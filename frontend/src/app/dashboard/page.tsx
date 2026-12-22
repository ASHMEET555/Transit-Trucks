"use client"

import Link from "next/link"
import { useCallback, useEffect, useState } from "react"
import { ArrowRight, Clock, MapPinned, Route, Truck, Wrench } from "lucide-react"
import { RealtimeIndicator } from "@/components/RealtimeIndicator"
import { StatPills } from "@/components/live-map/stat-pills"
import { apiRequest } from "@/lib/api"
import { useProfile } from "@/lib/ProfileContext"
import { useFleetEvents } from "@/lib/realtime/useFleetEvents"
import { DriverHome, type DriverDashboard } from "./_components/DriverHome"

type KPIs = {
  active_trips: number
  pending_trips: number
  available_vehicles: number
  in_shop_vehicles: number
}

function OperationsDashboard({ driver }: { driver: boolean }) {
  const [data, setData] = useState<KPIs | DriverDashboard | null>(null)
  const [error, setError] = useState<string | null>(null)

  const refresh = useCallback(async () => {
    try {
      setData(await apiRequest<KPIs | DriverDashboard>(driver ? "/dashboard/me" : "/dashboard/kpis"))
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not load dashboard")
    }
  }, [driver])

  useEffect(() => { void refresh() }, [refresh])
  const { status } = useFleetEvents({
    onReconnect: refresh,
    onEvent: ({ type }) => {
      if (/^(trip|vehicle|driver|maintenance)\./.test(type)) void refresh()
    },
  })

  return (
    <div className="mx-auto max-w-7xl space-y-6 p-4 sm:p-8">
      {error && <div role="alert" className="rounded-lg border border-border bg-sand p-4 text-sm">{error} <button type="button" onClick={refresh} className="ml-2 font-semibold underline">Retry</button></div>}
      {data && "driver_license" in data ? <DriverHome data={data} realtimeStatus={status} /> : <>
        <header className="rounded-2xl bg-primary p-6 text-primary-foreground sm:p-9">
          <p className="text-sm font-medium opacity-80">TransitOps</p>
          <h1 className="mt-2 text-3xl font-semibold tracking-tight sm:text-4xl">Fleet operations</h1>
          <p className="mt-3 text-sm opacity-85">Monitor the dispatch board and follow active trips.</p>
          <div className="mt-6 flex flex-wrap gap-3">
            <Link href="/live-map" className="inline-flex items-center gap-2 rounded-lg bg-card px-4 py-2 text-sm font-semibold text-foreground hover:bg-accent"><MapPinned className="size-4" /> Live freight map</Link>
            <Link href="/trips" className="inline-flex items-center gap-2 rounded-lg border border-current px-4 py-2 text-sm font-semibold hover:opacity-80">Trip board <ArrowRight className="size-4" /></Link>
          </div>
        </header>
        <section aria-label="Fleet snapshot" className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-lg font-semibold">Fleet snapshot</h2>
            <RealtimeIndicator status={status} />
          </div>
          {data && "active_trips" in data ? <StatPills items={[
            { label: "Dispatched trips", value: data.active_trips, icon: Route, tone: "primary" },
            { label: "Draft trips", value: data.pending_trips, icon: Clock, tone: "mist" },
            { label: "Available vehicles", value: data.available_vehicles, icon: Truck, tone: "sage" },
            { label: "In maintenance", value: data.in_shop_vehicles, icon: Wrench, tone: "signal" },
          ]} /> : !error && <p role="status" className="text-sm text-muted-foreground">Loading fleet metrics…</p>}
        </section>
      </>}
    </div>
  )
}

export default function DashboardPage() {
  const { currentProfile } = useProfile()
  return currentProfile && <OperationsDashboard key={currentProfile.id} driver={currentProfile.role === "Driver"} />
}
