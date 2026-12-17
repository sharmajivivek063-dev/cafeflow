package integration

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cafeflow/internal/auth"
	"cafeflow/internal/catalog"
	"cafeflow/internal/httpapi"
	"cafeflow/internal/orders"
	"cafeflow/internal/platform/mysql"
	"cafeflow/migrations"
	"github.com/gin-gonic/gin"
)

func TestMySQLOrdering(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN requires a disposable MySQL database")
	}
	db, err := mysql.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := migrations.Up(ctx, db); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 17, 5, 0, 0, 0, time.UTC)
	identity, err := auth.New(auth.SQLRepository{DB: db}, func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	ordering := orders.New(orders.SQLRepository{DB: db}, func() time.Time { return clock })
	gin.SetMode(gin.TestMode)
	api, err := httpapi.New(httpapi.Config{Secure: true, Origins: []string{origin}}, identity,
		catalog.New(catalog.SQLRepository{DB: db}), ordering, db.PingContext, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := harness{t: t, api: api}
	suffix := strings.ToLower(rand.Text())
	email := "orders-" + suffix + "@example.test"
	credentials := fmt.Sprintf(`"email":%q,"password":"synthetic test passphrase"`, email)
	h.call("POST", "/auth/register", `{"name":"Ordering Test",`+credentials+`}`, 201, nil)
	promoteQuery := `
		UPDATE users
		SET role = 'admin'
		WHERE email = ?`
	if _, err := db.ExecContext(ctx, promoteQuery, email); err != nil {
		t.Fatal(err)
	}
	admin := h.call("POST", "/auth/login", "{"+credentials+"}", 200, nil).Result().Cookies()
	var category catalog.Category
	read(t, h.call("POST", "/admin/categories", fmt.Sprintf(`{"name":%q,"is_active":true}`, suffix), 201, admin), &category)
	productBody := fmt.Sprintf(`{"category_id":%d,"name":"M2 Toast","base_price_paise":6500,"is_available":true,
		"options":[{"name":"Size","min_select":1,"max_select":1,"values":[{"name":"Large","price_delta_paise":500}]}]}`, category.ID)
	var product catalog.Product
	read(t, h.call("POST", "/admin/products", productBody, 201, admin), &product)
	productPath := fmt.Sprintf("/menu/products/%d", product.ID)
	read(t, h.call("GET", productPath, "", 200, nil), &product)
	productAdminPath := fmt.Sprintf("/admin/products/%d", product.ID)
	stockPath := fmt.Sprintf("/admin/inventory/%d", product.ID)
	guest := h.call("POST", "/auth/guest", "", 204, nil).Result().Cookies()
	other := h.call("POST", "/auth/guest", "", 204, nil).Result().Cookies()
	h.call("PUT", stockPath, `{"available_qty":1}`, 401, guest)
	h.call("PUT", stockPath, `{"available_qty":1}`, 200, admin)

	var slots struct{ Items []time.Time }
	read(t, h.call("GET", "/checkout/pickup-times", "", 200, nil), &slots)
	if len(slots.Items) == 0 || !slots.Items[0].Equal(clock.Add(15*time.Minute)) {
		t.Fatalf("unexpected first available pickup time: %v", slots.Items)
	}
	valueID := product.Options[0].Values[0].ID
	cart := func(at time.Time, values string, duplicate bool) string {
		item := fmt.Sprintf(`{"product_id":%d,"quantity":1,"option_value_ids":[%s]}`, product.ID, values)
		items := item
		if duplicate {
			items += "," + item
		}
		return fmt.Sprintf(`"pickup_at":%q,"items":[%s]`, at.Format(time.RFC3339), items)
	}
	selected := fmt.Sprint(valueID)
	validCart := cart(slots.Items[0], selected, false)
	h.call("POST", "/checkout/quote", "{"+cart(clock, selected, false)+"}", 400, nil)
	h.call("POST", "/checkout/quote", "{"+cart(slots.Items[0], "", false)+"}", 400, nil)
	h.call("POST", "/checkout/quote", "{"+cart(slots.Items[0], fmt.Sprint(valueID+1), false)+"}", 400, nil)
	h.call("POST", "/checkout/quote", "{"+cart(slots.Items[0], selected+","+selected, false)+"}", 400, nil)
	h.call("POST", "/checkout/quote", "{"+cart(slots.Items[0], selected, true)+"}", 409, nil)
	var quote orders.Quote
	read(t, h.call("POST", "/checkout/quote", "{"+validCart+"}", 200, nil), &quote)
	if quote.Total != 7000 || quote.Currency != "INR" || quote.Items[0].Options[0].ValueName != "Large" {
		t.Fatalf("unexpected quote: %+v", quote)
	}
	checkout := `{` + validCart + `,"guest_name":"Demo Guest","guest_mobile":"9999999999","expected_total_paise":7000}`
	h.call("POST", "/orders", checkout, 401, nil)
	h.call("POST", "/orders", strings.Replace(checkout, "7000", "1", 1), 409, guest)

	start := make(chan struct{})
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-start
			replies <- h.request("POST", "/orders", checkout, origin, "1", guest)
		}()
	}
	close(start)
	first, second := <-replies, <-replies
	if first.Code != http.StatusCreated {
		first, second = second, first
	}
	status(t, first, 201)
	status(t, second, 409)
	if !strings.Contains(second.Body.String(), "insufficient_stock") {
		t.Fatalf("unexpected concurrent-order failure: %s", second.Body.String())
	}
	var order orders.Order
	read(t, first, &order)
	if order.Fulfillment != orders.PendingPayment || order.TrackingToken == "" {
		t.Fatalf("unexpected order: %+v", order)
	}
	countOrdersQuery := `
		SELECT COUNT(DISTINCT order_id)
		FROM order_items
		WHERE product_id = ?`
	var orderCount int
	if err := db.QueryRowContext(ctx, countOrdersQuery, product.ID).Scan(&orderCount); err != nil || orderCount != 1 {
		t.Fatalf("want one committed order for the last item, got %d (%v)", orderCount, err)
	}
	path := "/orders/" + order.Number
	trackPath := "/orders/track/" + order.TrackingToken
	h.call("GET", path, "", 404, other)
	h.call("GET", path, "", 404, admin)
	h.call("POST", path+"/cancel", "", 404, other)
	h.call("GET", trackPath, "", 200, nil)
	h.call("PUT", productAdminPath, strings.Replace(productBody, "M2 Toast", "Renamed Toast", 1), 200, admin)
	var stored orders.Order
	read(t, h.call("GET", path, "", 200, guest), &stored)
	if stored.Items[0].Name != "M2 Toast" || stored.Total != 7000 || stored.TrackingToken != "" {
		t.Fatalf("order snapshot changed: %+v", stored)
	}
	h.call("POST", path+"/cancel", "", 204, guest)
	h.call("POST", path+"/cancel", "", 204, guest)
	assertStock := func(wantAvailable, wantReserved int64) {
		t.Helper()
		query := `
			SELECT available_qty, reserved_qty
			FROM inventory
			WHERE product_id = ?`
		var available, reserved int64
		err := db.QueryRowContext(ctx, query, product.ID).Scan(&available, &reserved)
		if err != nil || available != wantAvailable || reserved != wantReserved {
			t.Fatalf("want stock (%d, %d), got (%d, %d), error %v", wantAvailable, wantReserved, available, reserved, err)
		}
	}
	assertStock(1, 0)

	read(t, h.call("GET", productPath, "", 200, nil), &product)
	selected = fmt.Sprint(product.Options[0].Values[0].ID)
	accountCart := cart(slots.Items[1], selected, false)
	accountCheckout := "{" + accountCart + `,"expected_total_paise":7000}`
	var accountOrder orders.Order
	read(t, h.call("POST", "/orders", accountCheckout, 201, admin), &accountOrder)
	if accountOrder.TrackingToken != "" {
		t.Fatal("registered order returned a guest token")
	}
	accountPath := "/orders/" + accountOrder.Number
	h.call("GET", accountPath, "", 404, guest)
	assertStock(0, 1)
	clock = clock.Add(11 * time.Minute)
	for range 2 {
		if err := ordering.Expire(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var expired orders.Order
	read(t, h.call("GET", accountPath, "", 200, admin), &expired)
	if expired.Fulfillment != orders.Expired {
		t.Fatalf("expected expired order, got %s", expired.Fulfillment)
	}
	h.call("POST", accountPath+"/cancel", "", 409, admin)
	assertStock(1, 0)
	clock = clock.Add(25 * time.Hour)
	h.call("GET", trackPath, "", 404, nil)
}
