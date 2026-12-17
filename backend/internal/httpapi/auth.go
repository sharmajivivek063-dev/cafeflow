package httpapi

import (
	"errors"
	"net/http"
	"time"

	"cafeflow/internal/auth"
	"github.com/gin-gonic/gin"
)

type loginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type registerInput struct {
	Name string `json:"name"`
	loginInput
}

func (a *API) passwordSlot(c *gin.Context, email string) bool {
	key, err := auth.NormalizeEmail(email)
	if err == nil && !a.accounts.allow(key) {
		limited(c)
		return false
	}
	select {
	case a.passwords <- struct{}{}:
		return true
	default:
		limited(c)
		return false
	}
}
func (a *API) register(c *gin.Context) {
	var input registerInput
	if !decode(c, &input) || !a.passwordSlot(c, input.Email) {
		return
	}
	defer func() { <-a.passwords }()
	user, err := a.auth.Register(c.Request.Context(), input.Name, input.Email, input.Password)
	var validation *auth.RegistrationError
	if errors.As(err, &validation) {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"error": "invalid_input", "fields": validation.Fields, "request_id": c.GetString("request_id"),
		})
		return
	}
	if errors.Is(err, auth.ErrConflict) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"error": "conflict", "detail": "This email is already registered. Sign in with your existing account.",
			"request_id": c.GetString("request_id"),
		})
		return
	}
	if a.handle(c, err) {
		return
	}
	c.JSON(http.StatusCreated, user)
}
func (a *API) login(c *gin.Context) {
	var input loginInput
	if !decode(c, &input) || !a.passwordSlot(c, input.Email) {
		return
	}
	defer func() { <-a.passwords }()
	user, creds, err := a.auth.Login(c.Request.Context(), input.Email, input.Password)
	if a.handle(c, err) {
		return
	}
	a.setCredentials(c, creds)
	c.JSON(200, user)
}
func (a *API) refresh(c *gin.Context) {
	creds, err := a.auth.Refresh(c.Request.Context(), a.cookie(c, "refresh"))
	if a.handle(c, err) {
		return
	}
	a.setCredentials(c, creds)
	c.Status(204)
}
func (a *API) logout(c *gin.Context) {
	if a.handle(c, a.auth.Logout(c.Request.Context(), a.cookie(c, "access"), a.cookie(c, "refresh"))) {
		return
	}
	a.setCookie(c, "access", "", -1)
	a.setCookie(c, "refresh", "", -1)
	c.Status(204)
}
func (a *API) guest(c *gin.Context) {
	token, err := a.auth.Guest(c.Request.Context(), a.cookie(c, "guest"))
	if a.handle(c, err) {
		return
	}
	if token != "" {
		a.setCookie(c, "guest", token, int(auth.GuestTTL.Seconds()))
	}
	c.Status(204)
}

func (a *API) authenticate(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := a.auth.User(c.Request.Context(), a.cookie(c, "access"))
		if a.handle(c, err) {
			return
		}
		if admin && user.Role != "admin" {
			fail(c, 403, "forbidden")
			return
		}
		c.Set("user", user)
		c.Next()
	}
}

func current(c *gin.Context) auth.User { return c.MustGet("user").(auth.User) }
func (a *API) cookieName(key string) string {
	if a.config.Secure {
		return "__Host-cafeflow_" + key
	}
	return "cafeflow_" + key
}
func (a *API) cookie(c *gin.Context, key string) string {
	cookie, err := c.Request.Cookie(a.cookieName(key))
	if err != nil {
		return ""
	}
	return cookie.Value
}
func (a *API) setCookie(c *gin.Context, key, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: a.cookieName(key), Value: value, Path: "/", HttpOnly: true,
		Secure: a.config.Secure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}
func (a *API) setCredentials(c *gin.Context, creds auth.Credentials) {
	remaining := max(1, int(time.Until(creds.ExpiresAt).Seconds()))
	a.setCookie(c, "access", creds.Access, min(remaining, int(auth.AccessTTL.Seconds())))
	a.setCookie(c, "refresh", creds.Refresh, remaining)
}
