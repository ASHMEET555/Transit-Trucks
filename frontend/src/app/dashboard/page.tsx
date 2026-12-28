"use client"

import Link from "next/link"
import { useCallback, useEffect, useState } from "react"
import { ArrowUpRight, CircleAlert, Clock3, FileWarning, Fuel, MapPinned, Route, Truck, Wrench } from "lucide-react"
import { RealtimeIndicator } from "@/components/RealtimeIndicator"
import { LiveTrucksMap } from "@/components/map/LiveTrucksMap"
import { apiRequest, fetchAllItems } from "@/lib/api"
import { useProfile } from "@/lib/ProfileContext"
import { useFleetEvents } from "@/lib/realtime/useFleetEvents"
import { hasReachedDestination } from "@/lib/live/liveTypes"
import { useLiveVehicles } from "@/lib/live/useLiveVehicles"
import { DriverHome, type DriverDashboard } from "./_components/DriverHome"
import type { Trip } from "../trips/_components/types"

type KPIs = { active_trips: number; pending_trips: number; available_vehicles: number; in_shop_vehicles: number }
type Proof = { trip_id: number | null; doc_type: string; review_status: string }
type WorkOrder = { id: number; vehicle_reg: string; description: string; status: string }
const ignoreMap = () => {}

function OperationsDashboard({ role }: { role: string }) {
  const driver = role === "Driver"
  const [data, setData] = useState<KPIs | DriverDashboard | null>(null)
  const [trips, setTrips] = useState<Trip[] | null>(null)
  const [proofs, setProofs] = useState<Proof[] | null>(null)
  const [orders, setOrders] = useState<WorkOrder[]>([])
  const [error, setError] = useState<string | null>(null)
  const [detailError, setDetailError] = useState(false)
  const [selected, setSelected] = useState<string | null>(null)
  const live = useLiveVehicles({ enabled: !driver })

  const refresh = useCallback(async () => {
    try {
      setData(await apiRequest<KPIs | DriverDashboard>(driver ? "/dashboard/me" : "/dashboard/kpis"))
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not load dashboard")
    }
  }, [driver])

  const refreshDetails = useCallback(async () => {
    if (driver) return
    const operationalRole = role === "Fleet Manager" || role === "Admin"
    const [tripResult, proofResult, orderResult] = await Promise.allSettled([
      fetchAllItems<Trip>("/trips/"),
      operationalRole ? fetchAllItems<Proof>("/documents") : Promise.resolve(null),
      operationalRole || role === "Safety Officer" ? fetchAllItems<WorkOrder>("/maintenance/") : Promise.resolve([]),
    ])
    if (tripResult.status === "fulfilled") setTrips(tripResult.value)
    if (proofResult.status === "fulfilled") setProofs(proofResult.value)
    if (orderResult.status === "fulfilled") setOrders(orderResult.value)
    setDetailError([tripResult, proofResult, orderResult].some((result) => result.status === "rejected"))
  }, [driver, role])

  const refreshAll = useCallback(() => { void refresh(); void refreshDetails() }, [refresh, refreshDetails])
  useEffect(refreshAll, [refreshAll])
  const { status } = useFleetEvents({
    onReconnect: refreshAll,
    onEvent: ({ type }) => {
      if (/^(trip|driver|maintenance|document)\./.test(type)) refreshAll()
      else if (type.startsWith("vehicle.") && type !== "vehicle.position") void refresh()
    },
  })

  if (driver) {
    if (data && "driver_license" in data) return <DriverHome data={data} realtimeStatus={status} />
    return <p role={error ? "alert" : "status"}>{error || "Loading your tripsâ€¦"}</p>
  }

  const kpis = data && "active_trips" in data ? data : null
  const completed = trips?.filter((trip) => trip.status === "Completed") ?? []
  const closed = completed.length + (trips?.filter((trip) => trip.status === "Cancelled").length ?? 0)
  const enRoute = live.vehicles.filter((vehicle) => !hasReachedDestination(vehicle))
  const active = live.vehicles.find((vehicle) => vehicle.vehicle_reg === selected)
  const acceptedProof = new Set(proofs?.filter((doc) => doc.doc_type === "pod" && doc.review_status === "reviewed").map((doc) => doc.trip_id))
  const attention = [
    ...enRoute.filter((vehicle) => vehicle.alerts.includes("low_fuel")).map((vehicle) => ({
      key: vehicle.vehicle_reg, title: `Low fuel Â· ${vehicle.vehicle_reg}`, detail: vehicle.fuel_pct == null ? "Telemetry alert" : `${Math.round(vehicle.fuel_pct)}% fuel remaining`, icon: Fuel, href: "/live-map",
    })),
    ...(proofs ? completed.filter((trip) => !acceptedProof.has(trip.id)).slice(0, 3).map((trip) => ({
      key: `proof-${trip.id}`, title: `POD needs review Â· Trip #${trip.id}`, detail: trip.destination_name, icon: FileWarning, href: "/documents",
    })) : []),
    ...orders.filter((order) => order.status === "Open").map((order) => ({
      key: `work-${order.id}`, title: `Maintenance Â· ${order.vehicle_reg}`, detail: order.description, icon: Wrench, href: "/maintenance",
    })),
  ]
  const days = Array.from({ length: 7 }, (_, index) => {
    const day = new Date()
    day.setUTCDate(day.getUTCDate() - (6 - index))
    const key = day.toISOString().slice(0, 10)
    return { key, label: day.toLocaleDateString(undefined, { weekday: "short", timeZone: "UTC" }), count: completed.filter((trip) => trip.completed_at?.slice(0, 10) === key).length }
  })
  const peak = Math.max(1, ...days.map((day) => day.count))
  const recent = [...(trips ?? [])].sort((a, b) => (b.updated_at || "").localeCompare(a.updated_at || "") || b.id - a.id).slice(0, 5)
  const metrics = [
    { label: "Dispatched trips", value: kpis?.active_trips, icon: Route, href: "/trips", color: "bg-[#fbe6e4] text-[#a52432]" },
    { label: "Draft trips", value: kpis?.pending_trips, icon: Clock3, href: "/trips", color: "bg-sand text-foreground" },
    { label: "Available vehicles", value: kpis?.available_vehicles, icon: Truck, href: "/fleet", color: "bg-accent text-primary" },
    { label: "Completion rate", value: closed ? `${Math.round(completed.length / closed * 100)}%` : null, icon: CircleAlert, href: "/trips", color: "bg-mist text-foreground" },
  ]

  return (
    <div className="mx-auto max-w-[1500px] space-y-5">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div><h1 className="text-3xl font-semibold tracking-tight">Fleet operations</h1><p className="mt-1 text-sm text-muted-foreground">Dispatch, fleet activity, and exceptions.</p></div>
        <div className="flex flex-wrap items-center gap-3"><RealtimeIndicator status={status} /><Link href="/trips" className="rounded-lg bg-[#a52432] px-4 py-2 text-sm font-semibold text-white hover:bg-[#8c1e2a]">Trip board</Link></div>
      </header>
      {(error || detailError) && <div role="alert" className="rounded-lg border border-border bg-sand p-3 text-sm">{error || "Some dashboard records could not load."} <button onClick={refreshAll} className="font-semibold underline">Retry</button></div>}
      <section aria-label="Fleet snapshot" className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        {metrics.map(({ label, value, icon: Icon, href, color }) => <Link key={label} href={href} className="rounded-xl border border-border bg-card p-4 hover:border-primary">
          <span className={`mb-3 inline-grid size-8 place-items-center rounded-lg ${color}`}><Icon className="size-4" aria-hidden="true" /></span>
          <span className="block text-xs text-muted-foreground">{label}</span><span className="text-2xl font-semibold tabular-nums">{value ?? "â€”"}</span>
          {label === "Completion rate" && closed > 0 && <span className="block text-xs text-muted-foreground">{completed.length} of {closed} closed trips</span>}
        </Link>)}
      </section>
      <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <section className="min-w-0 overflow-hidden rounded-xl border border-border bg-card">
          <div className="flex flex-wrap items-center justify-between gap-2 p-4"><h2 className="font-semibold">Live fleet</h2><Link href="/live-map" className="inline-flex items-center gap-1 text-sm font-medium text-primary">Live freight map <ArrowUpRight className="size-4" /></Link></div>
          <div className="relative isolate h-64 bg-muted">
            {live.vehicles.length ? <LiveTrucksMap vehicles={live.vehicles} selectedReg={selected} focusKey={selected ?? "fleet"} onSelect={setSelected} onReady={ignoreMap} /> :
              <p className="grid h-full place-items-center text-sm text-muted-foreground">{live.error ?? (live.loading ? "Loading positionsâ€¦" : "No dispatched trucks to display.")}</p>}
          </div>
          <p className="px-4 py-2 text-xs text-muted-foreground">{active ? `${active.vehicle_reg} Â· ${active.origin.name} â†’ ${active.destination.name}` : `${enRoute.length} trucks in transit Â· ${enRoute.filter((vehicle) => vehicle.freshness === "fresh").length} fresh GPS reports`}</p>
        </section>
        <section className="rounded-xl border border-border bg-card p-4">
          <h2 className="mb-2 font-semibold">Needs attention</h2>
          {!attention.length && <p className="py-4 text-sm text-muted-foreground">{live.loading || trips === null ? "Checking fleet activityâ€¦" : live.error || detailError ? "Some alerts could not be checked." : "No open items in the available data."}</p>}
          <ul className="divide-y divide-border">{attention.slice(0, 5).map(({ key, title, detail, icon: Icon, href }) => <li key={key}><Link href={href} className="flex items-center gap-3 rounded-lg py-2.5 hover:bg-muted">
            <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-sand text-foreground"><Icon className="size-4" aria-hidden="true" /></span>
            <span className="min-w-0 flex-1"><span className="block text-sm font-medium">{title}</span><span className="block truncate text-xs text-muted-foreground">{detail}</span></span><ArrowUpRight className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          </Link></li>)}</ul>
        </section>
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <section className="rounded-xl border border-border bg-card p-4">
          <h2 className="font-semibold">Trips completed by day</h2><p className="text-xs text-muted-foreground">Last seven days Â· UTC</p>
          {days.some((day) => day.count > 0) ? <ul className="mt-4 grid grid-cols-7 gap-1">
            {days.map((day) => <li key={day.key} className="text-center text-xs"><div className="flex h-24 flex-col justify-end gap-1"><span>{day.count}</span><div className="mx-auto w-3/4 max-w-7 rounded-t bg-primary" style={{ height: `${day.count / peak * 72}px` }} /></div><span className="mt-1 block text-muted-foreground">{day.label}</span></li>)}
          </ul> : <p className="mt-4 text-sm text-muted-foreground">{trips ? "No completed trips recorded in this period." : "Completion history is unavailable."}</p>}
          {kpis && <p className="mt-4 border-t border-border pt-3 text-sm text-muted-foreground">{kpis.available_vehicles} available Â· {kpis.in_shop_vehicles} in maintenance</p>}
        </section>
        <section className="rounded-xl border border-border bg-card p-4">
          <h2 className="font-semibold">Recent trip activity</h2>
          {!recent.length && <p className="mt-3 text-sm text-muted-foreground">No recent trips to display.</p>}
          <ul className="mt-2 divide-y divide-border">{recent.map((trip) => <li key={trip.id}><Link href="/trips" className="flex items-center justify-between gap-2 py-2 text-sm hover:underline"><span className="min-w-0 break-words">#{trip.id} Â· {trip.source_name} â†’ {trip.destination_name}</span><span className="shrink-0 text-xs text-muted-foreground">{trip.status}</span></Link></li>)}</ul>
        </section>
      </div>
    </div>
  )
}

export default function DashboardPage() {
  const { currentProfile } = useProfile()
  return currentProfile && <OperationsDashboard key={currentProfile.id} role={currentProfile.role} />
}
