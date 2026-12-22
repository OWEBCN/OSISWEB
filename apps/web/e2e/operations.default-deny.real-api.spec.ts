import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const username = process.env.E2E_LOGIN_TEST_USERNAME ?? "oweb-e2e-login-user";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";
const prokerID = "77777777-7777-4777-8777-777777777777";
const activityID = "22222222-2222-4222-8222-222222222222";
const taskID = "33333333-3333-4333-8333-333333333333";
const issueID = "55555555-5555-4555-8555-555555555555";

test("real API keeps every Operational Core area default-deny for an ordinary account", async ({ page }) => {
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

  const results = await page.evaluate(async (ids) => {
    const paths = [
      "/api/v1/operations/prokers",
      "/api/v1/operations/secretariat/overview",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budgets",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budgets/22222222-2222-4222-8222-222222222222/revisions",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/lines",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/history",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/cashbook",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/cashbook/22222222-2222-4222-8222-222222222222/history",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/history",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/correspondence",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/correspondence/22222222-2222-4222-8222-222222222222/history",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/documents",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/documents/22222222-2222-4222-8222-222222222222/versions",
      `/api/v1/operations/prokers/${ids.proker}/history`,
      `/api/v1/operations/prokers/${ids.proker}/checklist`,
      `/api/v1/operations/prokers/${ids.proker}/amendments`,
      `/api/v1/operations/prokers/${ids.proker}/tasks`,
      `/api/v1/operations/prokers/${ids.proker}/tasks/${ids.task}/history`,
      `/api/v1/operations/prokers/${ids.proker}/committee`,
      `/api/v1/operations/prokers/${ids.proker}/milestones`,
      `/api/v1/operations/prokers/${ids.proker}/activities`,
      `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}/rundown`,
      `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}/needs`,
      `/api/v1/operations/prokers/${ids.proker}/issues`,
      `/api/v1/operations/prokers/${ids.proker}/issues/${ids.issue}/history`,
      `/api/v1/operations/prokers/${ids.proker}/roles`,
    ];
    const responses: Array<{ path: string; status: number }> = [];
    for (const path of paths) {
      const response = await fetch(path, { credentials: "include" });
      responses.push({ path, status: response.status });
    }
    const mutations: Array<{ path: string; method: string; body: Record<string, unknown> }> = [
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests", method: "POST", body: { budget_revision_id: "22222222-2222-4222-8222-222222222222", budget_line_id: "33333333-3333-4333-8333-333333333333", purpose: "Test", category_code: "test", requested_amount: 100 } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444", method: "PUT", body: { purpose: "Test", category_code: "test", requested_amount: 100 } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/submit", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/cancel", method: "POST", body: { reason: "Test" } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/review", method: "POST", body: { action: "review" } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/decision", method: "POST", body: { decision: "approve" } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/verify", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests/44444444-4444-4444-8444-444444444444/disburse", method: "POST", body: { reference: "TEST" } },
    ];
    const mutationResults: Array<{ path: string; status: number }> = [];
    for (const mutation of mutations) {
      const response = await fetch(mutation.path, {
        method: mutation.method,
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(mutation.body),
      });
      mutationResults.push({ path: mutation.path, status: response.status });
    }
    return { reads: responses, mutations: mutationResults };
  }, {
    proker: prokerID,
    activity: activityID,
    task: taskID,
    issue: issueID,
  });

  expect(results.reads).toHaveLength(27);
  expect(results.reads, "all Operational Core read endpoints must deny an ordinary account").toEqual(
    results.reads.map((result) => ({ ...result, status: 403 })),
  );
  expect(results.mutations).toHaveLength(8);
  expect(results.mutations, "all fund request mutation endpoints must deny an ordinary account").toEqual(
    results.mutations.map((result) => ({ ...result, status: 403 })),
  );
});
