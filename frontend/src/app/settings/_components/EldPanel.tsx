"use client"

import { FormEvent, useEffect, useState } from "react"
import { Button } from "@/components/Button"
import { Input } from "@/components/Input"
import { ApiError, apiRequest } from "@/lib/api"

type EldMap = { provider: string; provider_vehicle_id: string; vehicle_reg: string }
type EldStatus = {
  provider: string
  api_token_configured: boolean
  webhook_secret_configured: boolean
  mapped_vehicles: number
  mapping_hint?: string
  last_success_at?: string
  last_success_event_id?: string
  last_success_vehicle_reg?: string
  last_error?: string
  last_error_kind?: string
  live_verification?: string
  live_verification_detail?: string
}

export function EldPanel() {
  const [items, setItems] = useState<EldMap[]>([])
  const [device, setDevice] = useState("")
  const [reg, setReg] = useState("")
  const [provider, setProvider] = useState("samsara")
  const [status, setStatus] = useState<EldStatus | null>(null)
  const [message, setMessage] = useState<string | null>(null)

  const load = () => {
    void apiRequest<{ items: EldMap[] }>("/eld/maps")
      .then((res) => setItems(res.items || []))
      .catch((err) => setMessage(err instanceof ApiError ? err.detail : "Could not load ELD maps."))
    void apiRequest<EldStatus>("/eld/status")
      .then(setStatus)
      .catch(() => setStatus(null))
  }

  useEffect(() => { load() }, [])

  async function save(e: FormEvent) {
    e.preventDefault()
    setMessage(null)
    try {
      await apiRequest("/eld/maps", { method: "PUT", body: { provider, provider_vehicle_id: device, vehicle_reg: reg } })
      setDevice("")
      setReg("")
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not save the ELD map.")
    }
  }

  async function sendSample() {
    setMessage(null)
    const mapped = items.find((item) => item.provider === "transit-eld") || items[0]
    if (!mapped) {
      setMessage("Map a device before sending a sample ELD event.")
      return
    }
    try {
      const res = await apiRequest<{ accepted: boolean; vehicle_reg: string }>(`/eld/events`, {
        method: "POST",
        body: {
          provider: mapped.provider === "samsara" ? "transit-eld" : mapped.provider,
          provider_event_id: `sample-${Date.now()}`,
          provider_vehicle_id: mapped.provider === "samsara" ? `ELD-${mapped.vehicle_reg}` : mapped.provider_vehicle_id,
          latitude: 39.5296,
          longitude: -119.8138,
          heading_deg: 90,
          speed_kmh: 48,
          recorded_at: new Date().toISOString(),
          fuel_pct: 61,
        },
      })
      setMessage(res.accepted ? `Accepted ELD ping for ${res.vehicle_reg}.` : "ELD ping stored without moving the live position.")
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not send the ELD event.")
    }
  }

  async function syncSamsara() {
    setMessage(null)
    try {
      const res = await apiRequest<{ accepted: number; skipped: number }>(`/eld/samsara/sync`, { method: "POST", body: {} })
      setMessage(`Samsara sync accepted ${res.accepted} positions and skipped ${res.skipped}.`)
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Samsara sync failed.")
      load()
    }
  }

  return (
    <section aria-label="ELD mapping" className="space-y-3 rounded-2xl border border-border bg-card p-5">
      <h2 className="font-medium text-foreground">ELD vehicle mapping</h2>
      <p className="text-sm text-muted-foreground">Map Samsara or transit-eld vehicle IDs onto fleet registrations. Simulator pings and manual map entries stay available.</p>
      {status && (
        <div className="space-y-1 rounded-xl bg-muted p-3 text-sm">
          <p>Samsara token: {status.api_token_configured ? "configured" : "missing"} · webhook secret: {status.webhook_secret_configured ? "configured" : "missing"}</p>
          <p>Mapped Samsara vehicles: {status.mapped_vehicles}</p>
          {status.last_success_at && <p>Latest successful event: {status.last_success_event_id} on {status.last_success_vehicle_reg} at {status.last_success_at}</p>}
          {status.last_error && <p role="alert">Provider error ({status.last_error_kind || "unknown"}): {status.last_error}</p>}
          {status.mapping_hint && <p>{status.mapping_hint}</p>}
          {status.live_verification_detail && <p>{status.live_verification_detail}</p>}
        </div>
      )}
      {message && <p role="status" className="text-sm">{message}</p>}
      <form onSubmit={(e) => void save(e)} className="grid gap-2 md:grid-cols-4">
        <select aria-label="ELD provider" className="rounded-lg border border-input px-3 py-2 text-sm" value={provider} onChange={(e) => setProvider(e.target.value)}>
          <option value="samsara">samsara</option>
          <option value="transit-eld">transit-eld</option>
        </select>
        <Input aria-label="ELD device ID" value={device} onChange={(e) => setDevice(e.target.value)} placeholder="Provider vehicle ID" required />
        <Input aria-label="Vehicle registration" value={reg} onChange={(e) => setReg(e.target.value)} placeholder="VH-1001" required />
        <Button type="submit">Save map</Button>
      </form>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="secondary" onClick={() => void sendSample()}>Send sample ELD ping</Button>
        <Button type="button" variant="secondary" onClick={() => void syncSamsara()}>Sync Samsara GPS</Button>
      </div>
      <ul className="space-y-1 text-sm text-muted-foreground">
        {items.slice(0, 8).map((item) => (
          <li key={`${item.provider}-${item.provider_vehicle_id}`}>{item.provider} · {item.provider_vehicle_id} → {item.vehicle_reg}</li>
        ))}
      </ul>
    </section>
  )
}
