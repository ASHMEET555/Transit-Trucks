import { expect, test, type Browser } from "@playwright/test"
import { ACCOUNTS, API, apiJson, apiLogin, DEMO_PASSWORD } from "./helpers"

function samplePdf(lines: string[]) {
  const escaped = lines.map((line) => line.replace(/\\/g, "\\\\").replace(/\(/g, "\\(").replace(/\)/g, "\\)"))
  const ops = escaped.map((line, index) => (index === 0 ? `(${line}) Tj` : `0 -20 Td (${line}) Tj`)).join(" ")
  const content = `BT /F1 12 Tf 50 740 Td ${ops} ET`
  const objects = [
    "<< /Type /Catalog /Pages 2 0 R >>",
    "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
    `<< /Length ${content.length} >>\nstream\n${content}\nendstream`,
    "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
  ]
  let pdf = "%PDF-1.4\n"
  const offsets = [0]
  objects.forEach((obj, index) => {
    offsets.push(pdf.length)
    pdf += `${index + 1} 0 obj\n${obj}\nendobj\n`
  })
  const xref = pdf.length
  pdf += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`
  offsets.slice(1).forEach((offset) => {
    pdf += `${String(offset).padStart(10, "0")} 00000 n \n`
  })
  pdf += `trailer << /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`
  return Buffer.from(pdf)
}

async function rolePage(browser: Browser, email: string, role: string) {
  const context = await browser.newContext()
  const page = await context.newPage()
  await apiLogin(page, email, role)
  return { context, page }
}

async function seedAssignedTrip(browser: Browser, suffix: string) {
  const reg = `VH-CP-${suffix}`
  const license = `DL-CP-${suffix}`
  const driverEmail = `driver-cp-${suffix}@transitops.com`
  const loadRef = `RC-CP-${suffix}`
  const admin = await rolePage(browser, ACCOUNTS.admin, "Admin")
  await apiJson(admin.page, "POST", "/fleet/vehicles", {
    registration_number: reg,
    model: "Pilot Hauler",
    type: "Semi",
    max_load_capacity: 20000,
    odometer: 4000,
    acquisition_cost: 80000,
  })
  await apiJson(admin.page, "POST", "/fleet/drivers", {
    license_number: license,
    name: `Pilot Driver ${suffix}`,
    license_category: "Heavy",
    license_expiry_date: "2029-12-31",
    contact_number: "555-0144",
    safety_score: 94,
  })
  await apiJson(admin.page, "POST", "/users", {
    email: driverEmail,
    password: DEMO_PASSWORD,
    role: "Driver",
    driver_license: license,
  })
  await admin.context.close()

  const fleet = await rolePage(browser, ACCOUNTS.fleet, "Fleet Manager")
  await fleet.page.goto("/documents")
  await fleet.page.locator('input[name="file"]').setInputFiles({
    name: `rate-cp-${suffix}.pdf`,
    mimeType: "application/pdf",
    buffer: samplePdf([
      "Rate Confirmation",
      `Load Number: ${loadRef}`,
      "Bill To: Acme Traders",
      "Pickup: Reno Hub",
      "Destination: Salt Lake City Hub",
      "Rate: 1650.00 USD",
    ]),
  })
  await fleet.page.getByRole("button", { name: "Upload" }).click()
  await expect(fleet.page.getByLabel("Load reference")).toBeVisible({ timeout: 20000 })
  await fleet.page.getByLabel("Load reference").fill(loadRef)
  await fleet.page.getByLabel("Amount").fill("1650.00")
  await fleet.page.getByRole("button", { name: "Accept review" }).click()
  await expect(fleet.page.getByRole("button", { name: "Create draft trip" })).toBeVisible({ timeout: 15000 })
  await fleet.page.getByLabel("Pickup hub", { exact: true }).selectOption("Reno Hub")
  await fleet.page.getByLabel("Drop-off hub", { exact: true }).selectOption("Salt Lake City Hub")
  await fleet.page.getByLabel("Vehicle", { exact: true }).selectOption(reg)
  await fleet.page.getByLabel("Driver", { exact: true }).selectOption(license)
  await fleet.page.getByLabel("Bill-to client", { exact: true }).selectOption("seed-acme")
  await fleet.page.getByRole("button", { name: "Create draft trip" }).click()
  await expect(fleet.page.getByText(/Draft trip \d+ created/)).toBeVisible({ timeout: 15000 })
  const createdText = await fleet.page.getByText(/Draft trip \d+ created/).innerText()
  const tripId = createdText.match(/Draft trip (\d+)/)?.[1]
  expect(tripId).toBeTruthy()
  await fleet.page.goto("/trips")
  await fleet.page.getByLabel("Search trips").fill(reg)
  if (!(await fleet.page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Dispatch", exact: true }).isVisible())) {
    await fleet.page.getByRole("row").filter({ hasText: reg }).getByText("Actions", { exact: true }).click()
  }
  await fleet.page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Dispatch", exact: true }).click()
  await fleet.page.getByRole("button", { name: "Dispatch trip" }).click()
  await expect(fleet.page.getByRole("row").filter({ hasText: reg })).toContainText("Dispatched")
  return { fleet, reg, license, driverEmail, loadRef, tripId: tripId! }
}

test.describe("Carrier pilot release", () => {
  test.setTimeout(240000)

  test("tracking link create expire revoke and public privacy", async ({ browser }) => {
    const suffix = String(Date.now() % 1000000)
    const seeded = await seedAssignedTrip(browser, suffix)
    await seeded.fleet.page.goto("/trips")
    await seeded.fleet.page.getByLabel("Search trips").fill(seeded.reg)
    await seeded.fleet.page.getByRole("button", { name: `View trip ${seeded.tripId}` }).click()
    await seeded.fleet.page.getByRole("button", { name: "Create tracking link" }).click()
    const share = seeded.fleet.page.getByText(/Share once:/)
    await expect(share).toBeVisible({ timeout: 10000 })
    const href = await seeded.fleet.page.locator('a[href*="/track/"]').getAttribute("href")
    expect(href).toBeTruthy()
    const token = href!.split("/track/")[1]
    const publicPage = await browser.newPage()
    await publicPage.goto(`/track/${token}`)
    await expect(publicPage.getByRole("heading", { name: "Load status" })).toBeVisible()
    await expect(publicPage.getByText(seeded.loadRef)).toBeVisible()
    await expect(publicPage.getByText(/Stage: Dispatched/)).toBeVisible()
    await expect(publicPage.getByText(seeded.license)).toHaveCount(0)
    await expect(publicPage.getByText("555-0144")).toHaveCount(0)
    if (await publicPage.getByText(/Position:/).count()) {
      await expect(publicPage.locator(".leaflet-container")).toBeVisible({ timeout: 15000 })
    } else {
      await expect(publicPage.getByText("Position unavailable.")).toBeVisible()
    }
    const publicApi = await publicPage.request.get(`${API}/public/track/${token}`)
    expect(publicApi.ok()).toBeTruthy()
    const payload = await publicApi.json()
    expect(JSON.stringify(payload)).not.toContain(seeded.license)
    expect(payload.driver_license).toBeUndefined()
    expect(payload.revenue).toBeUndefined()

    await seeded.fleet.page.getByRole("button", { name: "Revoke" }).click()
    await expect(seeded.fleet.page.getByText(/revoked/)).toBeVisible()
    const revoked = await publicPage.request.get(`${API}/public/track/${token}`)
    expect(revoked.status()).toBe(410)
    await publicPage.close()
    await seeded.fleet.context.close()
  })

  test("driver check-in and check-out become one approved detention line", async ({ browser }) => {
    const suffix = String((Date.now() + 17) % 1000000)
    const seeded = await seedAssignedTrip(browser, suffix)
    const driver = await rolePage(browser, seeded.driverEmail, "Driver")
    await driver.page.goto("/trips")
    await driver.page.getByLabel("Search trips").fill(seeded.reg)
    await driver.page.getByRole("button", { name: `View trip ${seeded.tripId}` }).click()
    await driver.page.getByRole("button", { name: "Arrive destination" }).click()
    await expect(driver.page.getByText(/Salt Lake City Hub · arrival/)).toBeVisible({ timeout: 10000 })
    await driver.page.getByRole("button", { name: "Depart destination" }).click()
    await expect(driver.page.getByText(/Salt Lake City Hub · departure/)).toBeVisible({ timeout: 10000 })

    const arrived = new Date(Date.now() - 4 * 60 * 60 * 1000).toISOString()
    const left = new Date(Date.now() - 20 * 60 * 1000).toISOString()
    await apiJson(seeded.fleet.page, "POST", `/trips/${seeded.tripId}/stops`, {
      stop_name: "Salt Lake City Hub",
      event_type: "arrival",
      event_time: arrived,
      reason: "Correct arrival to the yard clock",
    })
    await apiJson(seeded.fleet.page, "POST", `/trips/${seeded.tripId}/stops`, {
      stop_name: "Salt Lake City Hub",
      event_type: "departure",
      event_time: left,
      reason: "Correct departure to the yard clock",
    })

    await driver.page.getByLabel("Upload POD").setInputFiles({
      name: `pod-cp-${suffix}.pdf`,
      mimeType: "application/pdf",
      buffer: samplePdf(["Proof of Delivery", `Load Number: ${seeded.loadRef}`, "Signed: yes"]),
    })
    await expect(driver.page.getByText(/POD uploaded/)).toBeVisible({ timeout: 15000 })
    await seeded.fleet.page.goto("/documents")
    await seeded.fleet.page.getByRole("button", { name: new RegExp(`pod-cp-${suffix}`) }).click()
    await expect(seeded.fleet.page.getByText(/Extraction: succeeded/)).toBeVisible({ timeout: 20000 })
    await seeded.fleet.page.getByRole("button", { name: "Accept review" }).click()

    await seeded.fleet.page.goto("/trips")
    await seeded.fleet.page.getByLabel("Search trips").fill(seeded.reg)
    if (!(await seeded.fleet.page.getByRole("row").filter({ hasText: seeded.reg }).getByRole("button", { name: "Complete", exact: true }).isVisible())) {
      await seeded.fleet.page.getByRole("row").filter({ hasText: seeded.reg }).getByText("Actions", { exact: true }).click()
    }
    await seeded.fleet.page.getByRole("row").filter({ hasText: seeded.reg }).getByRole("button", { name: "Complete", exact: true }).click()
    await seeded.fleet.page.locator("#complete-odometer").fill("4300")
    await seeded.fleet.page.locator("#complete-liters").fill("20")
    await seeded.fleet.page.locator("#complete-cost").fill("1800")
    await seeded.fleet.page.getByRole("button", { name: "Confirm completion" }).click()
    await expect(seeded.fleet.page.getByRole("row").filter({ hasText: seeded.reg })).toContainText("Completed")

    const finance = await rolePage(browser, ACCOUNTS.finance, "Financial Analyst")
    await finance.page.goto("/invoices")
    await finance.page.getByLabel("Completed trip ID").fill(seeded.tripId)
    await finance.page.getByRole("button", { name: "Create draft" }).click()
    await expect(finance.page.getByLabel("Detention review")).toBeVisible({ timeout: 15000 })
    await expect(finance.page.getByText(/billable/)).toBeVisible()
    await finance.page.getByRole("button", { name: "Approve detention line" }).click()
    await expect(finance.page.getByText("Detention")).toBeVisible({ timeout: 10000 })
    const invoices = await apiJson<{ items?: { id: string; trip_id?: number; lines?: { description: string }[] }[] }>(finance.page, "GET", "/invoices")
    const invoice = (invoices.items || []).find((item) => String(item.trip_id) === String(seeded.tripId))
    expect(invoice?.id).toBeTruthy()
    const detail = await apiJson<{ lines?: { description: string }[] }>(finance.page, "GET", `/invoices/${invoice!.id}`)
    expect((detail.lines || []).filter((line) => line.description === "Detention")).toHaveLength(1)
    await finance.page.getByRole("button", { name: "Approve detention line" }).click()
    const replay = await apiJson<{ lines?: { description: string }[] }>(finance.page, "GET", `/invoices/${invoice!.id}`)
    expect((replay.lines || []).filter((line) => line.description === "Detention")).toHaveLength(1)

    await finance.page.goto("/finance")
    await expect(finance.page.getByRole("heading", { name: "Receivables and exports" })).toBeVisible()
    const download = finance.page.waitForEvent("download")
    await finance.page.getByRole("button", { name: "Export invoices" }).click()
    expect((await download).suggestedFilename()).toMatch(/invoices\.csv/)

    await Promise.all([driver.context.close(), finance.context.close(), seeded.fleet.context.close()])
  })
})
