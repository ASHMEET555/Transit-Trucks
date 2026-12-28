import Image from "next/image"
import Link from "next/link"
import { ArrowRight, MapPinned } from "lucide-react"
import { loginHref } from "@/lib/safeNext"

export function Hero() {
  return (
    <section aria-labelledby="hero-title" className="relative isolate overflow-hidden bg-[#10252b] text-white lg:flex lg:min-h-[clamp(580px,47vw,780px)] lg:items-center">
      <div className="relative aspect-[16/9] lg:absolute lg:inset-0 lg:-z-10 lg:aspect-auto">
        <Image
          src="/images/hero-truck.png"
          alt="Semi truck driving on a desert highway at golden hour"
          fill
          priority
          sizes="100vw"
          className="object-cover"
        />
      </div>
      <div aria-hidden="true" className="pointer-events-none absolute inset-0 -z-10 hidden bg-[linear-gradient(90deg,#101e24_0%,rgba(16,30,36,0.94)_12%,rgba(16,30,36,0.77)_29%,rgba(16,30,36,0)_53%)] lg:block" />
      <div className="mx-auto w-full max-w-[1520px] px-4 pb-10 pt-8 sm:px-6 lg:px-10 lg:py-20">
        <p className="text-sm font-semibold text-[#ffc5b9]">Carrier operations software</p>
        <h1 id="hero-title" className="mt-4 max-w-[12ch] text-4xl sm:text-5xl font-semibold leading-[1.04] tracking-tight text-balance md:text-6xl">
          Control your fleet from dispatch to payment
        </h1>
        <p className="mt-5 max-w-[34ch] text-base leading-relaxed text-white/90 sm:text-lg">
          Turn rate confirmations into trips, track freight on the road, and use delivery paperwork to bill customers and settle driver pay.
        </p>
        <div className="mt-7 flex flex-wrap items-center gap-4">
          <Link href="/login" className="inline-flex items-center gap-2 rounded-lg bg-[#a52432] px-5 py-3 text-sm font-semibold text-white hover:bg-[#88202b]">
            Sign in <ArrowRight className="size-4" aria-hidden="true" />
          </Link>
          <Link href={loginHref("/live-map")} className="inline-flex items-center gap-2 text-sm font-semibold text-white hover:underline">
            <MapPinned className="size-4" aria-hidden="true" /> Open live map
          </Link>
        </div>
      </div>
    </section>
  )
}
