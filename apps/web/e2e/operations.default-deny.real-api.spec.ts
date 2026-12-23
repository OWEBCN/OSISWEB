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
      "/api/v1/operations/divisions",
      `/api/v1/operations/prokers/${ids.proker}`,
      `/api/v1/operations/prokers/${ids.proker}/checklist/66666666-6666-4666-8666-666666666666/history`,
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/checklist-templates",
      `/api/v1/operations/prokers/${ids.proker}/eligible-members/issues`,
      `/api/v1/operations/prokers/${ids.proker}/eligible-members/tasks`,
      `/api/v1/operations/prokers/${ids.proker}/eligible-members/activities`,
      `/api/v1/operations/prokers/${ids.proker}/eligible-members/roles`,
      `/api/v1/operations/prokers/${ids.proker}/eligible-members/committee`,
      `/api/v1/operations/prokers/${ids.proker}/amendments/88888888-8888-4888-8888-888888888888`,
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
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budgets", method: "POST", body: { name: "Test" } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budgets/22222222-2222-4222-8222-222222222222/revisions", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/lines", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/lines/44444444-4444-4444-8444-444444444444", method: "PUT", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/lines/44444444-4444-4444-8444-444444444444", method: "DELETE", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/submit", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/review", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budget-revisions/33333333-3333-4333-8333-333333333333/decision", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/correspondence", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/documents", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/documents/22222222-2222-4222-8222-222222222222/versions", method: "POST", body: {} },
      { path: "/api/v1/operations/prokers", method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/submit`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/administrative-review`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/decision`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/request-changes`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/reject`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/cancel`, method: "POST", body: { reason: "Test" } },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/checklist-templates", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/checklist-templates/22222222-2222-4222-8222-222222222222/items", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/checklist-templates/22222222-2222-4222-8222-222222222222/items/33333333-3333-4333-8333-333333333333", method: "PUT", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/checklist-templates/22222222-2222-4222-8222-222222222222/publish", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/checklist-templates/22222222-2222-4222-8222-222222222222/versions", method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/checklist`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/checklist/apply-template`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/checklist/66666666-6666-4666-8666-666666666666`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/amendments`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/amendments/88888888-8888-4888-8888-888888888888/administrative-review`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/amendments/88888888-8888-4888-8888-888888888888/request-changes`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/amendments/88888888-8888-4888-8888-888888888888/approve`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/amendments/88888888-8888-4888-8888-888888888888/reject`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/activities`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}/rundown`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}/rundown/99999999-9999-4999-8999-999999999999`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}/needs`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/activities/${ids.activity}/needs/99999999-9999-4999-8999-999999999999`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/milestones`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/milestones/99999999-9999-4999-8999-999999999999`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/milestones/reorder`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/milestones/99999999-9999-4999-8999-999999999999/dependencies/88888888-8888-4888-8888-888888888888`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/milestones/99999999-9999-4999-8999-999999999999/dependencies/88888888-8888-4888-8888-888888888888`, method: "DELETE", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/issues`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/issues/${ids.issue}`, method: "PUT", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/roles`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/roles/99999999-9999-4999-8999-999999999999/end`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/committee/sections`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/committee/members`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/committee/members/99999999-9999-4999-8999-999999999999/end`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/tasks`, method: "POST", body: {} },
      { path: `/api/v1/operations/prokers/${ids.proker}/tasks/${ids.task}`, method: "PUT", body: {} },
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

  expect(results.reads).toHaveLength(37);
  expect(results.reads, "all Operational Core read endpoints must deny an ordinary account").toEqual(
    results.reads.map((result) => ({ ...result, status: 403 })),
  );
  expect(results.mutations).toHaveLength(60);
  expect(results.mutations, "all fund request mutation endpoints must deny an ordinary account").toEqual(
    results.mutations.map((result) => ({ ...result, status: 403 })),
  );
});
