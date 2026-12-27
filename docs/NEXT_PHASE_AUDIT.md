# Launch audit and next-agent assignment

Baseline: published branch `launch`, commit `cd1b14f`. The original landing page, client directory, documents, invoices, settlements, and launch tests are in the branch. Assess progress by verified workflows rather than a percentage.

## Observed on the local Compose stack

- Gateway readiness passed. Landing navigation passed in desktop and mobile Chromium.
- The live Go API accepted a scanned PNG and the worker successfully extracted reference RC-9001, Acme Traders, Reno Hub, Salt Lake City Hub and USD 1,850.
- The original carrier journey created its Admin fixtures, then stalled before Fleet Manager upload. A temporary copy clearing browser cookies at each role switch advanced through intake review, draft creation and reuse on retry, dispatch, and assigned-driver POD upload. The API denied another driver with HTTP 403.
- The isolated journey failed at POD review. The Load reference input stayed empty instead of showing the fixture reference. Check the stored extraction fields and the review form's synchronization with polling before deciding where to fix it. This run did not reach invoice or settlement verification. Both modules exist in source.

## P0 — close the release gaps

1. Fix role switching in `frontend/e2e/launch-journey.spec.ts` and `helpers.ts`. Use independent browser contexts for Admin fixture setup, Fleet Manager, assigned Driver, other Driver, and Finance. Use an isolated seeded Compose database and unique fixtures.
2. Reproduce the POD failure. Query the document API for job state and extracted fields. If the worker extracted the reference, hydrate review fields after polling reaches success while preserving user edits. If the API lacks it, fix the POD extraction/parser against the test fixture. For low-confidence real documents, show a manual-review state; reject reference mismatches unless a documented override is allowed and audited.
3. Harden the Go document worker. It currently selects queued jobs and calls OCR subprocesses without a context deadline. Add bounded subprocess execution, reclaim stalled processing jobs with a lease/attempt limit, and write the job and document terminal states atomically. Test a worker interruption, timeout, and restart.
4. Run the full Chromium journey through completed trip, issued invoice PDF packet, recorded payment, approved settlement, and CSV. Add assertions for duplicate issue, overlapping settlement approval, driver financial-data scope, and persistence after restart. Run the same checks on an isolated HTTPS staging deployment. Record exact commands and results before release.

## P1 — first expansion after P0 is green

Start with stop events and detention. Add a `trip_stop_events` table keyed by trip and stop, storing arrival/departure, event time, source and actor. Add assigned-driver check-in/out controls and dispatcher correction with a reason. Calculate dwell from paired events and configured free time. Present a billing suggestion with supporting timestamps and require finance approval before adding a draft invoice line. Test repeat events, invalid order, cross-trip permissions and duplicate invoice lines.

Then wire one ELD provider into the existing telemetry ingest path with vehicle mapping, a deduplicated provider event ID and source timestamp. Keep manual check-ins available. Follow with private expiring tracking links and reviewed broker updates, then accounting export and reconciliation. Brokerage cover workflows, factoring, and provider-backed payroll remain separate milestones. Use `AGENT_IMPLEMENTATION_SPEC.md` for the wider backlog.
