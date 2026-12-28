# haulline

**Fleet operations software for trucking carriers.** Manage trucks, drivers, and loads from dispatch through billing and driver pay.

[**Open haulline**](https://haulline.ashmeet.tech/) · [Sign in](https://haulline.ashmeet.tech/login) · [Explore features](#product-features) · [View architecture](#system-architecture)

![haulline Fleet Operations dashboard with a live freight map, fleet counts, and an attention queue](docs/product/fleet-operations.jpg)

## Product features

| | |
| --- | --- |
| **Fleet operations**<br>See dispatched and draft trips, available vehicles, completion rates, and the issues that need attention. | **Dispatch and trip management**<br>Assign vehicles and drivers, dispatch loads, and manage trips from the board or searchable register. |
| **Live freight map**<br>Find trucks, inspect route progress and GPS freshness, and review exceptions such as low fuel or route deviations. | **Customer tracking**<br>Share a shipment status link with customers. Set its expiry or revoke it when access is no longer needed. |
| **Document intake**<br>Upload rate confirmations, bills of lading, and proof of delivery. Review extracted fields and use approved rate confirmations to create draft trips. | **Delivery and detention**<br>Record stop arrivals and departures, review proof of delivery, and approve eligible detention charges for billing. |
| **Invoicing and receivables**<br>Prepare and issue invoices, download PDF packets, record partial or full payments, and export receivables. | **Driver settlements**<br>Configure pay rules, preview pay for a period, approve settlement runs, and export statements. |
| **Fleet and client records**<br>Manage vehicles, drivers, clients, maintenance work, licensing dates, and availability. | **Costs, reports, and controls**<br>Track fuel and maintenance expenses, compare cost per kilometre, export reports, and review account permissions and audit history. |

## Use haulline

1. [Open the hosted app](https://haulline.ashmeet.tech/login) and sign in with the role assigned to your account. For a new account, ask your workspace administrator to provision access.
2. Start in **Fleet Operations** for the fleet snapshot, live map, and attention queue. Open **Trips** to manage assigned loads or **Fleet** to view vehicles, drivers, and maintenance.
3. Use **Documents** for shipment paperwork and **Finance** for invoices, receivables, and settlements, according to your role.

## System architecture

```mermaid
flowchart TB
    User["Fleet teams, drivers and finance"] --> Web["Next.js web app · AWS Amplify"]
    Customer["Customers with a tracking link"] --> Web

    Web -->|"HTTPS requests and WebSocket updates"| Gateway["Caddy HTTPS gateway · AWS EC2"]

    subgraph Backend["AWS EC2 · Application services"]
        Gateway --> API["Go API · Sessions, roles and audit"]
        API --> Fleet["Dispatch, fleet and tracking"]
        API --> Billing["Invoices, payments and settlements"]
        API --> Documents["Document intake and review"]
        Documents --> Jobs["Extraction worker · OCR and PDF text"]
        Documents --> Files[("Persistent document storage")]
        Jobs --> Files
        Simulator["GPS simulator"] --> Fleet
    end

    Fleet --> DB[("PostgreSQL · Trips, telemetry and route cache")]
    Billing --> DB
    Documents --> DB
    Jobs --> DB
    API --> DB
    LaneData["Cached OSRM road geometry"] --> DB
    Tiles["OpenStreetMap tiles"] --> Web

    classDef surface fill:#e6f2f0,stroke:#185261,color:#142c33
    classDef service fill:#faf0e7,stroke:#a52432,color:#342422
    classDef storage fill:#edf1fa,stroke:#405985,color:#202940
    class Web,Gateway surface
    class API,Fleet,Billing,Documents,Jobs,Simulator service
    class DB,Files storage
```

## License

The repository is released under the [MIT License](LICENSE). Copyright © 2026 Gaurav, as stated in the repository license. The frontend includes [Tremor Labs components under MIT](frontend/LICENSE.md). Map data is attributed to [OpenStreetMap contributors](https://www.openstreetmap.org/copyright).
