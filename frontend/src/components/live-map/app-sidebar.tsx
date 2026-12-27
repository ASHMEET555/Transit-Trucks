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

export function AppSidebar({ role = "Fleet Manager" }: { role?: string }) {
  const pathname = usePathname()
  const { logout } = useProfile()
  const items = getSidebarItemsForRole(role)

  return (
    <aside aria-label="TransitOps navigation" className="hidden w-20 shrink-0 flex-col items-center border-r border-border bg-card py-6 md:flex">
      <Link href="/dashboard" aria-label="TransitOps home" className="grid size-10 place-items-center rounded-xl bg-primary text-primary-foreground">
        <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
          <path d="M4 7l8 10 8-10" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </Link>

      <nav aria-label="App" className="mt-10 flex flex-1 flex-col items-center gap-3">
        {items.map(({ label, icon: Icon, href }) => {
          const active = pathname === href || (href !== "/dashboard" && pathname?.startsWith(href))
          return (
            <Link
              key={label}
              href={href}
              aria-label={label}
              title={label}
              aria-current={active ? "page" : undefined}
              className={cn(
                "relative grid size-11 place-items-center rounded-2xl text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
                active && "bg-muted text-primary",
              )}
            >
              <Icon className="size-5" aria-hidden="true" />
              {active && <span className="absolute -bottom-1 size-1.5 rounded-full bg-signal" aria-hidden="true" />}
            </Link>
          )
        })}
      </nav>

      <div className="flex flex-col items-center gap-3">
        <button type="button" onClick={logout} aria-label="Sign out" title="Sign out" className="grid size-11 place-items-center rounded-2xl text-muted-foreground hover:bg-muted">
          <LogOut className="size-5" aria-hidden="true" />
        </button>
      </div>
    </aside>
  )
}
