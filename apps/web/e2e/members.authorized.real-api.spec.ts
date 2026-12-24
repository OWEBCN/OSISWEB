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

  const payload = (await membersResponse.json()) as {
    items: Array<{
      member_id: string;
      member_number: string | null;
      full_name: string;
      membership_status: string;
      member_status: string;
    }>;
    total: number;
  };
  const member = payload.items.find((item) => item.member_number === "E2E-OPS-MEMBER");
  expect(member).toBeTruthy();
  expect(member?.full_name).toBe("E2E Operational Test Member");
  expect(member?.member_status).toBe("active");
  expect(member?.membership_status).toBe("active");

  await expect(page.getByRole("heading", { name: "Direktori anggota" })).toBeVisible();
  const memberLink = page.getByRole("link", { name: "E2E Operational Test Member" });
  await expect(memberLink).toBeVisible();
  await expect(page.getByText("No. anggota: E2E-OPS-MEMBER")).toBeVisible();

  const detailPath = `/api/v1/organization/members/${member!.member_id}`;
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
});
