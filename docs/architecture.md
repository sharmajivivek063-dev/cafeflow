# Architecture

CafeFlow is a single-store pickup modular monolith. Gin owns transport, domain services own input and business validation, and MySQL repositories own SQL. API processes use a bounded pool and run separately from the migration command.

## Decisions

- ADR 001. Browser clients use short-lived opaque authenticated sessions and rotated refresh credentials. MySQL stores SHA-256 token digests and resolves roles from the current user row. Cookie-authenticated mutations require an allowed Origin and a custom header.
- ADR 002. Public catalog queries filter on both category activity and product availability. Admin reads include hidden entries. Product option groups belong to one product and specify bounded selection counts.
- ADR 003. Apply versioned migrations with Goose. Use UTC connections and integer paise. Sequence is baseline audit storage, identity and sessions, catalog and options, then future transactional modules.
- ADR 004. Future order creation owns immutable snapshots and stock reservation in one transaction. Future payment processing owns provider attempts, inbox, reconciliation and refunds. Late verified capture must enter a resolution path independent of fulfillment state.

Cash, tax, pickup hours, refunds, identity verification and inventory policies require confirmation in their respective phases.

## Planned API and schema

| Phase | API under /api/v1 | Schema |
| --- | --- | --- |
| M2 | Checkout quote, order creation, order detail, guest tracking and pickup availability | Pickup slots, orders, immutable item snapshots, guest tracking tokens, stock and reservations |
| M3 | Payment intent, authorized payment status and Razorpay webhook | Provider attempts, webhook inbox, checkout idempotency and refund intents |
| M4 | Staff order list and transitions, inventory adjustments, sales reports and operator workflows | Reporting indexes and any additional audit data required by the confirmed flows |

Keep order pricing and stock decisions in the checkout transaction. Keep provider network calls outside database transactions and retain enough durable state to reconcile an interrupted request.
