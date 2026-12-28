# haulline

Planned hosted demo: [haulline.ashmeet.tech](https://haulline.ashmeet.tech).

haulline is a fleet-operations prototype built on Next.js, Go and PostgreSQL. In the demo, dispatchers manage drivers and vehicles, run trips through dispatch and closeout, and follow simulated truck positions on the live freight map.

## Start the demo

Run these commands from the repository root using Docker Compose. Use a fresh demo database. The seed command replaces operational sample records.

1. Copy `deploy/demo.env.example` to `deploy/demo.env` and set the database password, session secret and demo login password. Use a URL-safe database password and a session secret of at least 32 bytes.
2. Start the application.

   ```sh
   docker compose --env-file deploy/demo.env up -d --build
   docker compose --env-file deploy/demo.env --profile demo run --rm seed
   docker compose --env-file deploy/demo.env --profile demo up -d simulator
   ```

3. Open [haulline](http://localhost:8080). Sign in as `fleet@transitops.com` and select **Fleet Manager**, or use `admin@transitops.com` and select **Admin** to show audit and user administration. Use the password you set in `SEED_PASSWORD`.
4. Open [Live freight map](http://localhost:8080/live-map), select a vehicle, and inspect its progress and dispatch brief. The simulator posts positions every two seconds. Dashed lines indicate approximate geometry when a road route is unavailable.

Readiness is available at [the gateway health endpoint](http://localhost:8080/readyz). Compose applies PostgreSQL migrations before Go starts. Caddy proxies browser requests and WebSocket upgrades to the same API origin.

For a hosted demo, use an isolated database and run the seed command during setup with the seeded password set and `ENV=local` for that command only. Run the application with `TRANSITOPS_ENV=production`, the public HTTPS URL in `PUBLIC_ORIGIN`, and fresh `SESSION_SECRET`, `METRICS_TOKEN`, and `JOB_SECRET` values. Set `COOKIE_DOMAIN` to the demo hostname. Configure `CADDY_SITE` and `GATEWAY_BIND` as shown in the example, or terminate TLS with your hosting provider and forward traffic to Caddy. Keep the database and Go/Next.js ports private. Limit access to invited demo users. Staging steps, the isolated Compose project, and the hosted smoke script are in [Staging deployment](docs/STAGING_DEPLOY.md).

## Workflows

| Workflow | What to show |
| --- | --- |
| Dispatch | Vehicle–driver suggestions, trip creation, dispatch, cancellation and completion |
| Live tracking | Route geometry, position freshness, source, distance and estimated arrival |
| Exceptions | Fuel, temperature, speed, driving-time and route signals with a reviewable dispatch brief |
| Registry and compliance | Vehicles, drivers, licensing, maintenance orders and availability |
| Finance and reporting | Trip expenses, dashboard KPIs, analytics and report exports |
| Document intake | Rate confirmation upload, extraction review, and a linked draft trip |
| Delivery paperwork | Assigned-driver BOL/POD upload and dispatch review before billing |
| Invoicing | Draft, issue, PDF packet, and manual payment recording |
| Driver settlements | Pay rules, period preview, approval, and statement CSV |
| Administration | Account creation and activation, notifications and audit history |

The demo uses a simulator and a rules-based dispatch brief. The live map also shows a read-only exception assistant that cites the trip, route, rule, and position timestamp, flags stale GPS, and keeps message, reroute, and reassignment behind operator approval. The client directory is stored in PostgreSQL and served by the Go API. Ledger fields on a client are directory metadata only; they do not post balances or expenses. ELD/device intake, customer tracking links, broker covering, factoring and a hosted model provider are extension points. The five-minute carrier launch path is in [Launch demo](docs/LAUNCH_DEMO.md).

See [Interview walkthrough](docs/INTERVIEW_DEMO.md) for a demo script, architecture notes, product comparison and AI roadmap. See [Simulator](backend-go/docs/SIMULATOR.md), [OSRM](backend-go/docs/OSRM.md), and the [API contract](api/openapi.yaml) for implementation details.
