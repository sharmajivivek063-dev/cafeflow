package integration

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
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

const origin = "https://cafe.example"

func TestMySQLAPI(t *testing.T) {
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
	for range 2 {
		if err := migrations.Up(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	clock := time.Now().UTC()
	a, err := auth.New(auth.SQLRepository{DB: db}, func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	api, err := httpapi.New(httpapi.Config{Secure: true, Origins: []string{origin}}, a, catalog.New(catalog.SQLRepository{DB: db}),
		orders.New(orders.SQLRepository{DB: db}, time.Now), db.PingContext, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := harness{t: t, api: api}
	h.call("GET", "/health/live", "", 200, nil)
	h.call("GET", "/health/ready", "", 200, nil)
	preflight := h.request("OPTIONS", "/auth/login", "", origin, "", nil)
	status(t, preflight, 204)
	if preflight.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatal("allowed preflight omitted CORS")
	}
	status(t, h.request("OPTIONS", "/auth/login", "", "https://evil.example", "", nil), 403)
	missingHeader := h.request("POST", "/auth/guest", "", origin, "", nil)
	status(t, missingHeader, 403)
	if !strings.Contains(missingHeader.Body.String(), "Set X-CSRF-Protection to 1.") {
		t.Fatal("CSRF response did not identify the missing protection header")
	}
	badOrigin := h.request("POST", "/auth/guest", "", "https://wrong.example", "1", nil)
	status(t, badOrigin, 403)
	if !strings.Contains(badOrigin.Body.String(), "Set Origin to an allowed frontend origin.") {
		t.Fatal("CSRF response did not identify the disallowed origin")
	}
	status(t, h.request("POST", "/auth/guest", "", "https://evil.example", "1", nil), 403)

	suffix := strings.ToLower(rand.Text())
	adminEmail := "admin-" + suffix + "@example.test"
	customerEmail := "user-" + suffix + "@example.test"
	password := "local synthetic password"
	credentials := func(email string) string { return fmt.Sprintf(`{"email":%q,"password":%q}`, email, password) }
	account := func(email, name string) string {
		return fmt.Sprintf(`{"email":%q,"password":%q,"name":%q}`, email, password, name)
	}
	h.call("POST", "/auth/register", strings.TrimSuffix(account(adminEmail, "Sample Admin"), "}")+`,"role":"admin"}`, 400, nil)
	var invalid struct{ Fields map[string]string }
	read(t, h.call("POST", "/auth/register", `{"name":"","email":"invalid","password":"short"}`, 400, nil), &invalid)
	if invalid.Fields["name"] == "" || !strings.Contains(invalid.Fields["email"], "name@example.com") ||
		!strings.Contains(invalid.Fields["password"], "12 characters") {
		t.Fatalf("missing registration guidance: %v", invalid.Fields)
	}
	h.call("POST", "/auth/register", account(adminEmail, "Sample Admin"), 201, nil)
	h.call("POST", "/auth/register", account(customerEmail, "Sample Customer"), 201, nil)
	duplicate := strings.ReplaceAll(account(strings.ToUpper(customerEmail), "Duplicate"), password, "different test password")
	var conflict struct{ Detail string }
	read(t, h.call("POST", "/auth/register", duplicate, 409, nil), &conflict)
	if !strings.Contains(conflict.Detail, "already registered") {
		t.Fatal("duplicate registration did not explain the conflict")
	}
	h.call("POST", "/auth/login", credentials("x'OR'1'='1@example.test"), 401, nil)
	updateAdminQuery := `
		UPDATE users
		SET role = 'admin'
		WHERE email = ?`
	if _, err := db.ExecContext(ctx, updateAdminQuery, adminEmail); err != nil {
		t.Fatal(err)
	}
	admin := h.call("POST", "/auth/login", credentials(adminEmail), 200, nil).Result().Cookies()
	customer := h.call("POST", "/auth/login", credentials(customerEmail), 200, nil).Result().Cookies()
	if len(admin) != 2 || len(customer) != 2 {
		t.Fatal("expected session cookies")
	}
	for _, cookie := range customer {
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
			t.Fatalf("unsafe cookie attributes for %s", cookie.Name)
		}
	}
	var customerProfile auth.User
	read(t, h.call("GET", "/me?user_id=1", "", 200, customer), &customerProfile)
	if customerProfile.Email != customerEmail || customerProfile.Role != "customer" || customerProfile.Name != "Sample Customer" {
		t.Fatal("profile did not match the original registered account")
	}
	h.call("GET", "/admin/products", "", 401, nil)
	h.call("POST", "/admin/categories", `{"name":"Forbidden"}`, 403, customer)
	updateStaffQuery := `
		UPDATE users
		SET role = 'staff'
		WHERE email = ?`
	if _, err := db.ExecContext(ctx, updateStaffQuery, customerEmail); err != nil {
		t.Fatal(err)
	}
	h.call("GET", "/admin/products", "", 403, customer)
	h.call("GET", "/menu/products/1%20OR%201=1", "", 400, nil)
	h.call("GET", "/menu/products?limit=101", "", 400, nil)
	h.call("POST", "/auth/register", `{"name":"`+strings.Repeat("x", 65<<10)+`"}`, 413, nil)

	var cat struct{ ID int64 }
	catBody := fmt.Sprintf(`{"name":%q,"sort_order":10,"is_active":false}`, "Demo "+suffix)
	read(t, h.call("POST", "/admin/categories", catBody, 201, admin), &cat)
	productBody := fmt.Sprintf(`{"category_id":%d,"name":"Filter Coffee","description":"Sample","base_price_paise":6500,"is_available":true,
 "options":[{"name":"Size","min_select":1,"max_select":1,"values":[{"name":"Regular","price_delta_paise":0}]}]}`, cat.ID)
	var product struct{ ID int64 }
	var optionError struct{ Fields map[string]string }
	read(t, h.call("POST", "/admin/products", strings.Replace(productBody, `"max_select":1`, `"max_select":2`, 1), 400, admin), &optionError)
	if !strings.Contains(optionError.Fields["options[0]"], "max_select") {
		t.Fatal("invalid option did not identify the affected field")
	}
	h.call("POST", "/admin/products", strings.Replace(productBody, `"base_price_paise":6500`, `"base_price_paise":-1`, 1), 400, admin)
	var priceError struct{ Fields map[string]string }
	read(t, h.call("POST", "/admin/products", strings.Replace(productBody, `"base_price_paise":6500,`, "", 1), 400, admin), &priceError)
	if !strings.Contains(priceError.Fields["base_price_paise"], "paise") {
		t.Fatal("missing price did not identify the required field")
	}
	read(t, h.call("POST", "/admin/products", productBody, 201, admin), &product)
	publicPath := fmt.Sprintf("/menu/products/%d", product.ID)
	adminPath := fmt.Sprintf("/admin/products/%d", product.ID)
	categoryPath := fmt.Sprintf("/admin/categories/%d", cat.ID)
	h.call("GET", publicPath, "", 404, nil)
	var listing struct{ Items []catalog.Product }
	filter := fmt.Sprintf("/menu/products?category_id=%d", cat.ID)
	read(t, h.call("GET", filter, "", 200, nil), &listing)
	if len(listing.Items) != 0 {
		t.Fatal("public listing exposed a product from an inactive category")
	}
	h.call("GET", categoryPath, "", 200, admin)
	h.call("PUT", categoryPath, strings.Replace(catBody, "false", "true", 1), 200, admin)
	read(t, h.call("GET", filter, "", 200, nil), &listing)
	if len(listing.Items) != 1 || listing.Items[0].ID != product.ID {
		t.Fatal("public listing omitted an available product")
	}
	var detail catalog.Product
	read(t, h.call("GET", publicPath, "", 200, nil), &detail)
	if detail.Price != 6500 || len(detail.Options) != 1 || len(detail.Options[0].Values) != 1 {
		t.Fatal("incomplete product detail")
	}
	invalidUpdate := strings.Replace(productBody, `"name":"Regular","price_delta_paise":0}`, `"name":"Regular","price_delta_paise":0},{"name":"Regular","price_delta_paise":1}`, 1)
	h.call("PUT", adminPath, strings.Replace(invalidUpdate, "6500", "9999", 1), 409, admin)
	read(t, h.call("GET", publicPath, "", 200, nil), &detail)
	if detail.Price != 6500 || len(detail.Options[0].Values) != 1 {
		t.Fatal("failed update changed product")
	}
	h.call("PUT", adminPath, productBody, 200, admin)
	h.call("DELETE", categoryPath, "", 409, admin)
	h.call("DELETE", adminPath, "", 204, admin)
	h.call("DELETE", categoryPath, "", 204, admin)
	h.call("GET", publicPath, "", 404, nil)
	var auditRows int
	countAuditQuery := `
		SELECT COUNT(*)
		FROM audit_logs a
		JOIN users u ON u.id = a.actor_user_id
		WHERE u.email = ?`
	if err := db.QueryRowContext(ctx, countAuditQuery, adminEmail).Scan(&auditRows); err != nil || auditRows != 6 {
		t.Fatalf("want six successful audited mutations, got %d (%v)", auditRows, err)
	}

	guest := h.call("POST", "/auth/guest", "", 204, nil).Result().Cookies()
	if len(guest) != 1 {
		t.Fatal("missing guest cookie")
	}
	if rotated := h.call("POST", "/auth/guest", "", 204, guest).Result().Cookies(); len(rotated) != 0 {
		t.Fatal("valid guest session replaced")
	}
	h.call("GET", "/me", "", 401, guest)
	clock = clock.Add(auth.AccessTTL + time.Second)
	h.call("GET", "/me", "", 401, customer)
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { replies <- h.request("POST", "/auth/refresh", "", origin, "1", customer) }()
	}
	first, second := <-replies, <-replies
	if first.Code != 204 {
		first, second = second, first
	}
	status(t, first, 204)
	status(t, second, 401)
	replacement := first.Result().Cookies()
	h.call("POST", "/auth/refresh", "", 401, customer)
	h.call("GET", "/me", "", 200, replacement)
	h.call("POST", "/auth/logout", "", 204, replacement)
	h.call("GET", "/me", "", 401, replacement)
	h.call("POST", "/auth/refresh", "", 401, replacement)
	clock = clock.Add(auth.GuestTTL)
	if cookies := h.call("POST", "/auth/guest", "", 204, guest).Result().Cookies(); len(cookies) != 1 || cookies[0].Value == guest[0].Value {
		t.Fatal("expired guest was not replaced")
	}
	var throttled bool
	for range 31 {
		r := h.request("POST", "/auth/guest", "", origin, "1", guest)
		if r.Code == 429 {
			throttled = r.Header().Get("Retry-After") != ""
			break
		}
		status(t, r, 204)
	}
	if !throttled {
		t.Fatal("auth route did not enforce IP quota")
	}
	simulateDBFailure(t, db, h)
}

func simulateDBFailure(t *testing.T, db *sql.DB, h harness) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	h.call("GET", "/health/ready", "", 503, nil)
	r := h.call("GET", "/menu/categories", "", 500, nil)
	if strings.Contains(r.Body.String(), "sql:") {
		t.Fatal("database error leaked")
	}
}

type harness struct {
	t   *testing.T
	api http.Handler
}

func (h harness) request(method, path, body, source, csrf string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Origin", source)
	req.Header.Set("X-CSRF-Protection", csrf)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	r := httptest.NewRecorder()
	h.api.ServeHTTP(r, req)
	return r
}
func (h harness) call(method, path, body string, code int, cookies []*http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	r := h.request(method, path, body, origin, "1", cookies)
	status(h.t, r, code)
	return r
}
func status(t *testing.T, r *httptest.ResponseRecorder, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("got status %d, want %d. Body %s", r.Code, want, r.Body.String())
	}
}
func read(t *testing.T, r *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), dst); err != nil {
		t.Fatal(err)
	}
}
