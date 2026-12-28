"use client"

import Link from "next/link"
import { useEffect, useState } from "react"
import { ArrowRight, CheckCircle2, FileScan, FileText, Receipt, Truck, Wallet } from "lucide-react"
import { demoSteps, fetchDemoScenarios, type DemoScenario } from "@/lib/public-demo"

const icons = [FileScan, Truck, CheckCircle2, Receipt, Wallet]

export function LoadWorkflow() {
  const [step, setStep] = useState(0)
  const [scenario, setScenario] = useState<DemoScenario | null>(null)
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    let active = true
    fetchDemoScenarios()
      .then(({ scenarios }) => { if (active) setScenario(scenarios.find((item) => item.status === "Settled") ?? scenarios[0] ?? null) })
      .catch(() => {})
      .finally(() => { if (active) setLoaded(true) })
    return () => { active = false }
  }, [])

  const current = demoSteps[step]
  const fields = scenario?.stages.find((item) => item.title === current.title)?.fields

  return (
    <section id="workflow" aria-labelledby="workflow-heading" className="scroll-mt-4 rounded-2xl border border-[#e5dcd3] bg-[#fffdf9] p-5 sm:p-8">
      <h2 id="workflow-heading" className="text-3xl font-semibold tracking-tight text-balance">Follow a load from paperwork to payment</h2>
      <div role="group" aria-label="Load workflow steps" className="mb-4 mt-6 grid grid-cols-2 gap-2 sm:grid-cols-5">
        {demoSteps.map(({ label, id }, index) => {
          const Icon = icons[index]
          return <button key={id} type="button" aria-pressed={step === index} onClick={() => setStep(index)}
            className="flex min-h-12 items-center gap-2 rounded-lg border border-[#e5dcd3] bg-[#f8f2ec] px-3 text-left text-sm font-semibold hover:border-[#a52432] aria-pressed:border-[#a52432] aria-pressed:bg-[#a52432] aria-pressed:text-white">
            <Icon className="size-4 shrink-0" aria-hidden="true" /> {label}
          </button>
        })}
      </div>
      <div className="grid min-w-0 gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)]">
        <div className="rounded-xl bg-[#f8f2ec] p-5">
          <FileText className="mb-3 size-5 text-[#a52432]" aria-hidden="true" />
          <h3 className="text-xl font-semibold">{current.title}</h3>
          <p className="mt-2 text-sm leading-relaxed text-[#5b5550]">{current.description}</p>
          <Link href="/login"
            className="mt-5 inline-flex items-center gap-2 text-sm font-semibold text-[#9f2635] hover:underline">
            Sign in to explore <ArrowRight className="size-4" aria-hidden="true" />
          </Link>
        </div>
        <div className="min-w-0 rounded-xl border border-[#e5dcd3] p-5">
          {scenario && <p className="mb-3 text-sm font-semibold text-[#174b55]">{scenario.id} · {scenario.from} to {scenario.to}</p>}
          {fields ? <dl className="grid grid-cols-2 gap-x-4 gap-y-3">
            {Object.entries(fields).map(([label, value]) => <div key={label} className="min-w-0"><dt className="text-xs text-[#5b5550]">{label}</dt><dd className="break-words text-sm font-semibold">{value}</dd></div>)}
          </dl> : <p role="status" className="text-sm text-[#5b5550]">{loaded ? "Sample preview unavailable." : "Loading the sample shipment…"}</p>}
        </div>
      </div>
    </section>
  )
}
