# Staging deployment

Public hosting is a separate step from the local Docker demo at `http://localhost:8080`. Use this checklist on an isolated staging host. Keep real passwords in `deploy/staging.env`, which stays out of git.

## Isolated database

1. Copy `deploy/staging.env.example` to `deploy/staging.env`.
2. Set a URL-safe `POSTGRES_PASSWORD`, a `SESSION_SECRET` of at least 32 bytes, `SEED_PASSWORD`, `METRICS_TOKEN`, and `JOB_SECRET`.
3. Set `PUBLIC_ORIGIN`, `COOKIE_DOMAIN`, and `CADDY_SITE` to the staging hostname. Use `TRANSITOPS_ENV=production` so the session cookie is `Secure`.
4. Point `OSRM_URL` at a routing service you control. If that service is down, the live map should draw dashed approximate routes.
5. Start a separate Compose project so the local `go_postgres` volume is not reused:

```sh
docker compose -p transitops-staging -f docker-compose.yml -f docker-compose.staging.yml --env-file deploy/staging.env up -d --build
```

6. Seed only during setup. The seed command refuses `ENV=production`, so run it with `ENV=local` for that one command:

```sh
docker compose -p transitops-staging -f docker-compose.yml -f docker-compose.staging.yml --env-file deploy/staging.env --profile demo run --rm -e ENV=local seed
docker compose -p transitops-staging -f docker-compose.yml -f docker-compose.staging.yml --env-file deploy/staging.env --profile demo up -d simulator
```

Keep PostgreSQL, Go, and Next.js off the public ports. Caddy is the only public entry.

## Hosted checks

From a machine that can reach the staging origin:

```sh
node scripts/validate-hosted.mjs --base https://haulline.ashmeet.tech --email fleet@transitops.com --password "$SEED_PASSWORD"
```

The script checks readiness, HTTPS login, `Secure`/`HttpOnly`/`SameSite=Lax` cookies, a protected endpoint, a WebSocket upgrade, live telemetry for `VH-1002`, and an OpenStreetMap tile. It does not replace the browser journeys.

Then run the two interview journeys in Chromium against the staging URL:

1. Fleet Manager: suggest an assignment, save a draft, dispatch, complete with a final odometer, confirm the linked fuel expense.
2. Live map: search and select a truck, pause and resume, toggle routes, review `VH-1002`, copy the dispatch brief.

Also confirm:

- HTTP redirects to HTTPS, or the host only serves HTTPS.
- `/readyz` returns ready through the gateway.
- Browser requests to `/api/v1/*` and `/api/v1/ws` stay on the same origin.
- A Driver session cannot list `/api/v1/clients`.
- Frontend and API error envelopes appear in gateway logs without credentials.
- Approximate-route fallback: stop or misconfigure `OSRM_URL`, dispatch a new trip, and confirm the map labels the dashed line as approximate.

## Benchmark on the intended host

Re-run the 10,000-trip dashboard benchmark against the staging database, not the laptop demo volume:

```sh
cd backend-go
DATABASE_URL=postgres://transitops:<password>@127.0.0.1:5432/transitops?sslmode=disable go test ./internal/app -run TestCompulsory_Dashboard_Benchmark10kTrips -count=1 -timeout 15m
```

Record p95 from a dedicated run. Local numbers in `docs/PERFORMANCE.md` are not a hosted capacity claim.

## Local demo versus staging

| Item | Local Docker demo | Staging |
| --- | --- | --- |
| Origin | `http://localhost:8080` | HTTPS hostname |
| Cookie | `Secure` off because `ENV=local` | `Secure` on |
| Database | Compose volume `go_postgres` | `transitops_staging_postgres` |
| Seed | Allowed | Setup only, with `ENV=local` for the seed command |
| Public deploy | Not required | You publish the staging host |

## Hosted haulline demo

- Frontend: [haulline.ashmeet.tech](https://haulline.ashmeet.tech), served by Amplify Gen 3 in ap-south-1.
- API readiness: [api-haulline.ashmeet.tech/readyz](https://api-haulline.ashmeet.tech/readyz).
- Amplify builds the frontend directory from launch on push. The Go backend is updated separately on the haulline-backend EC2 instance.
- PostgreSQL and uploaded documents use persistent Docker volumes. The server, simulator, database and HTTPS gateway restart with Docker. Keep the instance running while sharing the demo.
- Use AWS Systems Manager Session Manager to administer the backend. The deployment environment lives in /etc/haulline.env and is readable only by root. The seed credentials are for the hosted sample database.
- A dedicated OSRM endpoint can provide road-following routes. Until one is configured, the seed and simulator use approximate routes.

Visitors can choose **Sign in with demo** on the hosted login page. This shared Fleet Manager account can view sample data and the live map. Use a private fleet account for writes.
