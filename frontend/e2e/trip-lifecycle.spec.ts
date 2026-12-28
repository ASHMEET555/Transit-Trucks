import { expect, test } from "@playwright/test"
import { ACCOUNTS, apiJson, apiLogin, chooseOption, cleanupE2EFixtures, login, pause } from "./helpers"

test.describe("Trip lifecycle and assignment coverage", () => {
  test.setTimeout(180000)

  test("suggest, save draft, dispatch, complete, and linked fuel expense", async ({ page }) => {
    const suffix = String(Date.now() % 1000000)
    const reg = `VH-LC-${suffix}`
    const license = `DL-LC-${suffix}`
    await apiLogin(page, ACCOUNTS.fleet, "Fleet Manager")
    await apiJson(page, "POST", "/fleet/vehicles", {
      registration_number: reg,
      model: "E2E Hauler",
      type: "Van",
      max_load_capacity: 4000,
      odometer: 12000,
      acquisition_cost: 25000,
    })
    await apiJson(page, "POST", "/fleet/drivers", {
      license_number: license,
      name: `E2E Driver ${suffix}`,
      license_category: "Van",
      license_expiry_date: "2029-12-31",
      contact_number: "555-0100",
      safety_score: 96,
    })

    await login(page, ACCOUNTS.fleet, "Fleet Manager")
    await page.goto("/trips")
    await page.getByRole("button", { name: "New trip" }).click()
    await chooseOption(page, "create-source", /New York Central Hub/)
    await chooseOption(page, "create-destination", /Chicago Logistics Hub/)
    await page.locator("#create-cargo").fill("850")
    await page.locator("#create-distance").fill("1140")
    await page.locator("#create-dispatch-toggle").uncheck()
    await page.getByRole("button", { name: "Suggest assignment" }).click()
    await expect(page.getByText(/Suggested:/)).toBeVisible({ timeout: 15000 })
    await chooseOption(page, "create-vehicle", new RegExp(reg))
    await chooseOption(page, "create-driver", new RegExp(license))
    await page.getByRole("button", { name: "Save draft" }).click()
    await expect(page.getByRole("heading", { name: "Create trip" })).toHaveCount(0)

    await page.getByLabel("Search trips").fill(reg)
    const draftRow = page.getByRole("row").filter({ hasText: reg })
    await expect(draftRow).toContainText("Draft")
    if (!(await draftRow.getByRole("button", { name: "Dispatch", exact: true }).isVisible())) {
      await draftRow.getByText("Actions", { exact: true }).click()
    }
    await draftRow.getByRole("button", { name: "Dispatch", exact: true }).click()
    await page.getByRole("button", { name: "Dispatch trip" }).click()
    await expect(page.getByRole("row").filter({ hasText: reg })).toContainText("Dispatched")

    if (!(await page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Complete", exact: true }).isVisible())) {
      await page.getByRole("row").filter({ hasText: reg }).getByText("Actions", { exact: true }).click()
    }
    await page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Complete", exact: true }).click()
    await page.locator("#complete-odometer").fill("12140")
    await page.locator("#complete-liters").fill("42")
    await page.locator("#complete-cost").fill("3900")
    await page.getByRole("button", { name: "Confirm completion" }).click()
    await expect(page.getByRole("row").filter({ hasText: reg })).toContainText("Completed")

    const trips = await apiJson<{ items?: { id: number; vehicle_reg: string }[] } | { id: number; vehicle_reg: string }[]>(
      page,
      "GET",
      "/trips/?limit=100",
    )
    const items = Array.isArray(trips) ? trips : trips.items || []
    const trip = items.find((item) => item.vehicle_reg === reg)
    expect(trip, "completed trip missing from API").toBeTruthy()

    await page.goto("/fuel-and-expenses")
    await expect(page.getByRole("heading", { name: "Fuel and expenses" })).toBeVisible()
    await page.locator("#expense-trip-filter").click()
    await page.getByRole("option", { name: new RegExp(`#${trip!.id} ·`) }).click()
    await expect(page.getByText(`Trip #${trip!.id}`).first()).toBeVisible({ timeout: 15000 })
  })

  test("assignment suggestion can use a vehicle beyond the first reference-data page", async ({ page }) => {
    cleanupE2EFixtures()
    const suffix = String(Date.now() % 1000000)
    const capacity = 500 + (Date.now() % 400)
    await apiLogin(page, ACCOUNTS.fleet, "Fleet Manager")

    for (let i = 0; i < 26; i++) {
      const n = String(i).padStart(2, "0")
      await apiJson(page, "POST", "/fleet/vehicles", {
        registration_number: `AA-E2E-${suffix}-${n}`,
        model: "Page Filler",
        type: "Van",
        max_load_capacity: 20000,
        odometer: 1000,
        acquisition_cost: 10000,
      })
      await apiJson(page, "POST", "/fleet/drivers", {
        license_number: `DL-AA-${suffix}-${n}`,
        name: `Filler Driver ${n}`,
        license_category: "Van",
        license_expiry_date: "2029-12-31",
        contact_number: "555-0101",
        safety_score: 70,
      })
      await pause(400)
    }

    const bestReg = `ZZ-E2E-${suffix}`
    const bestLic = `DL-ZZ-${suffix}`
    await apiJson(page, "POST", "/fleet/vehicles", {
      registration_number: bestReg,
      model: "Tight Fit",
      type: "Van",
      max_load_capacity: capacity,
      odometer: 800,
      acquisition_cost: 18000,
    })
    await apiJson(page, "POST", "/fleet/drivers", {
      license_number: bestLic,
      name: `Best Driver ${suffix}`,
      license_category: "Van",
      license_expiry_date: "2029-12-31",
      contact_number: "555-0102",
      safety_score: 99,
    })

    const firstPage = await apiJson<{ items: { registration_number: string }[] }>(
      page,
      "GET",
      "/fleet/vehicles?limit=25",
    )
    expect(firstPage.items.map((item) => item.registration_number)).not.toContain(bestReg)

    const suggestion = await apiJson<{ suggested_vehicle_reg: string; suggested_driver_license: string }>(
      page,
      "POST",
      "/trips/suggest",
      { cargo_weight: capacity, source_name: "New York Central Hub", destination_name: "Chicago Logistics Hub" },
    )
    expect(suggestion.suggested_vehicle_reg).toBe(bestReg)
    expect(suggestion.suggested_driver_license).toBe(bestLic)

    await login(page, ACCOUNTS.fleet, "Fleet Manager")
    await page.goto("/trips")
    await page.getByRole("button", { name: "New trip" }).click()
    await chooseOption(page, "create-source", /New York Central Hub/)
    await chooseOption(page, "create-destination", /Chicago Logistics Hub/)
    await page.locator("#create-cargo").fill(String(capacity))
    await page.locator("#create-distance").fill("1140")
    await page.locator("#create-dispatch-toggle").uncheck()
    await page.getByRole("button", { name: "Suggest assignment" }).click()
    await expect(page.getByText(new RegExp(`Suggested:.*${bestReg}`))).toBeVisible({ timeout: 15000 })
    await expect(page.locator("#create-vehicle")).toContainText(bestReg)
    await page.getByRole("button", { name: "Save draft" }).click()
    await page.getByLabel("Search trips").fill(bestReg)
    await expect(page.getByRole("row").filter({ hasText: bestReg })).toContainText("Draft")
    cleanupE2EFixtures()
  })
})
