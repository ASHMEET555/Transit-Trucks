# TransitOps launch demo

Five-minute carrier journey on the local split stack or Compose gateway.

## Accounts

Use the seeded password from `SEED_PASSWORD` (local default `TransitOps2026!`).

| Role | Email |
| --- | --- |
| Fleet Manager | `fleet@transitops.com` |
| Driver | `driver1@transitops.com` |
| Financial Analyst | `finance@transitops.com` |
| Admin | `admin@transitops.com` |

## Journey

1. Sign in as Fleet Manager. Open **Documents**. Upload `backend-go/testdata/rate-confirmation.pdf` or the scanned `backend-go/testdata/rate-confirmation-scan.png` as a rate confirmation. Wait for extraction, correct any field, accept the review, choose hubs, vehicle, driver and bill-to client, then create the draft trip. Confirm the same document again and check that the original trip is reused.
2. Dispatch the trip from **Trips**. Open **Live map** and confirm the assigned vehicle is moving with source and freshness labels.
3. Sign in as the assigned driver. Open the trip and upload `backend-go/testdata/pod.pdf` as POD. A different driver must be denied.
4. Sign in as Fleet Manager, accept the POD after checking the load reference, then complete the trip with odometer and fuel.
5. Sign in as Financial Analyst. Create the invoice draft from the completed trip ID, issue it, download the PDF packet, and record a payment with a reference and date.
6. Save a per-trip or per-mile pay rule if needed, preview the settlement period, create the run, approve it, and download the CSV. Approving an overlapping run that contains the same trip must fail.
7. Restart the API and confirm the document, invoice PDF, settlement statement, and audit history are still present.

## What this release does not include

ELD vendor connections, broker order covering, factoring, QuickBooks, statutory payroll, and public hosting credentials stay outside this launch slice. Staging steps are in [STAGING_DEPLOY.md](STAGING_DEPLOY.md).
