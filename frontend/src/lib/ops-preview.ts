import { apiRequest } from "@/lib/api"
import type { FleetCardData } from "@/components/fleet/types"
import { coverCards, showcaseCards } from "@/lib/data/sample-fleet"

export type OpsPreview = {
  source: string
  active_vehicles: { value: string; caption: string }
  on_time_delivery: { value: string; caption: string }
  idle_vehicles: { value: string; caption: string }
  utilization: { label: string; value: number }[]
  hours_on_road: { label: string; value: number }[]
  cost_breakdown: { label: string; value: number }[]
  cost_total: string
  route: {
    code: string
    origin: string
    destination: string
    eta: string
    progress: number
    stops: { name: string; time: string; done: boolean }[]
  } | null
  maintenance: { task: string; vehicle: string; issue: string; assignee: string; priority: "high" | "medium" | "low" }[]
  vehicles: { name: string; plate: string; status: "moving" | "idle" | "service"; speed: number; fuel: number; location: string; driver: string }[]
  drivers: { name: string; role: string; score: number; hours: number; trips: number }[]
  alerts: { severity: "critical" | "warning" | "info"; title: string; detail: string; vehicle: string; time: string }[]
  safety_index: { value: string; caption: string }
  carbon_saved: { value: string; caption: string }
}

const fuelColors = ["var(--chart-1)", "var(--chart-3)", "var(--chart-2)", "var(--chart-4)"]
const weekDays = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"].map((label) => ({ label, value: 0 }))

export const emptyPreview: OpsPreview = {
  source: "pending",
  active_vehicles: { value: "—", caption: "Loading live figures" },
  on_time_delivery: { value: "—", caption: "Loading live figures" },
  idle_vehicles: { value: "—", caption: "Loading live figures" },
  utilization: weekDays,
  hours_on_road: weekDays,
  cost_breakdown: [],
  cost_total: "—",
  route: null,
  maintenance: [],
  vehicles: [],
  drivers: [],
  alerts: [],
  safety_index: { value: "—", caption: "Loading live figures" },
  carbon_saved: { value: "—", caption: "Loading live figures" },
}

export async function fetchOpsPreview(): Promise<OpsPreview> {
  return apiRequest<OpsPreview>("/public/ops-preview", { auth: false })
}

export function coverCardsFromPreview(preview: OpsPreview): typeof coverCards {
  const highlight = Math.max(0, preview.utilization.findIndex((d) => d.value === Math.max(...preview.utilization.map((x) => x.value), 0)))
  return {
    ...coverCards,
    active: { ...coverCards.active, value: preview.active_vehicles.value, caption: preview.active_vehicles.caption, delta: 0 },
    ontime: { ...coverCards.ontime, value: preview.on_time_delivery.value, caption: preview.on_time_delivery.caption, delta: 0 },
    idle: { ...coverCards.idle, value: preview.idle_vehicles.value, caption: preview.idle_vehicles.caption, delta: 0 },
    utilization: {
      ...coverCards.utilization,
      highlight,
      days: preview.utilization.length ? preview.utilization : weekDays,
    },
    fuel: {
      ...coverCards.fuel,
      total: preview.cost_total || "$0",
      segments: (preview.cost_breakdown.length ? preview.cost_breakdown : [{ label: "No spend", value: 1 }]).map((s, i) => ({
        ...s,
        color: fuelColors[i % fuelColors.length],
      })),
    },
    route: preview.route
      ? { ...coverCards.route, ...preview.route }
      : { ...coverCards.route, code: "No trip", origin: "No dispatch", destination: "Idle", eta: "—", progress: 0, stops: [] },
    maintenance: {
      ...coverCards.maintenance,
      items: preview.maintenance.length
        ? preview.maintenance.map((item) => ({ ...item, icon: "wrench" as const }))
        : [{ icon: "wrench" as const, task: "No open maintenance", vehicle: "Fleet", issue: "Queue is clear", assignee: "Shop", priority: "low" as const }],
    },
  }
}

export function showcaseCardsFromPreview(preview: OpsPreview): FleetCardData[] {
  const cards = [...showcaseCards]
  return cards.map((card) => {
    if (card.kind === "route") {
      if (!preview.route) return { ...card, code: "No trip", origin: "No dispatch", destination: "Idle", eta: "—", progress: 0, stops: [] }
      return { ...card, ...preview.route }
    }
    if (card.kind === "vehicle") {
      const index = card.id === "s-veh-2" ? 1 : 0
      const vehicle = preview.vehicles[index]
      if (!vehicle) return { ...card, name: "No vehicle", plate: "—", status: "idle", speed: 0, fuel: 0, location: "Awaiting fleet data", driver: "Unassigned" }
      return { ...card, ...vehicle, image: card.image }
    }
    if (card.kind === "alert") {
      const alert = preview.alerts[card.id === "s-alert-2" ? 1 : 0]
      if (!alert) return { ...card, title: "No live alerts", detail: "The fleet has no open exception from the API.", vehicle: "Fleet", time: "live" }
      return { ...card, ...alert }
    }
    if (card.kind === "driver") {
      const driver = preview.drivers[card.id === "s-driver-2" ? 1 : 0]
      if (!driver) return { ...card, name: "No driver", initials: "—", role: "Unassigned", score: 0, hours: 0, trips: 0, badges: ["No driver on record"] }
      const initials = driver.name.split(" ").map((p) => p[0]).join("").slice(0, 2).toUpperCase()
      return { ...card, name: driver.name, initials, role: driver.role, score: driver.score, hours: driver.hours, trips: driver.trips, badges: [`${driver.trips} completed trips`] }
    }
    if (card.kind === "fuel") {
      return {
        ...card,
        total: preview.cost_total || "$0",
        segments: (preview.cost_breakdown.length ? preview.cost_breakdown : [{ label: "No spend", value: 1 }]).map((s, i) => ({
          ...s,
          color: fuelColors[i % fuelColors.length],
        })),
      }
    }
    if (card.kind === "maintenance") {
      return {
        ...card,
        items: preview.maintenance.length
          ? preview.maintenance.map((item) => ({ ...item, icon: "wrench" as const }))
          : [{ icon: "wrench" as const, task: "No open maintenance", vehicle: "Fleet", issue: "Queue is clear", assignee: "Shop", priority: "low" as const }],
      }
    }
    if (card.kind === "utilization") {
      const highlight = Math.max(0, preview.hours_on_road.findIndex((d) => d.value === Math.max(...preview.hours_on_road.map((x) => x.value), 0)))
      return { ...card, highlight, days: preview.hours_on_road.length ? preview.hours_on_road : weekDays }
    }
    if (card.kind === "stat" && card.id === "s-stat-co2") {
      return { ...card, value: preview.carbon_saved.value, caption: preview.carbon_saved.caption, delta: 0 }
    }
    if (card.kind === "stat" && card.id === "s-stat-safety") {
      return { ...card, value: preview.safety_index.value, caption: preview.safety_index.caption, delta: 0 }
    }
    return card
  })
}

export function vehicleHref(plate?: string) {
  return plate && plate !== "—" ? `/fleet?reg=${encodeURIComponent(plate)}` : "/fleet"
}

export function cardHref(kind: FleetCardData["kind"], signedIn: boolean, loginHref: (path: string) => string, plate?: string) {
  const path =
    kind === "vehicle" ? vehicleHref(plate)
    : kind === "driver" ? "/drivers"
    : kind === "maintenance" ? "/maintenance"
    : kind === "fuel" ? "/fuel-and-expenses"
    : kind === "utilization" ? "/analytics"
    : kind === "route" || kind === "alert" ? "/live-map"
    : "/dashboard"
  return signedIn ? path : loginHref(path)
}
