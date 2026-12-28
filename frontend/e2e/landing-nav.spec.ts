import { expect, test } from "@playwright/test"

const viewports = [
  { name: "desktop", width: 1440, height: 900 },
  { name: "mobile", width: 390, height: 844 },
]

for (const vp of viewports) {
  test(`landing navigation works on ${vp.name}`, async ({ page }) => {
    await page.setViewportSize({ width: vp.width, height: vp.height })
    await page.goto("/")
    await expect(page.getByRole("heading", { name: /Control your fleet/i })).toBeVisible()
    await expect(page.getByRole("img", { name: /Semi truck driving on a desert highway/i })).toBeVisible()
    const workflow = page.getByRole("region", { name: "Follow a load from paperwork to payment" })
    await workflow.getByRole("button", { name: "Invoice", exact: true }).click()
    await expect(workflow.getByText("DEMO-INV-104", { exact: true })).toBeVisible()
    await workflow.getByRole("link", { name: "Sign in to explore" }).click()
    await expect(page).toHaveURL(/\/login$/)
    await expect(page.getByRole("button", { name: "Sign in with demo", exact: true })).toBeVisible()
    await page.goto("/")
    await expect(page.getByText(/Live fleet figures|Loading live fleet figures|Live figures unavailable/i).first()).toBeVisible()
    await page.getByRole("link", { name: "Open stat module" }).first().click()
    await expect(page).toHaveURL(/\/login\?next=|\/dashboard/)
    await page.goto("/")

    if (vp.name === "mobile") {
      await page.getByRole("button", { name: "Open navigation" }).click()
      await page.getByRole("navigation", { name: "Mobile" }).getByRole("link", { name: "Overview" }).click()
    } else {
      await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Overview" }).click()
    }
    await expect(page.locator("#cover")).toBeVisible()

    await page.getByRole("link", { name: "Sign in", exact: true }).first().click()
    await expect(page).toHaveURL(/\/login$/)
    await page.goto("/")

    await page.getByRole("link", { name: "Open live map" }).click()
    await expect(page).toHaveURL(/\/login\?next=%2Flive-map|\/login\?next=\/live-map|\/live-map/)
  })
}
