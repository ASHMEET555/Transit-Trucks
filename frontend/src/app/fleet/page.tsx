"use client"

import { Suspense } from "react"
import { useSearchParams } from "next/navigation"
import VehicleRegistry from "./_components/VehicleRegistry"

function FleetRegistry() {
  const params = useSearchParams()
  return <VehicleRegistry initialReg={params.get("reg")} />
}

export default function FleetPage() {
  return (
    <Suspense fallback={null}>
      <FleetRegistry />
    </Suspense>
  )
}
