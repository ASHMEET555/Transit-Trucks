#!/usr/bin/env node
/**
 * Hosted/staging smoke checks. Does not print cookies or passwords.
 *
 *   node scripts/validate-hosted.mjs --base https://staging.example.com --email fleet@transitops.com --password "$SEED_PASSWORD"
 */
const args = Object.fromEntries(
  process.argv.slice(2).reduce((pairs, token, index, all) => {
    if (token.startsWith("--")) pairs.push([token.slice(2), all[index + 1]])
    return pairs
  }, []),
)

const base = (args.base || process.env.STAGING_BASE_URL || "").replace(/\/+$/, "")
const email = args.email || process.env.E2E_FM_EMAIL || "fleet@transitops.com"
const password = args.password || process.env.E2E_PASSWORD || process.env.SEED_PASSWORD || ""
const https = base.startsWith("https://")

if (!base || !password) {
  console.error("Usage: node scripts/validate-hosted.mjs --base <origin> --email <email> --password <password>")
  process.exit(2)
}

const results = []
function record(name, ok, detail) {
  results.push({ name, ok, detail })
  console.log(`${ok ? "PASS" : "FAIL"}  ${name}${detail ? ` — ${detail}` : ""}`)
}

async function request(path, options = {}) {
  const response = await fetch(`${base}${path}`, options)
  const text = await response.text()
  return { response, text }
}

function cookieFlags(setCookie) {
  const raw = setCookie || ""
  return {
    present: /transitops_session=/.test(raw),
    httpOnly: /httponly/i.test(raw),
    lax: /samesite=lax/i.test(raw),
    secure: /(?:^|;|\s)secure(?:;|$)/i.test(raw),
    raw,
  }
}

const ready = await request("/readyz")
record("readyz", ready.response.ok, `${ready.response.status} ${ready.text.slice(0, 80)}`)

const health = await request("/healthz")
record("healthz", health.response.status === 200 || health.response.status === 404, `${health.response.status}`)

const unauth = await request("/api/v1/trips")
record("protected trips", unauth.response.status === 401, `status ${unauth.response.status}`)

const login = await fetch(`${base}/api/v1/auth/login`, {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ email, password, expected_role: "Fleet Manager" }),
})
const setCookie = login.headers.getSetCookie?.().join(";") || login.headers.get("set-cookie") || ""
const flags = cookieFlags(setCookie)
record("login", login.ok, `status ${login.status}`)
record("cookie HttpOnly", flags.present && flags.httpOnly, flags.present ? "session cookie present" : "session cookie missing")
record("cookie SameSite=Lax", flags.lax, flags.lax ? "Lax" : "SameSite missing")
if (https) {
  record("cookie Secure on HTTPS", flags.secure, flags.secure ? "Secure" : "Secure missing")
} else {
  record("cookie Secure skipped on HTTP demo", true, "local HTTP demo")
}

const cookieHeader = (login.headers.getSetCookie?.() || [])
  .map((entry) => entry.split(";")[0])
  .join("; ")
const authed = { headers: { Cookie: cookieHeader } }

const me = await request("/api/v1/auth/me", authed)
record("auth/me", me.response.ok, `status ${me.response.status}`)

const live = await request("/api/v1/live/vehicles", authed)
let lowFuel = false
if (live.response.ok) {
  const body = JSON.parse(live.text)
  const truck = (body.items || []).find((item) => item.vehicle_reg === "VH-1002")
  lowFuel = Boolean(truck && (truck.alerts || []).includes("low_fuel"))
  record("live vehicles", true, `${(body.items || []).length} dispatched`)
  record("VH-1002 low fuel", lowFuel, truck ? `alerts=${(truck.alerts || []).join(",") || "none"} freshness=${truck.freshness}` : "VH-1002 not on the live board")
} else {
  record("live vehicles", false, `status ${live.response.status}`)
}

const ticketRes = await request("/api/v1/realtime/ticket", { method: "POST", headers: { Cookie: cookieHeader } })
if (ticketRes.response.ok) {
  const ticket = JSON.parse(ticketRes.text).ticket
  const wsUrl = `${base.replace(/^http/, "ws")}/api/v1/ws?ticket=${encodeURIComponent(ticket)}`
  const wsOk = await new Promise((resolve) => {
    const socket = new WebSocket(wsUrl)
    const timer = setTimeout(() => {
      socket.close()
      resolve(false)
    }, 8000)
    socket.addEventListener("open", () => {
      clearTimeout(timer)
      socket.close()
      resolve(true)
    })
    socket.addEventListener("error", () => {
      clearTimeout(timer)
      resolve(false)
    })
  })
  record("websocket upgrade", wsOk, wsOk ? "opened" : "upgrade failed")
} else {
  record("websocket upgrade", false, `ticket status ${ticketRes.response.status}`)
}

try {
  const tile = await fetch("https://tile.openstreetmap.org/3/2/3.png", {
    headers: { "User-Agent": "TransitOps-staging-check/1.0" },
  })
  record("map tiles", tile.ok, `status ${tile.status}`)
} catch (error) {
  record("map tiles", false, error instanceof Error ? error.message : "tile fetch failed")
}

const failed = results.filter((item) => !item.ok)
process.exit(failed.length ? 1 : 0)
