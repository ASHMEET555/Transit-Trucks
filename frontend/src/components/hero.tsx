"use client"

import Image from "next/image"
import Link from "next/link"
import { useEffect, useState } from "react"
import { ArrowRight, Gauge, Navigation } from "lucide-react"
import { fetchOpsPreview, vehicleHref } from "@/lib/ops-preview"
import { useProfile } from "@/lib/ProfileContext"
import { loginHref } from "@/lib/safeNext"

const metrics = [
  { value: "Live", label: "Fleet Telematics" },
  { value: "SQL", label: "KPI Accuracy" },
  { value: "Zero", label: "PII Broadcasts" },
]

export function Hero() {
  const { isAuthenticated } = useProfile()
  const [chip, setChip] = useState({ title: "Loading live trip", detail: "Reading the fleet API", plate: "" })
  const mapHref = isAuthenticated ? "/live-map" : loginHref("/live-map")
  const truckPath = chip.plate ? vehicleHref(chip.plate) : "/fleet"
  const truckHref = isAuthenticated ? truckPath : loginHref(truckPath)

  useEffect(() => {
    void fetchOpsPreview()
      .then((preview) => {
        const vehicle = preview.vehicles[0]
        const route = preview.route
        if (vehicle && route) {
          setChip({
            title: `${vehicle.plate} · ${vehicle.status === "moving" ? "In transit" : vehicle.location}`,
            detail: `${route.origin} → ${route.destination} · ${route.code}`,
            plate: vehicle.plate,
          })
          return
        }
        if (vehicle) {
          setChip({ title: `${vehicle.plate} · ${vehicle.name}`, detail: vehicle.location, plate: vehicle.plate })
          return
        }
        setChip({ title: "No dispatched trip", detail: "Open the live map for current positions", plate: "" })
      })
      .catch(() => setChip({ title: "Live trip unavailable", detail: "Sign in to open the vehicle registry", plate: "" }))
  }, [])

  return (
    <section aria-labelledby="hero-title" className="grid items-center gap-12 pb-16 pt-8 lg:grid-cols-[1fr_1.05fr] lg:gap-10 lg:pb-24 lg:pt-14">
      <div>
        <p className="text-xs font-medium uppercase tracking-[0.22em] text-muted-foreground">
          Fleet intelligence platform
        </p>
        <h1 id="hero-title" className="mt-5 text-5xl font-semibold leading-[0.98] tracking-[-0.035em] text-balance sm:text-6xl lg:text-7xl">
          Control your fleet{" "}
          <span className="font-serif text-[1.08em] font-normal italic tracking-[-0.01em] text-chart-5">
            with calm clarity.
          </span>
        </h1>
        <p className="mt-6 max-w-md text-base leading-relaxed text-foreground/70 sm:text-lg">
          Dispatch trips, follow simulated truck positions, and close out fuel and expenses from one
          operations workspace.
        </p>
        <div className="mt-9 flex flex-wrap items-center gap-6">
          <Link
            href={isAuthenticated ? "/dashboard" : loginHref("/dashboard")}
            className="inline-flex items-center gap-2 rounded-2xl bg-primary px-6 py-3.5 text-sm font-medium text-primary-foreground shadow-[0_12px_30px_-12px_oklch(0.3_0.05_160/0.7)] transition-transform hover:-translate-y-0.5"
          >
            {isAuthenticated ? "Open dashboard" : "Sign in to TransitOps"} <ArrowRight className="size-4" aria-hidden="true" />
          </Link>
          <a href="#cover" className="group inline-flex items-center gap-3 text-sm font-medium">
            Explore preview
          </a>
          <Link href={mapHref} className="text-sm font-medium underline-offset-4 hover:underline">
            Open live map
          </Link>
        </div>
        <p className="mt-5 text-sm text-muted-foreground">The cards below read live fleet figures from the API. Sign in to open the matching screens.</p>
        <dl className="mt-12 grid max-w-md grid-cols-3 gap-4 border-t border-foreground/10 pt-6">
          {metrics.map((m) => (
            <div key={m.label}>
              <dt className="sr-only">{m.label}</dt>
              <dd className="text-2xl font-semibold tracking-tight tabular-nums">{m.value}</dd>
              <dd className="mt-1 text-xs leading-snug text-muted-foreground">{m.label}</dd>
            </div>
          ))}
        </dl>
      </div>

      <div className="relative">
        <div className="relative aspect-[4/3.6] overflow-hidden rounded-[56px] rounded-tl-[140px] rounded-br-[140px] bg-muted sm:rounded-[72px] sm:rounded-tl-[180px] sm:rounded-br-[180px]">
          <Image
            src="/images/hero-truck.png"
            alt="Semi truck driving on highway at golden hour"
            fill
            priority
            sizes="(min-width: 1024px) 50vw, 100vw"
            className="object-cover"
          />
        </div>

        <Link
          href={truckHref}
          className="absolute left-3 top-6 flex items-center gap-3 rounded-2xl bg-card/95 p-3 pr-4 shadow-xl ring-1 ring-foreground/5 backdrop-blur sm:-left-6 sm:top-16"
        >
          <span className="grid size-10 place-items-center rounded-xl bg-sage text-foreground">
            <Navigation className="size-4" aria-hidden="true" />
          </span>
          <div>
            <p className="text-sm font-medium">{chip.title}</p>
            <p className="text-xs text-muted-foreground">{chip.detail}</p>
          </div>
        </Link>

        <div className="absolute -bottom-6 right-2 grid size-40 place-items-center rounded-full bg-sage text-center shadow-[0_20px_40px_-20px_oklch(0.3_0.05_160/0.6)] ring-8 ring-background sm:-right-4 sm:size-44">
          <div>
            <Gauge className="mx-auto size-5 text-chart-5" aria-hidden="true" />
            <p className="mt-1.5 text-3xl font-semibold tracking-tight">Active</p>
            <p className="mt-0.5 px-6 text-xs leading-snug text-foreground/70">Fleet operations live</p>
          </div>
        </div>
      </div>
    </section>
  )
}
