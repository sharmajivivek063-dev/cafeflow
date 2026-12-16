# CafeFlow — Product & Technical Specification
Version 1.0 | 16 December 2026

## 1. Purpose and decisions
Build a portfolio-quality, production-oriented coffee-shop ordering platform that can later serve one real Indian café. New repository, separate from the existing task API. Launch with **one shop**, **pickup only**, **budget-friendly menu**, **guest and registered checkout**, **online payment plus optional cash at pickup**, and a staff/admin dashboard. Delivery, premium products, coupons, prepaid membership, and multi-branch support are future enhancements, not launch requirements. Cash-at-pickup is a proposed option to confirm before implementation.

Stack: Go (current stable version), Gin, `database/sql` with MySQL driver, MySQL 8+, React with TypeScript, Docker Compose, Postman/OpenAPI, GitHub Actions. Razorpay sandbox as the initial gateway candidate; check current API documentation and account eligibility before integration. Use a modular monolith, not microservices.

## 2. Roles and experience
- Guest: browse products, choose variants/add-ons, order for pickup, pay, track via unguessable expiring token; no coupons or membership benefits.
- Registered customer: same plus profile, order history, future standard coupons; never access another user's orders.
- Staff: view paid/accepted pickup orders and progress preparation; cannot edit financial records or grant admin privileges.
- Admin: manage catalog, inventory, pickup availability, staff roles, refunds under explicit authorization, and reports.

Core pages: Home, Menu/Product Detail, Cart, Checkout, Payment Result, Track Order, Register/Login, My Orders, Admin Login, Admin Menu, Admin Orders, Admin Inventory, Admin Reports. Gallery, story, opening hours, location, contact and mobile accessibility are part of public site.

## 3. Order lifecycle
Draft cart -> checkout quote -> order `PENDING_PAYMENT` (or `AWAITING_CASH` if cash enabled).
For online payment: verified gateway confirmation -> `PAID` -> `ACCEPTED` -> `PREPARING` -> `READY_FOR_PICKUP` -> `COMPLETED`.
Alternative transitions: `PAYMENT_FAILED`, `EXPIRED`, `CANCELLED`, `REFUND_PENDING`, `REFUNDED` with explicit permitted transitions and financial status tracked separately from fulfillment status. A failed browser redirect is not authoritative. Never treat an unverified client callback as payment success. Handle payment success arriving after cancellation/expiry through reconciliation and refund/manual review, not silently discarding funds.
Order creation stores immutable item names, quantities, unit prices, tax/discount breakdown, currency INR and total in integer paise. Server calculates all prices and eligibility. Use snapshots so catalog edits do not change existing orders.

## 4. Payment reliability — nonnegotiable
- Create internal order with unique merchant reference before requesting gateway order/payment.
- Persist gateway IDs, attempt state, amount and currency; unique constraints for gateway payment IDs and event IDs.
- Authenticate webhook using provider-specified HMAC/signature procedure on the **raw request body**, current provider docs, constant-time comparison, configured secret and documented rotation.
- Webhook inbox: durably store deduplicated event, acknowledge promptly, process idempotently, and retry safely. Never assume event ordering.
- On successful verified payment, atomically transition payment and order states in a MySQL transaction; duplicate delivery must be harmless.
- Reconcile unresolved payments by calling the provider's authenticated API after restart, missed webhook or uncertain timeout. A gateway API timeout means **unknown**, not failed; never automatically charge again.
- Use checkout idempotency keys scoped to the authenticated user or guest session and request fingerprint; store unique keys, enforce same-response replay, reject key reuse with different payload.
- Refunds require authorization, persisted intent, gateway verification and reconciliation. No blind retries of non-idempotent gateway calls.
- Never store PAN, CVV, UPI PIN or other payment credentials; use provider-hosted checkout. Keep production and sandbox credentials separate.

## 5. Inventory and concurrency
Define whether stock represents sellable prepared items or ingredients; v1 may use sellable product stock. Reserve inventory atomically with conditional SQL updates (`available >= requested`) inside transaction. Reservation has expiration, and failed/expired/cancelled orders release it exactly once. Confirm reservation on payment; prevent negative inventory. Use row locks/consistent lock order where needed; test concurrent last-item purchases. For made-to-order drinks, use availability/capacity limits rather than pretending each coffee is pre-stocked.

## 6. Security requirements
Threat model: credential stuffing, broken object-level authorization, admin privilege escalation, price tampering, replay/duplicate requests, webhook forgery, CSRF/XSS, SQL injection, mass assignment, secret leakage, resource exhaustion, malicious file uploads, insider misuse.
- TLS/HTTPS, secure headers, restrictive CORS, request size limits, timeouts, and rate limits by route and principal; configure trusted proxies explicitly.
- Parameterized SQL only; context-aware DB calls and connection pool limits; migrations under version control; least-privilege DB credentials.
- Strong password hashing (Argon2id preferred, or appropriately configured bcrypt), password reset with short-lived one-use token, email/mobile verification if used; do not log secrets.
- JWT only if appropriate: validate algorithm, issuer, audience, exp/nbf, key rotation; short-lived access tokens; rotating revocable refresh tokens stored hashed. For browser clients prefer HttpOnly Secure SameSite cookies and CSRF defense on cookie-authenticated mutations. Avoid storing long-lived tokens in localStorage.
- Server-side role checks on every privileged action; object ownership checks for every order and profile; guest tracking token cryptographically random, scoped, expiring, and stored hashed.
- Strict input validation, output encoding, CSP appropriate to frontend, avoid unsafe HTML; sanitize uploads or avoid uploads in v1.
- Store secrets in env/secret manager, never git; .env.example only; dependency scanning and secret scanning; audit admin actions with actor, request ID and timestamp, redact PII.
- Encrypt in transit; use encrypted backups/storage where available; minimize PII, define retention/deletion and access policies; consider applicable Indian privacy, tax and consumer requirements with qualified review before live launch.
- No system is 'fully secure'; require threat modeling, code review, penetration testing and ongoing patches before production.

## 7. Suggested MySQL schema
`users(id, name, email nullable unique, mobile nullable unique, password_hash nullable, role, created_at, updated_at)`
`refresh_sessions(id, user_id, token_hash, expires_at, revoked_at)`
`products(id, category_id, name, description, base_price_paise, is_available, image_url, created_at, updated_at)`
`categories(id, name, sort_order, is_active)`
`product_options`, `product_option_values` for size, milk and add-ons with price deltas
`inventory(id, product_id unique, available_qty, reserved_qty, updated_at)` (only for stock-tracked products)
`carts`, `cart_items` (optional server cart for logged-in; guests can carry signed/session cart but reprice at checkout)
`orders(id, public_order_no unique, user_id nullable, guest_name, guest_mobile, order_type, fulfillment_status, payment_status, subtotal_paise, discount_paise, tax_paise, total_paise, currency, pickup_at, created_at, updated_at)`
`order_items(id, order_id, product_id nullable, product_name_snapshot, selected_options_json, qty, unit_price_paise, line_total_paise)`
`inventory_reservations(id, order_id, product_id, qty, status, expires_at)`
`payments(id, order_id, provider, provider_order_id unique nullable, provider_payment_id unique nullable, amount_paise, currency, status, created_at, updated_at)`
`payment_events(id, provider_event_id unique, payload_hash, processing_status, received_at, processed_at)` (protect raw event payload as sensitive)
`checkout_idempotency(id, scope, idem_key, request_hash, order_id, response_json, expires_at, unique(scope, idem_key))`
`guest_tracking_tokens(id, order_id, token_hash unique, expires_at)`
`audit_logs(id, actor_user_id, action, entity_type, entity_id, request_id, created_at)`

Use foreign keys, CHECK constraints where appropriate, explicit indexes on common filters, UTC timestamps, and schema migrations. Avoid float for money.

## 8. Proposed API (versioned `/api/v1`)
Public: `GET /health/live`, `GET /health/ready`, `GET /menu/categories`, `GET /menu/products`, `GET /menu/products/:id`.
Auth: `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`, `GET /me`.
Checkout: `POST /checkout/quote`, `POST /orders` (Idempotency-Key), `GET /orders/:id` (owner only), `GET /orders/track/:token` (guest), `POST /orders/:id/payment-intent` (idempotent).
Payment: `POST /webhooks/razorpay` (public endpoint, **signature-verified**), `GET /orders/:id/payment-status` (authorized).
Admin/staff: `GET /admin/orders`, `PATCH /admin/orders/:id/status`, CRUD `/admin/products`, `/admin/categories`, inventory adjustments, `GET /admin/reports/sales`; protect each by role and audit.
Prefer opaque public order identifiers over sequential IDs in external URLs. Document request/response schemas, status codes, pagination, filtering and errors in OpenAPI.

## 9. Repo structure
```
cafeflow/
  backend/
    cmd/api/main.go
    internal/config/
    internal/http/{handlers,middleware,routes}/
    internal/{auth,catalog,cart,orders,inventory,payments,admin}/
    internal/platform/{mysql,logging,clock}/
    migrations/
    tests/integration/
    go.mod
  frontend/
    src/{app,pages,components,features,lib,styles}/
    package.json
  docs/{architecture.md,api.md,security.md,runbook.md}
  .github/workflows/
  compose.yaml
  .env.example
  README.md
```
Modules should expose interfaces at external boundaries (gateway, clock, repository), use dependency injection, avoid circular dependencies, and keep HTTP handlers thin. Use Go context, errors.Is/As, and structured logs.

## 10. Test plan and release gates
Unit: pricing, tax/discount, authorization, state transitions, webhook validation, idempotency.
Integration: MySQL migrations, rollback, duplicate checkout, concurrent stock reservation, role isolation, guest-token access.
Failure injection: payment captured then server crashes before DB update; webhook duplicate/out of order; webhook delivery lost; gateway timeout; DB unavailable; retry after unknown result; reservation expiry; refunds.
Security: invalid JWT, wrong roles, cross-user access, forged webhook, price tampering, SQL injection, brute force throttling, CSRF if cookie auth, sensitive data in logs.
CI: gofmt/go vet, `go test -race`, integration tests with ephemeral MySQL, frontend lint/typecheck/tests/build, vulnerability/secret scanning. Document measured test outcomes; don't claim unperformed security audits.
Production readiness: HTTPS, domain, secrets, least-privilege accounts, automated backups and restore drill, monitoring/alerts, rollback, incident playbook, payment reconciliation job, data retention, legal/payment-provider review.

## 11. Phases and acceptance criteria
M0: architecture, ADRs, OpenAPI outline, migration and threat model.
M1: catalog + authentication + guest sessions; admin can manage menu; users cannot access others' data.
M2: cart, server-side quote, pickup time, inventory reservation, order state machine; concurrent orders cannot oversell.
M3: sandbox gateway, verified webhooks, idempotency and reconciliation; crash-after-payment scenario passes.
M4: staff dashboard, reporting, observability, Docker/CI, docs, deployment checklist.
Later: delivery (address, service area, fees, rider tracking), coupons for registered users, capped prepaid 30-day membership with explicit expiry and renewal, premium menu, branches. Do not implement later phases prematurely.

## 12. Business assumptions requiring validation
Initial audience and exact shop location undecided; sample prices are illustrative, not market-verified. Membership examples (₹149/30 days, capped discounts) are hypotheses requiring margin analysis. Decide whether cash-at-pickup is enabled, how taxes are calculated, actual pickup hours, cancellation/refund policy, stock model, and identity verification before launch. Never use real customer/payment data in demos.
