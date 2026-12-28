"use client"

import { useState, type ReactNode } from "react"
import { Pagination } from "@/components/Pagination"
import { CardShell } from "@/components/fleet/card-shell"
import { Table, TableBody, TableCell, TableHead, TableHeaderCell, TableRow } from "@/components/Table"
import { CardHead } from "./chrome"
import { StatusBadge } from "./StatusBadge"
import type { Trip } from "./types"

interface TripTableProps {
  trips: Trip[]
  loading: boolean
  onOpen: (trip: Trip) => void
  renderActions: (trip: Trip) => ReactNode
  emptyAction: ReactNode
}

const PAGE_SIZE = 10

export function TripTable({ trips, loading, onOpen, renderActions, emptyAction }: TripTableProps) {
  const [page, setPage] = useState(1)
  const pageNumber = Math.min(page, Math.max(1, Math.ceil(trips.length / PAGE_SIZE)))
  const rows = [...trips].sort((a, b) => b.id - a.id).slice((pageNumber - 1) * PAGE_SIZE, pageNumber * PAGE_SIZE)

  function actions(trip: Trip) {
    const options = renderActions(trip)
    if (!options) return null
    return (
      <details className="relative inline-block text-left">
        <summary className="cursor-pointer rounded-md border border-border px-2 py-1 text-xs font-medium hover:bg-muted">Actions</summary>
        <div className="absolute right-0 z-20 mt-1 flex w-max max-w-52 flex-col items-start gap-1 rounded-lg border border-border bg-card p-2 shadow-lg">{options}</div>
      </details>
    )
  }

  function view(trip: Trip) {
    return <button type="button" aria-label={`View trip ${trip.id}`} onClick={() => onOpen(trip)} className="font-semibold text-primary hover:underline">#{trip.id}</button>
  }

  return (
    <CardShell as="section" aria-label="Trip register" className="overflow-visible">
      <CardHead title="Trip register" meta={loading ? "Loading…" : `${trips.length} trips`} />
      {loading ? <p className="mt-4 text-sm text-muted-foreground" role="status">Loading trips…</p> : !rows.length ? (
        <div className="space-y-3 py-8 text-center"><p className="text-sm">No trips match these filters.</p>{emptyAction}</div>
      ) : <>
        <div className="mt-3 hidden md:block">
          <Table aria-label="Trip register" className="w-full table-fixed">
            <TableHead>
              <TableRow>
                <TableHeaderCell scope="col" className="w-16">Trip</TableHeaderCell>
                <TableHeaderCell scope="col">Route</TableHeaderCell>
                <TableHeaderCell scope="col" className="w-28">Vehicle</TableHeaderCell>
                <TableHeaderCell scope="col" className="w-28">Status</TableHeaderCell>
                <TableHeaderCell scope="col" className="w-24 text-right">Actions</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {rows.map((trip) => <TableRow key={trip.id}>
                <TableCell className="py-2">{view(trip)}</TableCell>
                <TableCell className="whitespace-normal break-words py-2">{trip.source_name} → {trip.destination_name}</TableCell>
                <TableCell className="break-words py-2">{trip.vehicle_reg}</TableCell>
                <TableCell className="py-2"><StatusBadge status={trip.status} /></TableCell>
                <TableCell className="py-2 text-right">{actions(trip)}</TableCell>
              </TableRow>)}
            </TableBody>
          </Table>
        </div>
        <ul aria-label="Trip cards" className="mt-3 space-y-2 md:hidden">
          {rows.map((trip) => <li key={trip.id} className="rounded-lg border border-border p-3">
            <div className="flex items-center justify-between gap-2">{view(trip)}<StatusBadge status={trip.status} /></div>
            <p className="mt-2 break-words text-sm">{trip.source_name} → {trip.destination_name}</p>
            <div className="mt-2 flex items-center justify-between gap-2 text-sm text-muted-foreground">{trip.vehicle_reg}{actions(trip)}</div>
          </li>)}
        </ul>
        <Pagination page={pageNumber} pageSize={PAGE_SIZE} total={trips.length} onPageChange={setPage} />
      </>}
    </CardShell>
  )
}
