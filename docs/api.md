# Frontend integration

Use the `/api/v1` prefix and send browser requests with `credentials: "include"`. Deploy the frontend and API on the same site over HTTPS so SameSite=Lax cookies work. Each browser mutation requires an Origin that exactly matches a configured frontend origin and `X-CSRF-Protection: 1`. JSON request bodies require `Content-Type: application/json` and are capped at 64 KiB. The frontend should keep credentials in the cookie jar.

Register creates a customer. Login sets the access and refresh cookies. Call refresh when the access token expires and serialize refresh calls across client requests. Logout revokes the presented session and clears both cookies. Guest establishment sets a separate expiring cookie. GET /me resolves only the caller's identity and requires no user identifier.

Catalog list responses use an `items` array. Use `limit` between 1 and 100 and `offset` between 0 and 10000. Products can be filtered by `category_id`. Public detail includes option and value IDs. Admin PUT replaces the entire object, including its option set. Product writes require an explicit base price. Omitted descriptions, ordering and boolean fields take their zero values. Option IDs can change when an admin replaces the option set. A category that still contains products returns 409 on delete.

Prices are integer INR paise. Register and login use email and bcrypt passwords. Customer registration uses a 12-character minimum and 72-byte maximum. Responses include a generated X-Request-ID; API errors include `error` and `request_id`. On 429, wait according to Retry-After.

For registration, enter a plain ASCII email address such as `name@example.com` with at most 254 characters and a name between 1 and 100 characters. The API trims and lowercases email addresses before saving them. Passwords can be passphrases and have no mandatory symbol or number pattern. The 72-byte limit counts UTF-8 bytes, so some characters count as multiple bytes.

Registration returns HTTP 400 with a `fields` map for invalid field values. Use the `email`, `password`, and `name` keys to display guidance next to each input. An email that is already registered returns HTTP 409 with a `detail` message. The existing account remains unchanged.

## Cart and pickup ordering

The client holds the draft cart. Each line supplies `product_id`, `quantity`, and selected `option_value_ids` from product detail. The server accepts up to 20 lines, 20 units per line, and 100 units per cart. It checks each option group's selection limits and combines quantities of the same product across lines for stock checks.

1. Fetch `GET /checkout/pickup-times` and use one of the returned RFC 3339 timestamps as `pickup_at`. Demo pickup times are every 15 minutes from 09:00 through 17:45 India time, for today and the next six calendar days. The minimum lead time is 15 minutes.
2. Send `POST /checkout/quote` with the cart and pickup time. The API returns line prices and an INR total in paise. Quotes use demo tax and discount amounts of zero. Quotes can change before submission and hold no stock.
3. Send `POST /orders` with the same cart and `expected_total_paise` from the quote. Use an active account session or call `POST /auth/guest` first. Guests also send `guest_name` and `guest_mobile` with 10 to 15 digits and an optional leading plus sign. A valid account session takes precedence when both cookies are present.
4. The order response returns `public_order_no`, a 10-minute reservation deadline, and a snapshot of the items and prices. Use `GET /orders/{number}` to retrieve it with the same account or guest session. The guest creation response also contains a tracking token. `GET /orders/track/{token}` returns status and pickup time until 24 hours after pickup. Treat that token as a credential.

A quote request uses this shape.

```json
{
  "items": [{"product_id": 42, "quantity": 2, "option_value_ids": [7]}],
  "pickup_at": "2026-12-18T10:30:00+05:30"
}
```

If order creation returns 409 `price_changed`, request a fresh quote and show the new total before submitting again. For 409 `product_unavailable` or `insufficient_stock`, let the customer edit their cart. A successful order starts in `PENDING_PAYMENT` with payment status `PENDING`. The owner can use `POST /orders/{number}/cancel` to move it to `CANCELLED`. Repeating a successful cancellation returns 204. The expiry worker moves abandoned orders to `EXPIRED` and releases stock. Payment processing and safe replay of an uncertain order submission are M3 work.

Admins can enable stock tracking for a product with `PUT /admin/inventory/{id}`. Supply `available_qty` as the quantity currently free to sell. The API preserves reserved units, reports both quantities, and audits the change. Products without an inventory row use catalog availability. Disable a tracked product in the catalog to retire it while preserving inventory and reservation records.
