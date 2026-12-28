import { expect, test } from "@playwright/test"
import { API } from "./helpers"

test("the former public demo redirects to sign-in and opens the seeded workspace", async ({ page, context }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto("/demo?shipment=DEMO-104&step=invoice")
  await expect(page).toHaveURL(/\/login$/)
  expect(await context.cookies()).toEqual([])
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible()
  await page.getByRole("button", { name: "Sign in with demo", exact: true }).click()
  await expect(page).toHaveURL(/\/dashboard$/)
  await expect(page.getByRole("heading", { name: "Fleet operations" })).toBeVisible()
  await expect(page.getByRole("heading", { name: "Needs attention" })).toBeVisible()
  const session = await page.request.get(`${API}/auth/me`)
  expect(session.ok()).toBeTruthy()
  expect(await session.json()).toMatchObject({ role: "Fleet Manager" })
})
