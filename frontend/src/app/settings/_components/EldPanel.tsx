"use client"

import { FormEvent, useEffect, useState } from "react"
import { Button } from "@/components/Button"
import { Input } from "@/components/Input"
import { ApiError, apiRequest } from "@/lib/api"

type EldMap = { provider: string; provider_vehicle_id: string; vehicle_reg: string }

export function EldPanel() {
  const [items, setItems] = useState<EldMap[]>([])
  const [device, setDevice] = useState("")
  const [reg, setReg] = useState("")
  const [message, setMessage] = useState<string | null>(null)

  const load = () => {
    void apiRequest<{ items: EldMap[] }>("/eld/maps")
      .then((res) => setItems(res.items || []))
      .catch((err) => setMessage(err instanceof ApiError ? err.detail : "Could not load ELD maps."))
  }

  useEffect(() => { load() }, [])

  async function save(e: FormEvent) {
    e.preventDefault()
    setMessage(null)
    try {
      await apiRequest("/eld/maps", { method: "PUT", body: { provider: "transit-eld", provider_vehicle_id: device, vehicle_reg: reg } })
      setDevice("")
      setReg("")
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not save the ELD map.")
    }
  }

  async function sendSample() {
    setMessage(null)
    const mapped = items[0]
    if (!mapped) {
      setMessage("Map a device before sending a sample ELD event.")
      return
    }
    try {
      const res = await apiRequest<{ accepted: boolean; vehicle_reg: string }>(`/eld/events`, {
        method: "POST",
        body: {
          provider: "transit-eld",
          provider_event_id: `sample-${Date.now()}`,
          provider_vehicle_id: mapped.provider_vehicle_id,
          latitude: 39.5296,
          longitude: -119.8138,
          heading_deg: 90,
          speed_kmh: 48,
          recorded_at: new Date().toISOString(),
          fuel_pct: 61,
        },
      })
      setMessage(res.accepted ? `Accepted ELD ping for ${res.vehicle_reg}.` : "ELD ping stored without moving the live position.")
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not send the ELD event.")
    }
  }

  return (
    <section aria-label="ELD mapping" className="space-y-3 rounded-2xl border border-border bg-card p-5">
      <h2 className="font-medium text-foreground">ELD vehicle mapping</h2>
      <p className="text-sm text-muted-foreground">Map transit-eld devices onto fleet registrations. Simulator pings and manual stop check-ins stay available.</p>
      {message && <p role="status" className="text-sm">{message}</p>}
      <form onSubmit={(e) => void save(e)} className="grid gap-2 md:grid-cols-3">
        <Input aria-label="ELD device ID" value={device} onChange={(e) => setDevice(e.target.value)} placeholder="ELD device ID" required />
        <Input aria-label="Vehicle registration" value={reg} onChange={(e) => setReg(e.target.value)} placeholder="VH-1001" required />
        <Button type="submit">Save map</Button>
      </form>
      <Button type="button" variant="secondary" onClick={() => void sendSample()}>Send sample ELD ping</Button>
      <ul className="space-y-1 text-sm text-muted-foreground">
        {items.slice(0, 8).map((item) => (
          <li key={`${item.provider}-${item.provider_vehicle_id}`}>{item.provider_vehicle_id} → {item.vehicle_reg}</li>
        ))}
      </ul>
    </section>
  )
}
