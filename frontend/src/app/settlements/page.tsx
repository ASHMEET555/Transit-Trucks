"use client"

import { useCallback, useEffect, useState } from "react"
import { Button } from "@/components/Button"
import { Input } from "@/components/Input"
import { ApiError, apiDownload, apiRequest } from "@/lib/api"
import { useProfile } from "@/lib/ProfileContext"

type Run = { id: string; period_start: string; period_end: string; status: string }
type Line = {
  trip_id: number
  driver_license: string
  amount_minor: number
  adjustment_minor?: number
  payable_minor?: number
  flagged: boolean
  flag_reason: string
  rule_type?: string
  miles?: number | null
}
type Rule = { id: string; driver_license: string | null; rule_type: string; rate_minor: number; effective_from: string }

export default function SettlementsPage() {
  const { currentProfile } = useProfile()
  const role = currentProfile?.role || ""
  const finance = role === "Admin" || role === "Financial Analyst"
  const [runs, setRuns] = useState<Run[]>([])
  const [rules, setRules] = useState<Rule[]>([])
  const [lines, setLines] = useState<Line[]>([])
  const [start, setStart] = useState("2026-12-01")
  const [end, setEnd] = useState("2026-12-31")
  const [rate, setRate] = useState("25000")
  const [ruleType, setRuleType] = useState("per_trip")
  const [driverLicense, setDriverLicense] = useState("")
  const [adjustTrip, setAdjustTrip] = useState("")
  const [adjustAmount, setAdjustAmount] = useState("0")
  const [adjustReason, setAdjustReason] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [active, setActive] = useState<string | null>(null)
  const [activeStatus, setActiveStatus] = useState<string | null>(null)

  const load = useCallback(async () => {
    const res = await apiRequest<{ items: Run[] }>("/settlement-runs")
    setRuns(res.items || [])
    if (finance) {
      const ruleRes = await apiRequest<{ items: Rule[] }>("/pay-rules")
      setRules(ruleRes.items || [])
    }
  }, [finance])

  useEffect(() => {
    void load().catch((err) => setError(err instanceof ApiError ? err.detail : "Could not load settlements."))
  }, [load])

  async function saveRule() {
    setError(null)
    try {
      await apiRequest("/pay-rules", {
        method: "POST",
        body: {
          rule_type: ruleType,
          rate_minor: Number(rate),
          currency: "USD",
          effective_from: start,
          driver_license: driverLicense || null,
        },
      })
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not save pay rule.")
    }
  }

  async function preview() {
    setError(null)
    try {
      const res = await apiRequest<{ items: Line[] }>("/settlements/preview", {
        method: "POST",
        body: { period_start: start, period_end: end },
      })
      setActive(null)
      setActiveStatus(null)
      setLines(res.items || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Preview failed.")
    }
  }

  async function createRun() {
    setError(null)
    try {
      const res = await apiRequest<{ id: string; items: Line[] }>("/settlement-runs", {
        method: "POST",
        body: { period_start: start, period_end: end },
      })
      setActive(res.id)
      setActiveStatus("preview")
      setLines(res.items || [])
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not create settlement run.")
    }
  }

  async function openRun(id: string) {
    const res = await apiRequest<{ items: Line[]; status?: string }>(`/settlement-runs/${id}`)
    const run = runs.find((item) => item.id === id)
    setActive(id)
    setActiveStatus(res.status || run?.status || null)
    setLines(res.items || [])
  }

  async function adjust() {
    if (!active) return
    setError(null)
    try {
      const res = await apiRequest<{ items: Line[] }>(`/settlement-runs/${active}/lines/${adjustTrip}`, {
        method: "PATCH",
        body: { adjustment_minor: Number(adjustAmount), adjustment_reason: adjustReason },
      })
      setLines(res.items || [])
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Adjustment failed.")
    }
  }

  async function approve() {
    if (!active) return
    try {
      await apiRequest(`/settlement-runs/${active}/approve`, { method: "POST", body: {} })
      setActiveStatus("approved")
      await load()
      await openRun(active)
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Approval failed.")
    }
  }

  return (
    <div className="space-y-6 p-6 lg:p-8">
      <h1 className="text-3xl font-semibold">Driver settlements</h1>
      <p className="text-sm text-muted-foreground">Weekly pay runs from completed trips. Taxes and payouts stay outside this module.</p>
      {error && <p role="alert" className="text-sm">{error}</p>}
      {finance && (
        <div className="grid gap-2 md:grid-cols-4">
          <Input aria-label="Period start" type="date" value={start} onChange={(e) => setStart(e.target.value)} />
          <Input aria-label="Period end" type="date" value={end} onChange={(e) => setEnd(e.target.value)} />
          <select className="rounded-lg border border-input bg-background px-3 py-2" value={ruleType} onChange={(e) => setRuleType(e.target.value)}>
            <option value="per_trip">Per trip</option>
            <option value="per_mile">Per mile</option>
          </select>
          <Input value={rate} onChange={(e) => setRate(e.target.value)} placeholder="Rate in minor units" />
          <Input value={driverLicense} onChange={(e) => setDriverLicense(e.target.value)} placeholder="Driver license override (optional)" />
          <Button variant="secondary" onClick={() => void saveRule()}>Save pay rule</Button>
          <Button variant="secondary" onClick={() => void preview()}>Preview period</Button>
          <Button onClick={() => void createRun()}>Create settlement run</Button>
        </div>
      )}
      {finance && rules.length > 0 && (
        <ul className="space-y-1 text-sm text-muted-foreground">
          {rules.map((rule) => (
            <li key={rule.id}>
              {rule.rule_type} · {(rule.rate_minor / 100).toFixed(2)} · {rule.driver_license || "company default"} · from {rule.effective_from}
            </li>
          ))}
        </ul>
      )}
      <ul className="space-y-2">
        {runs.map((run) => (
          <li key={run.id}>
            <button type="button" className="text-left underline" onClick={() => void openRun(run.id)}>
              {run.period_start} to {run.period_end} · {run.status}
            </button>
          </li>
        ))}
      </ul>
      {lines.length > 0 && (
        <div className="space-y-2 rounded-2xl border border-border bg-card p-4">
          {lines.map((line) => (
            <p key={`${line.trip_id}-${line.driver_license}`} className="text-sm">
              Trip {line.trip_id} · {line.driver_license} · {((line.payable_minor ?? line.amount_minor) / 100).toFixed(2)}
              {line.rule_type ? ` · ${line.rule_type}` : ""}
              {line.miles != null ? ` · ${line.miles} mi` : ""}
              {line.flagged ? ` · flagged: ${line.flag_reason}` : ""}
            </p>
          ))}
          {finance && active && activeStatus === "preview" && (
            <div className="grid gap-2 md:grid-cols-4">
              <Input value={adjustTrip} onChange={(e) => setAdjustTrip(e.target.value)} placeholder="Trip ID to adjust" />
              <Input value={adjustAmount} onChange={(e) => setAdjustAmount(e.target.value)} placeholder="Adjustment minor units" />
              <Input value={adjustReason} onChange={(e) => setAdjustReason(e.target.value)} placeholder="Reason" />
              <Button variant="secondary" onClick={() => void adjust()}>Save adjustment</Button>
            </div>
          )}
          {finance && active && activeStatus === "preview" && <Button onClick={() => void approve()}>Approve run</Button>}
          {active && (
            <Button variant="secondary" onClick={() => void apiDownload(`/settlement-runs/${active}/csv`, `settlement-${active}.csv`)}>
              Download statement CSV
            </Button>
          )}
        </div>
      )}
    </div>
  )
}
