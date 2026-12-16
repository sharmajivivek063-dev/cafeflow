# Threat model

| Boundary | Exposure | Control |
| --- | --- | --- |
| Browser | CSRF and token disclosure | HttpOnly cookies, Secure by default, SameSite=Lax, exact Origin allowlist and required mutation header |
| Identity | Stuffing and privilege escalation | Password hashing, throttling, fixed registration role and current DB role lookup |
| Object access | Cross-customer access | Self-only profile endpoint. Future orders require ownership on every read and mutation |
| Catalog | Injection, hidden products, mass assignment | Parameters, strict JSON fields, public visibility filters and admin gate |
| Operations | Secret or PII leakage | Route-template logging, generic internal errors, no body/cookie logging |
| Future checkout | Tampered totals, oversell and duplicate requests | Server pricing, transactional reservations and checkout idempotency |
| Future gateway | Forgery, replay and timeout ambiguity | Raw-body signature, durable event inbox, provider verification and reconciliation |

Before launch, review TLS, proxy trust, credential lifecycle, retention and deletion, backup restoration, monitoring, dependencies, penetration testing and applicable Indian legal requirements.

M1 treats email as a login identifier. Email ownership verification and self-service password reset remain open. Duplicate registration exposes whether an email is registered. Rotation invalidates the previous credential. Session-family reuse detection remains open. Browser clients need to coordinate refresh and logout. Operators can revoke sessions after suspected compromise.
