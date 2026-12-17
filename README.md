# CafeFlow

Go/Gin and MySQL 8+ backend for one pickup café. The API supports catalog browsing, admin menu management, customer accounts, guest sessions, server-priced checkout, pickup times, and pending orders with stock reservations. The frontend currently supports public catalog browsing.

## Local setup

1. Install Go 1.27.5 and Docker Compose. Copy `.env.example` to `.env` and set your own local database passwords.
2. Start MySQL with `docker compose up -d --wait mysql`.
3. Set DATABASE_DSN in the repository's .env file and adjust FRONTEND_ORIGINS if needed. In PowerShell, run:

```powershell
cd backend
go run ./cmd/migrate
go run .
```

The API listens on port 8080 by default. Use the same hostname for the API and frontend in the browser, typically `localhost`. Compose reads `.env` automatically. The API and migration commands load the repository .env file. Exported environment variables take precedence.

Load [demo catalog data](backend/seeds/demo.sql) using a MySQL client connected to the development database. The script seeds catalog entries at illustrative prices. See the [runbook](docs/runbook.md) for controlled admin setup.

## API

- Contract and frontend integration details are in [OpenAPI](docs/openapi.yaml) and [API notes](docs/api.md).
- Open the [CafeFlow M1 Postman collection](docs/CafeFlow%20M1) to exercise the local API. See the [Postman setup](docs/runbook.md#postman-admin-requests).
- See the [architecture decisions](docs/architecture.md), [threat model](docs/security.md), and [operator runbook](docs/runbook.md).

## Verify locally

From `backend/`, run `go test ./...`, `go vet ./...`, and `go build ./...`. Set `TEST_DATABASE_DSN` to a dedicated, disposable MySQL database to enable the API integration test. It applies migrations and writes synthetic accounts, sessions, and audit entries. Run `go test -race -count=1 ./...` with a supported C compiler and CGO enabled.
