import { expect, test } from "@playwright/test"
import { ACCOUNTS, apiJson, apiLogin, login } from "./helpers"

test.describe("Client directory persistence", () => {
  test.setTimeout(90000)

  test("create, reload, and second authorized session see the same client", async ({ page, browser }) => {
    const suffix = String(Date.now() % 1000000)
    const code = `CL-E2E-${suffix}`
    const name = `E2E Client ${suffix}`

    await login(page, ACCOUNTS.fleet, "Fleet Manager")
    await page.goto("/clients")
    await page.getByRole("button", { name: "Add client" }).click()
    await page.locator("#client-name").fill(name)
    await page.locator("#client-code").fill(code)
    await page.locator("#client-city").fill("Pune")
    await page.getByRole("button", { name: "Save client" }).click()
    await page.getByLabel("Search clients").fill(code)
    await expect(page.getByRole("row").filter({ hasText: code })).toContainText(name)

    await page.reload()
    await page.getByLabel("Search clients").fill(code)
    await expect(page.getByRole("row").filter({ hasText: code })).toContainText(name)

    const admin = await browser.newPage()
    await login(admin, ACCOUNTS.admin, "Admin")
    await admin.goto("/clients")
    await admin.getByLabel("Search clients").fill(code)
    await expect(admin.getByRole("row").filter({ hasText: code })).toContainText(name)
    await admin.close()

    await apiLogin(page, ACCOUNTS.fleet, "Fleet Manager")
    const listed = await apiJson<{ items: { code: string; name: string }[] }>(page, "GET", `/clients?q=${code}`)
    expect(listed.items.some((item) => item.code === code && item.name === name)).toBeTruthy()
  })
})
