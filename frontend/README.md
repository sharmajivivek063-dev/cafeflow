# CafeFlow frontend

Milestone 1 covers the café homepage, story, gallery, visit information, and public catalog. The menu reads the public endpoints in [the API contract](../docs/openapi.yaml). Product options show price estimates. The current backend contract has catalog and account operations. Checkout, tracking, payment and staff workflows will follow their corresponding contracts and review milestones.

## Run locally

From `frontend/`, use Node 24 and run `npm ci`, then `npm run dev`. By default the frontend at `http://localhost:5173` reads `http://localhost:8080/api/v1`. To override the base, copy `.env.example` to `.env.local` and set `VITE_API_BASE_URL`. Configure the Go backend with the exact frontend origin. Browser requests use credentials and the same hostname should be used for API and frontend during local development.

Run `npm run dev:mock` for the labeled demo catalog. The mock server only handles public catalog reads and is enabled by the Vite mock development mode. Normal development and production use the configured API. The home gallery contains generated illustrative photography. Hours, address and contact details need confirmed café information.

## Checks

- `npm run lint`
- `npm run typecheck`
- `npm test`
- `npm run build`
- `npx playwright install chromium` then `npm run test:e2e`

For static hosting, rewrite client routes such as `/menu/1` to `index.html` and configure the public API URL at build time. Vite environment variables prefixed with `VITE_` are public configuration.
