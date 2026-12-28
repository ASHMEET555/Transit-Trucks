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

test.describe("Carrier launch journey", () => {
  test.setTimeout(240000)

  test("rate confirmation through invoice and settlement", async ({ browser }) => {
    const suffix = String(Date.now() % 1000000)
    const reg = `VH-LJ-${suffix}`
    const license = `DL-LJ-${suffix}`
    const driverEmail = `driver-lj-${suffix}@transitops.com`
    const loadRef = `RC-${suffix}`

    const admin = await rolePage(browser, ACCOUNTS.admin, "Admin")
    await apiJson(admin.page, "POST", "/fleet/vehicles", {
      registration_number: reg,
      model: "Launch Hauler",
      type: "Semi",
      max_load_capacity: 20000,
      odometer: 5000,
      acquisition_cost: 80000,
    })
    await apiJson(admin.page, "POST", "/fleet/drivers", {
      license_number: license,
      name: `Launch Driver ${suffix}`,
      license_category: "Heavy",
      license_expiry_date: "2029-12-31",
      contact_number: "555-0199",
      safety_score: 95,
    })
    await apiJson(admin.page, "POST", "/users", {
      email: driverEmail,
      password: DEMO_PASSWORD,
      role: "Driver",
      driver_license: license,
    })

    const fleet = await rolePage(browser, ACCOUNTS.fleet, "Fleet Manager")
    await fleet.page.goto("/documents")
    await fleet.page.locator('input[name="file"]').setInputFiles({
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
    await fleet.page.getByRole("button", { name: "Upload" }).click()
    await expect(fleet.page.getByText(/succeeded|failed|queued|processing/).first()).toBeVisible({ timeout: 20000 })
    await expect(fleet.page.getByLabel("Load reference")).toBeVisible({ timeout: 20000 })
    await fleet.page.getByLabel("Load reference").fill(loadRef)
    await fleet.page.getByLabel("Amount").fill("1850.00")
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

    await fleet.page.getByRole("button", { name: "Create draft trip" }).click()
    await expect(fleet.page.getByText(new RegExp(`Existing draft trip ${tripId} reused`))).toBeVisible()

    await fleet.page.goto("/trips")
    await fleet.page.getByLabel("Search trips").fill(reg)
    const draftRow = fleet.page.getByRole("row").filter({ hasText: reg })
    await expect(draftRow).toContainText("Draft")
    if (!(await draftRow.getByRole("button", { name: "Dispatch", exact: true }).isVisible())) {
      await draftRow.getByText("Actions", { exact: true }).click()
    }
    await draftRow.getByRole("button", { name: "Dispatch", exact: true }).click()
    await fleet.page.getByRole("button", { name: "Dispatch trip" }).click()
    await expect(fleet.page.getByRole("row").filter({ hasText: reg })).toContainText("Dispatched")

    await fleet.page.goto("/live-map")
    await expect(fleet.page.getByRole("heading", { name: "Live freight map" })).toBeVisible()
    await fleet.page.getByRole("searchbox", { name: "Search dispatched trucks" }).fill(reg)
    await expect(fleet.page.getByRole("button", { name: new RegExp(reg) })).toBeVisible({ timeout: 15000 })

    const driver = await rolePage(browser, driverEmail, "Driver")
    await driver.page.goto("/trips")
    await expect(driver.page.getByLabel("Search trips")).toBeVisible({ timeout: 20000 })
    await driver.page.getByLabel("Search trips").fill(reg)
    await driver.page.getByRole("button", { name: /View trip/ }).click()
    await expect(driver.page.getByLabel("Upload POD")).toBeVisible({ timeout: 15000 })
    await driver.page.getByLabel("Upload POD").setInputFiles({
      name: `pod-${suffix}.pdf`,
      mimeType: "application/pdf",
      buffer: samplePdf(["Proof of Delivery", `Load Number: ${loadRef}`, "Signed: yes"]),
    })
    await expect(driver.page.getByText(/POD uploaded/)).toBeVisible({ timeout: 15000 })

    const other = await rolePage(browser, ACCOUNTS.driver, "Driver")
    const denied = await other.page.request.post(`${API}/documents`, {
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
    const driverInvoices = await driver.page.request.get(`${API}/invoices`)
    expect([401, 403]).toContain(driverInvoices.status())
    const driverTrip = await driver.page.request.get(`${API}/trips/${tripId}`)
    expect(driverTrip.ok()).toBeTruthy()
    const driverTripBody = await driverTrip.json()
    expect(driverTripBody.revenue == null || driverTripBody.revenue === 0 || driverTripBody.revenue === undefined).toBeTruthy()

    await fleet.page.goto("/documents")
    await fleet.page.getByRole("button", { name: new RegExp(`pod-${suffix}`) }).click()
    await expect(fleet.page.getByText(/Extraction: succeeded/)).toBeVisible({ timeout: 20000 })
    await expect(fleet.page.getByLabel("Load reference")).toHaveValue(loadRef, { timeout: 20000 })
    await fleet.page.getByRole("button", { name: "Accept review" }).click()
    await expect(fleet.page.getByText(/reviewed/).first()).toBeVisible()

    await fleet.page.goto("/trips")
    await fleet.page.getByLabel("Search trips").fill(reg)
    if (!(await fleet.page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Complete", exact: true }).isVisible())) {
      await fleet.page.getByRole("row").filter({ hasText: reg }).getByText("Actions", { exact: true }).click()
    }
    await fleet.page.getByRole("row").filter({ hasText: reg }).getByRole("button", { name: "Complete", exact: true }).click()
    await fleet.page.locator("#complete-odometer").fill("5400")
    await fleet.page.locator("#complete-liters").fill("40")
    await fleet.page.locator("#complete-cost").fill("3600")
    await fleet.page.getByRole("button", { name: "Confirm completion" }).click()
    await expect(fleet.page.getByRole("row").filter({ hasText: reg })).toContainText("Completed")

    const finance = await rolePage(browser, ACCOUNTS.finance, "Financial Analyst")
    await finance.page.goto("/invoices")
    await finance.page.getByLabel("Completed trip ID").fill(tripId!)
    await finance.page.getByRole("button", { name: "Create draft" }).click()
    await expect(finance.page.getByRole("button", { name: "Issue", exact: true })).toBeVisible({ timeout: 15000 })
    await finance.page.getByRole("button", { name: "Issue", exact: true }).click()
    await expect(finance.page.getByRole("button", { name: "Download PDF packet" })).toBeVisible({ timeout: 15000 })
    const invoices = await apiJson<{ items?: { id: string; invoice_number?: string; trip_id?: number }[] }>(finance.page, "GET", "/invoices")
    const invoiceItems = invoices.items || []
    const issued = invoiceItems.find((item) => String(item.trip_id) === String(tripId)) || invoiceItems[0]
    expect(issued?.id).toBeTruthy()
    const firstIssue = await finance.page.request.post(`${API}/invoices/${issued.id}/issue`, { headers: { "Idempotency-Key": `issue-${suffix}` } })
    const secondIssue = await finance.page.request.post(`${API}/invoices/${issued.id}/issue`, { headers: { "Idempotency-Key": `issue-again-${suffix}` } })
    expect(firstIssue.ok()).toBeTruthy()
    expect(secondIssue.ok()).toBeTruthy()
    const firstBody = await firstIssue.json()
    const secondBody = await secondIssue.json()
    expect(secondBody.invoice_number).toBe(firstBody.invoice_number)

    const invoiceDownload = finance.page.waitForEvent("download")
    await finance.page.getByRole("button", { name: "Download PDF packet" }).click()
    expect((await invoiceDownload).suggestedFilename()).toMatch(/INV-.*\.pdf/)
    await finance.page.getByLabel("Payment minor units").fill("185000")
    await finance.page.getByLabel("Check or ACH reference").fill(`CHK-${suffix}`)
    await finance.page.getByRole("button", { name: "Record payment" }).click()
    await expect(finance.page.getByRole("button", { name: new RegExp(`Trip ${tripId} · paid`) })).toBeVisible({ timeout: 15000 })

    await finance.page.goto("/settlements")
    await finance.page.getByRole("button", { name: "Preview period" }).click()
    await finance.page.getByRole("button", { name: "Create settlement run" }).click()
    await expect(finance.page.getByRole("button", { name: "Approve run" })).toBeVisible({ timeout: 15000 })
    await finance.page.getByRole("button", { name: "Approve run" }).click()
    await expect(finance.page.getByRole("button", { name: "Approve run" })).toHaveCount(0, { timeout: 15000 })
    await expect(finance.page.getByRole("button", { name: "Download statement CSV" })).toBeVisible({ timeout: 15000 })
    const runs = await apiJson<{ items?: { id: string; status: string }[] }>(finance.page, "GET", "/settlement-runs")
    const approvedRun = (runs.items || []).find((run) => run.status === "approved")
    expect(approvedRun?.id).toBeTruthy()
    const replayApprove = await finance.page.request.post(`${API}/settlement-runs/${approvedRun!.id}/approve`, { headers: { "Idempotency-Key": `approve-${suffix}` } })
    expect(replayApprove.ok()).toBeTruthy()
    const csvDownload = finance.page.waitForEvent("download")
    await finance.page.getByRole("button", { name: "Download statement CSV" }).click()
    expect((await csvDownload).suggestedFilename()).toMatch(/settlement-.*\.csv/)

    await finance.page.reload()
    await finance.page.goto("/invoices")
    await expect(finance.page.getByRole("button", { name: new RegExp(`Trip ${tripId} · paid`) })).toBeVisible({ timeout: 15000 })

    await Promise.all([admin.context.close(), fleet.context.close(), driver.context.close(), other.context.close(), finance.context.close()])
  })
})
