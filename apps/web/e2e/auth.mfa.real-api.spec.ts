import { createHmac } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });
// This flow intentionally waits for a new 30-second TOTP step and mutates the
// dedicated MFA account. Give it enough time and avoid retrying against state
// left behind by a partially completed enrollment.
test.describe.configure({ retries: 0, timeout: 90_000 });

const username = process.env.E2E_MFA_TEST_USERNAME ?? "oweb-e2e-mfa-user";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";

async function postJSON<T>(page: Page, path: string, body: unknown): Promise<{ status: number; body: T }> {
  return page.evaluate(async ({ requestPath, requestBody }) => {
    const response = await fetch(requestPath, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(requestBody),
    });
    const result = response.status === 204 ? null : await response.json();
    return { status: response.status, body: result };
  }, { requestPath: path, requestBody: body }) as { status: number; body: T };
}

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

function totp(secret: Buffer, step: number): string {
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(step));
  const digest = createHmac("sha1", secret).update(counter).digest();
  const offset = digest[digest.length - 1] & 0x0f;
  const binary = digest.readUInt32BE(offset) & 0x7fffffff;
  return String(binary % 1_000_000).padStart(6, "0");
}

async function loginAndReachMFA(page: Page): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByRole("heading", { name: "Verifikasi dua langkah" })).toBeVisible();
}

test("real API MFA enrollment, TOTP replay protection, and single-use recovery codes", async ({ page }) => {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

  const enrollment = await postJSON<{ secret: string; provisioning_uri: string }>(
    page, "/api/v1/auth/mfa/enroll/start", {},
  );
  expect(enrollment.status).toBe(200);
  expect(enrollment.body.provisioning_uri).toContain("otpauth://totp/");
  const secret = decodeBase32(enrollment.body.secret);

  const enrollmentStep = Math.floor(Date.now() / 30_000);
  const confirmation = await postJSON<{ mfa_enabled: boolean; recovery_codes: string[] }>(
    page, "/api/v1/auth/mfa/enroll/confirm", { code: totp(secret, enrollmentStep) },
  );
  expect(confirmation.status).toBe(200);
  expect(confirmation.body.mfa_enabled).toBe(true);
  expect(confirmation.body.recovery_codes).toHaveLength(10);
  const recoveryCode = confirmation.body.recovery_codes[0];
  expect(recoveryCode).toBeTruthy();

  expect((await postJSON<null>(page, "/api/v1/auth/logout", {})).status).toBe(204);

  await loginAndReachMFA(page);
  const acceptedStep = Math.floor(Date.now() / 30_000) + 1;
  const acceptedTotp = totp(secret, acceptedStep);
  await page.getByLabel("Kode authenticator atau recovery code").fill(acceptedTotp);
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

  await postJSON<null>(page, "/api/v1/auth/logout", {});
  await loginAndReachMFA(page);
  await page.getByLabel("Kode authenticator atau recovery code").fill(acceptedTotp);
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.locator("p.auth-error")).toContainText("MFA verification failed");

  await postJSON<null>(page, "/api/v1/auth/logout", {});
  await loginAndReachMFA(page);
  await page.getByLabel("Kode authenticator atau recovery code").fill(recoveryCode);
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();

  // Rotation requires a fresh TOTP step, not the step already consumed at login.
  const lastAcceptedStep = acceptedStep;
  while (Math.floor(Date.now() / 30_000) <= lastAcceptedStep) {
    await page.waitForTimeout(250);
  }
  const rotationStep = Math.floor(Date.now() / 30_000);
  await page.getByLabel("Kode authenticator").fill(totp(secret, rotationStep));
  await page.getByRole("button", { name: "Rotasi recovery codes" }).click();
  await expect(page.getByRole("status")).toContainText("Previous recovery codes are invalid");
  const rotatedCodes = await page.locator(".recovery-panel li").allTextContents();
  expect(rotatedCodes).toHaveLength(10);
  expect(rotatedCodes).not.toContain(recoveryCode);
  const replacementCode = rotatedCodes[0];
  expect(replacementCode).toBeTruthy();

  await postJSON<null>(page, "/api/v1/auth/logout", {});
  await loginAndReachMFA(page);
  await page.getByLabel("Kode authenticator atau recovery code").fill(recoveryCode);
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.locator("p.auth-error")).toContainText("MFA verification failed");

  await postJSON<null>(page, "/api/v1/auth/logout", {});
  await loginAndReachMFA(page);
  await page.getByLabel("Kode authenticator atau recovery code").fill(replacementCode);
  await page.getByRole("button", { name: "Verifikasi" }).click();
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
});
