import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const username = process.env.E2E_OPERATIONS_APPROVER_USERNAME ?? "oweb-e2e-operations-approver";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";

test("real API renders member directory for a scoped member reader", async ({ page }) => {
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

  const membersResponsePromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/organization/members?limit=50&offset=0"),
  );
  await page.goto("/organization/members");
  const membersResponse = await membersResponsePromise;
  expect(membersResponse.status()).toBe(200);
  expect(membersResponse.headers()["cache-control"]).toBe("no-store");

  await expect(page.getByRole("heading", { name: "Direktori anggota" })).toBeVisible();
  const memberLink = page.getByRole("link", { name: "E2E Operational Test Member" });
  await expect(memberLink).toBeVisible();
  await expect(page.getByText("No. anggota: E2E-OPS-MEMBER")).toBeVisible();
  await expect(page.getByText("active", { exact: true })).toBeVisible();
  await expect(page.getByText("Belum memiliki penempatan aktif.")).toBeVisible();
  const memberHref = await memberLink.getAttribute("href");
  expect(memberHref).toMatch(/^\/organization\/members\/[0-9a-f-]+$/i);
  const memberID = memberHref!.split("/").pop()!;

  const detailPath = `/api/v1/organization/members/${memberID}`;
  const detailResponsePromise = page.waitForResponse((response) =>
    response.url().endsWith(detailPath),
  );
  const appointmentHistoryPromise = page.waitForResponse((response) =>
    response.url().includes(`${detailPath}/appointment-history`),
  );
  const membershipHistoryPromise = page.waitForResponse((response) =>
    response.url().includes(`${detailPath}/membership-change-history`),
  );
  await memberLink.click();
  const [detailResponse, appointmentHistoryResponse, membershipHistoryResponse] = await Promise.all([
    detailResponsePromise,
    appointmentHistoryPromise,
    membershipHistoryPromise,
  ]);
  for (const response of [detailResponse, appointmentHistoryResponse, membershipHistoryResponse]) {
    expect(response.status()).toBe(200);
    expect(response.headers()["cache-control"]).toBe("no-store");
  }

  await expect(page.getByRole("heading", { name: "Detail anggota" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "E2E Operational Test Member" })).toBeVisible();
  await expect(page.getByText("Nomor anggota: E2E-OPS-MEMBER")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Riwayat jabatan dan divisi" })).toBeVisible();
  await expect(page.getByText("Belum ada riwayat penempatan.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Riwayat perubahan keanggotaan" })).toBeVisible();
  await expect(page.getByText("Belum ada permintaan perubahan keanggotaan.")).toBeVisible();
  await expect(page.getByText("Halaman 1 dari 1 · 0 catatan").first()).toBeVisible();
  const appointmentPagination = page.getByLabel("Navigasi halaman riwayat jabatan");
  const changePagination = page.getByLabel("Navigasi halaman riwayat perubahan keanggotaan");
  await expect(appointmentPagination.getByRole("button", { name: "Sebelumnya" })).toBeDisabled();
  await expect(appointmentPagination.getByRole("button", { name: "Berikutnya" })).toBeDisabled();
  await expect(changePagination.getByRole("button", { name: "Sebelumnya" })).toBeDisabled();
  await expect(changePagination.getByRole("button", { name: "Berikutnya" })).toBeDisabled();
});
