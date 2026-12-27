import { expect, test } from "@playwright/test"
import { ACCOUNTS, API, apiJson, apiLogin, DEMO_PASSWORD, login } from "./helpers"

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

test.describe("Carrier launch journey", () => {
  test.setTimeout(240000)

  test("rate confirmation through invoice and settlement", async ({ page }) => {
    const suffix = String(Date.now() % 1000000)
    const reg = `VH-LJ-${suffix}`
    const license = `DL-LJ-${suffix}`
    const driverEmail = `driver-lj-${suffix}@transitops.com`
    const loadRef = `RC-${suffix}`

    await apiLogin(page, ACCOUNTS.admin, "Admin")
    await apiJson(page, "POST", "/fleet/vehicles", {
      registration_number: reg,
      model: "Launch Hauler",
      type: "Semi",
      max_load_capacity: 20000,
      odometer: 5000,
      acquisition_cost: 80000,
    })
    await apiJson(page, "POST", "/fleet/drivers", {
      license_number: license,
      name: `Launch Driver ${suffix}`,
      license_category: "Heavy",
      license_expiry_date: "2029-12-31",
      contact_number: "555-0199",
      safety_score: 95,
    })
    await apiJson(page, "POST", "/users", {
      email: driverEmail,
      password: DEMO_PASSWORD,
      role: "Driver",
      driver_license: license,
    })

    await login(page, ACCOUNTS.fleet, "Fleet Manager")
    await page.goto("/documents")
    await page.locator('input[name="file"]').setInputFiles({
      name: `rate-${suffix}.pdf`,
      mimeType: "application/pdf",
      buffer: samplePdf([
        "Rate Confirmation",
        `Load Number: ${loadRef}`,
        "Bill To: Acme Traders",
        "Pickup: Reno Hub",
        "Destination: Salt Lake City Hub",
        "Rate: 1850.00 USD",
      ]),
    })
    await page.getByRole("button", { name: "Upload" }).click()
    await expect(page.getByText(/succeeded|failed|queued|processing/).first()).toBeVisible({ timeout: 20000 })
    await expect(page.getByLabel("Load reference")).toBeVisible({ timeout: 20000 })
    await page.getByLabel("Load reference").fill(loadRef)
    await page.getByLabel("Amount").fill("1850.00")
    await page.getByRole("button", { name: "Accept review" }).click()
    await expect(page.getByRole("button", { name: "Create draft trip" })).toBeVisible({ timeout: 15000 })

    await page.getByLabel("Pickup hub", { exact: true }).selectOption("Reno Hub")
    await page.getByLabel("Drop-off hub", { exact: true }).selectOption("Salt Lake City Hub")
    await page.getByLabel("Vehicle", { exact: true }).selectOption(reg)
    await page.getByLabel("Driver", { exact: true }).selectOption(license)
    await page.getByLabel("Bill-to client", { exact: true }).selectOption("seed-acme")
    await page.getByRole("button", { name: "Create draft trip" }).click()
    await expect(page.getByText(/Draft trip \d+ created/)).toBeVisible({ timeout: 15000 })
    const createdText = await page.getByText(/Draft trip \d+ created/).innerText()
    const tripId = createdText.match(/Draft trip (\d+)/)?.[1]
    expect(tripId).toBeTruthy()

    await page.getByRole("button", { name: "Create draft trip" }).click()
    await expect(page.getByText(new RegExp(`Existing draft trip ${tripId} reused`))).toBeVisible()

    await page.goto("/trips")
    await page.getByLabel("Search trips").fill(reg)
    const draftRow = page.getByRole("row").filter({ hasText: reg })
    await expect(draftRow).toContainText("Draft")
    await draftRow.getByRole("button", { name: "Dispatch" }).click()
    await page.getByRole("button", { name: "Dispatch trip" }).click()
    await expect(page.getByRole("row").filter({ hasText: reg })).toContainText("Dispatched")

    await page.goto("/live-map")
    await expect(page.getByRole("heading", { name: "Live freight map" })).toBeVisible()
    await page.getByRole("searchbox", { name: "Search dispatched trucks" }).fill(reg)
    await expect(page.getByRole("button", { name: new RegExp(reg) })).toBeVisible({ timeout: 15000 })

    await apiLogin(page, driverEmail, "Driver")
    await page.goto("/trips")
    await expect(page.getByLabel("Search trips")).toBeVisible({ timeout: 20000 })
    await page.getByLabel("Search trips").fill(reg)
    await page.getByRole("button", { name: /View trip/ }).click()
    await expect(page.getByLabel("Upload POD")).toBeVisible({ timeout: 15000 })
    await page.getByLabel("Upload POD").setInputFiles({
      name: `pod-${suffix}.pdf`,
      mimeType: "application/pdf",
      buffer: samplePdf(["Proof of Delivery", `Load Number: ${loadRef}`, "Signed: yes"]),
    })
    await expect(page.getByText(/POD uploaded/)).toBeVisible({ timeout: 15000 })

    await apiLogin(page, ACCOUNTS.driver, "Driver")
    const denied = await page.request.post(`${API}/documents`, {
      multipart: {
        doc_type: "pod",
        trip_id: tripId!,
        file: {
          name: `pod-denied-${suffix}.pdf`,
          mimeType: "application/pdf",
          buffer: samplePdf(["Proof of Delivery", `Load Number: ${loadRef}`, "Signed: yes"]),
        },
      },
      headers: { "Idempotency-Key": `deny-${suffix}` },
    })
    expect(denied.status()).toBe(403)

    await apiLogin(page, ACCOUNTS.fleet, "Fleet Manager")
    await page.goto("/documents")
    await page.getByRole("button", { name: new RegExp(`pod-${suffix}`) }).click()
    await expect(page.getByLabel("Load reference")).toHaveValue(loadRef, { timeout: 20000 })
    await page.getByRole("button", { name: "Accept review" }).click()
    await expect(page.getByText(/reviewed/).first()).toBeVisible()

    await page.goto("/trips")
    await page.getByLabel("Search trips").fill(reg)
    await page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Complete" }).click()
    await page.locator("#complete-odometer").fill("5400")
    await page.locator("#complete-liters").fill("40")
    await page.locator("#complete-cost").fill("3600")
    await page.getByRole("button", { name: "Confirm completion" }).click()
    await expect(page.getByRole("row").filter({ hasText: reg })).toContainText("Completed")

    await apiLogin(page, "finance@transitops.com", "Financial Analyst")
    await page.goto("/invoices")
    await page.getByLabel("Completed trip ID").fill(tripId!)
    await page.getByRole("button", { name: "Create draft" }).click()
    await expect(page.getByRole("button", { name: "Issue", exact: true })).toBeVisible({ timeout: 15000 })
    await page.getByRole("button", { name: "Issue", exact: true }).click()
    await expect(page.getByRole("button", { name: "Download PDF packet" })).toBeVisible({ timeout: 15000 })
    const invoiceDownload = page.waitForEvent("download")
    await page.getByRole("button", { name: "Download PDF packet" }).click()
    expect((await invoiceDownload).suggestedFilename()).toMatch(/INV-.*\.pdf/)
    await page.getByLabel("Payment minor units").fill("185000")
    await page.getByLabel("Check or ACH reference").fill(`CHK-${suffix}`)
    await page.getByRole("button", { name: "Record payment" }).click()
    await expect(page.getByText(new RegExp(`Trip ${tripId} · paid`))).toBeVisible({ timeout: 15000 })

    await page.goto("/settlements")
    await page.getByRole("button", { name: "Preview period" }).click()
    await page.getByRole("button", { name: "Create settlement run" }).click()
    await expect(page.getByRole("button", { name: "Approve run" })).toBeVisible({ timeout: 15000 })
    await page.getByRole("button", { name: "Approve run" }).click()
    await expect(page.getByText(/approved/).first()).toBeVisible({ timeout: 15000 })
    await page.getByRole("button", { name: "Approve run" }).click()
    const csvDownload = page.waitForEvent("download")
    await page.getByRole("button", { name: "Download statement CSV" }).click()
    expect((await csvDownload).suggestedFilename()).toMatch(/settlement-.*\.csv/)
  })
})
