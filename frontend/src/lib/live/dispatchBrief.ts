import type { LiveVehicle } from "./liveTypes"

const actions: Record<string, string> = {
  late_arrival: "Confirm the next stop window and prepare a revised arrival update.",
  speeding: "Review the recorded speed against the posted limit.",
  low_fuel: "Confirm the next fuel stop with the driver.",
  reefer_temp_out_of_range: "Ask the driver to verify the trailer temperature and setpoint.",
  hos_near_limit: "Check the driver's ELD and available hours before changing the plan.",
}

export function dispatchBrief(truck: LiveVehicle) {
  const route = `Trip ${truck.trip_id} · ${truck.vehicle_reg} · ${truck.origin.name} → ${truck.destination.name}`
  if (truck.freshness !== "fresh") {
    return [route, "Current position needs confirmation. Check the telemetry feed before relying on the ETA."]
  }

  const notes = truck.alerts.flatMap((alert) => actions[alert] ? [actions[alert]] : [])
  if (truck.status === "off_route") notes.unshift("Verify the location and any planned detour.")
  if (truck.status === "breakdown") notes.unshift("Confirm whether the driver needs roadside assistance.")
  if (notes.length === 0) notes.push("No exception rules triggered on the latest report.")
  return [route, ...notes]
}
