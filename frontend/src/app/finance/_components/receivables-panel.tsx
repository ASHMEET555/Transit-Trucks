"use client"

import { useEffect, useState } from "react"
import { Button } from "@/components/Button"
import { Input } from "@/components/Input"
import { ApiError, apiDownload, apiRequest } from "@/lib/api"
import { useProfile } from "@/lib/ProfileContext"

type Receivable = {
  invoice_id: string
  invoice_number: string
  trip_id: number
  display_status: string
  currency: string
  balance_minor: number
  paid_minor: number
  total_minor: number
  bucket: string
  aging_days: number
}

type Missing = {
  payment_id: string
  invoice_id: string
  invoice_number: string
  amount_minor: number
  paid_on: string
}

export function ReceivablesPanel() {
  const { currentProfile } = useProfile()
  const role = currentProfile?.role || ""
  const allowed = role === "Admin" || role === "Financial Analyst"
  const [from, setFrom] = useState("")
  const [to, setTo] = useState("")
  const [status, setStatus] = useState("issued")
  const [outstanding, setOutstanding] = useState(0)
  const [aging, setAging] = useState<Record<string, number>>({})
  const [items, setItems] = useState<Receivable[]>([])
  const [overdue, setOverdue] = useState<Receivable[]>([])
  const [missing, setMissing] = useState<Missing[]>([])
  const [error, setError] = useState<string | null>(null)

  const load = () => {
    void apiRequest<{ outstanding_minor: number; aging: Record<string, number>; items: Receivable[]; overdue: Receivable[]; missing_references: Missing[] }>("/finance/receivables")
      .then((res) => {
        setOutstanding(res.outstanding_minor || 0)
        setAging(res.aging || {})
        setItems(res.items || [])
        setOverdue(res.overdue || [])
        setMissing(res.missing_references || [])
      })
      .catch((err) => setError(err instanceof ApiError ? err.detail : "Could not load receivables."))
  }

  useEffect(() => {
    if (allowed) load()
  }, [allowed])

  if (!allowed) return null

  const query = `${from ? `from=${from}&` : ""}${to ? `to=${to}&` : ""}status=${encodeURIComponent(status)}`

  return (
    <section aria-label="Receivables and exports" className="space-y-4 rounded-2xl border border-border bg-card p-5">
      <div>
        <h2 className="text-xl font-semibold">Receivables and exports</h2>
        <p className="mt-1 text-sm text-muted-foreground">Outstanding balances include partial payments. Exports use persisted invoice, payment, and settlement records.</p>
      </div>
      {error && <p role="alert" className="text-sm">{error}</p>}
      <p>Outstanding {(outstanding / 100).toFixed(2)} USD</p>
      <ul className="grid gap-2 text-sm md:grid-cols-5">
        {Object.entries(aging).map(([bucket, amount]) => (
          <li key={bucket} className="rounded-xl bg-muted px-3 py-2">{bucket.replaceAll("_", " ")} · {(amount / 100).toFixed(2)}</li>
        ))}
      </ul>
      <div className="grid gap-2 md:grid-cols-4">
        <Input aria-label="Export from date" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
        <Input aria-label="Export to date" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        <Input aria-label="Invoice export status" value={status} onChange={(e) => setStatus(e.target.value)} />
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="secondary" onClick={() => void apiDownload(`/finance/exports/invoices.csv?${query}`, "invoices.csv")}>Export invoices</Button>
          <Button type="button" variant="secondary" onClick={() => void apiDownload(`/finance/exports/payments.csv?${query}`, "payments.csv")}>Export payments</Button>
          <Button type="button" variant="secondary" onClick={() => void apiDownload(`/finance/exports/settlements.csv?${query}`, "settlements.csv")}>Export settlements</Button>
        </div>
      </div>
      <div>
        <h3 className="font-medium">Open invoices</h3>
        <ul className="mt-2 space-y-1 text-sm">
          {items.map((item) => (
            <li key={item.invoice_id}>{item.invoice_number || item.invoice_id} · trip {item.trip_id} · {item.display_status} · balance {(item.balance_minor / 100).toFixed(2)} {item.currency} · paid {(item.paid_minor / 100).toFixed(2)}</li>
          ))}
        </ul>
      </div>
      <div>
        <h3 className="font-medium">Overdue invoices</h3>
        {overdue.length === 0 ? <p className="text-sm text-muted-foreground">No overdue invoices.</p> : (
          <ul className="mt-2 space-y-1 text-sm">{overdue.map((item) => <li key={item.invoice_id}>{item.invoice_number || item.invoice_id} · {item.aging_days} days</li>)}</ul>
        )}
      </div>
      <div>
        <h3 className="font-medium">Missing payment references</h3>
        {missing.length === 0 ? <p className="text-sm text-muted-foreground">Every recorded payment has a reference.</p> : (
          <ul className="mt-2 space-y-1 text-sm">{missing.map((item) => <li key={item.payment_id}>{item.invoice_number || item.invoice_id} · {(item.amount_minor / 100).toFixed(2)} on {item.paid_on}</li>)}</ul>
        )}
      </div>
    </section>
  )
}
