package httpapi

import (
	"context"
	"strconv"

	"cafeflow/internal/catalog"
	"github.com/gin-gonic/gin"
)

func page(c *gin.Context) (catalog.Page, bool) {
	limit, e1 := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, e2 := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if e1 != nil || e2 != nil {
		fail(c, 400, "invalid_pagination")
		return catalog.Page{}, false
	}
	return catalog.Page{Limit: limit, Offset: offset}, true
}
func (a *API) categories(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := page(c)
		if !ok {
			return
		}
		items, err := a.catalog.Categories(c.Request.Context(), admin, p)
		if !a.handle(c, err) {
			c.JSON(200, gin.H{"items": items})
		}
	}
}
func (a *API) products(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := page(c)
		if !ok {
			return
		}
		category, err := strconv.ParseInt(c.DefaultQuery("category_id", "0"), 10, 64)
		if err != nil {
			fail(c, 400, "invalid_category")
			return
		}
		items, err := a.catalog.Products(c.Request.Context(), admin, category, p)
		if !a.handle(c, err) {
			c.JSON(200, gin.H{"items": items})
		}
	}
}
func (a *API) category(c *gin.Context) {
	key, ok := id(c)
	if !ok {
		return
	}
	result, err := a.catalog.Category(c.Request.Context(), true, key)
	if !a.handle(c, err) {
		c.JSON(200, result)
	}
}
func (a *API) product(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := id(c)
		if !ok {
			return
		}
		result, err := a.catalog.Product(c.Request.Context(), admin, key)
		if !a.handle(c, err) {
			c.JSON(200, result)
		}
	}
}
func mutationID(c *gin.Context, update bool) (int64, bool) {
	if update {
		return id(c)
	}
	return 0, true
}
func actor(c *gin.Context) catalog.Actor {
	return catalog.Actor{UserID: current(c).ID, RequestID: c.GetString("request_id")}
}
func saved(c *gin.Context, key int64, update bool) {
	status := 201
	if update {
		status = 200
	}
	c.JSON(status, gin.H{"id": key})
}
func (a *API) saveCategory(update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := mutationID(c, update)
		var input catalog.CategoryInput
		if !ok || !decode(c, &input) {
			return
		}
		key, err := a.catalog.SaveCategory(c.Request.Context(), actor(c), key, input)
		if !a.handle(c, err) {
			saved(c, key, update)
		}
	}
}
func (a *API) saveProduct(update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := mutationID(c, update)
		var input struct {
			catalog.ProductInput
			Price *int64 `json:"base_price_paise"`
		}
		if !ok || !decode(c, &input) {
			return
		}
		if input.Price == nil {
			a.handle(c, catalog.FieldErrors{"base_price_paise": "Send an integer price in paise. For example, 6500 means 65 rupees."})
			return
		}
		input.ProductInput.Price = *input.Price
		key, err := a.catalog.SaveProduct(c.Request.Context(), actor(c), key, input.ProductInput)
		if !a.handle(c, err) {
			saved(c, key, update)
		}
	}
}
func (a *API) remove(remove func(context.Context, catalog.Actor, int64) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := id(c)
		if ok && !a.handle(c, remove(c.Request.Context(), actor(c), key)) {
			c.Status(204)
		}
	}
}
