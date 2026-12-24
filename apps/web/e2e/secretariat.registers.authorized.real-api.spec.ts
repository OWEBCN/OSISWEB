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
    response.url().includes("/api/v1/operations/periods/") && response.url().endsWith("/correspondence"),
  );
  const documentsPromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/operations/periods/") && response.url().endsWith("/documents"),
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

  const correspondenceBody = await correspondenceResponse.json() as {
    items: Array<{ subject: string }>;
  };
  const documentsBody = await documentsResponse.json() as {
    items: Array<{ title: string; version_count: number }>;
  };
  expect(correspondenceBody.items.some((item) => item.subject === "Surat masuk E2E")).toBe(true);
  expect(documentsBody.items.some((item) =>
    item.title === "Dokumen surat masuk E2E" && item.version_count === 2
  )).toBe(true);

  await expect(page.getByRole("heading", { name: "Register Surat & Dokumen" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Catat surat masuk / keluar" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Surat masuk E2E", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Daftarkan metadata dokumen" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Dokumen surat masuk E2E", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Catat metadata versi dokumen" })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});
