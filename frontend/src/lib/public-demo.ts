import { apiRequest } from "@/lib/api"

export type DemoScenario = {
  id: string
  title: string
  status: string
  from: string
  to: string
  reg: string
  driver: string
  stages: { title: string; fields: Record<string, string> }[]
}

export const demoSteps = [
  { id: "ocr", label: "OCR", title: "Rate confirmation", description: "Review the extracted load reference, customer, stops, and freight amount before dispatch." },
  { id: "dispatch", label: "Dispatch", title: "Dispatch", description: "See the assigned truck, driver, route, and trip status as the shipment moves." },
  { id: "delivery", label: "Delivery", title: "Proof of delivery", description: "Check the delivery paperwork against the load before releasing it to billing." },
  { id: "invoice", label: "Invoice", title: "Invoice", description: "See the freight charge, approved detention, recorded payment, and remaining balance." },
  { id: "driver-pay", label: "Driver pay", title: "Driver settlement", description: "Review the miles, pay rule, and approved amount behind the driver statement." },
]

export function fetchDemoScenarios() {
  return apiRequest<{ scenarios: DemoScenario[] }>("/public/demo", { auth: false })
}
