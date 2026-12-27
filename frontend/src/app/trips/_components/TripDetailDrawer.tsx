"use client"

import { useCallback, useEffect, useState } from "react"
import {
  RiFileListLine,
  RiLockLine,
  RiMoneyDollarCircleLine,
  RiRoadMapLine,
  RiTimeLine,
  RiUserLine,
} from "@remixicon/react"
import { Button } from "@/components/Button"
import { Skeleton } from "@/components/Skeleton"
import {
  Drawer,
  DrawerBody,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@/components/Drawer"
import { ApiError, apiRequest, apiUpload, extractItems } from "@/lib/api"
import { SectionIcon } from "./chrome"
import { StatusBadge } from "./StatusBadge"
import {
  formatDateTime,
  formatNumber,
  type AuditEntry,
  type ExpenseRow,
  type Trip,
} from "./types"

interface TripDetailDrawerProps {
  tripId: number | null
  role: string
  onClose: () => void
}

type SectionState<T> =
  | { kind: "idle" | "loading" }
  | { kind: "error"; message: string; forbidden: boolean }
  | { kind: "ready"; data: T }

const EXPENSE_ROLES = ["Admin", "Fleet Manager", "Financial Analyst"]

function errorState(err: unknown, fallback: string): Extract<SectionState<never>, { kind: "error" }> {
  if (err instanceof ApiError && err.status === 403) {
    return {
      kind: "error",
      forbidden: true,
      message: "Your role cannot view this section. Ask an administrator for access if you need it.",
    }
  }
  const message =
    err instanceof ApiError
      ? `${err.code ? `[${err.code}] ` : ""}${err.detail}`
      : fallback
  return { kind: "error", forbidden: false, message }
}

function SectionSkeleton() {
  return (
    <div className="space-y-2" aria-label="Loading section">
      <Skeleton className="h-4 w-2/3 motion-reduce:animate-none" />
      <Skeleton className="h-4 w-1/2 motion-reduce:animate-none" />
    </div>
  )
}

function SectionError({
  message,
  forbidden,
  onRetry,
}: {
  message: string
  forbidden: boolean
  onRetry: () => void
}) {
  return (
    <div
      role="alert"
      className="rounded-2xl border border-border bg-muted p-3 text-sm"
    >
      <p className="flex items-start gap-2 text-foreground">
        {forbidden && (
          <RiLockLine className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        )}
        <span>{message}</span>
      </p>
      {!forbidden && (
        <Button variant="secondary" onClick={onRetry} className="mt-2">
          Retry
        </Button>
      )}
    </div>
  )
}

export function TripDetailDrawer({ tripId, role, onClose }: TripDetailDrawerProps) {
  const [detail, setDetail] = useState<SectionState<Trip>>({ kind: "idle" })
  const [expenses, setExpenses] = useState<SectionState<ExpenseRow[]>>({ kind: "idle" })
  const [audit, setAudit] = useState<SectionState<AuditEntry[]>>({ kind: "idle" })

  const loadDetail = useCallback(() => {
    if (tripId === null) return
    setDetail({ kind: "loading" })
    apiRequest<Trip>(`/trips/${tripId}`)
      .then((data) => setDetail({ kind: "ready", data }))
      .catch((err) =>
        setDetail(errorState(err, "Trip details failed to load. Check your connection, then retry.")),
      )
  }, [tripId])

  const loadExpenses = useCallback(() => {
    if (tripId === null) return
    if (!EXPENSE_ROLES.includes(role)) {
      setExpenses({
        kind: "error",
        forbidden: true,
        message: "Your role cannot view expenses. Ask an administrator for access if you need it.",
      })
      return
    }
    setExpenses({ kind: "loading" })
    apiRequest<unknown>(`/expenses?trip_id=${tripId}`)
      .then((data) => setExpenses({ kind: "ready", data: extractItems<ExpenseRow>(data) }))
      .catch((err) =>
        setExpenses(errorState(err, "Expenses failed to load. Check your connection, then retry.")),
      )
  }, [tripId, role])

  const loadAudit = useCallback(() => {
    if (tripId === null) return
    if (role !== "Admin") {
      setAudit({
        kind: "error",
        forbidden: true,
        message: "The audit log is limited to administrators. The trip lifecycle below covers the key events.",
      })
      return
    }
    setAudit({ kind: "loading" })
    apiRequest<unknown>(`/audit?entity=trips&entity_id=${tripId}&limit=50`)
      .then((data) => setAudit({ kind: "ready", data: extractItems<AuditEntry>(data) }))
      .catch((err) =>
        setAudit(errorState(err, "Audit entries failed to load. Check your connection, then retry.")),
      )
  }, [tripId, role])

  useEffect(() => {
    if (tripId === null) {
      setDetail({ kind: "idle" })
      setExpenses({ kind: "idle" })
      setAudit({ kind: "idle" })
      return
    }
    loadDetail()
    loadExpenses()
    loadAudit()
  }, [tripId, loadDetail, loadExpenses, loadAudit])

  const trip = detail.kind === "ready" ? detail.data : null
  const lifecycle: { label: string; at: string | null | undefined }[] = trip
    ? [
        { label: "Trip created", at: trip.created_at },
        { label: "Last update", at: trip.updated_at },
        ...(trip.completed_at ? [{ label: "Trip completed", at: trip.completed_at }] : []),
      ]
    : []

  return (
    <Drawer open={tripId !== null} onOpenChange={(open) => !open && onClose()}>
      <DrawerContent aria-label={tripId !== null ? `Details for trip ${tripId}` : "Trip details"}>
        <DrawerHeader>
          <DrawerTitle>
            {tripId !== null ? `Trip #${tripId}` : "Trip details"}
          </DrawerTitle>
          <DrawerDescription>
            {trip
              ? `${trip.source_name} to ${trip.destination_name}`
              : "Loading trip details."}
          </DrawerDescription>
        </DrawerHeader>
        <DrawerBody>
          {detail.kind === "loading" && <SectionSkeleton />}
          {detail.kind === "error" && (
            <SectionError
              message={detail.message}
              forbidden={detail.forbidden}
              onRetry={loadDetail}
            />
          )}
          {trip && (
            <div className="space-y-6">
              <div className="flex items-center gap-2">
                <StatusBadge status={trip.status} />
                <span className="text-sm tabular-nums text-muted-foreground">
                  {role !== "Driver" ? `$${formatNumber(trip.revenue)} · ` : ""}{formatNumber(trip.planned_distance)} km planned
                </span>
              </div>

              <section aria-label="Assignment">
                <h3 className="flex items-center gap-2 text-sm font-semibold text-foreground">
                  <SectionIcon icon={RiUserLine} />
                  Assignment
                </h3>
                <dl className="mt-2 grid grid-cols-1 gap-2 text-sm sm:grid-cols-2">
                  <div className="rounded-2xl border border-border bg-muted px-3 py-2">
                    <dt className="text-xs text-muted-foreground">Vehicle</dt>
                    <dd className="font-serif text-foreground">
                      {trip.vehicle_reg}
                    </dd>
                  </div>
                  <div className="rounded-2xl border border-border bg-muted px-3 py-2">
                    <dt className="text-xs text-muted-foreground">Driver</dt>
                    <dd className="font-mono tabular-nums text-foreground">
                      {trip.driver_license}
                    </dd>
                  </div>
                  <div className="rounded-2xl border border-border bg-muted px-3 py-2">
                    <dt className="text-xs text-muted-foreground">Cargo</dt>
                    <dd className="tabular-nums text-foreground">
                      {formatNumber(trip.cargo_weight)} kg
                    </dd>
                  </div>
                  {role !== "Driver" && (
                    <div className="rounded-2xl border border-border bg-muted px-3 py-2">
                      <dt className="text-xs text-muted-foreground">Revenue</dt>
                      <dd className="tabular-nums text-foreground">
                        ${formatNumber(trip.revenue)}
                      </dd>
                    </div>
                  )}
                </dl>
              </section>

              <section aria-label="Odometer chain">
                <h3 className="flex items-center gap-2 text-sm font-semibold text-foreground">
                  <SectionIcon icon={RiRoadMapLine} />
                  Odometer chain
                </h3>
                {trip.start_odometer === null || trip.start_odometer === undefined ? (
                  <p className="mt-2 text-sm text-muted-foreground">
                    {trip.status === "Draft"
                      ? "The start reading is recorded when the trip is dispatched."
                      : "No start reading recorded yet."}
                  </p>
                ) : (
                  <ol className="mt-2 space-y-2 text-sm">
                    <li className="flex items-center justify-between gap-2 rounded-2xl border border-border bg-muted px-3 py-2">
                      <span className="text-muted-foreground">Start</span>
                      <span className="font-mono tabular-nums text-foreground">
                        {formatNumber(trip.start_odometer)}
                      </span>
                    </li>
                    <li className="flex items-center justify-between gap-2 rounded-2xl border border-border bg-muted px-3 py-2">
                      <span className="text-muted-foreground">Final</span>
                      <span className="font-mono tabular-nums text-foreground">
                        {trip.final_odometer ?? "Pending"}
                      </span>
                    </li>
                    {trip.final_odometer !== null && trip.final_odometer !== undefined && (
                      <li className="flex items-center justify-between gap-2 rounded-2xl border border-border bg-card px-3 py-2">
                        <span className="text-muted-foreground">Distance travelled</span>
                        <span className="font-mono tabular-nums text-foreground">
                          {formatNumber(trip.final_odometer - trip.start_odometer)} km
                        </span>
                      </li>
                    )}
                  </ol>
                )}
              </section>

              <section aria-label="Expenses">
                <h3 className="flex items-center gap-2 text-sm font-semibold text-foreground">
                  <SectionIcon icon={RiMoneyDollarCircleLine} />
                  Expenses
                </h3>
                <div className="mt-2">
                  {expenses.kind === "loading" && <SectionSkeleton />}
                  {expenses.kind === "error" && (
                    <SectionError
                      message={expenses.message}
                      forbidden={expenses.forbidden}
                      onRetry={loadExpenses}
                    />
                  )}
                  {expenses.kind === "ready" &&
                    (expenses.data.length === 0 ? (
                      <p className="text-sm text-muted-foreground">
                        No expenses logged for this trip yet. Fuel logged at
                        completion appears here.
                      </p>
                    ) : (
                      <ul className="space-y-2">
                        {expenses.data.map((expense) => (
                          <li
                            key={expense.id}
                            className="flex items-center justify-between gap-2 rounded-2xl border border-border bg-muted px-3 py-2 text-sm"
                          >
                            <span>
                              <span className="font-medium text-foreground">
                                {expense.type}
                              </span>{" "}
                              <span className="text-muted-foreground">
                                · {expense.date}
                                {expense.liters !== null && expense.liters !== undefined &&
                                  ` · ${formatNumber(expense.liters)} L`}
                              </span>
                            </span>
                            <span className="font-mono tabular-nums text-foreground">
                              ${(expense.amount ?? expense.cost).toLocaleString()}
                            </span>
                          </li>
                        ))}
                      </ul>
                    ))}
                </div>
              </section>

              <TripStops tripId={trip.id} origin={trip.source_name} destination={trip.destination_name} status={trip.status} role={role} />

              {(role === "Admin" || role === "Fleet Manager" || role === "Financial Analyst") && (
                <TripCustomerShare tripId={trip.id} status={trip.status} role={role} />
              )}

              <TripPaperwork tripId={trip.id} role={role} />

              <section aria-label="Timeline">
                <h3 className="flex items-center gap-2 text-sm font-semibold text-foreground">
                  <SectionIcon icon={audit.kind === "ready" ? RiFileListLine : RiTimeLine} />
                  Timeline
                </h3>
                <div className="mt-2">
                  {audit.kind === "loading" && <SectionSkeleton />}
                  {audit.kind === "error" && !audit.forbidden && (
                    <SectionError
                      message={audit.message}
                      forbidden={false}
                      onRetry={loadAudit}
                    />
                  )}
                  {(audit.kind === "ready" || (audit.kind === "error" && audit.forbidden)) && (
                    <div className="space-y-3">
                      {audit.kind === "error" && (
                        <p className="flex items-start gap-2 rounded-2xl bg-muted p-3 text-sm text-muted-foreground">
                          <RiLockLine className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                          <span>{audit.message}</span>
                        </p>
                      )}
                      {audit.kind === "ready" && audit.data.length > 0 && (
                        <ol className="space-y-2">
                          {audit.data.map((entry) => (
                            <li
                              key={entry.id}
                              className="rounded-2xl border border-border bg-muted px-3 py-2 text-sm"
                            >
                              <p className="font-medium text-foreground">
                                {entry.action}
                              </p>
                              <p className="text-xs text-muted-foreground">
                                {entry.actor_email || entry.actor || "System"} ·{" "}
                                <time dateTime={entry.at}>{formatDateTime(entry.at)}</time>
                              </p>
                            </li>
                          ))}
                        </ol>
                      )}
                      <ol className="space-y-2" aria-label="Trip lifecycle">
                        {lifecycle.map((item) => (
                          <li
                            key={item.label}
                            className="flex items-center justify-between gap-2 rounded-2xl bg-muted px-3 py-2 text-sm"
                          >
                            <span className="text-foreground">{item.label}</span>
                            <span className="text-xs tabular-nums text-muted-foreground">
                              {item.at ? (
                                <time dateTime={item.at}>{formatDateTime(item.at)}</time>
                              ) : (
                                "—"
                              )}
                            </span>
                          </li>
                        ))}
                      </ol>
                    </div>
                  )}
                </div>
              </section>
            </div>
          )}
        </DrawerBody>
      </DrawerContent>
    </Drawer>
  )
}

function TripPaperwork({ tripId, role }: { tripId: number; role: string }) {
  const [docs, setDocs] = useState<{ id: string; doc_type: string; review_status: string; review_notes?: string; original_filename: string }[]>([])
  const [invoiceId, setInvoiceId] = useState<string | null>(null)
  const [message, setMessage] = useState<string | null>(null)

  useEffect(() => {
    void apiRequest<{ items: { id: string; doc_type: string; review_status: string; review_notes?: string; original_filename: string }[] }>(`/documents?trip_id=${tripId}`)
      .then((res) => setDocs(res.items || []))
      .catch(() => setDocs([]))
    if (role === "Admin" || role === "Financial Analyst" || role === "Fleet Manager") {
      void apiRequest<{ items: { id: string; trip_id: number }[] }>("/invoices")
        .then((res) => setInvoiceId(res.items.find((item) => item.trip_id === tripId)?.id || null))
        .catch(() => setInvoiceId(null))
    }
  }, [tripId, role])

  async function upload(docType: "bol" | "pod", file: File | undefined) {
    if (!file) return
    const data = new FormData()
    data.set("doc_type", docType)
    data.set("trip_id", String(tripId))
    data.set("file", file)
    try {
      await apiUpload("/documents", data, `${docType}-${tripId}-${file.name}`)
      const res = await apiRequest<{ items: typeof docs }>(`/documents?trip_id=${tripId}`)
      setDocs(res.items || [])
      setMessage(`${docType.toUpperCase()} uploaded. Dispatch will review it before billing.`)
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Upload failed.")
    }
  }

  return (
    <section aria-label="Paperwork">
      <h3 className="text-sm font-semibold text-foreground">BOL and POD</h3>
      <p className="mt-1 text-xs text-muted-foreground">Assigned drivers can upload delivery paperwork from this trip.</p>
      {message && <p className="mt-2 text-xs text-muted-foreground">{message}</p>}
      <ul className="mt-2 space-y-1 text-sm">
        {docs.map((doc) => (
          <li key={doc.id}>
            {doc.doc_type.toUpperCase()} · {doc.original_filename} · {doc.review_status}
            {doc.review_status === "rejected" && doc.review_notes ? ` · ${doc.review_notes}` : ""}
          </li>
        ))}
      </ul>
      {(role === "Driver" || role === "Admin" || role === "Fleet Manager") && (
        <div className="mt-3 grid gap-2 sm:grid-cols-2">
          <label className="text-xs">
            Upload BOL
            <input aria-label="Upload BOL" className="mt-1 block w-full text-xs" type="file" accept=".pdf,image/jpeg,image/png" onChange={(e) => void upload("bol", e.target.files?.[0])} />
          </label>
          <label className="text-xs">
            Upload POD
            <input aria-label="Upload POD" className="mt-1 block w-full text-xs" type="file" accept=".pdf,image/jpeg,image/png" onChange={(e) => void upload("pod", e.target.files?.[0])} />
          </label>
        </div>
      )}
      {(role === "Admin" || role === "Financial Analyst" || role === "Fleet Manager") && (
        <p className="mt-3 text-xs">
          {invoiceId ? <a className="underline" href="/invoices">Open invoice {invoiceId.slice(0, 8)}</a> : "Create a billing draft from Invoices after the trip is completed and the POD is accepted."}
        </p>
      )}
    </section>
  )
}

function TripStops({ tripId, origin, destination, status, role }: { tripId: number; origin: string; destination: string; status: string; role: string }) {
  const [items, setItems] = useState<{ stop_name: string; event_type: string; event_time: string }[]>([])
  const [detention, setDetention] = useState<{ dwell_minutes: number; billable_minutes: number; amount_minor: number; approved: boolean } | null>(null)
  const [reason, setReason] = useState("")
  const [correctedAt, setCorrectedAt] = useState("")
  const [message, setMessage] = useState<string | null>(null)
  const canWrite = role === "Driver" || role === "Admin" || role === "Fleet Manager"
  const active = status === "Dispatched" || status === "Completed"

  const load = () => {
    void apiRequest<{ items: { stop_name: string; event_type: string; event_time: string }[]; detention: { dwell_minutes: number; billable_minutes: number; amount_minor: number; approved: boolean } }>(`/trips/${tripId}/stops`)
      .then((res) => {
        setItems(res.items || [])
        setDetention(res.detention)
      })
      .catch(() => setItems([]))
  }

  useEffect(() => { load() }, [tripId])

  async function record(stop_name: string, event_type: "arrival" | "departure") {
    setMessage(null)
    try {
      const eventTime = role !== "Driver" && correctedAt ? new Date(correctedAt).toISOString() : undefined
      await apiRequest(`/trips/${tripId}/stops`, {
        method: "POST",
        body: { stop_name, event_type, reason: role === "Driver" ? "" : reason, event_time: eventTime },
      })
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not record the stop event.")
    }
  }

  return (
    <section aria-label="Stop events">
      <h3 className="text-sm font-semibold text-foreground">Stop check-in</h3>
      <p className="mt-1 text-xs text-muted-foreground">Arrival and departure at {origin} and {destination} drive dwell and detention.</p>
      {message && <p role="alert" className="mt-2 text-xs">{message}</p>}
      <ul className="mt-2 space-y-1 text-xs text-muted-foreground">
        {items.map((item) => (
          <li key={`${item.stop_name}-${item.event_type}`}>{item.stop_name} · {item.event_type} · {item.event_time}</li>
        ))}
      </ul>
      {detention && (
        <p className="mt-2 text-xs">Dwell {detention.dwell_minutes} min · billable {detention.billable_minutes} min · {(detention.amount_minor / 100).toFixed(2)} {detention.approved ? "approved" : "pending finance"}</p>
      )}
      {canWrite && active && (
        <div className="mt-3 space-y-2">
          {role !== "Driver" && (
            <>
              <input aria-label="Stop correction reason" className="w-full rounded-lg border border-input px-3 py-2 text-sm" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Reason only if correcting a recorded stop" />
              <input aria-label="Corrected stop time" className="w-full rounded-lg border border-input px-3 py-2 text-sm" type="datetime-local" value={correctedAt} onChange={(e) => setCorrectedAt(e.target.value)} />
            </>
          )}
          <div className="grid gap-2 sm:grid-cols-2">
            <Button className="min-h-11 w-full" type="button" variant="secondary" onClick={() => void record(origin, "arrival")}>Arrive origin</Button>
            <Button className="min-h-11 w-full" type="button" variant="secondary" onClick={() => void record(origin, "departure")}>Depart origin</Button>
            <Button className="min-h-11 w-full" type="button" variant="secondary" onClick={() => void record(destination, "arrival")}>Arrive destination</Button>
            <Button className="min-h-11 w-full" type="button" variant="secondary" onClick={() => void record(destination, "departure")}>Depart destination</Button>
          </div>
        </div>
      )}
    </section>
  )
}

function TripCustomerShare({ tripId, status, role }: { tripId: number; status: string; role: string }) {
  const [links, setLinks] = useState<{ id: string; status: string; expires_at: string; created_by: string }[]>([])
  const [createdUrl, setCreatedUrl] = useState<string | null>(null)
  const [draft, setDraft] = useState<{ body: string; stale: boolean; unavailable_reason: string } | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const canWrite = role === "Admin" || role === "Fleet Manager"
  const trackable = status === "Dispatched" || status === "Completed"

  const load = () => {
    void apiRequest<{ items: { id: string; status: string; expires_at: string; created_by: string }[] }>(`/trips/${tripId}/tracking-links`)
      .then((res) => setLinks(res.items || []))
      .catch(() => setLinks([]))
    void apiRequest<{ body: string; stale: boolean; unavailable_reason: string }>(`/trips/${tripId}/broker-draft`)
      .then(setDraft)
      .catch(() => setDraft(null))
  }

  useEffect(() => { load() }, [tripId])

  async function createLink() {
    setMessage(null)
    try {
      const res = await apiRequest<{ token: string; path: string }>(`/trips/${tripId}/tracking-links`, { method: "POST", body: { expires_in_hours: 72 } })
      const url = `${window.location.origin}${res.path}`
      setCreatedUrl(url)
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not create a tracking link.")
    }
  }

  async function expireOrRevoke(id: string, action: "expire" | "revoke") {
    setMessage(null)
    try {
      await apiRequest(`/trips/${tripId}/tracking-links/${id}/${action}`, { method: "POST", body: {} })
      load()
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not update the tracking link.")
    }
  }

  async function generateDraft() {
    setMessage(null)
    try {
      const res = await apiRequest<{ body: string; stale: boolean; unavailable_reason: string }>(`/trips/${tripId}/broker-draft`, { method: "POST", body: {} })
      setDraft(res)
    } catch (err) {
      setMessage(err instanceof ApiError ? err.detail : "Could not draft the broker update.")
    }
  }

  return (
    <section aria-label="Customer tracking" className="space-y-3">
      <h3 className="text-sm font-semibold text-foreground">Customer tracking and broker draft</h3>
      <p className="text-xs text-muted-foreground">Public links show load reference, stage, and the latest allowed position. Driver identity, rates, and documents stay private.</p>
      {message && <p role="alert" className="text-xs">{message}</p>}
      {canWrite && trackable && <Button type="button" variant="secondary" onClick={() => void createLink()}>Create tracking link</Button>}
      {createdUrl && (
        <p className="break-all text-xs">Share once: <a className="underline" href={createdUrl}>{createdUrl}</a></p>
      )}
      <ul className="space-y-1 text-xs text-muted-foreground">
        {links.map((link) => (
          <li key={link.id} className="flex flex-wrap items-center gap-2">
            <span>{link.status} · expires {link.expires_at} · {link.created_by}</span>
            {canWrite && link.status === "active" && (
              <>
                <Button type="button" variant="secondary" onClick={() => void expireOrRevoke(link.id, "expire")}>Expire</Button>
                <Button type="button" variant="secondary" onClick={() => void expireOrRevoke(link.id, "revoke")}>Revoke</Button>
              </>
            )}
          </li>
        ))}
      </ul>
      {canWrite && <Button type="button" variant="secondary" onClick={() => void generateDraft()}>Draft broker update</Button>}
      {draft && (
        <div className="space-y-2">
          {draft.stale && <p className="text-xs">Position data is stale.</p>}
          {draft.unavailable_reason && <p className="text-xs">{draft.unavailable_reason}</p>}
          <textarea aria-label="Broker status draft" className="min-h-28 w-full rounded-lg border border-input px-3 py-2 text-sm" readOnly value={draft.body} />
          <Button type="button" variant="secondary" onClick={() => void navigator.clipboard.writeText(draft.body)}>Copy draft</Button>
        </div>
      )}
    </section>
  )
}
