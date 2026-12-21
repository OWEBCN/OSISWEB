import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off" });

const username = process.env.E2E_LOGIN_TEST_USERNAME ?? "oweb-e2e-login-user";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";

test("real Go API login creates a session cookie and logout revokes it", async ({ page, context }) => {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  const loginResponsePromise = page.waitForResponse((response) => response.url().includes("/api/v1/auth/login"));
  const meResponsePromise = page.waitForResponse((response) => response.url().includes("/api/v1/auth/me"));
  await page.getByRole("button", { name: "Masuk" }).click();
  const loginResponse = await loginResponsePromise;
  expect(loginResponse.status(), "login endpoint status").toBe(200);
  const meResponse = await meResponsePromise;
  expect(meResponse.status(), "authenticated session endpoint status").toBe(200);
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
  await expect(page.getByText(`Login sebagai ${username}.`)).toBeVisible();

  const cookies = await context.cookies();
  const sessionCookie = cookies.find((cookie) => cookie.name === "__Host-oweb_session");
  expect(sessionCookie).toBeDefined();
  expect(sessionCookie?.httpOnly).toBe(true);
  expect(sessionCookie?.secure).toBe(true);
  expect(sessionCookie?.sameSite).toBe("Lax");
  expect(sessionCookie?.path).toBe("/");

  const authenticated = await page.evaluate(async () => {
    const response = await fetch("/api/v1/auth/me", { credentials: "include" });
    return { status: response.status, body: await response.json() };
  });
  expect(authenticated.status).toBe(200);
  expect(authenticated.body.username).toBe(username);

  await page.getByRole("button", { name: "Keluar" }).click();
  await expect(page.getByRole("heading", { name: "Masuk ke akun" })).toBeVisible();

  const afterLogout = await page.evaluate(async () => {
    const response = await fetch("/api/v1/auth/me", { credentials: "include" });
    return response.status;
  });
  expect(afterLogout).toBe(401);

  await page.getByLabel("Username").fill(`${username}-invalid`);
  await page.getByLabel("Password").fill("definitely-the-wrong-password");
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.locator("p.auth-error")).toContainText("invalid username or password");
});
