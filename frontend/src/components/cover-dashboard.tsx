"use client"

import Link from "next/link"
import { usePathname } from "next/navigation"
import { useEffect, useState } from "react"
import {
  Bell,
  CalendarDays,
  LayoutGrid,
  LogOut,
  Search,
  Settings,
  Truck,
  User,
  Users,
  Wrench,
} from "lucide-react"
import { FleetCard } from "@/components/fleet/fleet-card"
import { cardHref, coverCardsFromPreview, emptyPreview, fetchOpsPreview } from "@/lib/ops-preview"
import { useProfile } from "@/lib/ProfileContext"
import { loginHref } from "@/lib/safeNext"

const rail = [
  { icon: LayoutGrid, label: "Overview", href: "/dashboard" },
  { icon: Truck, label: "Vehicles", href: "/fleet" },
  { icon: User, label: "Drivers", href: "/drivers" },
  { icon: Users, label: "Clients", href: "/clients" },
  { icon: Wrench, label: "Maintenance", href: "/maintenance" },
  { icon: CalendarDays, label: "Schedule", href: "/trips" },
]

function dest(path: string, signedIn: boolean) {
  return signedIn ? path : loginHref(path)
}

function Rail({ signedIn }: { signedIn: boolean }) {
  const pathname = usePathname()
  return (
    <nav
      aria-label="Dashboard navigation"
      className="hidden w-16 shrink-0 flex-col items-center gap-2 rounded-full bg-card py-4 shadow-sm ring-1 ring-foreground/5 lg:flex"
    >
      {rail.map(({ icon: Icon, label, href }) => {
        const active = pathname === href
        return (
          <Link
            key={label}
            href={dest(href, signedIn)}
            aria-label={signedIn ? label : `${label} (sign in)`}
            aria-current={active ? "page" : undefined}
            className="grid size-11 place-items-center rounded-full text-foreground/70 transition-colors hover:bg-muted hover:text-foreground"
          >
            <Icon className="size-[18px]" aria-hidden="true" />
          </Link>
        )
      })}
      <span className="my-2 h-px w-6 bg-border" aria-hidden="true" />
      <Link
        href={dest("/settings", signedIn)}
        aria-label={signedIn ? "Settings" : "Settings (sign in)"}
        className="grid size-11 place-items-center rounded-full text-foreground/70 transition-colors hover:bg-muted hover:text-foreground"
      >
        <Settings className="size-[18px]" aria-hidden="true" />
      </Link>
      <Link
        href={dest("/dashboard", signedIn)}
        aria-label="Sign in"
        className="mt-auto grid size-11 place-items-center rounded-full text-foreground/70 transition-colors hover:bg-muted hover:text-foreground"
      >
        <LogOut className="size-[18px]" aria-hidden="true" />
      </Link>
    </nav>
  )
}

export function CoverDashboard() {
  const { isAuthenticated } = useProfile()
  const [cards, setCards] = useState(() => coverCardsFromPreview(emptyPreview))
  const [live, setLive] = useState(false)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    void fetchOpsPreview()
      .then((preview) => {
        setCards(coverCardsFromPreview(preview))
        setLive(true)
      })
      .catch(() => {
        setLive(false)
        setFailed(true)
      })
  }, [])

  return (
    <section id="cover" aria-labelledby="cover-title" className="rounded-[40px] bg-canvas p-3 sm:p-5 lg:p-6">
      <div className="mb-4 inline-flex items-center gap-2 rounded-full bg-sand px-3 py-1 text-xs font-semibold text-foreground ring-1 ring-foreground/10">
        {live ? "Live fleet figures from the TransitOps API" : failed ? "Live figures unavailable — sign in for the dashboard" : "Loading live fleet figures"}
      </div>
      <div className="flex gap-5">
        <Rail signedIn={isAuthenticated} />
        <div className="min-w-0 flex-1">
          <div className="flex flex-col gap-4 px-1 pb-5 pt-1 md:flex-row md:items-center md:justify-between">
            <div>
              <h2 id="cover-title" className="text-2xl font-semibold tracking-tight sm:text-3xl">
                Dispatch preview
              </h2>
              <p className="mt-1 text-sm text-muted-foreground">
                Cards open the matching fleet, trip, maintenance, and finance screens.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <Link
                href={dest("/dashboard", isAuthenticated)}
                className="inline-flex h-12 flex-1 items-center gap-2 rounded-full bg-card px-5 text-sm font-medium shadow-sm ring-1 ring-foreground/5 md:w-80 md:flex-none"
              >
                <Search className="size-4" aria-hidden="true" />
                {isAuthenticated ? "Open the live dashboard" : "Sign in to search the fleet"}
              </Link>
              <Link
                href={dest("/notifications", isAuthenticated)}
                aria-label={isAuthenticated ? "Notifications" : "Notifications (sign in)"}
                className="grid size-12 place-items-center rounded-full bg-card shadow-sm ring-1 ring-foreground/5 transition-colors hover:bg-muted"
              >
                <Bell className="size-[18px]" aria-hidden="true" />
              </Link>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <FleetCard data={cards.active} href={isAuthenticated ? "/fleet" : loginHref("/fleet")} />
            <FleetCard data={cards.ontime} href={isAuthenticated ? "/trips" : loginHref("/trips")} />
            <FleetCard data={cards.idle} href={cardHref("vehicle", isAuthenticated, loginHref)} className="sm:col-span-2 lg:col-span-1" />
            <FleetCard data={cards.utilization} href={cardHref("utilization", isAuthenticated, loginHref)} className="sm:col-span-2" />
            <FleetCard data={cards.fuel} href={cardHref("fuel", isAuthenticated, loginHref)} className="sm:col-span-2 lg:col-span-1" />
            <FleetCard data={cards.route} href={cardHref("route", isAuthenticated, loginHref)} className="sm:col-span-2 lg:col-span-1" />
            <FleetCard data={cards.maintenance} href={cardHref("maintenance", isAuthenticated, loginHref)} className="sm:col-span-2" />
          </div>
        </div>
      </div>
    </section>
  )
}
