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

    const task = await apiRequest(approverPage, `${base}/tasks`, "POST", {
      title: "E2E operational task",
      description: "Verify task creation and immutable event history.",
      priority: "normal",
    });
    expect(task.status, JSON.stringify(task)).toBe(201);
    expect(task.data?.id).toBeTruthy();
    const taskHistory = await apiRequest(approverPage, `${base}/tasks/${task.data.id}/history`);
    expect(taskHistory.status, JSON.stringify(taskHistory)).toBe(200);
    expect(taskHistory.data?.items?.[0]?.event_type).toBe("created");

    const milestone = await apiRequest(approverPage, `${base}/milestones`, "POST", {
      title: "E2E milestone",
      description: "Verify date-bounded milestone creation.",
      starts_on: "2026-12-20",
      due_on: "2026-12-25",
    });
    expect(milestone.status, JSON.stringify(milestone)).toBe(201);
    expect(milestone.data?.starts_on).toBe("2026-12-20");
    expect(milestone.data?.due_on).toBe("2026-12-25");

    const activity = await apiRequest(approverPage, `${base}/activities`, "POST", {
      title: "E2E activity",
      concept: "Verify activity, needs, and rundown lifecycle.",
      venue: "Test venue",
    });
    expect(activity.status, JSON.stringify(activity)).toBe(201);
    const activityBase = `${base}/activities/${activity.data.id}`;
    const need = await apiRequest(approverPage, `${activityBase}/needs`, "POST", {
      item_name: "E2E sound system",
      description: "A synthetic activity need.",
      status: "needed",
    });
    expect(need.status, JSON.stringify(need)).toBe(201);
    const needUpdate = await apiRequest(approverPage, `${activityBase}/needs/${need.data.id}`, "PUT", {
      item_name: need.data.item_name,
      description: need.data.description,
      status: "available",
      expected_updated_at: need.data.updated_at,
    });
    expect(needUpdate.status, JSON.stringify(needUpdate)).toBe(200);
    expect(needUpdate.data?.readiness_percent).toBe(100);

    const rundown = await apiRequest(approverPage, `${activityBase}/rundown`, "POST", {
      title: "E2E rundown item",
      description: "Verify ordered rundown creation.",
      location: "Main hall",
      sort_order: 0,
    });
    expect(rundown.status, JSON.stringify(rundown)).toBe(201);
    expect(rundown.data?.sort_order).toBe(0);

    const issue = await apiRequest(approverPage, `${base}/issues`, "POST", {
      title: "E2E reported issue",
      description: "Verify issue report and event history.",
      severity: "medium",
      follow_up: "Review during E2E.",
    });
    expect(issue.status, JSON.stringify(issue)).toBe(201);
    const issueHistory = await apiRequest(approverPage, `${base}/issues/${issue.data.id}/history`);
    expect(issueHistory.status, JSON.stringify(issueHistory)).toBe(200);
    expect(issueHistory.data?.items?.[0]?.event_type).toBe("reported");

    const eligibleMembers = await apiRequest(approverPage, `${base}/eligible-members/roles`);
    expect(eligibleMembers.status, JSON.stringify(eligibleMembers)).toBe(200);
    const operationalMembershipID = eligibleMembers.data?.items?.[0]?.membership_id;
    expect(operationalMembershipID).toBeTruthy();

    const committeeSection = await apiRequest(approverPage, `${base}/committee/sections`, "POST", {
      name: "E2E Committee Section",
      description: "Synthetic committee section.",
      sort_order: 0,
    });
    expect(committeeSection.status, JSON.stringify(committeeSection)).toBe(201);
    const committeeMember = await apiRequest(approverPage, `${base}/committee/members`, "POST", {
      membership_id: operationalMembershipID,
      section_id: committeeSection.data.id,
      role_label: "PIC E2E",
      is_person_in_charge: true,
    });
    expect(committeeMember.status, JSON.stringify(committeeMember)).toBe(201);
    expect(committeeMember.data?.section_id).toBe(committeeSection.data.id);

    const projectRole = await apiRequest(approverPage, `${base}/roles`, "POST", {
      membership_id: process.env.E2E_OPERATIONS_MEMBER_ID ?? "",
      role_code: "ketua_pelaksana",
      reason: "Synthetic Proker role assignment E2E.",
    });
    expect(projectRole.status, JSON.stringify(projectRole)).toBe(201);
    const endedRole = await apiRequest(approverPage, `${base}/roles/${projectRole.data.id}/end`, "POST", {
      reason: "End synthetic assignment after E2E validation.",
    });
    expect(endedRole.status, JSON.stringify(endedRole)).toBe(200);
    expect(endedRole.data?.status).toBe("ended");
  } finally {
    await Promise.all([submitterPage.close(), reviewerPage.close(), approverPage.close()]);
  }
});
