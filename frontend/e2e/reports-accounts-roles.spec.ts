import { expect, test } from "@playwright/test"
import { ACCOUNTS, DEMO_PASSWORD, apiLogin, login, pause } from "./helpers"

test.describe("Reports, accounts, and role boundaries", () => {
  test.setTimeout(90000)

  test("populated reports chart renders from completed trip data", async ({ page }) => {
    await login(page, ACCOUNTS.fleet, "Fleet Manager")
    await page.goto("/reports")
    await expect(page.getByRole("heading", { name: "Reports" })).toBeVisible()
    await expect(page.getByRole("heading", { name: "Distance per day" })).toBeVisible()
    await expect(page.locator("svg").first()).toBeVisible({ timeout: 15000 })
    await expect(page.getByText("No dated trips in the selected range.")).toHaveCount(0)
  })

  test("admin can create, deactivate, and reactivate an account", async ({ page, browser }) => {
    const email = `e2e-user-${Date.now()}@transitops.com`
    await login(page, ACCOUNTS.admin, "Admin")
    await page.goto("/settings")
    await page.getByRole("button", { name: "Add user" }).click()
    await page.locator("#user-email").fill(email)
    await page.locator("#user-password").fill("AccountPass123!")
    await page.locator("#user-role").click()
    await page.getByRole("option", { name: "Fleet Manager" }).click()
    await page.getByRole("button", { name: "Save user" }).click()
    await expect(page.getByRole("row").filter({ hasText: email })).toContainText("Active")

    await page.getByRole("button", { name: `Deactivate ${email}` }).click()
    await expect(page.getByRole("row").filter({ hasText: email })).toContainText("Deactivated")

    const blocked = await browser.newPage()
    await blocked.goto("/login")
    await blocked.getByRole("button", { name: "Fleet Manager", exact: true }).click()
    await blocked.locator("#fleet-email").fill(email)
    await blocked.locator("#fleet-password").fill("AccountPass123!")
    await blocked.locator('button[type="submit"]').click()
    await expect(blocked.getByRole("alert")).toBeVisible({ timeout: 10000 })
    await blocked.close()

    await page.getByRole("button", { name: `Activate ${email}` }).click()
    await expect(page.getByRole("row").filter({ hasText: email })).toContainText("Active")

    const restored = await browser.newPage()
    await login(restored, email, "Fleet Manager", "AccountPass123!")
    await restored.goto("/dashboard")
    await expect(restored).not.toHaveURL(/login/)
    await restored.close()
  })

  test("driver and safety officer stay inside their role boundaries", async ({ page }) => {
    await pause(2000)
    await login(page, ACCOUNTS.driver, "Driver")
    await page.goto("/clients")
    await expect(page.getByText("Clients are limited to Admin and Fleet Manager roles.")).toBeVisible()
    await page.goto("/trips")
    await expect(page.getByRole("button", { name: "New trip" })).toHaveCount(0)

    await page.context().clearCookies()
    await login(page, ACCOUNTS.safety, "Safety Officer")
    await page.goto("/settings")
    await expect(page.getByText("Users admin is limited to administrators.")).toBeVisible()

    await apiLogin(page, ACCOUNTS.driver, "Driver", DEMO_PASSWORD)
    const driverClients = await page.request.get(`${process.env.E2E_API_URL || "http://localhost:8000/api/v1"}/clients`)
    expect(driverClients.status()).toBe(403)
  })
})
