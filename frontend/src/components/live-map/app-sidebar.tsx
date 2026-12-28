"use client"

import Link from "next/link"
import { usePathname } from "next/navigation"
import { Building2, CircleUser, Contact, FileSpreadsheet, FileText, House, LogOut, MapPinned, Settings, ShieldCheck, Truck, Users, Wrench } from "lucide-react"
import { cn } from "@/lib/utils"
import { useProfile } from "@/lib/ProfileContext"

interface SidebarItem {
  label: string
  icon: typeof House
  href: string
}

const ALL_ITEMS: SidebarItem[] = [
  { label: "Overview", icon: House, href: "/dashboard" },
  { label: "Live map", icon: MapPinned, href: "/live-map" },
  { label: "Trips", icon: Building2, href: "/trips" },
  { label: "Documents", icon: FileText, href: "/documents" },
  { label: "Invoices", icon: FileSpreadsheet, href: "/invoices" },
  { label: "Finance", icon: FileSpreadsheet, href: "/finance" },
  { label: "Settlements", icon: FileSpreadsheet, href: "/settlements" },
  { label: "Vehicles", icon: Truck, href: "/fleet" },
  { label: "Drivers", icon: Users, href: "/drivers" },
  { label: "Clients", icon: Contact, href: "/clients" },
  { label: "Maintenance", icon: Wrench, href: "/maintenance" },
  { label: "Expenses", icon: FileSpreadsheet, href: "/fuel-and-expenses" },
  { label: "Analytics", icon: CircleUser, href: "/analytics" },
  { label: "Reports", icon: FileSpreadsheet, href: "/reports" },
  { label: "Audit log", icon: ShieldCheck, href: "/audit" },
  { label: "Settings", icon: Settings, href: "/settings" },
]

export function getSidebarItemsForRole(role: string): SidebarItem[] {
  switch (role) {
    case "Admin":
      return ALL_ITEMS
    case "Fleet Manager":
      return ALL_ITEMS.filter((i) => i.href !== "/audit" && i.href !== "/settlements")
    case "Driver":
      return ALL_ITEMS.filter((i) => ["/dashboard", "/live-map", "/trips", "/documents", "/settlements"].includes(i.href))
    case "Safety Officer":
      return ALL_ITEMS.filter((i) => ["/dashboard", "/live-map", "/fleet", "/drivers", "/maintenance"].includes(i.href))
    case "Financial Analyst":
      return ALL_ITEMS.filter((i) => ["/dashboard", "/live-map", "/trips", "/documents", "/invoices", "/finance", "/settlements", "/clients", "/fuel-and-expenses", "/analytics", "/reports"].includes(i.href))
    default:
      return ALL_ITEMS.filter((i) => ["/dashboard", "/live-map"].includes(i.href))
  }
}

const groups = [
  { label: "Operations", paths: ["/dashboard", "/live-map", "/trips", "/documents"] },
  { label: "Fleet", paths: ["/fleet", "/drivers", "/clients", "/maintenance"] },
  { label: "Finance", paths: ["/invoices", "/finance", "/settlements", "/fuel-and-expenses", "/analytics", "/reports"] },
  { label: "Workspace", paths: ["/audit", "/settings"] },
]

function Navigation({ role }: { role: string }) {
  const pathname = usePathname()
  const items = getSidebarItemsForRole(role)

  return (
    <nav aria-label="App" className="space-y-4">
      {groups.map((group) => {
        const entries = group.paths.flatMap((path) => items.filter((item) => item.href === path))
        if (!entries.length) return null
        return (
          <section key={group.label} aria-label={group.label}>
            <h2 className="mb-1 px-3 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{group.label}</h2>
            {entries.map(({ label, icon: Icon, href }) => {
              const active = pathname === href || Boolean(pathname?.startsWith(href + "/"))
              return (
                <Link key={href} href={href} aria-current={active ? "page" : undefined}
                  className={cn("flex min-h-9 items-center gap-2.5 rounded-lg px-3 text-sm hover:bg-muted", active ? "bg-accent font-semibold text-primary" : "text-muted-foreground")}>
                  <Icon className="size-4 shrink-0" aria-hidden="true" />
                  {label}
                </Link>
              )
            })}
          </section>
        )
      })}
    </nav>
  )
}

export function MobileAppNavigation({ role }: { role: string }) {
  const pathname = usePathname()
  return (
    <details key={pathname} className="border-b border-border bg-card px-4 py-2 lg:hidden">
      <summary className="cursor-pointer rounded-md px-2 py-2 text-sm font-medium">Workspace navigation</summary>
      <div className="py-2"><Navigation role={role} /></div>
    </details>
  )
}

export function AppSidebar({ role = "Fleet Manager" }: { role?: string }) {
  const { logout } = useProfile()
  return (
    <aside aria-label="TransitOps navigation" className="sticky top-0 hidden h-dvh w-52 shrink-0 flex-col gap-5 overflow-y-auto border-r border-border bg-card p-3 lg:flex">
      <Link href="/dashboard" aria-label="TransitOps home" className="flex items-center gap-2 px-2 py-1 font-semibold">
        <span className="grid size-8 place-items-center rounded-lg bg-primary text-primary-foreground"><Truck className="size-4" /></span>
        TransitOps
      </Link>
      <Navigation role={role} />
      <button type="button" onClick={logout} className="mt-auto flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-muted-foreground hover:bg-muted">
        <LogOut className="size-4" aria-hidden="true" /> Sign out
      </button>
    </aside>
  )
}
