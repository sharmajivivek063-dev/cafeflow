# Frontend integration

Use the `/api/v1` prefix and send browser requests with `credentials: "include"`. Deploy the frontend and API on the same site over HTTPS so SameSite=Lax cookies work. Each browser mutation requires an Origin that exactly matches a configured frontend origin and `X-CSRF-Protection: 1`. JSON request bodies require `Content-Type: application/json` and are capped at 64 KiB. The frontend should keep credentials in the cookie jar.

Register creates a customer. Login sets the access and refresh cookies. Call refresh when the access token expires and serialize refresh calls across client requests. Logout revokes the presented session and clears both cookies. Guest establishment sets a separate expiring cookie. GET /me resolves only the caller's identity and requires no user identifier.

Catalog list responses use an `items` array. Use `limit` between 1 and 100 and `offset` between 0 and 10000. Products can be filtered by `category_id`. Public detail includes option and value IDs. Admin PUT replaces the entire object, including its option set. Product writes require an explicit base price. Omitted descriptions, ordering and boolean fields take their zero values. Option IDs can change when an admin replaces the option set. A category that still contains products returns 409 on delete.

Prices are integer INR paise. Register and login use email and bcrypt passwords. Customer registration uses a 12-character minimum and 72-byte maximum. Responses include a generated X-Request-ID; API errors include `error` and `request_id`. On 429, wait according to Retry-After.

For registration, enter a plain ASCII email address such as `name@example.com` with at most 254 characters and a name between 1 and 100 characters. The API trims and lowercases email addresses before saving them. Passwords can be passphrases and have no mandatory symbol or number pattern. The 72-byte limit counts UTF-8 bytes, so some characters count as multiple bytes.

Registration returns HTTP 400 with a `fields` map for invalid field values. Use the `email`, `password`, and `name` keys to display guidance next to each input. An email that is already registered returns HTTP 409 with a `detail` message. The existing account remains unchanged.
