# Haulline

**Fleet operations software for trucking carriers.** Manage trucks, drivers, and loads from dispatch through billing and driver pay.

[**Open haulline**](https://haulline.ashmeet.tech/) · [Sign in](https://haulline.ashmeet.tech/login) · [Product features](#product-features) · [System architecture](#system-architecture)

![Animated haulline product preview showing the fleet dashboard, live freight map, trip board, and document workspace](docs/product/product-preview.gif)

[View the fleet dashboard as a still image](docs/product/fleet-operations.jpg)

| Vehicles | Drivers | Dispatched trucks | Cached road corridors |
| :---: | :---: | :---: | :---: |
| **50** | **40** | **24** | **10** |

Hosted sample fleet at verification. GPS positions are simulated, and dispatch counts change as trips close.

## Product features

### Dispatch and fleet operations

[Open the trip board](https://haulline.ashmeet.tech/trips)

![haulline trip board showing loads grouped by dispatch status](docs/product/dispatch.jpg)

- **Plan and dispatch loads.** Assign a vehicle and driver, review route and load details, and track drafts, dispatched loads, completed trips, and cancellations on the board.
- **See where to act.** Fleet Operations brings together current dispatch counts, vehicle availability, recent activity, and issues such as missing delivery paperwork.
- **Manage the fleet.** Keep vehicle, driver, and client records together with licensing dates, maintenance history, and availability.

### Live tracking and customer visibility

[Open the freight map](https://haulline.ashmeet.tech/live-map)

![haulline freight map with truck markers, road routes, and the dispatched-truck list](docs/product/live-freight.jpg)

- **Follow the trip.** Inspect truck position, route progress, estimated arrival, telemetry source, and GPS freshness. Select a truck to focus on its route and dispatch brief.
- **Review exceptions.** See available signals for low fuel, stale positions, and route deviation, with evidence attached to the trip.
- **Share shipment status.** Create an expiring customer tracking link and revoke it when access is no longer needed.

### Documents, invoices, and driver pay

[Open documents](https://haulline.ashmeet.tech/documents) · [Open finance](https://haulline.ashmeet.tech/finance)

![haulline document workspace for uploading, extracting, and reviewing freight paperwork](docs/product/documents.jpg)

- **Turn paperwork into work.** Upload rate confirmations, bills of lading, and proof of delivery. Review extracted fields and use an accepted rate confirmation to create a draft trip.
- **Connect delivery to billing.** Record stop events, review proof of delivery, and approve eligible detention charges. Issue invoices, download PDF packets, record partial or full payments, and export receivables.
- **Close out fleet costs and pay.** Track expenses and cost per kilometre. Apply driver pay rules, review settlement lines, approve runs, and export statements.

## System architecture

The diagram separates the browser, the Go application, and the services that supply routes, map tiles, and simulated vehicle positions. Dashed arrows show telemetry and event delivery.

```mermaid
flowchart TB
    Ops["Dispatch, drivers, safety and finance"]
    Customer["Customer with an expiring tracking link"]

    subgraph Hosting["Browser and hosting"]
        Web["Next.js on AWS Amplify"]
        Map["Leaflet freight map"]
        Desk["Operations, documents and finance"]
        Track["Limited customer tracking view"]
        Web --- Map
        Web --- Desk
        Web --- Track
    end
    Ops --> Web
    Customer --> Track

    subgraph Compute["AWS EC2 application host"]
        direction TB
        Gateway["Caddy HTTPS gateway"]
        Entry["Go HTTP API"]
        Access["Session validation, role checks and audit"]
        Public["Tracking token validation"]
        Gateway --> Entry
        Entry --> Access
        Entry --> Public

        subgraph Services["Operational services"]
            Trips["Dispatch, trips and stop events"]
            Fleet["Fleet, drivers and maintenance"]
            GPS["Position intake and route progress"]
            Events["WebSocket event delivery"]
        end
        subgraph Finance["Documents and finance"]
            Intake["Rate confirmation, BOL and POD intake"]
            OCR["Background PDF text and OCR worker"]
            Review["Extraction and delivery review"]
            Bill["Invoices, detention and payments"]
            Pay["Driver pay rules and settlements"]
        end
        Access --> Trips & Fleet & GPS & Intake & Bill & Pay
        Public --> GPS
        GPS -.-> Events
        Intake -->|"Queue extraction"| OCR
        OCR -->|"Extracted fields"| Review
        Review -->|"Accepted rate confirmation"| Trips
        Review -->|"Accepted POD"| Bill
        Trips -->|"Stop events and closeout"| Bill & Pay
        Trips -->|"Assignment and lifecycle changes"| Events
    end

    Desk -->|"HTTPS API requests"| Gateway
    Map -->|"Load positions and route geometry"| Gateway
    Track -->|"Token-scoped status request"| Gateway
    Events -.->|"WebSocket via Caddy"| Web

    subgraph Storage["Persistent data"]
        PG[("PostgreSQL · trips, positions, jobs and finance")]
        Files[("Document storage · uploaded files")]
    end
    Trips & Fleet & GPS & Review & Bill & Pay --> PG
    Intake --> PG & Files
    Files --> OCR

    Sim["GPS simulator"] -.->|"Position updates"| GPS
    Routes["OSRM road geometry"] -->|"Cache seeded corridors"| PG
    Tiles["OpenStreetMap tiles"] --> Map

    classDef ui fill:#e3f4f1,stroke:#18635d,color:#102d29
    classDef core fill:#eaf0ff,stroke:#355ca8,color:#172643
    classDef flow fill:#fff0e5,stroke:#a94b27,color:#442316
    classDef store fill:#f3eafb,stroke:#704b96,color:#2c1b3d
    class Web,Map,Desk,Track ui
    class Gateway,Entry,Access,Public,Trips,Fleet,GPS,Events core
    class Intake,OCR,Review,Bill,Pay flow
    class PG,Files store
```

[Product features](#product-features) · [Build highlights](#build-highlights) · [Backend engineering reference](https://github.com/ASHMEET555/haulline/blob/backend-go/README.md)

## Build highlights

### A map that can explain a position

A GPS report flows through the Go API with a source and timestamp. The service matches the position to cached road geometry to derive trip progress and distance remaining. Leaflet uses that result to draw the route and orient the truck marker, while the freight map shows whether the position is fresh. The simulator supplies GPS and vehicle telemetry for the hosted sample fleet.

### A review step between extraction and billing

Uploads enter a background extraction queue. The worker reads PDF text or uses OCR, then exposes extracted fields for review. An accepted rate confirmation can become a draft trip. An accepted proof of delivery and a bill-to client are required before invoicing. Payments and approved settlements remain separate records with their own exports.

### Cost and pay linked to completed work

Fleet reporting connects fuel and maintenance expenses to individual vehicles. Completed-trip odometer readings provide the distance for per-kilometre costs. Driver settlements use configured pay rules and an approval step before the statement is exported.

### Role-based access in the API

Fleet managers work dispatch and fleet records. Drivers work assigned trips and paperwork. Finance handles invoices and driver settlements. Administrative actions and customer tracking links have separate access checks.

## Use haulline

[Sign in to the hosted app](https://haulline.ashmeet.tech/login) with the role assigned to your account. For a new account, ask your workspace administrator to provision access. Start with **Fleet Operations** for the fleet snapshot, then open **Trips**, **Documents**, or **Finance** for the work you need to do.

## License

Released under the [MIT License](LICENSE), with copyright credit to **Ashmeet Singh Sandhu** and the existing notice for **Gaurav** retained. The frontend includes [Tremor Labs components under MIT](frontend/LICENSE.md). Map data is attributed to [OpenStreetMap contributors](https://www.openstreetmap.org/copyright).
