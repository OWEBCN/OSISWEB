import { expect, test } from "@playwright/test";

test.use({ trace: "off", screenshot: "off", video: "off" });

test("real API rejects unauthenticated Operational Core reads and writes", async ({ page }) => {
  await page.goto("/login");

  const results = await page.evaluate(async () => {
    const reads = [
      "/api/v1/operations/prokers",
      "/api/v1/operations/divisions",
      "/api/v1/operations/secretariat/overview",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budgets",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/cashbook",
      "/api/v1/operations/finance/periods",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/correspondence",
      "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/documents",
      "/api/v1/operations/prokers/77777777-7777-4777-8777-777777777777/history",
      "/api/v1/operations/prokers/77777777-7777-4777-8777-777777777777/tasks",
    ];
    const readResults: Array<{ path: string; status: number }> = [];
    for (const path of reads) {
      const response = await fetch(path, { credentials: "include" });
      readResults.push({ path, status: response.status });
    }

    const writes: Array<{ path: string; method: string; body: Record<string, unknown> }> = [
      { path: "/api/v1/operations/prokers", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/budgets", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/fund-requests", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/correspondence", method: "POST", body: {} },
      { path: "/api/v1/operations/periods/11111111-1111-4111-8111-111111111111/documents", method: "POST", body: {} },
      { path: "/api/v1/operations/prokers/77777777-7777-4777-8777-777777777777/cancel", method: "POST", body: { reason: "unauthenticated test" } },
    ];
    const writeResults: Array<{ path: string; method: string; status: number }> = [];
    for (const write of writes) {
      const response = await fetch(write.path, {
        method: write.method,
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(write.body),
      });
      writeResults.push({ path: write.path, method: write.method, status: response.status });
    }
    return { reads: readResults, writes: writeResults };
  });

  expect(results.reads).toHaveLength(11);
  expect(results.reads, "unauthenticated reads must be rejected before data access").toEqual(
    results.reads.map((result) => ({ ...result, status: 401 })),
  );
  expect(results.writes).toHaveLength(6);
  expect(results.writes, "unauthenticated writes must be rejected before business mutations").toEqual(
    results.writes.map((result) => ({ ...result, status: 401 })),
  );
});
