"use client"

import { progressWidthPct } from "@/lib/live/liveUtils.mjs"
import type { LiveVehicle } from "@/lib/live/liveTypes"

// Dark forest trip card for the selected truck. Every number shown comes
// from the backend live endpoint; nothing here is estimated from the client.
export function TripProgressCard({ vehicle }: { vehicle: LiveVehicle | null }) {
  if (!vehicle) {
    return (
      <section
        aria-label="Selected trip"
        className="rounded-3xl bg-primary p-5 text-primary-foreground"
      >
        <p className="text-sm font-medium">No truck selected</p>
        <p className="mt-1 text-sm opacity-70">Select a truck to follow its trip.</p>
      </section>
    )
  }

  const hasPosition = vehicle.latitude != null && vehicle.longitude != null
  const pct = vehicle.progress_pct ?? null
  const eta = vehicle.eta ? new Date(vehicle.eta).toLocaleTimeString(undefined, {
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  }) : null

  return (
    <section aria-label={`Trip ${vehicle.trip_id}`} className="rounded-3xl bg-primary p-5 text-primary-foreground">
      <p className="text-xs uppercase tracking-widest text-primary-foreground/90">Trip {vehicle.trip_id}</p>
      <p className="mt-2 font-serif text-2xl italic leading-snug">
        {vehicle.origin.name}
      </p>
      <p className="font-serif text-2xl italic leading-snug opacity-80">
        <span aria-hidden="true">→ </span>
        {vehicle.destination.name}
      </p>

      {!hasPosition ? (
        <p role="status" className="mt-4 text-sm font-medium">
          No position yet
        </p>
      ) : (
        <p className="mt-4 text-sm opacity-80" role="status">
          {vehicle.vehicle_reg} · {pct != null ? `${pct.toFixed(1)}% of route` : "progress unavailable"}
          {vehicle.route_provider === "approximate" ? " · approximate route" : ""}
        </p>
      )}

      <div
        className="mt-3 h-2 overflow-hidden rounded-full bg-primary-foreground/20"
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct != null ? Math.round(pct * 10) / 10 : undefined}
        aria-label="Route progress"
      >
        <div
          className="h-full rounded-full bg-signal transition-[width] duration-700 ease-linear motion-reduce:transition-none"
          style={{ width: `${progressWidthPct(pct)}%` }}
        />
      </div>

      <dl className="mt-4 grid grid-cols-2 gap-2 text-sm">
        <div><dt className="text-xs text-primary-foreground/90">Speed</dt><dd>{vehicle.speed_kmh == null ? "—" : `${Math.round(vehicle.speed_kmh)} km/h`}</dd></div>
        <div><dt className="text-xs text-primary-foreground/90">Fuel</dt><dd>{vehicle.fuel_pct == null ? "—" : `${Math.round(vehicle.fuel_pct)}%`}</dd></div>
        <div><dt className="text-xs text-primary-foreground/90">Remaining</dt><dd>{vehicle.miles_remaining == null ? "—" : `${Math.round(vehicle.miles_remaining)} mi`}</dd></div>
        {vehicle.reefer_temp_c != null && <div><dt className="text-xs text-primary-foreground/90">Trailer temperature</dt><dd>{vehicle.reefer_temp_c.toFixed(1)} °C</dd></div>}
      </dl>

      <p className="mt-3 text-sm opacity-80">
        {eta ? (
          <>
            ETA <span className="font-medium text-primary-foreground">{eta}</span>
          </>
        ) : (
          "ETA unavailable"
        )}
        {vehicle.delay_minutes > 15 && ` · ${vehicle.delay_minutes} min over route baseline`}
        {vehicle.position_origin === "simulator" || vehicle.source === "simulator" ? " · simulated GPS" : ""}
        {vehicle.position_origin === "manual" || vehicle.source === "manual" ? " · manual entry" : ""}
        {vehicle.position_origin === "samsara" ? " · Samsara" : ""}
        {vehicle.position_origin === "transit-eld" || (vehicle.source === "device" && vehicle.position_origin !== "samsara" && vehicle.position_origin !== "manual") ? " · connected provider" : ""}
      </p>
    </section>
  )
}
