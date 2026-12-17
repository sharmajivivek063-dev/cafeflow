package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"cafeflow/internal/auth"
	"cafeflow/internal/catalog"
	"cafeflow/internal/orders"

	"github.com/gin-gonic/gin"
)

type Config struct {
	Origins, Proxies []string
	Secure           bool
}
type API struct {
	auth      *auth.Service
	catalog   *catalog.Service
	orders    *orders.Service
	config    Config
	log       *slog.Logger
	passwords chan struct{}
	accounts  *limiter
}

func New(cfg Config, a *auth.Service, menu *catalog.Service, ordering *orders.Service, ready func(context.Context) error, log *slog.Logger) (*gin.Engine, error) {
	api := &API{auth: a, catalog: menu, orders: ordering, config: cfg, log: log, passwords: make(chan struct{}, 4), accounts: newLimiter(10, 10_000)}
	r := gin.New()
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	r.HandleMethodNotAllowed = true
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := r.SetTrustedProxies(cfg.Proxies); err != nil {
		return nil, err
	}
	r.Use(api.request, api.browser)
	r.NoRoute(func(c *gin.Context) { fail(c, 404, "not_found") })
	r.NoMethod(func(c *gin.Context) { fail(c, 405, "method_not_allowed") })
	v := r.Group("/api/v1")
	v.GET("/health/live", func(c *gin.Context) { c.JSON(200, gin.H{"status": "live"}) })
	v.GET("/health/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()
		if ready(ctx) != nil {
			fail(c, 503, "unavailable")
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})
	public := v.Group("/menu", rate(newLimiter(240, 20_000)))
	public.GET("/categories", api.categories(false))
	public.GET("/products", api.products(false))
	public.GET("/products/:id", api.product(false))
	identity := v.Group("/auth", rate(newLimiter(30, 20_000)))
	identity.POST("/register", api.register)
	identity.POST("/login", api.login)
	identity.POST("/refresh", api.refresh)
	identity.POST("/logout", api.logout)
	identity.POST("/guest", api.guest)
	v.GET("/me", rate(newLimiter(120, 20_000)), api.authenticate(false), func(c *gin.Context) { c.JSON(200, current(c)) })
	checkout := v.Group("/checkout", rate(newLimiter(90, 20_000)))
	checkout.GET("/pickup-times", api.pickupTimes)
	checkout.POST("/quote", api.quote)
	orderRoutes := v.Group("/orders", rate(newLimiter(60, 20_000)))
	orderRoutes.GET("/track/:token", api.trackOrder)
	orderRoutes.POST("", api.orderPrincipal, api.limitOrderCreation(newLimiter(10, 20_000)), api.createOrder)
	orderRoutes.GET("/:number", api.orderPrincipal, api.getOrder)
	orderRoutes.POST("/:number/cancel", api.orderPrincipal, api.cancelOrder)
	admin := v.Group("/admin", rate(newLimiter(120, 20_000)), api.authenticate(true), ratePrincipal(newLimiter(90, 10_000)))
	admin.GET("/categories", api.categories(true))
	admin.GET("/categories/:id", api.category)
	admin.POST("/categories", api.saveCategory(false))
	admin.PUT("/categories/:id", api.saveCategory(true))
	admin.DELETE("/categories/:id", api.remove(api.catalog.DeleteCategory))
	admin.GET("/products", api.products(true))
	admin.GET("/products/:id", api.product(true))
	admin.POST("/products", api.saveProduct(false))
	admin.PUT("/products/:id", api.saveProduct(true))
	admin.DELETE("/products/:id", api.remove(api.catalog.DeleteProduct))
	admin.PUT("/inventory/:id", api.setStock)
	return r, nil
}

func (a *API) request(c *gin.Context) {
	start := time.Now()
	var random [16]byte
	rand.Read(random[:])
	id := hex.EncodeToString(random[:])
	c.Set("request_id", id)
	c.Header("X-Request-ID", id)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Frame-Options", "DENY")
	c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	if a.config.Secure {
		c.Header("Strict-Transport-Security", "max-age=31536000")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	defer func() {
		if recover() != nil {
			a.log.Error("request panic", "request_id", id)
			if !c.Writer.Written() {
				fail(c, 500, "internal_error")
			} else {
				c.Abort()
			}
		}
		a.log.Info("http request", "request_id", id, "route", c.FullPath(), "method", c.Request.Method,
			"status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds())
	}()
	c.Next()
}

func (a *API) browser(c *gin.Context) {
	origin := c.GetHeader("Origin")
	allowed := false
	for _, value := range a.config.Origins {
		if origin == value {
			allowed = true
			break
		}
	}
	c.Writer.Header().Add("Vary", "Origin")
	if allowed {
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Expose-Headers", "X-Request-ID, Retry-After")
	}
	if c.Request.ContentLength > 64<<10 {
		fail(c, 413, "body_too_large")
		return
	}
	switch c.Request.Method {
	case http.MethodOptions:
		if !allowed {
			fail(c, 403, "origin_forbidden")
			return
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Protection")
		c.AbortWithStatus(204)
	case http.MethodGet, http.MethodHead:
		c.Next()
	default:
		if !allowed {
			failCSRF(c, "Set Origin to an allowed frontend origin.")
			return
		}
		if c.GetHeader("X-CSRF-Protection") != "1" {
			failCSRF(c, "Set X-CSRF-Protection to 1.")
			return
		}
		c.Next()
	}
}

func failCSRF(c *gin.Context, detail string) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"error": "csrf_forbidden", "detail": detail, "request_id": c.GetString("request_id"),
	})
}

func fail(c *gin.Context, status int, code string) {
	c.AbortWithStatusJSON(status, gin.H{"error": code, "request_id": c.GetString("request_id")})
}

func (a *API) handle(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	var fields catalog.FieldErrors
	switch {
	case errors.As(err, &fields):
		c.AbortWithStatusJSON(400, gin.H{
			"error": "invalid_input", "fields": fields, "request_id": c.GetString("request_id"),
		})
	case errors.Is(err, auth.ErrInvalid), errors.Is(err, catalog.ErrInvalid):
		fail(c, 400, "invalid_input")
	case errors.Is(err, auth.ErrUnauthorized):
		fail(c, 401, "unauthorized")
	case errors.Is(err, auth.ErrConflict), errors.Is(err, catalog.ErrConflict):
		fail(c, 409, "conflict")
	case errors.Is(err, catalog.ErrMissing):
		fail(c, 404, "not_found")
	case errors.Is(err, orders.ErrInvalid):
		fail(c, 400, "invalid_checkout")
	case errors.Is(err, orders.ErrMissing):
		fail(c, 404, "not_found")
	case errors.Is(err, orders.ErrUnavailable):
		fail(c, 409, "product_unavailable")
	case errors.Is(err, orders.ErrStock):
		fail(c, 409, "insufficient_stock")
	case errors.Is(err, orders.ErrPriceChanged):
		fail(c, 409, "price_changed")
	case errors.Is(err, orders.ErrState):
		fail(c, 409, "invalid_order_state")
	default:
		a.log.Error("request failed", "request_id", c.GetString("request_id"), "error_type", errorType(err))
		fail(c, 500, "internal_error")
	}
	return true
}

func errorType(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	return "unexpected"
}

func decode(c *gin.Context, dst any) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		fail(c, 415, "unsupported_media_type")
		return false
	}
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	err = d.Decode(dst)
	if err == nil {
		if extra := d.Decode(new(any)); extra == io.EOF {
			return true
		} else if extra == nil {
			err = errors.New("multiple JSON values")
		} else {
			err = extra
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(c, 413, "body_too_large")
	} else {
		fail(c, 400, "invalid_json")
	}
	return false
}

func id(c *gin.Context) (int64, bool) {
	v, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || v <= 0 {
		fail(c, 400, "invalid_id")
		return 0, false
	}
	return v, true
}
