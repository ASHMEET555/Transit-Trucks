import Image from "next/image"
import Link from "next/link"
import { ArrowRight, ChartNoAxesCombined, MapPinned, ReceiptText, Route, Truck, Users, Wrench } from "lucide-react"

const modules = [
  { icon: Route, name: "Dispatch", description: "Suggest a vehicle–driver pairing, create a trip, dispatch it, and record completion and odometer readings." },
  { icon: MapPinned, name: "Live tracking", description: "Follow dispatched trucks on a map, inspect route progress, and see when a position becomes stale." },
  { icon: Truck, name: "Fleet registry", description: "Manage vehicle availability, capacity, odometers, and registration details." },
  { icon: Users, name: "Driver compliance", description: "Track licensing, expiration dates, and availability before assigning a driver." },
  { icon: Wrench, name: "Maintenance", description: "Open and close service orders and see which vehicles are in the shop." },
  { icon: ReceiptText, name: "Fuel and expenses", description: "Log fuel and operating expenses against trips and review the ledger." },
  { icon: ChartNoAxesCombined, name: "Reporting", description: "Review utilization and trip metrics, follow notifications, and export operational reports." },
]

export default function LandingPage() {
  return (
    <div className="min-h-screen bg-canvas text-foreground">
      <header className="mx-auto flex max-w-7xl items-center justify-between gap-3 px-5 py-5 sm:px-9">
        <Link href="/" aria-label="TransitOps home" className="flex items-center gap-2 font-semibold tracking-tight">
          <span className="grid size-9 place-items-center rounded-xl bg-primary text-primary-foreground"><Truck className="size-5" aria-hidden="true" /></span>
          TransitOps
        </Link>
        <nav aria-label="Product navigation" className="flex items-center gap-4 text-sm font-medium sm:gap-7">
          <a href="#workflows" className="hover:underline">Workflows</a>
          <Link href="/login" className="rounded-lg bg-primary px-3 py-2 text-primary-foreground hover:opacity-90 sm:px-4">Sign in</Link>
        </nav>
      </header>
      <main className="mx-auto max-w-7xl px-5 pb-16 sm:px-9">
        <section className="relative isolate grid min-h-[540px] overflow-hidden rounded-[2rem] bg-[#122936] text-white md:min-h-[590px]">
          <Image src="/images/hero-truck.png" alt="Freight truck on a highway" fill priority sizes="(min-width: 1280px) 1208px, 100vw" className="-z-20 object-cover object-[62%_center]" />
          <div className="absolute inset-0 -z-10 bg-gradient-to-r from-[#102733] via-[#102733]/90 to-[#102733]/35" />
          <div className="max-w-3xl self-center p-7 sm:p-12 lg:p-16">
            <p className="text-sm font-semibold text-[#a5ded3]">Dispatch and fleet telemetry</p>
            <h1 className="mt-4 max-w-xl text-5xl font-semibold leading-[1.05] tracking-tight text-balance sm:text-6xl lg:text-7xl">Keep every trip in view</h1>
            <p className="mt-6 max-w-lg text-base leading-relaxed text-slate-200 sm:text-lg">Assign drivers and trucks, follow active routes, and handle fleet exceptions from one operations workspace.</p>
            <div className="mt-8 flex flex-wrap items-center gap-4">
              <Link href="/login" className="inline-flex items-center gap-3 rounded-lg bg-[#a8e4d5] px-5 py-3 font-semibold text-[#102733] hover:bg-[#c3eee2]">Open demo <ArrowRight className="size-4" /></Link>
              <a href="#workflows" className="rounded-lg border border-white/55 px-5 py-3 font-medium hover:bg-white/10">Explore workflows</a>
            </div>
            <p className="mt-5 text-sm text-slate-200">The demo uses seeded fleet data and simulated GPS.</p>
          </div>
        </section>

        <section id="workflows" className="scroll-mt-6 py-14 sm:py-20" aria-labelledby="workflows-heading">
          <h2 id="workflows-heading" className="text-3xl font-semibold tracking-tight sm:text-4xl">From dispatch to closeout</h2>
          <div className="mt-7 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {modules.map(({ icon: Icon, name, description }) => <article key={name} className="rounded-2xl border border-border bg-card p-6">
              <span className="grid size-10 place-items-center rounded-lg bg-accent text-primary"><Icon className="size-5" aria-hidden="true" /></span>
              <h3 className="mt-4 text-lg font-semibold">{name}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">{description}</p>
            </article>)}
          </div>
        </section>

        <section className="flex flex-wrap items-center justify-between gap-6 rounded-2xl bg-primary p-7 text-primary-foreground sm:p-10">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">See what needs a dispatcher’s attention</h2>
            <p className="mt-2 max-w-lg text-sm leading-relaxed opacity-85">Filter active trips by telemetry exceptions and copy a draft brief with the next action to review.</p>
          </div>
          <Link href="/live-map" className="inline-flex items-center gap-3 rounded-lg bg-card px-4 py-3 text-sm font-semibold text-foreground hover:bg-accent">Open live map <ArrowRight className="size-4" /></Link>
        </section>
      </main>
    </div>
  )
}
