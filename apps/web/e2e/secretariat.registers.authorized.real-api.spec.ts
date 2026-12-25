import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const username = process.env.E2E_OPERATIONS_APPROVER_USERNAME ?? "oweb-e2e-operations-approver";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";

test("real API renders Secretariat registers for a scoped reader", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  const loginResponsePromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/auth/login"),
  );
  await page.getByRole("button", { name: "Masuk" }).click();
  const loginResponse = await loginResponsePromise;
  expect(loginResponse.status()).toBe(200);
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

  const overviewPromise = page.waitForResponse((response) =>
    response.url().endsWith("/api/v1/operations/secretariat/overview"),
  );
  const correspondencePromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/operations/periods/") && new URL(response.url()).pathname.endsWith("/correspondence"),
  );
  const documentsPromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/operations/periods/") && new URL(response.url()).pathname.endsWith("/documents"),
  );
  await page.goto("/operations/secretariat/registers");
  const [overviewResponse, correspondenceResponse, documentsResponse] = await Promise.all([
    overviewPromise,
    correspondencePromise,
    documentsPromise,
  ]);

  for (const response of [overviewResponse, correspondenceResponse, documentsResponse]) {
    expect(response.status()).toBe(200);
    expect(response.headers()["cache-control"]).toBe("no-store");
  }

  // The preceding operations.workflow real-API test creates these synthetic records
  // in this same isolated database and runs before this register UI test.

  await expect(page.getByRole("heading", { name: "Register Surat & Dokumen" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Catat surat masuk / keluar" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Surat masuk E2E", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Daftarkan metadata dokumen" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Dokumen surat masuk E2E", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Catat metadata versi dokumen" })).toBeVisible();
  await expect(page.locator(".auth-error")).toHaveCount(0);
});
