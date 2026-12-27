# TransitOps interview walkthrough

## Start with the dispatcher's job

“I built TransitOps to give a small fleet one place to answer three questions. Can I dispatch this load with the trucks and drivers available? Where is it now? What needs attention before I close it out?”

“I started with the operating workflow and its data. The application records trips, assignments and expenses in PostgreSQL. The simulator exercises the same authenticated ingest path that powers the map. For the interview I can show vehicle movement, a position going stale, and a dispatcher reviewing an exception.”

## Five-minute demo

1. **Landing and live dashboard.** Open the site and sign in as Fleet Manager. Point to the KPIs backed by Go. Open the trip board and show the draft, dispatched and completed states.
2. **Dispatch.** Create a draft using available equipment and a licensed driver. Explain how the suggestion ranks eligible assignments. Dispatch it, then open Live freight map. If routing is slow or the live feed is still starting, use one of the seeded active trips already on the map.
3. **Visibility.** Search by registration, select a truck and explain the route line, freshness, route progress and telemetry. Pause and resume the feed. A dashed line marks approximate geometry. An ETA is a point-in-time estimate and uses the route progress and reported speed.
4. **Exception review.** Turn on **Needs review only** and select demo truck `VH-1002`, which starts at 12% simulated fuel. Copy its dispatch brief. Open the exception assistant and show the evidence list, timestamp, and proposed next action. Message, reroute, and reassignment stay disabled until the operator confirms review, and the prototype records approval without sending anything. A brief can also ask the dispatcher to verify a GPS gap, check reefer telemetry, or confirm a detour.
5. **Closeout and controls.** Show a completed trip, its fuel or expense record, maintenance history, and a report. Use the Admin account separately to show audited actions and account controls.

## What I built

| Area | Design and trade-off |
| --- | --- |
| Assignment and trip lifecycle | Go validates availability, load capacity and licensing. A transactional transition updates trip, vehicle and driver records, with database constraints protecting active assignments. Mutation idempotency supports safe retries. |
| Fleet and people | Vehicle and driver registries track availability and compliance data. The same vehicle has a maintenance and expense history across successive trips. A Driver account uses its linked license for scoped tracking. |
| Telemetry | The simulator posts explicitly labeled reports. The API joins dispatched trips to a cached route and the latest position since dispatch, so reports from a previous run are excluded. The browser polls telemetry and uses WebSockets for operational changes. |
| Routing and arrival | OSRM supplies cached geometry when available. TransitOps projects a position onto that geometry. It falls back to dashed approximate routes, and compares fresh ETA against a route baseline when it has OSRM duration. Customer-promised delivery windows are future data. |
| Reporting and audit | Cost and activity views draw from Go and PostgreSQL. Reports and export paths support business review. Role-based authorization and audit records support accountability. |
| Exception workflow | The filter and brief use telemetry freshness, operational status, and named backend rules. The exception assistant returns structured evidence from those same facts. The draft stays under the operator's control. |

The dashboard previously rendered a static preview. Compose targeted a legacy Python service. The map substituted sample vehicles when Go returned an empty response. The refined workflow uses the Go API, exposes empty and interrupted states, and uses distinguishable freshness and operating-status fields.

## Verification before the interview

- Browser walkthrough covered sign-in, live KPIs, suggested assignment, saving a draft, dispatch, completion with final odometer, and the linked fuel expense.
- The live-map browser suite covered movement from a new telemetry report, selecting a trip, route overlays, and desktop and mobile accessibility. A separate run verified the seeded low-fuel truck and brief copying through the Compose gateway.
- The Admin walkthrough created and deactivated an account using Go and verified that sign-out invalidated the session.
- PostgreSQL integration covered operational CRUD, audit, role scope and WebSocket delivery. The 10,000-trip dashboard benchmark exceeded its concurrent target once during parallel verification and passed in a dedicated rerun. Treat this as local evidence and benchmark the intended host before making a capacity claim.
- The client directory lists, creates, edits and deactivates PostgreSQL-backed records through the Go API. Ledger fields are metadata and do not post accounting entries.
- Browser regression specs cover the trip lifecycle, assignment suggestions beyond the first reference-data page, populated reports, account activation, and role boundaries. Hosted HTTPS checks are documented separately from the local Docker demo.

## How Trucking with AI overlaps

| Workflow | TransitOps | Trucking with AI publicly describes |
| --- | --- | --- |
| Dispatch | Fleet-side assignment suggestions and trip lifecycle | A custom carrier TMS combining load intake, dispatch and driver workflows. [Carrier product](https://truckingwithai.com/carriers) |
| Visibility | Simulated GPS, internal live map, progress and exception review | ELD-based tracking and automated pickup and delivery updates for brokers. [Carrier product](https://truckingwithai.com/carriers) |
| Document workflow | Possible future intake with operator verification | AI rate-confirmation intake, driver-captured BOLs and PODs attached to invoicing, and document matching for broker billing. [Carrier product](https://truckingwithai.com/carriers) · [Broker product](https://truckingwithai.com/brokers) |
| Back office | Fuel and expense ledger, maintenance and trip KPIs | Customized invoicing, settlements and payroll, detention billing and accounting integrations. [Carrier product](https://truckingwithai.com/carriers) |
| Commercial approach | Portfolio prototype for carrier operations | Custom deployments for carriers and brokers with a dedicated engineer and integrations around each customer's workflows. [Company site](https://truckingwithai.com/) · [About](https://truckingwithai.com/about) |

A useful interview angle is implementation depth. Pick one mechanics question, such as preventing a second trip from assigning the same truck, and one workflow question, such as what a dispatcher needs to see before trusting a delay alert.

## How I would add AI

**Exception assistant.** Keep the rules as the source of event facts. Give a model read-only access to the approved trip fields, the recent position summary, the rule triggered, and a dispatcher playbook. Ask it for a structured summary, recommended next action and the evidence behind each claim. For example, draft a carrier update from a confirmed ETA. Keep send, reroute and reassignment behind an explicit operator approval.

**Document intake.** Extract rate-confirmation fields into a draft with page references and confidence. Ask the operator to resolve low-confidence pickup and delivery windows or rate mismatches. Match a POD against the trip before handing it to invoicing. Put reviewed decisions and corrections into an evaluation set.

**Prediction and evaluation.** Start with the current routing baseline. Introduce an ETA model after collecting actual trips, timestamp quality, dwell events and promised windows. Compare corridor-wise error, late-load recall, false alerts and lead time against the baseline. Track operator edits and approval rates on generated briefs. When data is stale, defer to the explicit freshness state.

## Commercial hypothesis and alternatives

“I could build and test a realistic fleet workflow, but I lacked a carrier or dispatcher network to validate it day to day. The Indian fleets I wanted to reach appeared fragmented from my vantage point. I'd validate that observation through interviews and one pilot rather than generalize it to the whole market. For the U.S., I considered freight marketplaces such as Uber Freight as an alternative direction. I chose to explore carrier-side operations because I could validate one workflow with a single design partner.”

A first pilot could start with ELD-based dispatch exceptions or rate-confirmation intake. Ask the dispatcher for recent examples, time the current workflow, replay historical cases, and compare the results during a supervised pilot. Discuss a single integration and a measurable business outcome before widening the product.

If asked what slowed the build down, explain the transition from a working prototype to reliable operations: validating scenarios with a real carrier, choosing an actual telemetry provider, and mapping route estimates to service commitments. The simulator let the software workflow move forward while those prerequisites were unresolved.
