# Handoff prompt for the next TransitOps agent

## Workspace and objective

Work in `E:\Hackathons\odoo\Transit-Trucks` on the local `backend-go` branch of `ASHMEET555/Transit-Trucks`. Preserve the existing working-tree changes. Keep the current demo usable while taking on the priorities below. The user will handle public deployment. Retain the current landing page, working Go integration, and existing role boundaries.

Read `README.md`, `docs/INTERVIEW_DEMO.md`, and `api/openapi.yaml` first. The app is Next.js, Go, PostgreSQL, Leaflet, and a Go vehicle simulator. Docker Compose runs migrations first and serves the API, WebSockets, and frontend on one origin through Caddy.

## Baseline to preserve

- Sign in as Fleet Manager. Suggest an assignment, save a draft, dispatch, then complete it with final odometer and fuel expense.
- Open the live map, search and select a truck, pause and resume, and toggle route lines. Use the seeded low-fuel truck `VH-1002` to review and copy a dispatch brief.
- Keep Driver trip and map responses scoped to the linked license. Keep Admin account creation, activation, deactivation, and audit behavior.
- Keep dashboard KPIs, reports, maintenance and expense views backed by Go. Keep operating status distinct from GPS freshness and distinguish approximate geometry in the UI.
- The map uses simulated telemetry. The dispatch brief uses explicit rules and a human review step.

## Priorities

1. **Complete the client directory.** The existing `/clients` screen stores demo data in memory. Implement PostgreSQL-backed client and contact records behind Admin/Fleet Manager authorization. Wire creation, listing, editing and deactivation into the existing UI. Preserve the client fields in use and define clearly which ledger fields are metadata. Add API contracts and test persistence across a hard refresh and another authenticated session.
2. **Finish deployment validation.** Use a separate seeded database and a staging domain. Verify HTTPS cookies, redirects, readiness, WebSocket upgrades, low-fuel simulation, protected endpoints, and map tiles. Run the two independent browser journeys above. Check frontend and API errors through the gateway. Use your own routing endpoint for hosted use and exercise the approximate-route fallback. Re-run the 10,000-trip benchmark on the intended host and record repeatable p95 measurements.
3. **Expand UI regression coverage.** Keep the existing Go/PostgreSQL tests and four live-map browser tests. Add a durable browser test for the suggested-assignment-to-expense journey, including recommendations beyond the first reference-data page. Cover the populated reports chart, account activation and deactivation, and key role distinctions. Use isolated fixtures and the configured base URL and test DB.
4. **Prototype one AI workflow.** Start with a read-only copilot that summarizes a trip exception from the actual position timestamp, rule, route and assigned trip. Return structured evidence, proposed next action, and uncertainty. Keep the current rules as a fallback. Put broker communication, rerouting and reassignment behind explicit operator approval. Test missing or stale positions and inaccurate drafts before expanding scope.
5. **Plan field integrations after the pilot.** Choose one ELD provider and capture authenticated device events with replay handling, trip assignment and freshness policies. Evaluate time-window-aware ETA against actual arrival times. A separate later option is rate-confirmation/POD extraction with field references and human verification before a trip or invoice is created.

## Completion criteria

Deliver small, verified increments and document the changed files, reproducible test commands, observed results and remaining gaps. Use real backend responses for demonstrated services. Report the exact scope of browser checks and distinguish a local Docker demo from a publicly hosted deployment. Keep real credentials and carrier data out of committed files.
