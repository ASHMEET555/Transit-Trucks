# TransitOps carrier launch brief

## Objective

Build a carrier operations product in `E:\Hackathons\odoo\Transit-Trucks`. The first release should complete one workflow from a broker rate confirmation through dispatch, proof of delivery, invoicing, and driver settlement. Restore the earlier TransitOps landing design using the project's own components and assets. Use publicly described competitor capabilities to identify gaps and implement them in the TransitOps interface.

## Recover and verify existing work first

- At review, the GitHub branch `transitops-interview-demo` and local HEAD were at `6abe4c6`. The earlier demo verified trip creation through completion and linked fuel expense, and the local stack served the frontend and Go backend through Caddy.
- Local stash `9e95083` contains migration 000009, the Go client/contact service, persisted client UI, an exception-brief prototype with approval handling, staging Compose and checks, and new browser tests for clients, trip lifecycle, reports, accounts and roles. It does not contain payroll, invoice processing or OCR. Hosting checks and new test results still need independent verification.
- Create an integration branch from `6abe4c6` in a separate worktree. Inspect `git stash show --include-untracked 9e95083`, then apply it with `git stash apply 9e95083`. Review staged and untracked files before committing. Retain the stash as a recovery copy. Exclude incidental screenshots, capture scripts and secrets from the commit. Run migrations against disposable PostgreSQL and verify the contributed modules before extending them. An approval endpoint for an exception draft does not constitute a carrier integration.

## Gap matrix

| Workflow | Today | Build for launch | Later |
| --- | --- | --- | --- |
| Load intake and dispatch | Manual trip board, suggestions, dispatch and closeout | Upload rate confirmation, review extracted fields, create a linked draft and reuse dispatch | Email intake, broker templates, multi-stop appointments, automatic tender handling |
| Driver and paperwork | Driver-scoped trips and registries | Mobile upload of bill of lading (BOL) and proof of delivery (POD), plus status and rejection feedback | Driver messaging, equipment document wallet, expiry OCR and onboarding checks |
| Tracking and exceptions | Simulated GPS, route progress, rules and local exception prototype | Preserve the map and show source/freshness throughout | ELD integrations, share links, check-call drafts, broker updates, detention and fuel-stop planning |
| Customer billing | Trip revenue, expenses and reports | Invoice draft, review, issue PDF with delivery evidence, record received payment manually | Factoring, accounting sync, detention billing, automated remittance reconciliation |
| Driver pay | Drivers and completed trips | Weekly settlement runs, simple pay rules, approval, statement and CSV | Provider-backed payroll, deductions/tax workflows, owner-operator splits and payouts |
| Back office and brokerage | Client/contact work in stash, fleet/compliance/audit | Recover client directory and use it for bill-to selection | IFTA, lane rates, carrier onboarding/verification, e-signatures, carrier payables and broker margin |

Competitor comparator: Trucking with AI markets a customized carrier workflow spanning document intake, dispatch, ELD status, delivery evidence, billing/factoring and settlements. It separately describes a broker workflow for order intake, covering loads, paperwork and settlement. Use the site's availability labels when evaluating broker capabilities. [Carrier product](https://truckingwithai.com/carriers) · [Broker product](https://truckingwithai.com/brokers) · [Built4U TMS](https://truckingwithai.com/products/build4u-tms)

## Build sequence and acceptance criteria

### 1. Restore the landing page and keep it functional

Use `git show d399caf:frontend/src/app/page.tsx` as the visual baseline. Reuse `SiteHeader`, `Hero`, `CoverDashboard`, `CardShowcase`, and `CtaFooter` from `frontend/src/components/`. Keep the authenticated `/dashboard` connected to Go KPIs. Label public preview data and replace preview-only search, profile and notification controls with a clear demo link or a truly usable interaction. Route header links, feature tabs, map and sign-in CTAs to working destinations and preserve safe login return paths. Add desktop and mobile Playwright navigation checks. Market only workflows that pass acceptance.

### 2. Document intake and trip linkage

Add private document storage with database metadata and a persisted extraction job. Use PDF text extraction first, then one OCR adapter for scans and photos. Support rate confirmations, BOLs and PODs. Validate uploads by type and size, limit document processing resources, and authorize each upload and download against the trip and role. Preserve original files. Display extraction status, editable fields, and evidence such as page number or source snippet. Rate confirmation fields should include reference, bill-to, pickup/drop-off dates and addresses, rate and currency. Require review before creating a trip. For delivery proof, show mismatch or missing-field review before billing. Use content digest and an operation idempotency key scoped to the proper owner/context. A retry should not create duplicate documents or trips. Cover text PDF, scanned photo, duplicate, extraction error, unauthorized access, and manual correction.

### 3. Invoice processing

Add persisted invoices, line items and payment records. Build an Invoices queue and a trip billing panel. Generate one draft for a completed trip with approved delivery evidence and a bill-to client. Allow authorized edits to line items and terms. On issue, allocate a unique number transactionally, snapshot amounts and document references, and generate an invoice PDF with a delivery packet. Support draft, issued, paid, and void states with audit events and explicit retry behavior. Use integer minor units and deterministic totals. Keep issue and payment-recording actions separate. Verify that a driver cannot see customer rates and that an issued invoice can be re-downloaded after restart.

### 4. Driver settlements

Add effective-dated pay rules, settlement runs and settlement lines. Start with per-trip and per-mile pay. Use verified completed-trip distance, snapshot the rule and source used for each line, and route missing mileage or pay configuration to review. Build a pay-period queue with a preview, approval and statement/CSV export. Prevent the same trip from being approved in two runs with a database constraint and a transactional approval flow. Restrict finance access and give drivers access to their own statements only. Verify calculations, duplicate submissions, empty periods, adjustments and permissions. Present this module as driver settlements. Statutory payroll and money movement require a separately validated provider integration.

### 5. Release verification

Update the OpenAPI contract and generated clients with each service. Keep changes additive and add migration and permission coverage. Use staged deployment instructions recovered from the stash, with an isolated test dataset. Run a fresh Compose build and the existing regressions, then prove this single journey through the browser:

1. Upload a scanned rate confirmation, correct an extracted field, and create one trip draft.
2. Dispatch the trip, check the live map, and submit delivery proof as the assigned driver.
3. Review delivery proof, complete the trip, issue and download the invoice packet, and record a payment.
4. Generate and approve the settlement, download the statement, and verify that a repeat approval cannot pay the trip twice.
5. Restart services and confirm the same documents, invoice, settlement and audit history are still present.

Deliver working routes, migrations, tests, seed fixtures using synthetic paperwork, and a five-minute demo script. Record the deployed URL if a staging host is available, exact verification results, and what remains gated by provider credentials or real data. Keep the known-good demo branch available while developing the launch branch.
