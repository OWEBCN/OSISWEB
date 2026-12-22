import { expect, test, type Page } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";
const submitterUsername = process.env.E2E_OPERATIONS_SUBMITTER_USERNAME ?? "oweb-e2e-operations-submitter";
const reviewerUsername = process.env.E2E_OPERATIONS_REVIEWER_USERNAME ?? "oweb-e2e-operations-reviewer";
const approverUsername = process.env.E2E_OPERATIONS_APPROVER_USERNAME ?? "oweb-e2e-operations-approver";

async function signIn(page: Page, username: string) {
  await page.goto("/login");
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill(password);
  const loginResponsePromise = page.waitForResponse((response) =>
    response.url().includes("/api/v1/auth/login"),
  );
  await page.getByRole("button", { name: "Masuk" }).click();
  const loginResponse = await loginResponsePromise;
  expect(loginResponse.status(), `login status for ${username}`).toBe(200);
  await expect(page.getByRole("heading", { name: "Berhasil masuk" })).toBeVisible();
}

async function apiRequest(page: Page, path: string, method = "GET", body?: unknown) {
  return page.evaluate(async ({ path, method, body }) => {
    const response = await fetch(path, {
      method,
      credentials: "include",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await response.text();
    let data: any = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    return { status: response.status, data };
  }, { path, method, body });
}

test("real API completes Proker workflow with separate submitter, reviewer, approver, and immutable history", async ({ browser }) => {
  const submitterPage = await browser.newPage();
  const reviewerPage = await browser.newPage();
  const approverPage = await browser.newPage();

  try {
    await signIn(submitterPage, submitterUsername);
    const created = await apiRequest(submitterPage, "/api/v1/operations/prokers", "POST", {
      code: `E2E-WORKFLOW-${Date.now()}`,
      title: "Positive Proker workflow E2E",
      purpose: "Verify separated submit, administrative review, and approval.",
      description: "Synthetic record in disposable test database.",
    });
    expect(created.status, JSON.stringify(created)).toBe(201);
    expect(created.data?.id).toBeTruthy();

    const base = `/api/v1/operations/prokers/${created.data.id}`;
    const submit = await apiRequest(submitterPage, `${base}/submit`, "POST", {});
    expect(submit.status, JSON.stringify(submit)).toBe(200);
    expect(submit.data?.workflow_status).toBe("submitted");

    await signIn(reviewerPage, reviewerUsername);
    const review = await apiRequest(reviewerPage, `${base}/administrative-review`, "POST", {
      reason: "Administrative E2E review passed by a separate actor.",
    });
    expect(review.status, JSON.stringify(review)).toBe(200);
    expect(review.data?.workflow_status).toBe("admin_reviewed");

    await signIn(approverPage, approverUsername);
    const approve = await apiRequest(approverPage, `${base}/decision`, "POST", {
      reason: "Approval E2E passed by a separate authorized actor.",
    });
    expect(approve.status, JSON.stringify(approve)).toBe(200);
    expect(approve.data?.workflow_status).toBe("approved");

    const history = await apiRequest(approverPage, `${base}/history`);
    expect(history.status, JSON.stringify(history)).toBe(200);
    expect(history.data?.items).toHaveLength(3);
    expect(history.data?.items.map((item: { action: string }) => item.action)).toEqual([
      "submitted",
      "admin_reviewed",
      "approved",
    ]);
    const actorIDs = history.data.items.map((item: { actor_user_id: string }) => item.actor_user_id);
    expect(actorIDs.every(Boolean)).toBe(true);
    expect(new Set(actorIDs).size, "submission, administrative review, and approval must have distinct actors").toBe(3);
  } finally {
    await Promise.all([submitterPage.close(), reviewerPage.close(), approverPage.close()]);
  }
});
