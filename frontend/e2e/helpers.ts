import { expect, Page } from "@playwright/test"
import { execSync } from "node:child_process"

export const API = process.env.E2E_API_URL || "http://localhost:8000/api/v1"
export const DEMO_PASSWORD =
  process.env.E2E_PASSWORD || process.env.SEED_PASSWORD || "TransitOps2026!"

export const ACCOUNTS = {
  fleet: process.env.E2E_FM_EMAIL || "fleet@transitops.com",
  admin: process.env.E2E_ADMIN_EMAIL || "admin@transitops.com",
  driver: process.env.E2E_DRIVER_EMAIL || "driver1@transitops.com",
  safety: process.env.E2E_SAFETY_EMAIL || "safety@transitops.com",
  finance: process.env.E2E_FINANCE_EMAIL || "finance@transitops.com",
}

export async function pause(ms: number) {
  await new Promise((resolve) => setTimeout(resolve, ms))
}

export async function login(page: Page, email: string, role: string, password = DEMO_PASSWORD) {
  for (let attempt = 0; attempt < 4; attempt++) {
    await page.goto("/login")
    await page.getByRole("button", { name: role, exact: true }).click()
    await page.locator("#fleet-email").fill(email)
    await page.locator("#fleet-password").fill(password)
    await page.locator('button[type="submit"]').click()
    try {
      await page.waitForURL((url) => !url.pathname.includes("/login"), { timeout: 15000 })
      return
    } catch (error) {
      const alert = page.locator('[role="alert"]').filter({ hasText: /too many requests|locked|incorrect|failed|account/i }).first()
      const message = (await alert.count()) ? await alert.innerText() : ""
      if (!/too many requests|locked/i.test(message) || attempt === 3) {
        throw error
      }
      await pause(16000)
    }
  }
}

export async function apiLogin(page: Page, email: string, role: string, password = DEMO_PASSWORD) {
  for (let attempt = 0; attempt < 4; attempt++) {
    const response = await page.request.post(`${API}/auth/login`, {
      data: { email, password, expected_role: role },
    })
    if (response.status() === 429) {
      await pause(16000)
      continue
    }
    expect(response.ok(), await response.text()).toBeTruthy()
    return
  }
  throw new Error(`login stayed rate limited for ${email}`)
}

export async function apiJson<T>(page: Page, method: string, route: string, data?: unknown): Promise<T> {
  for (let attempt = 0; attempt < 4; attempt++) {
    const response = await page.request.fetch(`${API}${route}`, {
      method,
      data,
      headers: data ? { "Idempotency-Key": crypto.randomUUID() } : undefined,
    })
    if (response.status() === 429) {
      await pause(16000)
      continue
    }
    expect(response.status(), await response.text()).toBeLessThan(300)
    if (response.status() === 204) return undefined as T
    return response.json() as Promise<T>
  }
  throw new Error(`still rate limited for ${method} ${route}`)
}

export function cleanupE2EFixtures() {
  execSync("python ../scripts/cleanup_e2e_fixtures.py", {
    stdio: "pipe",
    env: {
      ...process.env,
      DATABASE_URL:
        process.env.E2E_DATABASE_URL ||
        process.env.DATABASE_URL ||
        "postgres://transitops:transitops@127.0.0.1:55432/transitops",
    },
  })
}

export async function chooseOption(page: Page, triggerId: string, option: string | RegExp) {
  await page.locator(`#${triggerId}`).click()
  await page.getByRole("option", { name: option }).click()
}
