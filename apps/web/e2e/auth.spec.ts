import { expect, test } from "@playwright/test";

const user = { user_id: "user-1", username: "qa-user", must_change_password: false };

test("public landing page links to login", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "OWEB" })).toBeVisible();
  await page.getByRole("link", { name: /Masuk ke OWEB/ }).click();
  await expect(page).toHaveURL(new RegExp("/login$"));
  await expect(page.getByRole("heading", { name: "Masuk ke akun" })).toBeVisible();
});

test("login failure is announced accessibly", async ({ page }) => {
  await page.route("**/api/v1/auth/login", async (route) => {
    await route.fulfill({
      status: 401,
      contentType: "application/json",
      body: JSON.stringify({ error: "Kredensial tidak valid." }),
    });
  });

  await page.goto("/login");
  await page.getByLabel("Username").fill("qa-user");
  await page.getByLabel("Password").fill("incorrect-password");
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByText("Kredensial tidak valid.", { exact: true })).toBeVisible();
});

test("MFA challenge can complete and logout returns to login", async ({ page }) => {
  await page.route("**/api/v1/auth/login", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify({ mfa_required: true, challenge_token: "qa-challenge" }),
  }));
  await page.route("**/api/v1/auth/mfa/verify", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/auth/me", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify(user),
  }));
  await page.route("**/api/v1/auth/logout", (route) => route.fulfill({ status: 204 }));

  await page.goto("/login");
  await page.getByLabel("Username").fill("qa-user");
  await page.getByLabel("Password").fill("correct-password");
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByRole("heading", { name: "Verifikasi dua langkah" })).toBeVisible();
  await page.getByLabel("Kode authenticator atau recovery code").fill("123456");
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
  await expect(page.getByText("Login sebagai qa-user.")).toBeVisible();
  await page.getByRole("button", { name: "Keluar" }).click();
  await expect(page.getByRole("heading", { name: "Masuk ke akun" })).toBeVisible();
});

test("first-time MFA enrollment displays recovery codes", async ({ page }) => {
  await page.route("**/api/v1/auth/login", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify({ mfa_enrollment_required: true, challenge_token: "qa-enroll" }),
  }));
  await page.route("**/api/v1/auth/mfa/enroll/start", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify({
      secret: "QAONLYSECRET",
      provisioning_uri: "otpauth://totp/OWEB:qa-user?secret=QAONLYSECRET",
    }),
  }));
  await page.route("**/api/v1/auth/mfa/enroll/confirm", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify({ recovery_codes: ["QA-CODE-ONE", "QA-CODE-TWO"] }),
  }));
  await page.route("**/api/v1/auth/me", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify(user),
  }));

  await page.goto("/login");
  await page.getByLabel("Username").fill("qa-user");
  await page.getByLabel("Password").fill("correct-password");
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByRole("heading", { name: "Aktifkan authenticator" })).toBeVisible();
  await expect(page.getByLabel("Provisioning URI")).toHaveValue(/otpauth:/);
  await page.getByLabel("Kode 6 digit").fill("123456");
  await page.getByRole("button", { name: "Aktifkan MFA" }).click();
  await expect(page.getByRole("heading", { name: "Simpan recovery codes" })).toBeVisible();
  await expect(page.getByText("QA-CODE-ONE")).toBeVisible();
});

test("mandatory password change rejects mismatched confirmation before sending", async ({ page }) => {
  let passwordChangeRequests = 0;
  await page.route("**/api/v1/auth/login", (route) => route.fulfill({
    status: 200, contentType: "application/json", body: JSON.stringify({ authenticated: true }),
  }));
  await page.route("**/api/v1/auth/me", (route) => route.fulfill({
    status: 200,
    contentType: "application/json",
    body: JSON.stringify({ ...user, must_change_password: true }),
  }));
  await page.route("**/api/v1/auth/password/change", async (route) => {
    passwordChangeRequests += 1;
    await route.fulfill({ status: 204 });
  });

  await page.goto("/login");
  await page.getByLabel("Username").fill("qa-user");
  await page.getByLabel("Password").fill("temporary-password");
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByRole("heading", { name: "Ganti password" })).toBeVisible();
  await page.getByLabel("Password saat ini").fill("temporary-password");
  await page.getByRole("textbox", { name: "Password baru", exact: true }).fill("new-password-123");
  await page.getByLabel("Ulangi password baru").fill("different-password");
  await page.getByRole("button", { name: "Ganti password" }).click();
  await expect(page.getByText("Konfirmasi password baru tidak sama.", { exact: true })).toBeVisible();
  expect(passwordChangeRequests).toBe(0);
});
