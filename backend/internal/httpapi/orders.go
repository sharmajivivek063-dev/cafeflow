package httpapi

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"

	"cafeflow/internal/auth"
	"cafeflow/internal/orders"
	"github.com/gin-gonic/gin"
)

func (a *API) pickupTimes(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": a.orders.PickupTimes()})
}

func (a *API) quote(c *gin.Context) {
	var cart orders.Cart
	if !decode(c, &cart) {
		return
	}
	quote, err := a.orders.Quote(c.Request.Context(), cart)
	if !a.handle(c, err) {
		c.JSON(http.StatusOK, quote)
	}
}

func (a *API) orderPrincipal(c *gin.Context) {
	ctx := c.Request.Context()
	user, err := a.auth.User(ctx, a.cookie(c, "access"))
	if err == nil {
		c.Set("order_principal", orders.Principal{UserID: user.ID})
		c.Next()
		return
	}
	if !errors.Is(err, auth.ErrUnauthorized) {
		a.handle(c, err)
		return
	}
	hash, err := a.auth.GuestIdentity(ctx, a.cookie(c, "guest"))
	if !a.handle(c, err) {
		c.Set("order_principal", orders.Principal{GuestHash: hash})
		c.Next()
	}
}

func orderPrincipal(c *gin.Context) orders.Principal {
	return c.MustGet("order_principal").(orders.Principal)
}

func (a *API) limitOrderCreation(l *limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		owner := orderPrincipal(c)
		key := "guest:" + hex.EncodeToString(owner.GuestHash)
		if owner.UserID != 0 {
			key = "user:" + strconv.FormatInt(owner.UserID, 10)
		}
		if !l.allow(key) {
			limited(c)
			return
		}
		c.Next()
	}
}

func (a *API) createOrder(c *gin.Context) {
	var checkout orders.Checkout
	if !decode(c, &checkout) {
		return
	}
	order, err := a.orders.Create(c.Request.Context(), orderPrincipal(c), checkout)
	if !a.handle(c, err) {
		c.Header("Location", "/api/v1/orders/"+order.Number)
		c.JSON(http.StatusCreated, order)
	}
}

func (a *API) getOrder(c *gin.Context) {
	order, err := a.orders.Get(c.Request.Context(), orderPrincipal(c), c.Param("number"))
	if !a.handle(c, err) {
		c.JSON(http.StatusOK, order)
	}
}

func (a *API) cancelOrder(c *gin.Context) {
	if !a.handle(c, a.orders.Cancel(c.Request.Context(), orderPrincipal(c), c.Param("number"))) {
		c.Status(http.StatusNoContent)
	}
}

func (a *API) trackOrder(c *gin.Context) {
	status, err := a.orders.Track(c.Request.Context(), c.Param("token"))
	if !a.handle(c, err) {
		c.JSON(http.StatusOK, status)
	}
}

func (a *API) setStock(c *gin.Context) {
	productID, ok := id(c)
	if !ok {
		return
	}
	var input struct {
		Available *int64 `json:"available_qty"`
	}
	if !decode(c, &input) {
		return
	}
	if input.Available == nil {
		fail(c, http.StatusBadRequest, "invalid_input")
		return
	}
	stock, err := a.orders.SetStock(c.Request.Context(), actor(c), productID, *input.Available)
	if !a.handle(c, err) {
		c.JSON(http.StatusOK, stock)
	}
}
