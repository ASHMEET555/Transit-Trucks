"use client"

import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from "react"
import { Button } from "@/components/Button"
import { Input } from "@/components/Input"
import { ApiError, apiBlobUrl, apiRequest, apiUpload, documentDownloadUrl, fetchAllItems } from "@/lib/api"
import { useProfile } from "@/lib/ProfileContext"

type Field = { value?: string; page?: number; snippet?: string }
type Doc = {
  id: string
  trip_id: number | null
  doc_type: string
  original_filename: string
  job_state: string
  review_status: string
  review_notes: string
  extraction_error: string
  extracted_fields: Record<string, Field>
  reviewed_fields: Record<string, Field>
}

const RATE_FIELDS = [
  ["external_ref", "Load reference"],
  ["bill_to", "Bill-to"],
  ["pickup_address", "Pickup address"],
  ["dropoff_address", "Drop-off address"],
  ["pickup_at", "Pickup appointment"],
  ["dropoff_at", "Drop-off appointment"],
  ["amount", "Amount"],
  ["currency", "Currency"],
] as const

const PROOF_FIELDS = [
  ["external_ref", "Load reference"],
  ["signed", "Signed"],
] as const

export default function DocumentsPage() {
  const { currentProfile, isLoaded } = useProfile()
  const role = currentProfile?.role || ""
  const canIntake = role === "Admin" || role === "Fleet Manager"
  const canReview = canIntake
  const [docs, setDocs] = useState<Doc[]>([])
  const [selected, setSelected] = useState<Doc | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [tripForm, setTripForm] = useState({
    source_name: "",
    destination_name: "",
    vehicle_reg: "",
    driver_license: "",
    cargo_weight: "1000",
    planned_distance: "100",
    bill_to_client_id: "",
  })
  const [destinations, setDestinations] = useState<{ name: string }[]>([])
  const [vehicles, setVehicles] = useState<{ registration_number: string }[]>([])
  const [drivers, setDrivers] = useState<{ license_number: string; name: string }[]>([])
  const [clients, setClients] = useState<{ id: string; name: string }[]>([])
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const dirtyFields = useRef(false)

  const load = useCallback(async () => {
    const res = await apiRequest<{ items: Doc[] }>("/documents")
    setDocs(res.items || [])
  }, [])

  useEffect(() => {
    if (!isLoaded) return
    void load().catch((err) => setError(err instanceof ApiError ? err.detail : "Could not load documents."))
  }, [isLoaded, load])

  const hydrateFields = useCallback((doc: Doc, preserveEdits: boolean) => {
    setFields((prev) => {
      const next: Record<string, string> = {}
      for (const [key] of doc.doc_type === "rate_confirmation" ? RATE_FIELDS : PROOF_FIELDS) {
        const extracted = doc.reviewed_fields?.[key]?.value || doc.extracted_fields?.[key]?.value || ""
        next[key] = preserveEdits && prev[key] ? prev[key] : extracted
      }
      return next
    })
  }, [])

  useEffect(() => {
    if (!selected || selected.job_state === "succeeded" || selected.job_state === "failed") return
    const timer = setInterval(() => {
      void apiRequest<Doc>(`/documents/${selected.id}`).then((doc) => {
        setSelected(doc)
        if (doc.job_state === "succeeded" || doc.job_state === "failed") {
          hydrateFields(doc, dirtyFields.current)
        }
        void load()
      })
    }, 1000)
    return () => clearInterval(timer)
  }, [selected, load, hydrateFields])

  useEffect(() => {
    if (!canIntake) return
    void Promise.all([
      fetchAllItems<{ name: string }>("/destinations"),
      fetchAllItems<{ registration_number: string }>("/fleet/vehicles"),
      fetchAllItems<{ license_number: string; name: string }>("/fleet/drivers"),
      fetchAllItems<{ id: string; name: string }>("/clients"),
    ]).then(([d, v, dr, c]) => {
      setDestinations(d)
      setVehicles(v)
      setDrivers(dr)
      setClients(c)
    }).catch(() => undefined)
  }, [canIntake])

  const fieldDefs = selected?.doc_type === "rate_confirmation" ? RATE_FIELDS : PROOF_FIELDS

  function openDoc(doc: Doc) {
    dirtyFields.current = false
    setSelected(doc)
    hydrateFields(doc, false)
    void apiBlobUrl(`/documents/${doc.id}/download`)
      .then((url) => {
        setPreviewUrl((prev) => {
          if (prev) URL.revokeObjectURL(prev)
          return url
        })
      })
      .catch(() => setPreviewUrl(null))
  }

  async function onUpload(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    const data = new FormData(form)
    setBusy(true)
    setError(null)
    try {
      const created = await apiUpload<Doc>("/documents", data, `upload-${Date.now()}`)
      form.reset()
      await load()
      openDoc(created)
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Upload failed.")
    } finally {
      setBusy(false)
    }
  }

  async function review(decision: "accepted" | "rejected") {
    if (!selected) return
    setBusy(true)
    setError(null)
    try {
      const payloadFields: Record<string, Field> = {}
      for (const [key, value] of Object.entries(fields)) payloadFields[key] = { value }
      const updated = await apiRequest<Doc>(`/documents/${selected.id}/review`, {
        method: "POST",
        body: { decision, fields: payloadFields, notes: decision === "accepted" ? "Reviewed in TransitOps" : "Rejected in TransitOps" },
      })
      setSelected(updated)
      await load()
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Review failed.")
    } finally {
      setBusy(false)
    }
  }

  async function createTrip() {
    if (!selected) return
    setBusy(true)
    setError(null)
    try {
      const result = await apiRequest<{ trip_id: number; replayed: boolean }>(`/documents/${selected.id}/create-trip`, {
        method: "POST",
        body: {
          ...tripForm,
          cargo_weight: Number(tripForm.cargo_weight),
          planned_distance: Number(tripForm.planned_distance),
        },
      })
      setError(result.replayed ? `Existing draft trip ${result.trip_id} reused.` : `Draft trip ${result.trip_id} created.`)
    } catch (err) {
      setError(err instanceof ApiError ? err.detail : "Could not create trip.")
    } finally {
      setBusy(false)
    }
  }

  const pending = useMemo(() => docs.filter((d) => d.review_status === "pending").length, [docs])

  if (!isLoaded) return <div className="p-8">Loading documents…</div>

  return (
    <div className="space-y-6 p-6 lg:p-8">
      <div>
        <h1 className="text-3xl font-semibold tracking-tight">Documents</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Upload rate confirmations, bills of lading, and proof of delivery. {pending} waiting for review.
        </p>
      </div>
      {error && <p role="alert" className="rounded-xl bg-muted px-4 py-3 text-sm">{error}</p>}

      <form onSubmit={onUpload} className="grid gap-3 rounded-2xl border border-border bg-card p-4 md:grid-cols-4">
        <label className="text-sm">
          Type
          <select name="doc_type" className="mt-1 w-full rounded-lg border border-input bg-background px-3 py-2" defaultValue={canIntake ? "rate_confirmation" : "pod"}>
            {canIntake && <option value="rate_confirmation">Rate confirmation</option>}
            <option value="bol">Bill of lading</option>
            <option value="pod">Proof of delivery</option>
          </select>
        </label>
        <label className="text-sm">
          Trip ID
          <Input name="trip_id" className="mt-1" placeholder="Required for BOL/POD" />
        </label>
        <label className="text-sm md:col-span-2">
          File
          <Input name="file" type="file" accept=".pdf,image/jpeg,image/png" required className="mt-1" />
        </label>
        <Button type="submit" disabled={busy}>Upload</Button>
      </form>

      <div className="grid gap-4 lg:grid-cols-[1fr_1.2fr]">
        <ul className="space-y-2">
          {docs.map((doc) => (
            <li key={doc.id}>
              <button type="button" onClick={() => openDoc(doc)} className="w-full rounded-2xl border border-border bg-card px-4 py-3 text-left">
                <p className="font-medium">{doc.original_filename}</p>
                <p className="text-xs text-muted-foreground">{doc.doc_type} · {doc.job_state} · {doc.review_status}</p>
              </button>
            </li>
          ))}
        </ul>

        {selected && (
          <section className="space-y-4 rounded-2xl border border-border bg-card p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="text-lg font-semibold">{selected.original_filename}</h2>
              <a className="text-sm underline" href={documentDownloadUrl(selected.id)} target="_blank" rel="noreferrer">Open original</a>
            </div>
            <p className="text-sm text-muted-foreground">Extraction: {selected.job_state}{selected.extraction_error ? ` · ${selected.extraction_error}` : ""}</p>
            {selected.job_state === "succeeded" && !fields.external_ref && (
              <p role="status" className="rounded-xl bg-sand px-3 py-2 text-sm">Manual review required. Enter the load reference before accepting this document.</p>
            )}
            {previewUrl && (
              <iframe title="Original document preview" src={previewUrl} className="h-64 w-full rounded-xl border border-border bg-muted" />
            )}
            {fieldDefs.map(([key, label]) => (
              <label key={key} className="block text-sm">
                {label}
                <Input className="mt-1" value={fields[key] || ""} onChange={(e) => { dirtyFields.current = true; setFields({ ...fields, [key]: e.target.value }) }} />
                {selected.extracted_fields?.[key]?.snippet && (
                  <span className="mt-1 block text-xs text-muted-foreground">
                    Page {selected.extracted_fields[key].page || "?"}: {selected.extracted_fields[key].snippet}
                  </span>
                )}
              </label>
            ))}
            {canReview && (
              <div className="flex flex-wrap gap-2">
                <Button type="button" disabled={busy} onClick={() => void review("accepted")}>Accept review</Button>
                <Button type="button" variant="secondary" disabled={busy} onClick={() => void review("rejected")}>Reject</Button>
                <Button type="button" variant="secondary" disabled={busy} onClick={() => void apiRequest(`/documents/${selected.id}/retry`, { method: "POST" }).then(() => load())}>Retry extraction</Button>
              </div>
            )}
            {canIntake && selected.doc_type === "rate_confirmation" && selected.review_status === "reviewed" && (
              <div className="grid gap-2 border-t border-border pt-4 md:grid-cols-2">
                <select aria-label="Pickup hub" className="rounded-lg border border-input px-3 py-2" value={tripForm.source_name} onChange={(e) => setTripForm({ ...tripForm, source_name: e.target.value })}>
                  <option value="">Pickup hub</option>
                  {destinations.map((d) => <option key={d.name} value={d.name}>{d.name}</option>)}
                </select>
                <select aria-label="Drop-off hub" className="rounded-lg border border-input px-3 py-2" value={tripForm.destination_name} onChange={(e) => setTripForm({ ...tripForm, destination_name: e.target.value })}>
                  <option value="">Drop-off hub</option>
                  {destinations.map((d) => <option key={d.name} value={d.name}>{d.name}</option>)}
                </select>
                <select aria-label="Vehicle" className="rounded-lg border border-input px-3 py-2" value={tripForm.vehicle_reg} onChange={(e) => setTripForm({ ...tripForm, vehicle_reg: e.target.value })}>
                  <option value="">Vehicle</option>
                  {vehicles.map((v) => <option key={v.registration_number} value={v.registration_number}>{v.registration_number}</option>)}
                </select>
                <select aria-label="Driver" className="rounded-lg border border-input px-3 py-2" value={tripForm.driver_license} onChange={(e) => setTripForm({ ...tripForm, driver_license: e.target.value })}>
                  <option value="">Driver</option>
                  {drivers.map((d) => <option key={d.license_number} value={d.license_number}>{d.name} · {d.license_number}</option>)}
                </select>
                <select aria-label="Bill-to client" className="rounded-lg border border-input px-3 py-2" value={tripForm.bill_to_client_id} onChange={(e) => setTripForm({ ...tripForm, bill_to_client_id: e.target.value })}>
                  <option value="">Bill-to client</option>
                  {clients.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                </select>
                <Input value={tripForm.cargo_weight} onChange={(e) => setTripForm({ ...tripForm, cargo_weight: e.target.value })} placeholder="Cargo kg" />
                <Button type="button" disabled={busy} onClick={() => void createTrip()}>Create draft trip</Button>
              </div>
            )}
          </section>
        )}
      </div>
    </div>
  )
}
