import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const username = process.env.E2E_LOGIN_TEST_USERNAME ?? "oweb-e2e-login-user";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";

test("real API keeps member directory default-deny for an ordinary account", async ({ page }) => {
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
  expect(membersResponse.status()).toBe(403);
  expect(membersResponse.headers()["cache-control"]).toBe("no-store");
  expect(await membersResponse.json()).toEqual({ error: "access denied" });

  await expect(page.getByRole("heading", { name: "Direktori anggota" })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveText(
    "Akun ini tidak memiliki akses ke direktori anggota.",
  );
  await expect(page.locator(".directory-list")).toHaveCount(0);
  await expect(page.getByRole("link", { name: /Buka penempatan divisi/ })).toHaveCount(0);
});
