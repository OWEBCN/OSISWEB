import { createHmac } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });
test.describe.configure({ retries: 0, timeout: 120_000 });

const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";
const adminUsername = process.env.E2E_ADMIN_RECOVERY_USERNAME ?? "oweb-e2e-admin-recovery-user";
const pembinaUsername = process.env.E2E_PEMBINA_REVIEW_USERNAME ?? "oweb-e2e-pembina-review-user";
const targetUsername = process.env.E2E_TEST_USERNAME ?? "oweb-e2e-user";
const mfaTargetUsername = process.env.E2E_MFA_RESET_TARGET_USERNAME ?? "oweb-e2e-mfa-reset-target-user";
const temporaryPassword = "temporary-password-for-admin-recovery-e2e";
const totpSecretByUser = new Map<string, Buffer>();

function decodeBase32(value: string): Buffer {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = 0;
  let accumulator = 0;
  const output: number[] = [];
  for (const character of value.replace(/=+$/g, "").toUpperCase()) {
    const digit = alphabet.indexOf(character);
    if (digit < 0) throw new Error("Invalid test TOTP secret encoding.");
    accumulator = (accumulator << 5) | digit;
    bits += 5;
    if (bits >= 8) {
      bits -= 8;
      output.push((accumulator >> bits) & 0xff);
    }
  }
  return Buffer.from(output);
}

function totp(secret: Buffer): string {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
  const digest = createHmac("sha1", secret).update(counter).digest();
  const offset = digest[digest.length - 1] & 0x0f;
  const binary = digest.readUInt32BE(offset) & 0x7fffffff;
  return String(binary % 1_000_000).padStart(6, "0");
}

async function loginOperator(page: Page, username: string): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();

  const enrollmentHeading = page.getByRole("heading", { name: "Aktifkan authenticator" });
  const mfaHeading = page.getByRole("heading", { name: "Verifikasi dua langkah" });
  await expect(page.getByRole("heading", { name: /Aktifkan authenticator|Verifikasi dua langkah/ })).toBeVisible();
  if (await enrollmentHeading.isVisible()) {
    const uri = await page.getByLabel("Provisioning URI").inputValue();
    const secretValue = new URL(uri).searchParams.get("secret");
    expect(secretValue).toBeTruthy();
    const secret = decodeBase32(secretValue!);
    totpSecretByUser.set(username, secret);
    const enrollmentStep = Math.floor(Date.now() / 30_000);
    await page.getByLabel("Kode 6 digit").fill(totp(secret));
    await page.getByRole("button", { name: "Aktifkan MFA" }).click();
    await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
    await page.getByRole("button", { name: "Keluar" }).click();
    await expect(page.getByRole("heading", { name: "Masuk ke akun" })).toBeVisible();
    while (Math.floor(Date.now() / 30_000) <= enrollmentStep) {
      await page.waitForTimeout(250);
    }

    await page.getByLabel("Username").fill(username);
    await page.getByLabel("Password").fill(password);
    await page.getByRole("button", { name: "Masuk" }).click();
  }

  await expect(mfaHeading).toBeVisible();
  const secret = totpSecretByUser.get(username);
  if (!secret) throw new Error("The isolated operator MFA factor was not enrolled in this test run.");
  await page.getByLabel("Kode authenticator atau recovery code").fill(totp(secret));
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
}

async function selectRecoveryTarget(page: Page, username: string): Promise<void> {
  await page.getByLabel("Cari akun berdasarkan username atau nama anggota").fill(username);
  await page.getByRole("button", { name: "Cari akun" }).click();
  const result = page.getByRole("button", { name: new RegExp(username) });
  await expect(result).toBeVisible();
  await result.click();
  await expect(page.getByText(new RegExp(`Akun target terpilih[\\s\\S]*${username}`))).toBeVisible();
}

test("real API Admin recovery and distinct Pembina MFA reset approval", async ({ browser }) => {
  const adminContext = await browser.newContext({
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? "http://localhost:3000",
  });
  const pembinaContext = await browser.newContext({
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? "http://localhost:3000",
  });
  const targetContext = await browser.newContext({
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? "http://localhost:3000",
  });
  const mfaTargetContext = await browser.newContext({
    baseURL: process.env.PLAYWRIGHT_BASE_URL ?? "http://localhost:3000",
  });

  try {
    const adminPage = await adminContext.newPage();
    await loginOperator(adminPage, adminUsername);
    await adminPage.goto("/admin/account-recovery");
    await expect(adminPage.getByRole("heading", { name: "Pemulihan akun" })).toBeVisible();

    await selectRecoveryTarget(adminPage, targetUsername);
    await adminPage.getByLabel("Password sementara (minimal 12 byte)").fill(temporaryPassword);
    await adminPage.getByLabel("Alasan reset password (10–500 byte)").fill(
      "Pemilik akun diverifikasi langsung oleh petugas sekolah sebelum reset password sementara.",
    );
    const passwordResetResponse = adminPage.waitForResponse((response) =>
      response.url().includes("/recover-password"),
    );
    await adminPage.getByRole("button", { name: "Reset password pengguna" }).click();
    expect((await passwordResetResponse).status()).toBe(200);
    await expect(adminPage.getByRole("status")).toContainText(
      "Pengguna wajib mengganti password saat masuk berikutnya",
    );

    const targetPage = await targetContext.newPage();
    await targetPage.goto("/login");
    await targetPage.getByLabel("Username").fill(targetUsername);
    await targetPage.getByLabel("Password").fill(temporaryPassword);
    const recoveredLogin = targetPage.waitForResponse((response) =>
      response.url().includes("/api/v1/auth/login"),
    );
    await targetPage.getByRole("button", { name: "Masuk" }).click();
    expect((await recoveredLogin).status()).toBe(200);
    await expect(targetPage.getByRole("heading", { name: "Ganti password" })).toBeVisible();
    const mustChange = await targetPage.evaluate(async () => {
      const response = await fetch("/api/v1/auth/me", { credentials: "include" });
      return response.json();
    });
    expect(mustChange.must_change_password).toBe(true);

    // Keep this authenticated session alive so the approval flow proves it is revoked.
    const mfaTargetSetupPage = await mfaTargetContext.newPage();
    await loginOperator(mfaTargetSetupPage, mfaTargetUsername);
    await expect(mfaTargetSetupPage.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

    await selectRecoveryTarget(adminPage, mfaTargetUsername);
    await adminPage.getByLabel("Alasan dan catatan verifikasi (10–500 byte)").fill(
      "Pengguna kehilangan perangkat authenticator dan identitas telah diverifikasi oleh sekolah.",
    );
    const requestResponse = adminPage.waitForResponse((response) =>
      response.url().includes("/mfa-reset-requests"),
    );
    await adminPage.getByRole("button", { name: "Kirim permintaan ke Pembina" }).click();
    expect((await requestResponse).status()).toBe(202);
    await expect(adminPage.getByRole("status")).toContainText("menunggu persetujuan Pembina");

    const pembinaPage = await pembinaContext.newPage();
    await loginOperator(pembinaPage, pembinaUsername);
    await pembinaPage.goto("/pembina/mfa-reset-requests");
    await expect(pembinaPage.getByRole("heading", { name: "Persetujuan reset MFA" })).toBeVisible();
    await expect(pembinaPage.getByText(mfaTargetUsername, { exact: true })).toBeVisible();
    await pembinaPage.getByLabel("Alasan keputusan Pembina (minimal 10 karakter)").fill(
      "Identitas dan permintaan telah diperiksa; reset disetujui sesuai prosedur pemulihan sekolah.",
    );
    const approvalResponse = pembinaPage.waitForResponse((response) =>
      response.url().includes("/mfa-reset-requests/") && response.url().endsWith("/approve"),
    );
    await pembinaPage.getByRole("button", { name: "Setujui reset" }).click();
    expect((await approvalResponse).status()).toBe(200);
    await expect(pembinaPage.getByRole("status")).toContainText("disetujui");

    // The target's pre-existing authenticated session must be invalid after approval.
    const staleSessionStatus = await mfaTargetSetupPage.evaluate(async () => {
      const response = await fetch("/api/v1/auth/me", { credentials: "include" });
      return response.status;
    });
    expect(staleSessionStatus).toBe(401);

    const mfaTargetPage = await mfaTargetContext.newPage();
    await mfaTargetPage.goto("/login");
    await mfaTargetPage.getByLabel("Username").fill(mfaTargetUsername);
    await mfaTargetPage.getByLabel("Password").fill(password);
    const afterResetLogin = mfaTargetPage.waitForResponse((response) =>
      response.url().includes("/api/v1/auth/login"),
    );
    await mfaTargetPage.getByRole("button", { name: "Masuk" }).click();
    expect((await afterResetLogin).status()).toBe(202);
    await expect(mfaTargetPage.getByRole("heading", { name: "Aktifkan authenticator" })).toBeVisible();
  } finally {
    await mfaTargetContext.close();
    await targetContext.close();
    await pembinaContext.close();
    await adminContext.close();
  }
});
