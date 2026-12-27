const TOKEN_PATHS: Record<string, string> = {
  "live-map": "/live-map",
  dashboard: "/dashboard",
  trips: "/trips",
}

export function safeNextPath(raw: string | null | undefined, fallback: string): string {
  if (!raw) return fallback
  let value = raw.trim()
  try {
    value = decodeURIComponent(value)
  } catch {
    return fallback
  }
  if (TOKEN_PATHS[value]) return TOKEN_PATHS[value]
  if (!value.startsWith("/") || value.startsWith("//") || value.includes("\\") || value.includes("://")) {
    return fallback
  }
  if (value.startsWith("/login")) return fallback
  return value
}

export function loginHref(nextPath: string): string {
  return `/login?next=${encodeURIComponent(nextPath)}`
}
