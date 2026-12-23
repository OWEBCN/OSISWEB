import { expect, test, type Page } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const username = process.env.E2E_PASSWORD_CHANGE_USERNAME ?? "oweb-e2e-password-user";
const initialPassword = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";
const replacementPassword = `${initialPassword}-rotated-for-e2e`;

async function login(page: Page, password: string) {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  const responsePromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/auth/login"),
  );
  await page.getByRole("button", { name: "Masuk" }).click();
  return responsePromise;
}

test("real API password update rejects invalid current credential and revokes all sessions", async ({
  page,
  browser,
}) => {
  await login(page, initialPassword);
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

  const secondContext = await browser.newContext({ baseURL: process.env.PLAYWRIGHT_BASE_URL ?? "http://localhost:3000" });
  try {
    const secondPage = await secondContext.newPage();
    await login(secondPage, initialPassword);
    await expect(secondPage.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

    await page.getByRole("button", { name: "Ganti password" }).click();
    await expect(page.getByRole("heading", { name: "Ganti password" })).toBeVisible();
    await page.getByLabel("Password saat ini").fill("invalid-value-for-test");
    await page.getByLabel("Password baru", { exact: true }).fill(replacementPassword);
    await page.getByLabel("Ulangi password baru").fill(replacementPassword);
    await page.getByRole("button", { name: "Ganti password" }).click();
    await expect(page.locator("p.auth-error")).toContainText("current password is incorrect");

    await page.getByLabel("Password saat ini").fill(initialPassword);
    const changeResponsePromise = page.waitForResponse((response) =>
      response.url().includes("/api/v1/auth/password/change"),
    );
    await page.getByRole("button", { name: "Ganti password" }).click();
    const changeResponse = await changeResponsePromise;
    expect(changeResponse.status()).toBe(204);
    await expect(page.getByRole("heading", { name: "Masuk ke akun" })).toBeVisible();
    await expect(page.getByRole("status")).toContainText("Password berhasil diganti");

    const firstSession = await page.evaluate(async () => {
      const response = await fetch("/api/v1/auth/me", { credentials: "include" });
      return response.status;
    });
    const secondSession = await secondPage.evaluate(async () => {
      const response = await fetch("/api/v1/auth/me", { credentials: "include" });
      return response.status;
    });
    expect(firstSession).toBe(401);
    expect(secondSession).toBe(401);

    const oldLogin = await login(page, initialPassword);
    expect(oldLogin.status()).toBe(401);
    await expect(page.locator("p.auth-error")).toContainText("invalid username or password");

    const newLogin = await login(page, replacementPassword);
    expect(newLogin.status()).toBe(200);
    await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
    const newSession = await page.evaluate(async () => {
      const response = await fetch("/api/v1/auth/me", { credentials: "include" });
      return { status: response.status, body: await response.json() };
    });
    expect(newSession.status).toBe(200);
    expect(newSession.body.username).toBe(username);
  } finally {
    await secondContext.close();
  }
});
