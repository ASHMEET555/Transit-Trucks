# Haulline frontend

The web application for **Hauline**, a fleet operations platform for trucking carriers.

- Live app: https://haulline.ashmeet.tech/
- Main project documentation: [../README.md](../README.md)
- Go backend: [../backend-go/README.md](../backend-go/README.md)

## Stack

| Area | Technology |
|---|---|
| Framework | Next.js 15 (App Router) |
| UI | React 19, TypeScript |
| Styling | Tailwind CSS 4 |
| Maps | Leaflet and React Leaflet |
| Charts | Recharts |
| Icons | Lucide and Remixicon |
| Theme | next-themes |

The frontend communicates with the Go HTTP API. The API base URL is configured through `NEXT_PUBLIC_API_URL`; the local default in `src/data/data.ts` is `http://localhost:8000/api/v1`.

## Local development

Prerequisites: Node.js and a running Hauline backend. Follow the [backend setup](../backend-go/README.md) and the [root README](../README.md) for the full local stack.

```bash
cd frontend
npm install
npm run dev
```

Open http://localhost:3000.

Set `NEXT_PUBLIC_API_URL` when the backend API is not available at the default local URL. Keep secrets and server-only credentials out of `NEXT_PUBLIC_*` variables because values with that prefix are exposed to the browser.

## Useful scripts

```bash
npm run dev       # Start the development server
npm run build     # Build the production app
npm run start     # Serve the production build
npm run lint      # Run Next.js linting
npm run typecheck # Run TypeScript checks
npm test          # Run frontend unit tests
npm run test:e2e  # Run Playwright end-to-end tests
```

## Product areas

The frontend supports the workflows described in the [main README](../README.md), including fleet operations, trips and dispatch, live freight tracking, document review, finance, invoicing, and driver settlements.

The hosted sample environment uses simulated GPS/vehicle telemetry. See the main README for the product walkthrough, architecture, screenshots, and current demo limitations.
