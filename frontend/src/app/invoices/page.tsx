"use client"

import { useCallback, useEffect, useMemo, useState } from "react"
import { Button } from "@/components/Button"
import { Pagination } from "@/components/Pagination"
import { Input } from "@/components/Input"
import { ApiError, apiDownload, apiRequest } from "@/lib/api"
import { useProfile } from "@/lib/ProfileContext"

type Line = {
  id: string
  description: string
  quantity: number
  unit_amount_minor: number
  amount_minor: number
}

type Invoice = {
  id: string
  trip_id: number
  status: string
  display_status?: string
  invoice_number: string | null
  currency: string
  terms: string
  total_minor: number
  paid_minor: number
  balance_minor: number
  aging_days?: number | null
  lines?: Line[]
}

const FILTERS = ["all", "draft", "issued", "partial", "paid", "void"] as const

function money(minor: number, currency: string) {
  return `${(minor / 100).toFixed(2)} ${currency}`
}

export default function InvoicesPage() {
  const { currentProfile } = useProfile()
  const role = currentProfile?.role || ""
  const allowed = role === "Admin" || role === "Financial Analyst" || role === "Fleet Manager"
  const canEdit = role === "Admin" || role === "Financial Analyst"
  const [items, setItems] = useState<Invoice[]>([])
  const [selected, setSelected] = useState<Invoice | null>(null)
  const [tripId, setTripId] = useState("")
  const [amount, setAmount] = useState("")
  const [reference, setReference] = useState("")
  const [paidOn, setPaidOn] = useState(() => new Date().toISOString().slice(0, 10))
  const [terms, setTerms] = useState("Net 30")
  const [filter, setFilter] = useState<(typeof FILTERS)[number]>("all")
  const [invoicePage, setInvoicePage] = useState(1)
  const [error, setError] = useState<string | null>(null)
  const [detention, setDetention] = useState<{
    dwell_minutes: number
    free_minutes: number
    billable_minutes: number
    amount_minor: number
    approved: boolean
    source_events?: { stop_name: string; event_type: string; event_time: string }[]
  } | null>(null)

  const load = useCallback(async () => {
    const res = await apiRequest<{ items: Invoice[] }>("/invoices")
    setItems(res.items || [])
  }, [])

  useEffect(() => {
    const invoicePageSize = 8
  const safeInvoicePage = Math.min(invoicePage, Math.max(1, Math.ceil(visible.length / invoicePageSize)))
  const invoicePageStart = (safeInvoicePage - 1) * invoicePageSize

  if (!allowed) return
    void load().catch((err) => setError(err instanceof ApiError ? err.detail : "Could not load invoices."))
  }, [allowed, load])

  const visible = useMemo(() => {
    return items.filter((inv) => filter === "all" || (inv.display_status || inv.status) === filter)
  }, [items, filter])

  async function openInvoice(id: string) {
    const rec = await apiRequest<Invoice>(`/invoices/${id}`)
    setSelected(rec)
    setTerms(rec.terms)
    try {
      const stops = await apiRequest<{ detention: typeof detention }>(`/trips/${rec.trip_id}/stops`)
      setDetention(stops.detention)
    } catch {
      setDetention(null)
    }
  }

  async function createDraft() {
    setError(null)
    try {
      const rec = await apiRequest<Invoice>(`/trips/${tripId}/invoice`, { method: "POST", body: {} })
      await load()
      await openInvoice(rec.id)
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not create invoice.")
    }
  }

  async function saveDraft() {
    if (!selected) return
    setError(null)
    try {
      const rec = await apiRequest<Invoice>(`/invoices/${selected.id}`, {
        method: "PATCH",
        body: { terms, lines: selected.lines || [] },
      })
      setSelected(rec)
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not save draft.")
    }
  }

  async function issue(id: string) {
    setError(null)
    try {
      const rec = await apiRequest<Invoice>(`/invoices/${id}/issue`, { method: "POST", body: {} })
      setSelected(rec)
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not issue invoice.")
    }
  }

  async function pay(id: string) {
    setError(null)
    try {
      const rec = await apiRequest<Invoice>(`/invoices/${id}/record-payment`, {
        method: "POST",
        body: { amount_minor: Number(amount), reference, paid_on: paidOn },
      })
      setSelected(rec)
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not record payment.")
    }
  }

  async function voidInvoice(id: string) {
    setError(null)
    try {
      const rec = await apiRequest<Invoice>(`/invoices/${id}/void`, { method: "POST", body: {} })
      setSelected(rec)
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not void invoice.")
    }
  }

  const invoicePageSize = 8
  const safeInvoicePage = Math.min(invoicePage, Math.max(1, Math.ceil(visible.length / invoicePageSize)))
  const invoicePageStart = (safeInvoicePage - 1) * invoicePageSize

  if (!allowed) return <div className="p-8">Invoices are limited to finance and dispatch roles.</div>

  return (
    <div className="space-y-6 p-6 lg:p-8">
      <div>
        <h1 className="text-3xl font-semibold">Invoices</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Draft, issue, download the packet, and record received payments. Overdue balances stay visible until paid.
        </p>
      </div>
      {error && <p role="alert" className="text-sm">{error}</p>}
      <div className="flex flex-wrap gap-2">
        {FILTERS.map((item) => (
          <Button key={item} variant={filter === item ? "default" : "secondary"} onClick={() => { setFilter(item); setInvoicePage(1) }}>
            {item}
          </Button>
        ))}
      </div>
      {canEdit && (
        <div className="flex flex-wrap gap-2">
          <Input aria-label="Completed trip ID" value={tripId} onChange={(e) => setTripId(e.target.value)} placeholder="Completed trip ID" />
          <Button onClick={() => void createDraft()}>Create draft</Button>
        </div>
      )}
      <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <div className="min-w-0">
        <ul className="space-y-2">
          {visible.slice(invoicePageStart, invoicePageStart + invoicePageSize).map((inv) => (
            <li key={inv.id}>
              <button type="button" onClick={() => void openInvoice(inv.id)} className="w-full rounded-xl border border-border bg-card px-3 py-2 text-left hover:bg-muted">
                <p className="font-medium">Trip {inv.trip_id} · {inv.display_status || inv.status} · {inv.invoice_number || "unnumbered"}</p>
                <p className="text-sm text-muted-foreground">
                  Total {money(inv.total_minor, inv.currency)} · balance {money(inv.balance_minor, inv.currency)} · {inv.terms}
                  {inv.aging_days != null ? ` · ${inv.aging_days} days` : ""}
                </p>
              </button>
            </li>
          ))}
        </ul>
        <Pagination page={safeInvoicePage} pageSize={invoicePageSize} total={visible.length} onPageChange={setInvoicePage} />
        </div>
        {selected && (
          <section className="space-y-3 rounded-2xl border border-border bg-card p-4">
            <h2 className="text-lg font-semibold">{selected.invoice_number || "Draft invoice"}</h2>
            <p className="text-sm text-muted-foreground">Trip {selected.trip_id} · {selected.display_status || selected.status}</p>
            <ul className="space-y-2 text-sm">
              {(selected.lines || []).map((line, index) => (
                <li key={line.id || index} className="space-y-2">
                  {canEdit && selected.status === "draft" ? (
                    <div className="grid gap-2 md:grid-cols-2">
                      <Input
                        aria-label={`Line ${index + 1} description`}
                        value={line.description}
                        onChange={(e) => {
                          const lines = [...(selected.lines || [])]
                          lines[index] = { ...line, description: e.target.value }
                          setSelected({ ...selected, lines })
                        }}
                      />
                      <Input
                        aria-label={`Line ${index + 1} amount minor units`}
                        value={String(line.unit_amount_minor)}
                        onChange={(e) => {
                          const unit = Number(e.target.value) || 0
                          const lines = [...(selected.lines || [])]
                          lines[index] = { ...line, unit_amount_minor: unit, amount_minor: Math.round(line.quantity * unit) }
                          setSelected({ ...selected, lines })
                        }}
                      />
                    </div>
                  ) : (
                    <div className="flex justify-between gap-2">
                      <span>{line.description}</span>
                      <span>{money(line.amount_minor, selected.currency)}</span>
                    </div>
                  )}
                </li>
              ))}
            </ul>
            {canEdit && selected.status === "draft" && (
              <div className="space-y-2">
                <Input aria-label="Invoice terms" value={terms} onChange={(e) => setTerms(e.target.value)} placeholder="Terms" />
                <Button variant="secondary" onClick={() => void saveDraft()}>Save draft</Button>
              </div>
            )}
            {detention && (
              <div className="space-y-1 rounded-xl bg-muted p-3 text-sm" aria-label="Detention review">
                <p>Dwell {detention.dwell_minutes} min · free {detention.free_minutes} min · billable {detention.billable_minutes} min</p>
                <p>Suggested amount {(detention.amount_minor / 100).toFixed(2)} {selected.currency} · {detention.approved ? "approved" : "pending approval"}</p>
                <ul className="text-xs text-muted-foreground">
                  {(detention.source_events || []).map((event) => (
                    <li key={`${event.stop_name}-${event.event_type}`}>{event.stop_name} · {event.event_type} · {event.event_time}</li>
                  ))}
                </ul>
              </div>
            )}
            <div className="flex flex-wrap gap-2">
              {canEdit && selected.status === "draft" && (
                <Button variant="secondary" onClick={() => void apiRequest<Invoice>(`/invoices/${selected.id}/detention`, { method: "POST" }).then((inv) => { setSelected(inv); return openInvoice(inv.id) }).then(() => load()).catch((err) => setError(err instanceof ApiError ? err.detail : "Detention could not be approved."))}>
                  Approve detention line
                </Button>
              )}
              {canEdit && selected.status === "draft" && <Button onClick={() => void issue(selected.id)}>Issue</Button>}
              {(selected.status === "issued" || selected.status === "paid") && (
                <Button variant="secondary" onClick={() => void apiDownload(`/invoices/${selected.id}/pdf`, `${selected.invoice_number || "invoice"}.pdf`)}>
                  Download PDF packet
                </Button>
              )}
              {canEdit && selected.status !== "paid" && selected.status !== "void" && (
                <Button variant="secondary" onClick={() => void voidInvoice(selected.id)}>Void</Button>
              )}
            </div>
            {canEdit && selected.status === "issued" && (
              <div className="grid gap-2 md:grid-cols-3">
                <Input aria-label="Payment minor units" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="Payment minor units" />
                <Input aria-label="Check or ACH reference" value={reference} onChange={(e) => setReference(e.target.value)} placeholder="Check or ACH reference" />
                <Input aria-label="Payment date" type="date" value={paidOn} onChange={(e) => setPaidOn(e.target.value)} />
                <Button onClick={() => void pay(selected.id)}>Record payment</Button>
              </div>
            )}
          </section>
        )}
      </div>
    </div>
  )
}
