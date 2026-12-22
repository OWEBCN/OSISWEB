import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

const username = process.env.E2E_OPERATIONS_TEST_USERNAME ?? "oweb-e2e-operations-user";
const password = process.env.E2E_TEST_PASSWORD ?? "only-for-ephemeral-test-database";

test("real API completes scoped Proker submit, administrative review, approval, and immutable history", async ({ page }) => {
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

  const result = await page.evaluate(async () => {
    const request = async (path: string, method = "GET", body?: unknown) => {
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
    };

    const created = await request("/api/v1/operations/prokers", "POST", {
      code: `E2E-WORKFLOW-${Date.now()}`,
      title: "Positive Proker workflow E2E",
      purpose: "Verify scoped submit, review, approval, and history.",
      description: "Synthetic record in disposable test database.",
    });
    if (created.status !== 201 || !created.data?.id) {
      return { created, submit: null, review: null, approve: null, history: null };
    }

    const base = `/api/v1/operations/prokers/${created.data.id}`;
    const submit = await request(`${base}/submit`, "POST", {});
    const review = submit.status === 200
      ? await request(`${base}/administrative-review`, "POST", { reason: "Administrative E2E review passed." })
      : null;
    const approve = review?.status === 200
      ? await request(`${base}/decision`, "POST", { reason: "Approval E2E passed." })
      : null;
    const history = approve?.status === 200 ? await request(`${base}/history`) : null;
    return { created, submit, review, approve, history };
  });

  expect(result.created?.status, JSON.stringify(result.created)).toBe(201);
  expect(result.submit?.status, JSON.stringify(result.submit)).toBe(200);
  expect(result.submit?.data?.workflow_status).toBe("submitted");
  expect(result.review?.status, JSON.stringify(result.review)).toBe(200);
  expect(result.review?.data?.workflow_status).toBe("admin_reviewed");
  expect(result.approve?.status, JSON.stringify(result.approve)).toBe(200);
  expect(result.approve?.data?.workflow_status).toBe("approved");
  expect(result.history?.status, JSON.stringify(result.history)).toBe(200);
  expect(result.history?.data?.items).toHaveLength(3);
  expect(result.history?.data?.items.map((item: { action: string }) => item.action)).toEqual([
    "submitted",
    "admin_reviewed",
    "approved",
  ]);
  expect(result.history?.data?.items.every((item: { actor_user_id: string }) => Boolean(item.actor_user_id))).toBe(true);
});
