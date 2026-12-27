# Carrier pilot release runbook

This phase lives on `carrier-pilot-release`. Do not merge into `launch` or publish a public host without approval.

## What this release adds

1. Trip tracking links, a public `/track/{token}` page, and broker status drafts on Trip Details.
2. Samsara GPS ingest through the existing ELD mapping path. Simulator remains the demo feed.
3. Mobile stop check-in, dispatcher timestamp corrections with audit, and finance detention approval onto one invoice line.
4. Finance CSV exports, receivables aging, overdue invoices, and missing payment references.

Statutory payroll, payouts, automatic factoring, and brokerage covering stay out of this phase.

## Local Compose

Use an isolated database volume. Do not reuse the interview demo volume if you need a clean rebuild.

```sh
docker compose -p transitops-pilot -f docker-compose.yml -f docker-compose.staging.yml --env-file deploy/demo.env up -d --build
```

If port 8080 is already taken, set `GATEWAY_BIND=127.0.0.1:18080:8080` for that project.

Seed only when the stack is empty:

```sh
docker compose -p transitops-pilot --profile demo run --rm seed
docker compose -p transitops-pilot --profile demo up -d simulator
```

Apply is automatic through the `migrate` service, including `000017_carrier_pilot`.

## Demo accounts

Password: `TransitOps2026!`

- Fleet Manager: `fleet@transitops.com`
- Finance: `finance@transitops.com`
- Driver: `driver1@transitops.com`

## Verify the original carrier journey

```sh
cd frontend
npx playwright test e2e/launch-journey.spec.ts --project=chromium
```

## Verify the new workflows

```sh
cd backend-go
go test ./internal/app -count=1 -timeout 15m -run "TestTrackingLinksPublicPrivacyAndBrokerDraft|TestSamsaraAdapterFixtures|TestDetentionAuditConcurrentApprovalAndFinanceExport|TestTripStopEventsDetentionAndPermissions|TestEldIngestMappingDedupeAndStale|TestReclaimStalledDocumentJob|TestInvoiceIssuePaymentAndSettlementApproval|TestCompulsory_RouterEnumeration"

cd ../frontend
npx playwright test e2e/carrier-pilot.spec.ts --project=chromium
```

Browser path:

1. Dispatch a trip, open Trip Details, create a tracking link, open `/track/{token}`, then revoke it.
2. Assigned driver records destination arrival and departure. Finance reviews dwell and approves one detention line.
3. Finance opens `/finance` and exports invoices, payments, and settlements.

## Persistence and interrupted OCR

Restart the API container, then confirm tracking link state, uploaded documents, invoices, and settlements are still present.

Interrupted OCR is recovered by the document worker lease reclaim. `TestReclaimStalledDocumentJob` covers a stalled `processing` job returning to `queued`.

## Samsara credentials

Set these only on the API host. Do not commit them.

- `SAMSARA_API_TOKEN`
- `SAMSARA_WEBHOOK_SECRET` (Samsara shows a Base64 secret)

Webhook URL: `POST /api/v1/eld/samsara/webhook`

If the token is missing, Settings shows an authentication error and **Sync Samsara GPS** returns `PROVIDER_AUTH_UNAVAILABLE`. Fixture tests still cover duplicate, stale, invalid, and unmapped payloads. Live vendor verification stays blocked until credentials exist.

## Staging HTTPS checks

Staging is a separate host. When it is available:

```sh
node scripts/validate-hosted.mjs --base https://staging.example.com --email fleet@transitops.com --password "$SEED_PASSWORD"
```

That script checks readiness, HTTPS cookies, a protected route, WebSockets, and map tiles. If no staging host or DNS is available, those checks are blocked by hosting.

Do not treat `http://localhost:8080` as a public deployment.
