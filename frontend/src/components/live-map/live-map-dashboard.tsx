"use client"

import Link from "next/link"
import { useEffect, useState } from "react"
import type { Map as LeafletMap } from "leaflet"
import { Activity, AlertTriangle, Clipboard, Search, Truck } from "lucide-react"
import { LiveTrucksMap } from "@/components/map/LiveTrucksMap"
import { TripProgressCard } from "@/components/live/TripProgressCard"
import { ApiError, apiRequest } from "@/lib/api"
import { dispatchBrief } from "@/lib/live/dispatchBrief"
import { hasReachedDestination } from "@/lib/live/liveTypes"
import { useLiveVehicles } from "@/lib/live/useLiveVehicles"
import { MapControls } from "./map-controls"
import { StatPills } from "./stat-pills"

type ExceptionBrief = {
  vehicle_reg: string
  trip_id: number
  source: string
  summary: string
  proposed_next_action: string
  uncertainty: string
  stale_data: boolean
  freshness: string
  recorded_at: string | null
  evidence: { kind: string; field: string; value: unknown; claim: string }[]
  draft_message: string
  rules_fallback: string[]
  gated_actions: { id: string; label: string; requires_approval: boolean; executed: boolean }[]
  draft_issues: string[]
}

export function LiveMapDashboard({ userRole }: { userRole?: string }) {
  const [paused, setPaused] = useState(false)
  const [query, setQuery] = useState("")
  const [exceptionsOnly, setExceptionsOnly] = useState(false)
  const [selectedReg, setSelectedReg] = useState<string | null>(null)
  const [showRoutes, setShowRoutes] = useState(true)
  const [focusRevision, setFocusRevision] = useState(0)
  const [map, setMap] = useState<LeafletMap | null>(null)
  const [copyStatus, setCopyStatus] = useState("")
  const [assistant, setAssistant] = useState<ExceptionBrief | null>(null)
  const [assistantError, setAssistantError] = useState<string | null>(null)
  const [reviewed, setReviewed] = useState(false)
  const [actionStatus, setActionStatus] = useState("")
  const { vehicles, lastSyncAt, loading, error, refetch } = useLiveVehicles({ enabled: !paused })
  const needsReview = (v: (typeof vehicles)[number]) =>
    v.status === "breakdown" || (!hasReachedDestination(v) &&
      (v.freshness !== "fresh" || v.alerts.length > 0 || ["delayed", "off_route"].includes(v.status)))

  const moving = vehicles.filter((vehicle) => vehicle.freshness === "fresh" && (vehicle.speed_kmh ?? 0) >= 3).length
  const search = query.trim().toLowerCase()
  const filtered = vehicles.filter((vehicle) =>
    (!exceptionsOnly || needsReview(vehicle)) &&
    [vehicle.vehicle_reg, vehicle.driver_name, vehicle.origin.name, vehicle.destination.name, String(vehicle.trip_id)]
      .some((value) => value?.toLowerCase().includes(search)),
  )
  const selected = filtered.find((vehicle) => vehicle.vehicle_reg === selectedReg) ?? null
  const brief = selected ? dispatchBrief(selected) : []
  const fresh = vehicles.filter((vehicle) => vehicle.freshness === "fresh").length
  const review = vehicles.filter(needsReview).length
  const simulated = vehicles.some((vehicle) => vehicle.source === "simulator")

  function select(reg: string | null) {
    setSelectedReg(reg)
    setCopyStatus("")
    setReviewed(false)
    setActionStatus("")
  }

  useEffect(() => {
    if (!selectedReg) {
      setAssistant(null)
      setAssistantError(null)
      return
    }
    let cancelled = false
    setAssistantError(null)
    apiRequest<ExceptionBrief>(`/live/vehicles/${encodeURIComponent(selectedReg)}/exception-brief`)
      .then((brief) => {
        if (!cancelled) setAssistant(brief)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setAssistant(null)
        setAssistantError(err instanceof ApiError ? err.detail : "Exception assistant unavailable. Using the rule-based brief.")
      })
    return () => {
      cancelled = true
    }
  }, [selectedReg, lastSyncAt])

  const canApprove = userRole === "Admin" || userRole === "Fleet Manager"

  async function approveAction(action: string) {
    if (!selectedReg || !reviewed) return
    setActionStatus("")
    try {
      const result = await apiRequest<{ executed: boolean; reason: string }>(
        `/live/vehicles/${encodeURIComponent(selectedReg)}/exception-actions`,
        { method: "POST", body: { action, approved: true } },
      )
      setActionStatus(result.executed ? "Action executed" : result.reason)
    } catch (err) {
      setActionStatus(err instanceof ApiError ? err.detail : "Approval could not be recorded.")
    }
  }

  return (
    <div className="mx-auto max-w-[1600px] space-y-5 p-4 sm:p-7">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm font-medium text-muted-foreground">Fleet visibility</p>
          <h1 className="mt-1 text-3xl font-semibold tracking-tight">Live freight map</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            {userRole === "Driver" ? "Your dispatched trips" : "Dispatched trips"} Ã‚Â· {simulated ? "Includes simulated GPS" : "Vehicle telemetry"}
          </p>
        </div>
        <div className="flex items-center gap-3 text-sm">
          <span className="text-muted-foreground" role="status">
            {paused ? "Paused" : error ? "Feed interrupted" : loading ? "ConnectingÃ¢â‚¬Â¦" : lastSyncAt ? "Feed connected" : "Waiting for feed"}
          </span>
          <button type="button" onClick={() => setPaused(!paused)} className="rounded-lg border border-border bg-card px-4 py-2 font-medium hover:bg-muted">
            {paused ? "Resume updates" : "Pause updates"}
          </button>
        </div>
      </header>

      <StatPills items={[
        { label: "Dispatched trucks", value: vehicles.length, icon: Truck, tone: "primary" },
        { label: "Moving now", value: moving, icon: Truck, tone: "mist" },
        { label: "Fresh positions", value: fresh, icon: Activity, tone: "sage" },
        { label: "Needs review", value: review, icon: AlertTriangle, tone: review ? "signal" : "mist" },
      ]} />

      {error && <div role="alert" className="flex flex-wrap items-center gap-3 rounded-xl border border-border bg-sand px-4 py-3 text-sm">
        {error}. {lastSyncAt && "Showing the last successful update."}
        {!paused && <button type="button" className="font-semibold underline" onClick={refetch}>Retry</button>}
      </div>}

      <div className="grid min-w-0 gap-4 lg:grid-cols-[21rem_minmax(0,1fr)]">
        <section aria-label="Dispatched trucks" className="min-w-0 rounded-2xl border border-border bg-card p-4 lg:h-[630px] lg:overflow-auto">
          <div className="flex items-center justify-between gap-2">
            <h2 className="font-semibold">Dispatched trucks</h2>
            <span className="text-xs text-muted-foreground">{filtered.length} shown</span>
          </div>
          <label className="mt-3 flex items-center gap-2 rounded-lg border border-border px-3">
            <Search className="size-4 text-muted-foreground" aria-hidden="true" />
            <input type="search" aria-label="Search dispatched trucks" placeholder="Truck, trip, driver or depot" value={query}
              onChange={(event) => setQuery(event.target.value)} className="min-w-0 flex-1 bg-transparent py-2 text-sm" />
          </label>
          <label className="my-3 flex items-center gap-2 text-sm">
            <input type="checkbox" checked={exceptionsOnly} onChange={(event) => setExceptionsOnly(event.target.checked)} />
            Needs review only
          </label>
          {filtered.length === 0 ? <div className="rounded-lg bg-muted p-4 text-sm text-muted-foreground">
            {loading ? "Loading dispatched tripsÃ¢â‚¬Â¦" : vehicles.length ? "No trucks match these filters." : "No dispatched trucks to display."}
            {!loading && !vehicles.length && <Link href="/trips" className="mt-2 block font-semibold text-primary underline">View trips</Link>}
          </div> : <ul className="max-h-52 space-y-1 overflow-y-auto">
            {filtered.map((vehicle) => <li key={vehicle.vehicle_reg}>
              <button type="button" aria-pressed={vehicle.vehicle_reg === selected?.vehicle_reg} onClick={() => select(vehicle.vehicle_reg)}
                className="w-full rounded-lg border border-transparent px-3 py-2 text-left hover:bg-muted aria-pressed:border-border aria-pressed:bg-accent">
                <span className="block text-sm font-semibold">{vehicle.vehicle_reg} <span className="ml-1 text-xs font-normal text-muted-foreground">#{vehicle.trip_id}</span></span>
                <span className="block truncate text-xs text-muted-foreground">{vehicle.origin.name} Ã¢â€ â€™ {vehicle.destination.name}</span>
                <span className="text-xs text-muted-foreground">{hasReachedDestination(vehicle) ? "At destination" : vehicle.freshness === "no_position" ? "Awaiting GPS" : `${vehicle.freshness} GPS`}{needsReview(vehicle) ? " Ã‚Â· Review" : ""}</span>
              </button>
            </li>)}
          </ul>}
          {selected && <div className="mt-4 space-y-3">
            <TripProgressCard vehicle={selected} />
            <section aria-label="Dispatch brief" className="rounded-xl border border-border bg-background p-3">
              <h3 className="text-sm font-semibold">Dispatch brief</h3>
              <p className="mt-1 text-xs text-muted-foreground">Rule-based draft for operator review</p>
              <ul className="my-2 space-y-1 text-sm">{brief.slice(1).map((note) => <li key={note}>{note}</li>)}</ul>
              <button type="button" className="inline-flex items-center gap-2 text-sm font-semibold text-primary underline"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(brief.join("\n"))
                    setCopyStatus("Brief copied")
                  } catch {
                    setCopyStatus("Clipboard unavailable")
                  }
                }}><Clipboard className="size-4" /> Copy brief</button>
              <span className="ml-2 text-xs text-muted-foreground" role="status">{copyStatus}</span>
            </section>
            <details className="rounded-xl border border-border bg-background p-3">
              <summary className="cursor-pointer text-sm font-semibold">Exception assistant</summary>
              <section aria-label="Exception assistant" className="mt-2">
                <p className="text-xs text-muted-foreground">
                  Read-only summary from the assigned trip, route, rule, and actual position timestamp. Rules stay available as the fallback.
                </p>
                {assistantError && <p className="mt-2 text-sm text-muted-foreground" role="status">{assistantError}</p>}
                {assistant && (
                  <div className="mt-2 space-y-2 text-sm">
                    {assistant.stale_data && (
                      <p className="rounded-lg bg-muted px-2 py-1 text-xs font-medium" role="status">
                        Stale or missing GPS Ã‚Â· freshness {assistant.freshness}
                        {assistant.recorded_at ? ` Ã‚Â· recorded ${assistant.recorded_at}` : " Ã‚Â· no position timestamp"}
                      </p>
                    )}
                    <p>{assistant.summary}</p>
                    <p><span className="font-medium">Proposed next action:</span> {assistant.proposed_next_action}</p>
                    <p className="text-xs text-muted-foreground">Uncertainty: {assistant.uncertainty} Ã‚Â· source {assistant.source}</p>
                    <ul className="space-y-1 text-xs text-muted-foreground">
                      {assistant.evidence.map((item) => (
                        <li key={`${item.kind}-${item.field}-${item.claim}`}>{item.claim}</li>
                      ))}
                    </ul>
                    {assistant.draft_issues.length > 0 && (
                      <ul className="space-y-1 text-xs text-destructive">
                        {assistant.draft_issues.map((issue) => <li key={issue}>{issue}</li>)}
                      </ul>
                    )}
                    <p className="text-xs">{assistant.draft_message}</p>
                    {canApprove && (
                      <div className="space-y-2 border-t border-border pt-2">
                        <label className="flex items-center gap-2 text-xs">
                          <input type="checkbox" checked={reviewed} onChange={(event) => setReviewed(event.target.checked)} />
                          I reviewed the evidence. External message, reroute, and reassignment still need this approval.
                        </label>
                        <div className="flex flex-wrap gap-2">
                          {assistant.gated_actions.map((action) => (
                            <button
                              key={action.id}
                              type="button"
                              disabled={!reviewed}
                              onClick={() => void approveAction(action.id)}
                              className="rounded-lg border border-border px-2 py-1 text-xs disabled:opacity-50"
                            >
                              Approve {action.label}
                            </button>
                          ))}
                        </div>
                        {actionStatus && <p className="text-xs text-muted-foreground" role="status">{actionStatus}</p>}
                      </div>
                    )}
                  </div>
                )}
              </section>
            </details>
          </div>}
        </section>
        <section aria-label="Fleet map" className="relative isolate h-[510px] overflow-hidden rounded-2xl border border-border bg-muted lg:h-[630px]">
          <LiveTrucksMap vehicles={filtered} selectedReg={selected?.vehicle_reg ?? null}
            focusKey={`${filtered.map((v) => `${v.vehicle_reg}:${Boolean(v.route_polyline)}:${v.latitude != null}`).join(",")}:${selected?.vehicle_reg ?? ""}:${focusRevision}`}
            showRoutes={showRoutes} onSelect={select} onReady={setMap} />
          <MapControls showRoutes={showRoutes} onShowRoutesChange={setShowRoutes}
            onZoomIn={() => map?.zoomIn()} onZoomOut={() => map?.zoomOut()}
            onRecenter={() => { select(null); setFocusRevision((revision) => revision + 1) }} />
        </section>
      </div>
    </div>
  )
}
