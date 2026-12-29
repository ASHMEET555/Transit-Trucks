# Haulline Go backend

The Hauline HTTP API and background services are implemented in Go. The backend uses PostgreSQL for application data and exposes the API consumed by the Next.js frontend.

## Requirements

- Go **1.26.10** (matches `go.mod` and the backend Docker build image)
- PostgreSQL 16+
- The repository's Go migration command (`go run ./cmd/migrate`)

## Configuration

The server requires these environment variables:

| Variable | Required | Purpose |
|---|---:|---|
| `DATABASE_URL` | Yes | PostgreSQL connection string. `POSTGRES_DSN` is also accepted as a fallback. |
| `SESSION_SECRET` | Yes | Unique secret of at least 32 bytes; weak or repetitive values are rejected. |
| `ENV` | Yes | `local` or `production`. |
| `ALLOWED_ORIGINS` | Yes | Comma-separated browser origins allowed to call the API. |
| `COOKIE_DOMAIN` | Yes | Domain used for the session cookie. |
| `PORT` | No | API listen port; defaults to `8000`. |

Production also requires non-development values for `METRICS_TOKEN` and `JOB_SECRET`. Other optional settings (including database pool sizing, trusted proxy ranges, simulator options, and routing URL) are read by the application configuration.

## Run locally (PowerShell)

Start a local PostgreSQL instance and create a database/user, then configure the connection and required application settings:

```powershell
$env:DATABASE_URL = "postgres://haulline:YOUR_DB_PASSWORD@localhost:5432/haulline?sslmode=disable"
$env:SESSION_SECRET = "replace-with-a-unique-random-secret-at-least-32-bytes"
$env:ENV = "local"
$env:ALLOWED_ORIGINS = "http://localhost:3000,http://localhost:8080"
$env:COOKIE_DOMAIN = "localhost"

go run ./cmd/migrate up
$env:SEED_PASSWORD = "choose-a-strong-local-demo-password"
go run ./cmd/seed
go run ./cmd/server
```

The API listens on port `8000` by default. Run the frontend separately; see [frontend/README.md](../frontend/README.md).

Seeding is refused when `ENV=production`. Set `SEED_PASSWORD` explicitly for local demo accounts rather than relying on the development fallback.

## Run the full stack with Docker Compose

From the repository root, configure the required secrets and start PostgreSQL, migrations, the Go backend, the frontend, and Caddy:

```powershell
$env:POSTGRES_PASSWORD = "choose-a-strong-local-db-password"
$env:SESSION_SECRET = "replace-with-a-unique-random-secret-at-least-32-bytes"
$env:PUBLIC_ORIGIN = "http://localhost:8080"
$env:COOKIE_DOMAIN = "localhost"

docker compose up --build -d postgres backend-go frontend gateway
```

Open the application at http://localhost:8080. Compose persists PostgreSQL data and uploaded documents in named Docker volumes.

For the optional demo seed data and GPS simulator, set `SEED_PASSWORD`, then use the `demo` profile:

```powershell
$env:SEED_PASSWORD = "choose-a-strong-local-demo-password"
docker compose --profile demo run --rm seed
docker compose --profile demo up -d simulator
```

The simulator generates sample vehicle positions and telemetry. It does not represent a physical GPS device or a live ELD-provider integration.

## Development checks

```bash
go test ./...
go vet ./...
```

The repository also uses `golangci-lint` where installed:

```bash
golangci-lint run
```

For the system overview, product workflows, and deployment diagram, see the [root README](../README.md).
