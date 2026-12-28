import { SiteHeader } from "@/components/site-header"
import { Hero } from "@/components/hero"
import { CoverDashboard } from "@/components/cover-dashboard"
import { CardShowcase } from "@/components/card-showcase"
import { CtaFooter } from "@/components/cta-footer"
import { LoadWorkflow } from "@/components/load-workflow"

export default function LandingPage() {
  return (
    <div className="min-h-screen bg-[#fbf6ef] text-[#262421] selection:bg-[#a52432] selection:text-white">
      <div className="mx-auto max-w-[1520px] px-4 sm:px-6 lg:px-10">
        <SiteHeader />
      </div>
      <main>
        <Hero />
        <div className="mx-auto max-w-[1520px] px-4 pt-8 sm:px-6 lg:px-10 lg:pt-12">
          <LoadWorkflow />
          <CoverDashboard />
          <CardShowcase />
          <CtaFooter />
        </div>
      </main>
    </div>
  )
}
