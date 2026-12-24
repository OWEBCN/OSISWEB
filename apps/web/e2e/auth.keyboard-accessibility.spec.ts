import { expect, test } from "@playwright/test";

test("login form follows keyboard focus order and submits with Enter", async ({ page }) => {
  let loginRequests = 0;
  await page.route("**/api/v1/auth/login", async (route) => {
    loginRequests += 1;
    await route.fulfill({
      status: 401,
      contentType: "application/json",
      body: JSON.stringify({ error: "Kredensial tidak valid." }),
    });
  });

  await page.goto("/login");
  const username = page.getByRole("textbox", { name: "Username" });
  const password = page.getByLabel("Password");
  const submit = page.getByRole("button", { name: "Masuk" });

  // Fill both required fields so native constraint validation does not block Enter submission.
  await username.fill("keyboard-test");
  await password.fill("invalid-password");
  await username.focus();
  await expect(username).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(password).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(submit).toBeFocused();
  const loginResponsePromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/auth/login"),
  );
  await submit.press("Enter");
  const loginResponse = await loginResponsePromise;
  expect(loginResponse.status()).toBe(401);
  expect(loginRequests).toBe(1);
  await expect(page.getByText("Kredensial tidak valid.", { exact: true })).toBeVisible();
});

test("required login fields prevent empty keyboard submission", async ({ page }) => {
  let loginRequests = 0;
  await page.route("**/api/v1/auth/login", async (route) => {
    loginRequests += 1;
    await route.fulfill({ status: 401, contentType: "application/json", body: "{}" });
  });

  await page.goto("/login");
  await page.getByRole("button", { name: "Masuk" }).click();

  await expect(page.getByRole("textbox", { name: "Username" })).toBeFocused();
  expect(loginRequests).toBe(0);
});
