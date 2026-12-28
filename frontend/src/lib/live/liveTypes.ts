export type LiveHubRef = {
  name: string
  latitude: number | null
  longitude: number | null
}

export type LiveVehicleStatus = "on_route" | "at_stop" | "delayed" | "off_route" | "breakdown" | "no_signal"

export type LiveVehicle = {
  vehicle_reg: string
  trip_id: number
  origin: LiveHubRef
  destination: LiveHubRef
  latitude: number | null
  longitude: number | null
  heading_deg: number | null
  speed_kmh: number | null
  recorded_at: string | null
  age_seconds: number | null
  source: string | null
  position_origin?: string | null
  progress_m: number | null
  route_length_m: number | null
  progress_pct: number | null
  route_polyline: string | null
  route_provider: string | null
  status: LiveVehicleStatus
  freshness: "no_position" | "fresh" | "stale" | "old"
  alerts: string[]
  driver_name?: string | null
  cargo_type: string
  cargo_weight: number
  fuel_pct?: number | null
  reefer_temp_c?: number | null
  eta: string | null
  delay_minutes: number
  miles_remaining: number | null
  reason?: string | null
}

export type LiveVehiclesResponse = {
  items: LiveVehicle[]
}

export function hasReachedDestination(vehicle: LiveVehicle) {
  return vehicle.freshness === "fresh" && vehicle.speed_kmh !== null &&
    vehicle.speed_kmh < 3 && (vehicle.progress_pct ?? 0) >= 99.9
}
