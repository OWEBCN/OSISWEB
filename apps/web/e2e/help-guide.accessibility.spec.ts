import { expect, test } from "@playwright/test";

test("usage guide exposes named navigation and keyboard-operable sections", async ({ page }) => {
  await page.goto("/bantuan");

  await expect(page.getByRole("heading", { level: 1, name: "Panduan menggunakan OWEB" })).toBeVisible();
  const navigation = page.getByRole("navigation", { name: "Daftar panduan" });
  await expect(navigation.getByRole("link", { name: "Masuk dan keamanan akun" })).toHaveAttribute("href", "#login");
  await expect(navigation.getByRole("link", { name: "Ruang kerja Finance" })).toHaveAttribute("href", "#finance");

  const loginSection = page.locator("details#login");
  const loginSummary = loginSection.locator("summary");
  await loginSummary.focus();
  await expect(loginSummary).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(loginSection).toHaveAttribute("open", "");
  await expect(loginSection.getByRole("link", { name: "Buka halaman masuk →" })).toBeVisible();

  const memberSection = page.locator("details#anggota");
  await memberSection.locator("summary").click();
  await expect(memberSection.getByRole("link", { name: "Buka direktori anggota →" })).toHaveAttribute("href", "/organization/members");
});

test("guide sections remain discoverable without opening disclosures", async ({ page }) => {
  await page.goto("/bantuan");
  const sections = page.locator("details.guide-item");
  await expect(sections).toHaveCount(6);
  for (const id of ["login", "proker", "divisi", "finance", "sekretariat", "anggota"]) {
    const section = page.locator("details#" + id);
    await expect(section.locator("summary")).toBeVisible();
    await expect(section).not.toHaveAttribute("open", "");
  }
});
