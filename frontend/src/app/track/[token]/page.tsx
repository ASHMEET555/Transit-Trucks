"use client"

import { useEffect, useState } from "react"
import { useParams } from "next/navigation"
import { CustomerTrackMap } from "@/components/map/CustomerTrackMap"
import { ApiError, apiRequest } from "@/lib/api"

type TrackPayload = {
  load_reference: string
  origin: string
  destination: string
  trip_stage: string
  visibility: string
  position_status: string
  eta: string | null
  eta_status: string
  position: {
    latitude: number
    longitude: number
    source: string
    recorded_at: string
    freshness: string
  } | null
}

function sourceLabel(source: string) {
  if (source === "simulator") return "Simulator"
  if (source === "manual") return "Manual entry"
  if (source === "samsara") return "Samsara"
  if (source === "transit-eld") return "transit-eld"
  if (source === "connected-provider") return "Connected provider"
  return source
}

export default function PublicTrackPage() {
  const params = useParams<{ token: string }>()
  const token = params.token
  const [data, setData] = useState<TrackPayload | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!token) return
    void apiRequest<TrackPayload>(`/public/track/${encodeURIComponent(token)}`, { auth: false })
      .then(setData)
      .catch((err) => setError(err instanceof ApiError ? err.detail : "This tracking link is unavailable."))
  }, [token])

  return (
    <main className="mx-auto flex min-h-screen max-w-xl flex-col justify-center gap-4 p-6">
      <p className="text-sm text-muted-foreground">TransitOps customer tracking</p>
      <h1 className="text-3xl font-semibold">Load status</h1>
      {error && <p role="alert" className="rounded-2xl border border-border bg-card p-4 text-sm">{error}</p>}
      {data && (
        <section aria-label="Public tracking" className="space-y-3 rounded-2xl border border-border bg-card p-5">
          <p className="text-sm text-muted-foreground">Load {data.load_reference}</p>
          <p className="text-lg font-medium">{data.origin} to {data.destination}</p>
          <p>Stage: {data.trip_stage}</p>
          <p className="text-sm text-muted-foreground">Visibility: {data.visibility === "completed" ? "Completed trip. Last allowed position only." : "Active trip."}</p>
          {data.position ? (
            <div className="space-y-3 text-sm">
              <CustomerTrackMap latitude={data.position.latitude} longitude={data.position.longitude} />
              <p>Position: {data.position.latitude.toFixed(5)}, {data.position.longitude.toFixed(5)}</p>
              <p>Source: {sourceLabel(data.position.source)}</p>
              <p>Recorded: {data.position.recorded_at}</p>
              <p>Freshness: {data.position.freshness}</p>
            </div>
          ) : (
            <p>Position unavailable.</p>
          )}
          <p>{data.eta ? `ETA ${data.eta}` : data.eta_status === "completed" ? "ETA closed because the trip is completed." : "ETA unavailable."}</p>
        </section>
      )}
    </main>
  )
}
