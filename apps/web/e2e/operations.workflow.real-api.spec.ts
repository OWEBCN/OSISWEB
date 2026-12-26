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

async function apiRequestRaw(page: Page, path: string, method: string, body: string) {
  return page.evaluate(async ({ path, method, body }) => {
    const response = await fetch(path, {
      method,
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body,
    });
    const text = await response.text();
    let data: any = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    return { status: response.status, data };
  }, { path, method, body });
}

test("real API renders the authorized period closeout workspace for the scoped approver", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/organization/periods");
  await expect(page.getByRole("heading", { name: "Penutupan Periode", exact: true })).toBeVisible();
  await expect(page.getByText("Periode aktif", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Tutup periode secara permanen" }).first()).toBeVisible();
});

test("real API completes Proker workflow with separate submitter, reviewer, approver, and immutable history", async ({ browser }) => {
  const submitterPage = await browser.newPage();
  const reviewerPage = await browser.newPage();
  const approverPage = await browser.newPage();

  try {
    await signIn(submitterPage, submitterUsername);
    const createPayload = {
      code: `E2E-WORKFLOW-${Date.now()}`,
      title: "Positive Proker workflow E2E",
      purpose: "Verify separated submit, administrative review, and approval.",
      description: "Synthetic record in disposable test database.",
      starts_on: "2026-12-20",
      ends_on: "2026-12-30",
    };
    const trailingCreateJSON = await apiRequestRaw(
      submitterPage,
      "/api/v1/operations/prokers",
      "POST",
      JSON.stringify(createPayload) + JSON.stringify({ unexpected: true }),
    );
    expect(trailingCreateJSON.status, JSON.stringify(trailingCreateJSON)).toBe(400);
    const created = await apiRequest(submitterPage, "/api/v1/operations/prokers", "POST", createPayload);
    expect(created.status, JSON.stringify(created)).toBe(201);
    expect(created.data?.id).toBeTruthy();

    const base = `/api/v1/operations/prokers/${created.data.id}`;
    const trailingWorkflowJSON = await apiRequestRaw(submitterPage, `${base}/submit`, "POST", "{}{}");
    expect(trailingWorkflowJSON.status, JSON.stringify(trailingWorkflowJSON)).toBe(400);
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

    // Administrative checklist items are period-bound, auditable, and concurrency-safe.
    const checklistCreate = await apiRequest(approverPage, `${base}/checklist`, "POST", {
      item_key: "proposal-document",
      title: "Dokumen proposal",
      description: "Lampiran administrasi untuk pengajuan.",
      is_required: true,
      status: "not_started",
    });
    expect(checklistCreate.status, JSON.stringify(checklistCreate)).toBe(201);
    expect(checklistCreate.data?.status).toBe("not_started");
    const dashboard = await apiRequest(approverPage, "/api/v1/operations/secretariat/overview?page=1&page_size=100");
    expect(dashboard.status, JSON.stringify(dashboard)).toBe(200);
    expect(dashboard.data?.summary?.total_prokers).toBeGreaterThan(0);
    expect(dashboard.data?.pagination?.total).toBeGreaterThan(0);
    expect(dashboard.data?.pagination?.total_pages).toBeGreaterThan(0);

    const correspondencePath = `/api/v1/operations/periods/${dashboard.data?.period_id ?? ""}/correspondence`;
    const incomingReference = `E2E-IN-${Date.now()}`;
    const incoming = await apiRequest(approverPage, correspondencePath, "POST", {
      direction: "incoming",
      reference_number: incomingReference,
      subject: "Surat masuk E2E",
      counterparty_name: "Pengirim sintetis",
      correspondence_date: "2026-12-22",
      received_at: "2026-12-22",
      notes: "Metadata-only E2E record.",
    });
    expect(incoming.status, JSON.stringify(incoming)).toBe(201);
    expect(incoming.data?.id).toBeTruthy();
    const duplicateReference = await apiRequest(approverPage, correspondencePath, "POST", {
      direction: "incoming",
      reference_number: incomingReference,
      subject: "Nomor duplikat harus ditolak",
    });
    expect(duplicateReference.status).toBe(409);
    const outgoing = await apiRequest(approverPage, correspondencePath, "POST", {
      direction: "outgoing",
      subject: "Surat keluar E2E tanpa nomor final",
      counterparty_name: "Penerima sintetis",
      correspondence_date: "2026-12-22",
      sent_at: "2026-12-22",
    });
    expect(outgoing.status, JSON.stringify(outgoing)).toBe(201);
    const correspondenceList = await apiRequest(approverPage, correspondencePath);
    expect(correspondenceList.status).toBe(200);
    expect(correspondenceList.data?.items?.length).toBeGreaterThanOrEqual(2);
    const incomingHistory = await apiRequest(approverPage, `${correspondencePath}/${incoming.data.id}/history`);
    expect(incomingHistory.status).toBe(200);
    expect(incomingHistory.data?.items?.[0]?.event_type).toBe("created");
    expect(incomingHistory.data?.items?.[0]?.after_state?.subject).toBe("Surat masuk E2E");

    const documentPath = `/api/v1/operations/periods/${dashboard.data.period_id}/documents`;
    const document = await apiRequest(approverPage, documentPath, "POST", {
      correspondence_id: incoming.data.id,
      title: "Dokumen surat masuk E2E",
      category: "correspondence",
      description: "Logical document record; no binary uploaded.",
    });
    expect(document.status, JSON.stringify(document)).toBe(201);
    const invalidDocumentChecksum = await apiRequest(approverPage, `${documentPath}/${document.data.id}/versions`, "POST", {
      file_name: "invalid-checksum.pdf",
      media_type: "application/pdf",
      checksum_sha256: "not-a-sha256",
    });
    expect(invalidDocumentChecksum.status).toBe(400);
    const documentVersionOne = await apiRequest(approverPage, `${documentPath}/${document.data.id}/versions`, "POST", {
      file_name: "surat-masuk-v1.pdf",
      media_type: "application/pdf",
      byte_size: 1024,
      checksum_sha256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      metadata_note: "Metadata only; object storage is not enabled.",
    });
    expect(documentVersionOne.status, JSON.stringify(documentVersionOne)).toBe(201);
    expect(documentVersionOne.data?.version_number).toBe(1);
    const documentVersionTwo = await apiRequest(approverPage, `${documentPath}/${document.data.id}/versions`, "POST", {
      file_name: "surat-masuk-v2.pdf",
      media_type: "application/pdf",
      byte_size: 2048,
      metadata_note: "New immutable metadata version.",
    });
    expect(documentVersionTwo.status, JSON.stringify(documentVersionTwo)).toBe(201);
    expect(documentVersionTwo.data?.version_number).toBe(2);
    const documentVersions = await apiRequest(approverPage, `${documentPath}/${document.data.id}/versions`);
    expect(documentVersions.status).toBe(200);
    expect(documentVersions.data?.items?.map((item: { version_number: number }) => item.version_number)).toEqual([2, 1]);
    const documents = await apiRequest(approverPage, documentPath);
    expect(documents.status).toBe(200);
    expect(documents.data?.items?.some((item: { id: string; version_count: number }) => item.id === document.data.id && item.version_count === 2)).toBe(true);

    await approverPage.goto("/operations/secretariat/registers");
    await expect(approverPage.getByRole("heading", { name: "Register Surat & Dokumen" })).toBeVisible();
    await expect(approverPage.getByRole("heading", { name: "Catat surat masuk / keluar" })).toBeVisible();
    await expect(approverPage.getByText("File tidak diunggah", { exact: false })).toBeVisible();
    const correspondenceSearch = approverPage.getByRole("textbox", { name: "Cari surat" });
    await correspondenceSearch.fill("Surat masuk E2E");
    await expect(approverPage.getByRole("heading", { name: /Daftar surat/ })).toBeVisible();
    await expect(approverPage.getByRole("cell", { name: "Surat masuk E2E", exact: true })).toBeVisible();
    await approverPage.getByRole("textbox", { name: "Cari dokumen" }).fill("Dokumen surat masuk E2E");
    await expect(approverPage.getByRole("heading", { name: /Daftar dokumen/ })).toBeVisible();
    await expect(approverPage.getByRole("cell", { name: "Dokumen surat masuk E2E", exact: true })).toBeVisible();
    expect(dashboard.data?.items?.some((item: { id: string }) => item.id === created.data.id)).toBe(true);
    const incompleteQueue = await apiRequest(approverPage, "/api/v1/operations/secretariat/overview?queue=incomplete");
    expect(incompleteQueue.status, JSON.stringify(incompleteQueue)).toBe(200);
    expect(incompleteQueue.data?.items?.some((item: { id: string }) => item.id === created.data.id)).toBe(true);
    const invalidDashboardPage = await apiRequest(approverPage, "/api/v1/operations/secretariat/overview?page=0");
    expect(invalidDashboardPage.status).toBe(400);
    const checklistSubmit = await apiRequest(approverPage, `${base}/checklist/${checklistCreate.data.id}`, "PUT", {
      title: checklistCreate.data.title,
      description: checklistCreate.data.description,
      is_required: checklistCreate.data.is_required,
      status: "in_progress",
      expected_updated_at: checklistCreate.data.updated_at,
    });
    expect(checklistSubmit.status, JSON.stringify(checklistSubmit)).toBe(200);
    const checklistSent = await apiRequest(approverPage, `${base}/checklist/${checklistCreate.data.id}`, "PUT", {
      title: checklistSubmit.data.title,
      description: checklistSubmit.data.description,
      is_required: checklistSubmit.data.is_required,
      status: "submitted",
      expected_updated_at: checklistSubmit.data.updated_at,
    });
    expect(checklistSent.status, JSON.stringify(checklistSent)).toBe(200);
    const checklistAccepted = await apiRequest(approverPage, `${base}/checklist/${checklistCreate.data.id}`, "PUT", {
      title: checklistSent.data.title,
      description: checklistSent.data.description,
      is_required: checklistSent.data.is_required,
      status: "accepted",
      expected_updated_at: checklistSent.data.updated_at,
    });
    expect(checklistAccepted.status, JSON.stringify(checklistAccepted)).toBe(200);
    const checklistReopen = await apiRequest(approverPage, `${base}/checklist/${checklistCreate.data.id}`, "PUT", {
      title: checklistAccepted.data.title,
      description: checklistAccepted.data.description,
      is_required: checklistAccepted.data.is_required,
      status: "needs_revision",
      expected_updated_at: checklistAccepted.data.updated_at,
    });
    expect(checklistReopen.status, JSON.stringify(checklistReopen)).toBe(409);
    const checklistList = await apiRequest(approverPage, `${base}/checklist`);
    expect(checklistList.status, JSON.stringify(checklistList)).toBe(200);
    expect(checklistList.data?.items?.some((item: { id: string }) => item.id === checklistCreate.data.id)).toBe(true);
    expect(checklistList.data?.summary).toEqual({
      required_total: 1,
      required_accepted: 1,
      required_complete: true,
    });
    const checklistHistory = await apiRequest(approverPage, `${base}/checklist/${checklistCreate.data.id}/history`);
    expect(checklistHistory.status, JSON.stringify(checklistHistory)).toBe(200);
    expect(checklistHistory.data?.items?.map((item: { event_type: string }) => item.event_type)).toEqual([
      "created", "updated", "updated", "updated",
    ]);

    // Period templates are draft-editable, immutable after publish, versioned,
    // and applied as independent Proker checklist snapshots.
    const templatesBase = `/api/v1/operations/periods/${checklistCreate.data.period_id}/checklist-templates`;
    const template = await apiRequest(approverPage, templatesBase, "POST", {
      template_key: `E2E-CHECKLIST-${Date.now()}`,
      name: "E2E administrative checklist",
      description: "Synthetic period template.",
    });
    expect(template.status, JSON.stringify(template)).toBe(201);
    const templateItem = await apiRequest(approverPage, `${templatesBase}/${template.data.id}/items`, "POST", {
      item_key: "budget-plan",
      title: "Rencana anggaran",
      description: "Lampiran anggaran kegiatan.",
      is_required: true,
      due_offset_days: 14,
      sort_order: 1,
    });
    expect(templateItem.status, JSON.stringify(templateItem)).toBe(201);
    const templateDraftEdit = await apiRequest(approverPage,
      `${templatesBase}/${template.data.id}/items/${templateItem.data.id}`, "PUT", {
        item_key: "budget-plan",
        title: "Rencana anggaran draft",
        description: "Lampiran anggaran kegiatan.",
        is_required: true,
        due_offset_days: 14,
        sort_order: 1,
      });
    expect(templateDraftEdit.status, JSON.stringify(templateDraftEdit)).toBe(200);
    const deniedTemplateRead = await apiRequest(submitterPage, templatesBase);
    expect(deniedTemplateRead.status, JSON.stringify(deniedTemplateRead)).toBe(403);
    const templatePublish = await apiRequest(approverPage, `${templatesBase}/${template.data.id}/publish`, "POST", {});
    expect(templatePublish.status, JSON.stringify(templatePublish)).toBe(200);
    const publishedList = await apiRequest(approverPage, templatesBase);
    expect(publishedList.status, JSON.stringify(publishedList)).toBe(200);
    expect(publishedList.data?.items?.find((item: { id: string }) => item.id === template.data.id)?.status).toBe("published");
    const publishedItemMutation = await apiRequest(approverPage,
      `${templatesBase}/${template.data.id}/items/${templateItem.data.id}`, "PUT", {
        item_key: "budget-plan",
        title: "Must not mutate published item",
        description: "Immutable check.",
        is_required: true,
        due_offset_days: 14,
        sort_order: 1,
      });
    expect(publishedItemMutation.status, JSON.stringify(publishedItemMutation)).toBe(409);

    const templateVersion = await apiRequest(approverPage, `${templatesBase}/${template.data.id}/versions`, "POST", {});
    expect(templateVersion.status, JSON.stringify(templateVersion)).toBe(201);
    expect(templateVersion.data?.version_number).toBe(2);
    const copiedDraftItems = await apiRequest(approverPage, templatesBase);
    const copiedTemplate = copiedDraftItems.data?.items?.find((item: { id: string }) => item.id === templateVersion.data.id);
    expect(copiedTemplate?.items).toHaveLength(1);
    const changedTemplateItem = await apiRequest(approverPage,
      `${templatesBase}/${templateVersion.data.id}/items/${copiedTemplate.items[0].id}`, "PUT", {
        item_key: "budget-plan",
        title: "Rencana anggaran diperbarui",
        description: "Versi kedua.",
        is_required: false,
        due_offset_days: 21,
        sort_order: 1,
      });
    expect(changedTemplateItem.status, JSON.stringify(changedTemplateItem)).toBe(200);
    const versionPublish = await apiRequest(approverPage, `${templatesBase}/${templateVersion.data.id}/publish`, "POST", {});
    expect(versionPublish.status, JSON.stringify(versionPublish)).toBe(200);
    const versionsAfterPublish = await apiRequest(approverPage, templatesBase);
    expect(versionsAfterPublish.data?.items?.find((item: { id: string }) => item.id === template.data.id)?.status).toBe("retired");
    expect(versionsAfterPublish.data?.items?.find((item: { id: string }) => item.id === templateVersion.data.id)?.status).toBe("published");

    const appliedTemplate = await apiRequest(approverPage, `${base}/checklist/apply-template`, "POST", {
      template_id: templateVersion.data.id,
    });
    expect(appliedTemplate.status, JSON.stringify(appliedTemplate)).toBe(201);
    expect(appliedTemplate.data?.created_items).toBe(1);
    const checklistAfterTemplate = await apiRequest(approverPage, `${base}/checklist`);
    expect(checklistAfterTemplate.data?.items?.some((item: { item_key: string; title: string }) =>
      item.item_key === "budget-plan" && item.title === "Rencana anggaran diperbarui")).toBe(true);
    const duplicateTemplateApply = await apiRequest(approverPage, `${base}/checklist/apply-template`, "POST", {
      template_id: templateVersion.data.id,
    });
    expect(duplicateTemplateApply.status, JSON.stringify(duplicateTemplateApply)).toBe(409);

    // Approved-Proker amendments create a new immutable version only after final approval.
    const amendment = await apiRequest(submitterPage, `${base}/amendments`, "POST", {
      reason: "Synthetic schedule and purpose adjustment.",
      title: "Positive Proker workflow E2E — amended",
      purpose: "Verify approved amendment creates a new version.",
      description: "Amended synthetic record in disposable test database.",
      starts_on: "2026-12-21",
      ends_on: "2026-12-31",
    });
    expect(amendment.status, JSON.stringify(amendment)).toBe(201);
    expect(amendment.data?.status).toBe("submitted");
    const amendmentReview = await apiRequest(reviewerPage, `${base}/amendments/${amendment.data.id}/administrative-review`, "POST", {
      reason: "Amendment administrative review passed.",
    });
    expect(amendmentReview.status, JSON.stringify(amendmentReview)).toBe(200);
    expect(amendmentReview.data?.status).toBe("admin_reviewed");
    const amendmentApproval = await apiRequest(approverPage, `${base}/amendments/${amendment.data.id}/approve`, "POST", {
      reason: "Amendment approved after review.",
    });
    expect(amendmentApproval.status, JSON.stringify(amendmentApproval)).toBe(200);
    expect(amendmentApproval.data?.status).toBe("approved");
    const amendmentDetail = await apiRequest(approverPage, `${base}/amendments/${amendment.data.id}`);
    expect(amendmentDetail.status, JSON.stringify(amendmentDetail)).toBe(200);
    expect(amendmentDetail.data?.status).toBe("approved");
    expect(amendmentDetail.data?.proposed_snapshot?.title).toContain("amended");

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
    const dependentMilestone = await apiRequest(approverPage, `${base}/milestones`, "POST", {
      title: "E2E dependent milestone",
      description: "Must wait for prerequisite completion.",
      starts_on: "2026-12-26",
      due_on: "2026-12-27",
    });
    expect(dependentMilestone.status, JSON.stringify(dependentMilestone)).toBe(201);
    const dependency = await apiRequest(approverPage, `${base}/milestones/${dependentMilestone.data.id}/dependencies/${milestone.data.id}`, "POST", {});
    expect(dependency.status, JSON.stringify(dependency)).toBe(201);
    const cycle = await apiRequest(approverPage, `${base}/milestones/${milestone.data.id}/dependencies/${dependentMilestone.data.id}`, "POST", {});
    expect(cycle.status, JSON.stringify(cycle)).toBe(409);
    const blockedCompletion = await apiRequest(approverPage, `${base}/milestones/${dependentMilestone.data.id}`, "PUT", {
      title: dependentMilestone.data.title,
      description: dependentMilestone.data.description,
      starts_on: dependentMilestone.data.starts_on,
      due_on: dependentMilestone.data.due_on,
      status: "done",
      expected_updated_at: dependentMilestone.data.updated_at,
    });
    expect(blockedCompletion.status, JSON.stringify(blockedCompletion)).toBe(409);
    const prerequisiteDone = await apiRequest(approverPage, `${base}/milestones/${milestone.data.id}`, "PUT", {
      title: milestone.data.title,
      description: milestone.data.description,
      starts_on: milestone.data.starts_on,
      due_on: milestone.data.due_on,
      status: "done",
      expected_updated_at: milestone.data.updated_at,
    });
    expect(prerequisiteDone.status, JSON.stringify(prerequisiteDone)).toBe(200);
    const dependentDone = await apiRequest(approverPage, `${base}/milestones/${dependentMilestone.data.id}`, "PUT", {
      title: dependentMilestone.data.title,
      description: dependentMilestone.data.description,
      starts_on: dependentMilestone.data.starts_on,
      due_on: dependentMilestone.data.due_on,
      status: "done",
      expected_updated_at: dependentMilestone.data.updated_at,
    });
    expect(dependentDone.status, JSON.stringify(dependentDone)).toBe(200);
    const staleMilestoneUpdate = await apiRequest(approverPage, `${base}/milestones/${milestone.data.id}`, "PUT", {
      title: "Stale overwrite must fail",
      description: milestone.data.description,
      starts_on: milestone.data.starts_on,
      due_on: milestone.data.due_on,
      status: "done",
      expected_updated_at: milestone.data.updated_at,
    });
    expect(staleMilestoneUpdate.status, JSON.stringify(staleMilestoneUpdate)).toBe(409);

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
    const resolvedIssue = await apiRequest(approverPage, `${base}/issues/${issue.data.id}`, "PUT", {
      title: issue.data.title,
      description: issue.data.description,
      severity: issue.data.severity,
      status: "resolved",
      follow_up: "Resolution verified by synthetic E2E.",
      expected_updated_at: issue.data.updated_at,
    });
    expect(resolvedIssue.status, JSON.stringify(resolvedIssue)).toBe(200);
    expect(resolvedIssue.data?.resolved_at).toBeTruthy();
    const closedIssue = await apiRequest(approverPage, `${base}/issues/${issue.data.id}`, "PUT", {
      title: resolvedIssue.data.title,
      description: resolvedIssue.data.description,
      severity: resolvedIssue.data.severity,
      status: "closed",
      follow_up: "Closure verified by synthetic E2E.",
      expected_updated_at: resolvedIssue.data.updated_at,
    });
    expect(closedIssue.status, JSON.stringify(closedIssue)).toBe(200);
    const reopenedIssue = await apiRequest(approverPage, `${base}/issues/${issue.data.id}`, "PUT", {
      title: closedIssue.data.title,
      description: closedIssue.data.description,
      severity: closedIssue.data.severity,
      status: "open",
      follow_up: "A closed issue must not reopen.",
      expected_updated_at: closedIssue.data.updated_at,
    });
    expect(reopenedIssue.status, JSON.stringify(reopenedIssue)).toBe(409);
    const finalIssueHistory = await apiRequest(approverPage, `${base}/issues/${issue.data.id}/history`);
    expect(finalIssueHistory.status, JSON.stringify(finalIssueHistory)).toBe(200);
    expect(finalIssueHistory.data?.items?.map((item: { event_type: string }) => item.event_type)).toEqual(["reported", "resolved", "closed"]);

    const eligibleMembers = await apiRequest(approverPage, `${base}/eligible-members/roles`);
    expect(eligibleMembers.status, JSON.stringify(eligibleMembers)).toBe(200);
    const issueEligibleMembers = await apiRequest(approverPage, `${base}/eligible-members/issues`);
    expect(issueEligibleMembers.status, JSON.stringify(issueEligibleMembers)).toBe(200);
    expect(issueEligibleMembers.data?.items).toEqual(eligibleMembers.data?.items);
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
      membership_id: operationalMembershipID,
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

test("real API sends no-store headers on private Secretariat collection reads", async ({ page }) => {
  await signIn(page, approverUsername);
  const result = await page.evaluate(async () => {
    const dashboard = await fetch("/api/v1/operations/secretariat/overview?page=1&page_size=1", {
      credentials: "include",
    });
    const dashboardBody = await dashboard.json();
    const periodID = dashboardBody.period_id;
    const paths = [
      "/api/v1/operations/secretariat/overview?page=1&page_size=1",
      `/api/v1/operations/periods/${periodID}/correspondence`,
      `/api/v1/operations/periods/${periodID}/documents`,
    ];
    const responses = [];
    for (const path of paths) {
      const response = await fetch(path, { credentials: "include" });
      responses.push({
        path,
        status: response.status,
        cacheControl: response.headers.get("cache-control"),
      });
    }
    return { periodID, responses };
  });
  expect(result.periodID).toBeTruthy();
  expect(result.responses).toHaveLength(3);
  for (const response of result.responses) {
    expect(response.status, `${response.path} status`).toBe(200);
    expect(response.cacheControl?.toLowerCase(), `${response.path} Cache-Control`).toContain("no-store");
  }

  const divisions = await apiRequest(page, "/api/v1/operations/divisions");
  expect(divisions.status, JSON.stringify(divisions)).toBe(200);
  expect(Array.isArray(divisions.data?.items)).toBe(true);
  const prokers = await apiRequest(page, "/api/v1/operations/prokers");
  expect(prokers.status, JSON.stringify(prokers)).toBe(200);
  expect(Array.isArray(prokers.data?.items)).toBe(true);
  await page.goto("/operations/divisions");
  await expect(page.getByRole("heading", { name: "Ruang kerja divisi", exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Daftar ruang kerja divisi" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Daftar Proker lintas divisi" })).toBeVisible();
  await expect(page.getByLabel("Cari Proker")).toBeVisible();
  await expect(page.getByLabel("Filter divisi")).toBeVisible();
  await expect(page.getByLabel("Status Proker")).toBeVisible();
  await expect(page.getByLabel("Urutkan")).toBeVisible();
  await page.getByLabel("Cari Proker").fill("E2E-OPS-DEFAULT-DENY");
  await expect(page.getByText("E2E-OPS-DEFAULT-DENY")).toBeVisible();
  await page.getByLabel("Cari Proker").fill("");
  await page.getByLabel("Status Proker").selectOption("active");
  await page.getByRole("button", { name: "Reset filter" }).click();
  await expect(page.getByLabel("Status Proker")).toHaveValue("all");
  await expect(page.getByRole("button", { name: "Muat ulang" })).toBeVisible();
  await expect(page.getByRole("link", { name: /Daftar Proker/ }).first()).toBeVisible();
  await expect(page.getByRole("link", { name: "Buka kesiapan kegiatan →" })).toHaveAttribute("href", "/operations/divisions/event-readiness");
  await expect(page.getByRole("link", { name: "Buka portofolio operasional →" })).toHaveAttribute("href", "/operations/divisions/activity-portfolio");
  await expect(page.locator("main").getByRole("link", { name: "Buka kesiapan kegiatan →" })).toBeVisible();
  await expect(page.locator("main").getByRole("link", { name: "Buka portofolio operasional →" })).toBeVisible();
  if (divisions.data.items.length > 0) {
    await expect(page.getByRole("heading", { name: divisions.data.items[0].name })).toBeVisible();
  }
  const pageText = await page.locator("main").innerText();
  expect(pageText).not.toMatch(/catatan coaching|nomor telepon|email pribadi|saldo kas|bukti pembayaran/i);
});

test("real API renders budget versus actual with dual permission and category currency matching", async ({ page }) => {
  await signIn(page, approverUsername);
  const periods = await apiRequest(page, "/api/v1/operations/finance/periods?permission=finance.budget.read");
  expect(periods.status, JSON.stringify(periods)).toBe(200);
  expect(periods.data.items.length).toBeGreaterThan(0);
  const periodID = periods.data.items[0].id;
  const report = await apiRequest(page, "/api/v1/operations/periods/" + periodID + "/budgets/actuals");
  expect(report.status, JSON.stringify(report)).toBe(200);
  expect(report.data.period_id).toBe(periodID);
  expect(report.data.matching).toBe("exact_currency_and_category_code");
  expect(report.data.budget_basis).toBe("latest_approved_revision_per_plan");
  expect(report.data.actual_basis).toBe("all_cashbook_outflows_in_period");
  expect(Array.isArray(report.data.items)).toBe(true);
  for (const item of report.data.items) {
    expect(item.currency_code).toMatch(/^[A-Z]{3}$/);
    expect(typeof item.category_code).toBe("string");
    expect(typeof item.planned_amount).toBe("string");
    expect(typeof item.actual_amount).toBe("string");
    expect(typeof item.variance_amount).toBe("string");
    expect(typeof item.has_budget).toBe("boolean");
    expect(typeof item.has_actual).toBe("boolean");
  }
  await page.goto("/operations/finance/budget-vs-actual");
  await expect(page.getByRole("heading", { name: "Budget vs Actual" })).toBeVisible();
  await expect(page.getByLabel("Periode", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Mata uang")).toBeVisible();
  await expect(page.getByLabel("Cari kategori")).toBeVisible();
  await expect(page.getByLabel("Cakupan data")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Ringkasan per mata uang" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Rincian kategori" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Ekspor CSV" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Cetak / Simpan PDF" })).toBeVisible();
  const excelButton = page.getByRole("button", { name: "Ekspor Excel (.xlsx)" });
  await expect(excelButton).toBeVisible();
  if (report.data.items.length > 0) {
    const downloadPromise = page.waitForEvent("download");
    await excelButton.click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("laporan-budget-vs-actual.xlsx");
    const stream = await download.createReadStream();
    expect(stream).not.toBeNull();
    let header = "";
    for await (const chunk of stream!) header += chunk.toString("latin1");
    expect(header.startsWith("PK")).toBe(true);
  } else {
    await expect(excelButton).toBeDisabled();
  }
});

test("real API budget workspace selects canonical period-scoped division and Proker scopes", async ({ page }) => {
  await signIn(page, approverUsername);
  const periods = await apiRequest(page, "/api/v1/operations/finance/periods?permission=finance.budget.read");
  expect(periods.status, JSON.stringify(periods)).toBe(200);
  expect(periods.data?.items?.length).toBeGreaterThan(0);
  const periodID = periods.data.items[0].id;
  const scopes = await apiRequest(page, "/api/v1/operations/periods/" + periodID + "/budget-scopes");
  expect(scopes.status, JSON.stringify(scopes)).toBe(200);
  expect(scopes.data?.period_id).toBe(periodID);
  expect(Array.isArray(scopes.data?.divisions)).toBe(true);
  expect(Array.isArray(scopes.data?.prokers)).toBe(true);
  for (const division of scopes.data.divisions) {
    expect(division.id).toBeTruthy();
    expect(division.code).toBeTruthy();
    expect(division.name).toBeTruthy();
  }
  for (const proker of scopes.data.prokers) {
    expect(proker.id).toBeTruthy();
    expect(proker.code).toBeTruthy();
    expect(proker.title).toBeTruthy();
  }

  const scopesLoaded = page.waitForResponse((response) => response.url().includes("/budget-scopes"));
  await page.goto("/operations/budgets");
  await expect(page.getByRole("heading", { name: "Anggaran dan Revisi", exact: true })).toBeVisible();
  await scopesLoaded;
  await expect(page.getByLabel("Periode", { exact: true })).toHaveValue(periodID);
  const scope = page.getByLabel("Cakupan", { exact: true });

  await scope.selectOption("division");
  if (scopes.data.divisions.length > 0) {
    const division = page.getByLabel("Divisi anggaran");
    await expect(division).toBeVisible();
    await expect(division.locator("option")).toHaveCount(scopes.data.divisions.length + 1);
    await division.selectOption(scopes.data.divisions[0].id);
    await expect(division).toHaveValue(scopes.data.divisions[0].id);
  } else {
    await expect(page.getByLabel("Divisi anggaran")).toHaveAttribute("placeholder", "Masukkan ID divisi");
  }

  await scope.selectOption("proker");
  if (scopes.data.prokers.length > 0) {
    const proker = page.getByLabel("Program kerja");
    await expect(proker).toBeVisible();
    await expect(proker.locator("option")).toHaveCount(scopes.data.prokers.length + 1);
    await proker.selectOption(scopes.data.prokers[0].id);
    await expect(proker).toHaveValue(scopes.data.prokers[0].id);
  } else {
    await expect(page.getByLabel("Program kerja")).toHaveAttribute("placeholder", "Masukkan ID Proker");
  }
  await expect(page.getByRole("button", { name: "Buat anggaran" })).toBeVisible();
});

test("real API renders fund request budget picker with manual ID fallback and no invented amount", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/fund-requests");
  await expect(page.getByRole("heading", { name: "Permintaan Dana", exact: true })).toBeVisible();
  await expect(page.getByLabel("Periode", { exact: true })).toBeVisible();
  await expect(page.getByLabel("ID revisi anggaran disetujui")).toBeVisible();
  await expect(page.getByLabel("ID baris anggaran")).toBeVisible();
  await expect(page.getByLabel("Nominal (integer)")).toHaveValue("");
  await expect(page.getByRole("button", { name: "Buat draft" })).toBeVisible();
});

test("real API fund request workspace filters, summaries, sorting, reset, and empty CSV state", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/fund-requests");
  await expect(page.getByRole("heading", { name: "Permintaan Dana", exact: true })).toBeVisible();
  const search = page.getByLabel("Cari keperluan/kategori/status");
  const status = page.getByLabel("Status permintaan");
  const proof = page.getByLabel("Status bukti");
  const sort = page.getByLabel("Urutkan");
  await expect(search).toBeVisible();
  await expect(status).toHaveValue("all");
  await expect(proof).toHaveValue("all");
  await expect(sort).toHaveValue("newest");
  await expect(status.locator("option")).toHaveCount(9);
  await expect(status.locator("option").nth(0)).toHaveAttribute("value", "all");
  await expect(status.locator("option").nth(1)).toHaveAttribute("value", "draft");
  await expect(status.locator("option").nth(2)).toHaveAttribute("value", "submitted");
  await expect(status.locator("option").nth(3)).toHaveAttribute("value", "revision_required");
  await expect(status.locator("option").nth(4)).toHaveAttribute("value", "approved");
  await expect(status.locator("option").nth(5)).toHaveAttribute("value", "rejected");
  await expect(status.locator("option").nth(6)).toHaveAttribute("value", "cancelled");
  await expect(status.locator("option").nth(7)).toHaveAttribute("value", "verified");
  await expect(status.locator("option").nth(8)).toHaveAttribute("value", "disbursed");
  await expect(proof.locator("option")).toHaveCount(3);
  await expect(proof.locator("option").nth(1)).toHaveAttribute("value", "provided");
  await expect(proof.locator("option").nth(2)).toHaveAttribute("value", "waiting_for_evidence");
  await expect(sort.locator("option")).toHaveCount(4);
  await expect(sort.locator("option").nth(0)).toHaveAttribute("value", "newest");
  await expect(sort.locator("option").nth(1)).toHaveAttribute("value", "oldest");
  await expect(sort.locator("option").nth(2)).toHaveAttribute("value", "amount_desc");
  await expect(sort.locator("option").nth(3)).toHaveAttribute("value", "amount_asc");
  await expect(page.getByLabel("Ringkasan permintaan dana")).toContainText("Total:");
  await expect(page.getByLabel("Ringkasan permintaan dana")).toContainText("Ditampilkan:");
  await expect(page.getByLabel("Ringkasan permintaan dana")).toContainText("Nominal terlihat:");
  const exportButton = page.getByRole("button", { name: /Ekspor CSV/ });
  await expect(exportButton).toBeDisabled();
  await search.fill("E2E-NO-MATCH-FUND-REQUEST-987654321");
  await expect(page.getByText("Tidak ada permintaan yang cocok dengan filter.")).toBeVisible();
  await expect(exportButton).toBeDisabled();
  await status.selectOption("submitted");
  await proof.selectOption("provided");
  await sort.selectOption("amount_desc");
  await expect(status).toHaveValue("submitted");
  await expect(proof).toHaveValue("provided");
  await expect(sort).toHaveValue("amount_desc");
  await page.getByRole("button", { name: "Reset filter" }).click();
  await expect(search).toHaveValue("");
  await expect(status).toHaveValue("all");
  await expect(proof).toHaveValue("all");
  await expect(sort).toHaveValue("newest");
});


test("real API renders read-only division event readiness workspace", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/divisions/event-readiness");
  await expect(page.getByRole("heading", { name: "Kesiapan Kegiatan" })).toBeVisible();
  await expect(page.getByLabel("Divisi")).toBeVisible();
  await expect(page.getByLabel("Program kerja")).toBeVisible();
  await expect(page.getByLabel("Cari kegiatan")).toBeVisible();
  await expect(page.getByLabel("Status kegiatan")).toBeVisible();
  await expect(page.getByLabel("Urutkan")).toBeVisible();
  await expect(page.getByRole("button", { name: "Reset filter" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Ekspor CSV" })).toBeVisible();
  const text = await page.locator("main").innerText();
  expect(text).not.toMatch(/catatan coaching|nomor telepon|email pribadi|saldo kas|bukti pembayaran/i);
});

test("real API Cashbook ledger filters, summaries, deterministic sorts, reset, and safe CSV", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/cashbook");
  await expect(page.getByRole("heading", { name: "Buku Kas", exact: true })).toBeVisible();
  const suffix = "E2E-LEDGER-" + Date.now();
  const localDateTime = () => {
    const date = new Date();
    const day = [date.getFullYear(), String(date.getMonth() + 1).padStart(2, "0"), String(date.getDate()).padStart(2, "0")].join("-");
    return day + "T" + [String(date.getHours()).padStart(2, "0"), String(date.getMinutes()).padStart(2, "0")].join(":");
  };
  const makeIncome = async (amount: string, description: string, category: string) => {
    await page.locator("#cashbook-amount").fill(amount);
    await page.locator("#cashbook-currency").fill("IDR");
    await page.locator("#cashbook-account").fill("cash");
    await page.locator("#cashbook-category").fill(category);
    await page.locator("#cashbook-description").fill(description);
    await page.locator("#cashbook-occurred-at").fill(localDateTime());
    await page.getByRole("button", { name: "Catat pemasukan" }).click();
    await expect(page.getByText("Pemasukan berhasil dicatat ke buku kas.")).toBeVisible();
  };
  await makeIncome("1234", "=1+1", "e2e-ledger-a");
  await makeIncome("5678", suffix + "-B", "e2e-ledger-b");
  const search = page.getByLabel("Cari nomor/keterangan/akun/kategori");
  const direction = page.getByLabel("Arah transaksi");
  const type = page.getByLabel("Jenis transaksi");
  const currency = page.locator("#cashbook-currency-filter");
  const account = page.locator("#cashbook-account-filter");
  const category = page.locator("#cashbook-category-filter");
  const from = page.getByLabel("Dari tanggal");
  const to = page.getByLabel("Sampai tanggal");
  const sort = page.getByLabel("Urutkan");
  await expect(search).toBeVisible();
  await expect(direction).toHaveValue("all");
  await expect(type).toHaveValue("all");
  await expect(currency).toHaveValue("all");
  await expect(account).toHaveValue("all");
  await expect(category).toHaveValue("all");
  await expect(sort).toHaveValue("newest");
  await expect(direction.locator("option")).toHaveCount(3);
  await expect(sort.locator("option")).toHaveCount(5);
  await expect(page.getByLabel("Ringkasan transaksi terlihat")).toContainText("Dimuat:");
  await expect(page.getByLabel("Ringkasan transaksi terlihat")).toContainText("IDR");
  await search.fill("e2e-ledger-a");
  await expect(page.getByRole("row").filter({ hasText: "=1+1" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: suffix + "-B" })).toHaveCount(0);
  await direction.selectOption("in");
  await type.selectOption("income");
  await currency.selectOption("IDR");
  await account.selectOption("cash");
  await category.selectOption("e2e-ledger-a");
  const now = new Date();
  const today = [now.getFullYear(), String(now.getMonth() + 1).padStart(2, "0"), String(now.getDate()).padStart(2, "0")].join("-");
  await from.fill(today);
  await to.fill(today);
  await sort.selectOption("amount_asc");
  await expect(direction).toHaveValue("in");
  await expect(type).toHaveValue("income");
  await expect(currency).toHaveValue("IDR");
  await expect(account).toHaveValue("cash");
  await expect(category).toHaveValue("e2e-ledger-a");
  await expect(sort).toHaveValue("amount_asc");
  const downloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: /Ekspor CSV/ }).click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe("buku-kas-transaksi.csv");
  const stream = await download.createReadStream();
  expect(stream).not.toBeNull();
  let csv = "";
  for await (const chunk of stream!) csv += chunk.toString();
  expect(csv).toContain("'=1+1");
  expect(csv).not.toContain(suffix + "-B");
  await page.getByRole("button", { name: "Reset filter" }).click();
  await expect(search).toHaveValue("");
  await expect(direction).toHaveValue("all");
  await expect(type).toHaveValue("all");
  await expect(currency).toHaveValue("all");
  await expect(account).toHaveValue("all");
  await expect(category).toHaveValue("all");
  await expect(from).toHaveValue("");
  await expect(to).toHaveValue("");
  await expect(sort).toHaveValue("newest");
  await search.fill("E2E-LEDGER-NO-MATCH-000000");
  await expect(page.getByText("Tidak ada transaksi yang cocok dengan filter.")).toBeVisible();
  await expect(page.getByRole("button", { name: /Ekspor CSV/ })).toBeDisabled();
});


test("real API Cashbook income form preserves full-range BIGINT input", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/cashbook");
  await expect(page.getByRole("heading", { name: "Buku Kas", exact: true })).toBeVisible();
  const description = "E2E-BIGINT-INCOME-" + Date.now();
  const amount = "9223372036854775807";
  await page.locator("#cashbook-amount").fill("9223372036854775808");
  await page.locator("#cashbook-currency").fill("IDR");
  await page.locator("#cashbook-account").fill("cash");
  await page.locator("#cashbook-category").fill("e2e-bigint");
  await page.locator("#cashbook-description").fill(description + "-overflow");
  await page.locator("#cashbook-occurred-at").fill(new Date().toISOString().slice(0, 16));
  await page.getByRole("button", { name: "Catat pemasukan" }).click();
  await expect(page.locator(".auth-error")).toContainText("rentang BIGINT");
  await expect(page.getByRole("row").filter({ hasText: description + "-overflow" })).toHaveCount(0);

  await page.locator("#cashbook-amount").fill(amount);
  await page.locator("#cashbook-description").fill(description);
  await page.getByRole("button", { name: "Catat pemasukan" }).click();
  const row = page.getByRole("row").filter({ hasText: description });
  await expect(row).toBeVisible();
  await expect(row).toContainText("9.223.372.036.854.775.807 IDR");
});
 
test("real API posts and reverses an income through the Cashbook UI", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/cashbook");
  await expect(page.getByRole("heading", { name: "Buku Kas", exact: true })).toBeVisible();
  const description = "E2E-REVERSAL-UI-" + Date.now();
  await page.locator("#cashbook-amount").fill("12345");
  await page.locator("#cashbook-currency").fill("IDR");
  await page.locator("#cashbook-account").fill("cash");
  await page.locator("#cashbook-category").fill("e2e-reversal");
  await page.locator("#cashbook-description").fill(description);
  await page.locator("#cashbook-occurred-at").fill(new Date().toISOString().slice(0, 16));
  await page.getByRole("button", { name: "Catat pemasukan" }).click();
  const originalRow = page.getByRole("row").filter({ hasText: description });
  await expect(originalRow).toBeVisible();
  await originalRow.getByRole("button", { name: "Buat reversal" }).click();
  await page.getByLabel("Alasan reversal").fill("Pembatalan pemasukan uji E2E");
  await page.getByLabel("Waktu reversal").fill(new Date().toISOString().slice(0, 16));
  await page.getByLabel("Saya memahami reversal menambah transaksi baru dan tidak mengubah transaksi asli.").check();
  await page.getByRole("button", { name: "Konfirmasi reversal" }).click();
  await expect(page.getByText(/dibalik melalui transaksi reversal/)).toBeVisible();
  await expect(page.getByText(description)).toBeVisible();
  await expect(page.getByText(/Reversal of .*Pembatalan pemasukan uji E2E/)).toBeVisible();
  await expect(originalRow.getByRole("button", { name: "Buat reversal" })).toHaveCount(0);
});

test("real API posts a reasoned Cashbook adjustment through the UI", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/cashbook");
  await expect(page.getByRole("heading", { name: "Buku Kas", exact: true })).toBeVisible();
  const description = "E2E-ADJUSTMENT-" + Date.now();
  await page.locator("#cashbook-adjustment-amount").fill("7654");
  await page.locator("#cashbook-adjustment-direction").selectOption("out");
  await page.locator("#cashbook-adjustment-currency").fill("IDR");
  await page.locator("#cashbook-adjustment-account").fill("cash");
  await page.locator("#cashbook-adjustment-category").fill("e2e-adjustment");
  await page.locator("#cashbook-adjustment-description").fill(description);
  await page.locator("#cashbook-adjustment-reason").fill("Koreksi saldo untuk pengujian E2E");
  await page.locator("#cashbook-adjustment-time").fill(new Date().toISOString().slice(0, 16));
  await page.getByRole("button", { name: "Catat penyesuaian" }).click();
  await expect(page.getByText(/Penyesuaian buku kas berhasil dicatat sebagai transaksi/)).toBeVisible();
  const row = page.getByRole("row").filter({ hasText: description });
  await expect(row).toBeVisible();
  await expect(row).toContainText("Keluar · adjustment");
  await expect(row).toContainText("7.654 IDR");
  await expect(row).toContainText("Koreksi saldo untuk pengujian E2E");
});

test("real API renders scoped activity, task, and milestone portfolios across authorized divisions", async ({ page }) => {
  await signIn(page, approverUsername);
  const divisions = await apiRequest(page, "/api/v1/operations/divisions");
  expect(divisions.status, JSON.stringify(divisions)).toBe(200);
  expect(Array.isArray(divisions.data?.items)).toBe(true);

  await page.goto("/operations/divisions/activity-portfolio");
  await expect(page.getByRole("heading", { name: "Portofolio Operasional Divisi", exact: true })).toBeVisible();
  await expect(page.getByLabel("Tampilkan")).toBeVisible();
  await expect(page.getByLabel("Divisi")).toBeVisible();
  await expect(page.getByLabel("Cari")).toBeVisible();
  await expect(page.getByLabel("Status")).toBeVisible();
  await expect(page.getByLabel("Tanggal dari")).toBeVisible();
  await expect(page.getByLabel("Tanggal sampai")).toBeVisible();
  await expect(page.getByLabel("Urutkan")).toBeVisible();

  const kinds = [
    { value: "activities", status: "planned" },
    { value: "tasks", status: "todo" },
    { value: "milestones", status: "pending" },
  ];
  for (const kind of kinds) {
    await page.getByLabel("Tampilkan").selectOption(kind.value);
    for (const division of divisions.data.items) {
      await page.getByLabel("Divisi").selectOption(division.code);
      await page.getByLabel("Cari").fill("E2E-NO-MATCH-" + kind.value + "-" + division.code);
      await expect(page.getByText(/0 dari .* item ditampilkan/)).toBeVisible();
      await page.getByLabel("Cari").fill("");
      await page.getByLabel("Status").selectOption(kind.status);
      await page.getByLabel("Tanggal dari").fill("2026-12-31");
      await page.getByLabel("Tanggal sampai").fill("2026-12-31");
      await page.getByLabel("Urutkan").selectOption("progress");
      await page.getByRole("button", { name: "Reset filter" }).click();
      await expect(page.getByLabel("Divisi")).toHaveValue("all");
      await expect(page.getByLabel("Status")).toHaveValue("all");
    }
    const countText = await page.getByText(/^\d+ dari \d+ item ditampilkan\.$/).innerText();
    if (Number.parseInt(countText, 10) > 0) {
      const downloadPromise = page.waitForEvent("download");
      await page.getByRole("button", { name: "Ekspor CSV" }).click();
      const download = await downloadPromise;
      expect(download.suggestedFilename()).toContain(kind.value);
    } else {
      await expect(page.getByRole("button", { name: "Ekspor CSV" })).toBeDisabled();
    }
  }

  const text = await page.locator("main").innerText();
  expect(text).not.toMatch(/catatan coaching|nomor telepon|email pribadi|saldo kas|bukti pembayaran|catatan evaluasi pribadi|assignee_membership_id/i);
});

test("real API secretariat registers filter and safely export correspondence and document metadata", async ({ page }) => {
  await signIn(page, approverUsername);
  const overview = await apiRequest(page, "/api/v1/operations/secretariat/overview");
  expect(overview.status, JSON.stringify(overview)).toBe(200);
  const periodID = overview.data.period_id;
  const marker = "E2E-REGISTER-" + Date.now();
  const letter = await apiRequest(page, "/api/v1/operations/periods/" + periodID + "/correspondence", "POST", {
    direction: "incoming", reference_number: marker, subject: "=1+1 " + marker, counterparty_name: "OWEB E2E", correspondence_date: "2026-12-24", received_at: "2026-12-25", notes: "Register export safety fixture",
  });
  expect(letter.status, JSON.stringify(letter)).toBe(201);
  const document = await apiRequest(page, "/api/v1/operations/periods/" + periodID + "/documents", "POST", {
    correspondence_id: letter.data.id, title: "=2+2 " + marker, category: "e2e-register", description: "Metadata export safety fixture",
  });
  expect(document.status, JSON.stringify(document)).toBe(201);
  const version = await apiRequest(page, "/api/v1/operations/periods/" + periodID + "/documents/" + document.data.id + "/versions", "POST", {
    file_name: marker + ".pdf", media_type: "application/pdf", byte_size: 1234, checksum_sha256: "a".repeat(64), metadata_note: "Metadata only; no physical file uploaded",
  });
  expect(version.status, JSON.stringify(version)).toBe(201);

  await page.goto("/operations/secretariat/registers");
  await expect(page.getByRole("heading", { name: "Register Surat & Dokumen" })).toBeVisible();
  await expect(page.getByText(/surat · .* masuk · .* keluar · .* dokumen/)).toBeVisible();
  await expect(page.getByLabel("Cari surat")).toBeVisible();
  await expect(page.getByLabel("Filter arah")).toBeVisible();
  await expect(page.getByLabel("Tanggal dari")).toBeVisible();
  await expect(page.getByLabel("Tanggal sampai")).toBeVisible();
  await expect(page.getByLabel("Urutkan").first()).toBeVisible();
  await page.getByLabel("Cari surat").fill(marker);
  await expect(page.getByRole("cell", { name: "=1+1 " + marker })).toBeVisible();
  await page.getByLabel("Filter arah").selectOption("outgoing");
  await expect(page.getByText("Tidak ada surat yang cocok dengan pencarian dan filter.")).toBeVisible();
  await page.getByLabel("Filter arah").selectOption("incoming");
  await page.getByLabel("Tanggal dari").fill("2026-12-25");
  await expect(page.getByText("Tidak ada surat yang cocok dengan pencarian dan filter.")).toBeVisible();
  await page.getByLabel("Tanggal dari").fill("2026-12-24");
  await page.getByLabel("Tanggal sampai").fill("2026-12-24");
  await page.getByLabel("Urutkan").first().selectOption("subject");
  await expect(page.getByRole("cell", { name: "=1+1 " + marker })).toBeVisible();
  const letterDownload = page.waitForEvent("download");
  await page.getByRole("button", { name: "Ekspor CSV surat" }).click();
  const letterFile = await letterDownload;
  expect(letterFile.suggestedFilename()).toBe("register-surat.csv");
  const letterStream = await letterFile.createReadStream();
  let letterCSV = "";
  for await (const chunk of letterStream!) letterCSV += chunk.toString();
  expect(letterCSV).toContain("'=1+1 " + marker);

  await page.getByLabel("Cari dokumen").fill(marker);
  await expect(page.getByRole("cell", { name: "=2+2 " + marker })).toBeVisible();
  await page.locator("#register-document-category").selectOption("e2e-register");
  await page.getByLabel("Urutkan").last().selectOption("title");
  await page.getByRole("button", { name: "Lihat versi" }).last().click();
  await expect(page.getByText(new RegExp(marker + "\\.pdf"))).toBeVisible();
  await expect(page.getByText(/1\.234 byte/)).toBeVisible();
  await expect(page.getByText(/SHA-256 a{64}/)).toBeVisible();
  const docDownload = page.waitForEvent("download");
  await page.getByRole("button", { name: "Ekspor CSV dokumen" }).click();
  const docFile = await docDownload;
  expect(docFile.suggestedFilename()).toBe("register-dokumen.csv");
  const docStream = await docFile.createReadStream();
  let docCSV = "";
  for await (const chunk of docStream!) docCSV += chunk.toString();
  expect(docCSV).toContain("'=2+2 " + marker);

  await page.getByRole("button", { name: "Reset semua filter" }).click();
  await expect(page.getByLabel("Filter arah")).toHaveValue("all");
  await expect(page.getByLabel("Tanggal dari")).toHaveValue("");
  await expect(page.getByLabel("Tanggal sampai")).toHaveValue("");
  await expect(page.locator("#register-document-category")).toHaveValue("all");
  await expect(page.getByLabel("Cari dokumen")).toHaveValue("");
});

test("real API calendar workspace exposes scoped filters, sorting, summaries, and reset", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/calendar");
  await expect(page.getByRole("heading", { name: "Jadwal & tenggat Proker" })).toBeVisible();
  await expect(page.getByLabel("Jenis")).toBeVisible();
  await expect(page.getByLabel("Cari")).toBeVisible();
  await expect(page.getByLabel("Proker", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Status")).toBeVisible();
  await expect(page.getByLabel("Urutkan")).toBeVisible();
  await expect(page.getByLabel("Dari")).toBeVisible();
  await expect(page.getByLabel("Sampai")).toBeVisible();

  const kind = page.getByLabel("Jenis");
  const proker = page.getByLabel("Proker", { exact: true });
  const status = page.getByLabel("Status");
  const sort = page.getByLabel("Urutkan");
  await kind.selectOption("activity");
  await proker.selectOption("all");
  await status.selectOption("all");
  await sort.selectOption("date_desc");
  await expect(page.getByRole("status").last()).toContainText("item jadwal");
  await sort.selectOption("title");
  await sort.selectOption("proker");
  await sort.selectOption("date_asc");

  const from = page.getByLabel("Dari");
  const to = page.getByLabel("Sampai");
  await from.fill("2026-12-01");
  await expect(to).toHaveAttribute("min", "2026-12-01");
  await to.fill("2026-12-31");
  await expect(from).toHaveAttribute("max", "2026-12-31");
  await page.getByLabel("Cari").fill("OWEB-CALENDAR-NO-MATCH");
  await expect(page.getByRole("button", { name: "Ekspor kalender (.ics)" })).toBeDisabled();
  await page.getByRole("button", { name: "Reset filter" }).click();
  await expect(kind).toHaveValue("all");
  await expect(proker).toHaveValue("all");
  await expect(status).toHaveValue("all");
  await expect(sort).toHaveValue("date_asc");
  await expect(from).toHaveValue("");
  await expect(to).toHaveValue("");
  await expect(page.getByLabel("Cari")).toHaveValue("");

  const countText = await page.getByRole("status").last().innerText();
  const visibleCount = Number.parseInt(countText, 10);
  if (visibleCount > 0) {
    const downloadPromise = page.waitForEvent("download");
    await page.getByRole("button", { name: "Ekspor kalender (.ics)" }).click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("oweb-proker.ics");
    const stream = await download.createReadStream();
    expect(stream).not.toBeNull();
    let ical = "";
    for await (const chunk of stream!) ical += chunk.toString("utf8");
    expect(ical).toContain("BEGIN:VCALENDAR");
    expect(ical).toContain("VERSION:2.0");
    expect(ical).toContain("END:VCALENDAR");
    expect(ical.match(/BEGIN:VEVENT/g)?.length).toBe(visibleCount);
    expect(ical).not.toMatch(/DESCRIPTION:.*(saldo|bukti pembayaran|catatan coaching)/i);
  } else {
    await expect(page.getByRole("button", { name: "Ekspor kalender (.ics)" })).toBeDisabled();
  }
});

test("real API renders the cashbook report and exports CSV for an authorized period", async ({ page }) => {
  await signIn(page, approverUsername);
  const periods = await apiRequest(page, "/api/v1/operations/finance/periods?permission=finance.cashbook.read");
  expect(periods.status, JSON.stringify(periods)).toBe(200);
  expect(Array.isArray(periods.data?.items)).toBe(true);
  expect(periods.data.items.length).toBeGreaterThan(0);
  const periodID = periods.data.items[0].id;
  const report = await apiRequest(page, "/api/v1/operations/periods/" + periodID + "/cashbook/report");
  expect(report.status, JSON.stringify(report)).toBe(200);
  expect(Array.isArray(report.data?.totals)).toBe(true);
  expect(Array.isArray(report.data?.by_account_category)).toBe(true);
  expect(Array.isArray(report.data?.balance_by_account_currency)).toBe(true);
  expect(Array.isArray(report.data?.by_month)).toBe(true);

  await page.goto("/operations/finance/reports");
  await expect(page.getByRole("heading", { name: "Laporan Buku Kas" })).toBeVisible();
  await expect(page.getByLabel("Periode", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Dari tanggal")).toBeVisible();
  await expect(page.getByLabel("Sampai tanggal")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Ringkasan" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Rincian akun dan kategori" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Saldo per akun dan mata uang" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Tren bulanan (UTC)" })).toBeVisible();
  const downloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: "Ekspor CSV" }).click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe("laporan-buku-kas.csv");
  const stream = await download.createReadStream();
  expect(stream).not.toBeNull();
  let csv = "";
  for await (const chunk of stream!) csv += chunk.toString();
  expect(csv).toContain("'=1+1");
  expect(csv).toContain("'@SUM(1,1)");
  expect(csv).toContain("Saldo akun");
  expect(csv).toContain("Saldo bersih");

  await expect(page.getByRole("button", { name: "Cetak / Simpan PDF" })).toBeVisible();
  const excelDownloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: "Ekspor Excel (.xlsx)" }).click();
  const excelDownload = await excelDownloadPromise;
  expect(excelDownload.suggestedFilename()).toBe("laporan-buku-kas.xlsx");
  const excelStream = await excelDownload.createReadStream();
  expect(excelStream).not.toBeNull();
  let xlsxHeader = "";
  for await (const chunk of excelStream!) xlsxHeader += chunk.toString("latin1");
  expect(xlsxHeader.startsWith("PK")).toBe(true);
  expect(xlsxHeader.length).toBeGreaterThan(500);
});

test("real API budget plan workspace filters, summaries, sorting, reset, and CSV state", async ({ page }) => {
  await signIn(page, approverUsername);
  const plansLoaded = page.waitForResponse((response) => response.url().includes("/budgets") && response.request().method() === "GET");
  await page.goto("/operations/budgets");
  await expect(page.getByRole("heading", { name: "Anggaran dan Revisi", exact: true })).toBeVisible();
  await plansLoaded;
  await expect(page.getByText("Memuat daftar anggaran…")).toBeHidden();
  const search = page.getByLabel("Cari anggaran");
  const scope = page.getByLabel("Cakupan anggaran");
  const status = page.getByLabel("Status anggaran");
  const sort = page.getByLabel("Urutkan");
  await expect(search).toBeVisible();
  await expect(scope).toHaveValue("all");
  await expect(status).toHaveValue("all");
  await expect(sort).toHaveValue("title_asc");
  await expect(scope.locator("option")).toHaveCount(4);
  await expect(scope.locator("option").nth(1)).toHaveAttribute("value", "organization");
  await expect(scope.locator("option").nth(2)).toHaveAttribute("value", "division");
  await expect(scope.locator("option").nth(3)).toHaveAttribute("value", "proker");
  await expect(status.locator("option")).toHaveCount(6);
  await expect(status.locator("option").nth(1)).toHaveAttribute("value", "draft");
  await expect(status.locator("option").nth(2)).toHaveAttribute("value", "submitted");
  await expect(status.locator("option").nth(3)).toHaveAttribute("value", "approved");
  await expect(status.locator("option").nth(4)).toHaveAttribute("value", "rejected");
  await expect(status.locator("option").nth(5)).toHaveAttribute("value", "revision_required");
  await expect(sort.locator("option")).toHaveCount(4);
  await expect(sort.locator("option").nth(0)).toHaveAttribute("value", "title_asc");
  await expect(sort.locator("option").nth(1)).toHaveAttribute("value", "title_desc");
  await expect(sort.locator("option").nth(2)).toHaveAttribute("value", "revision_desc");
  await expect(sort.locator("option").nth(3)).toHaveAttribute("value", "revision_asc");
  await expect(page.getByLabel("Ringkasan daftar anggaran")).toContainText("Total dimuat:");
  await expect(page.getByLabel("Ringkasan daftar anggaran")).toContainText("Ditampilkan:");
  const exportButton = page.getByRole("button", { name: /Ekspor CSV/ });
  await search.fill("E2E-BUDGET-PLAN-NO-MATCH-987654321");
  await expect(page.getByText("Tidak ada anggaran yang cocok dengan filter.")).toBeVisible();
  await expect(exportButton).toBeDisabled();
  await scope.selectOption("division");
  await status.selectOption("approved");
  await sort.selectOption("title_desc");
  await expect(sort).toHaveValue("title_desc");
  await sort.selectOption("revision_asc");
  await expect(sort).toHaveValue("revision_asc");
  await sort.selectOption("revision_desc");
  await expect(scope).toHaveValue("division");
  await expect(status).toHaveValue("approved");
  await expect(sort).toHaveValue("revision_desc");
  await page.getByRole("button", { name: "Reset filter" }).click();
  await expect(search).toHaveValue("");
  await expect(scope).toHaveValue("all");
  await expect(status).toHaveValue("all");
  await expect(sort).toHaveValue("title_asc");
  if (await exportButton.isEnabled()) {
    const downloadPromise = page.waitForEvent("download");
    await exportButton.click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe("daftar-anggaran.csv");
    const stream = await download.createReadStream();
    expect(stream).not.toBeNull();
    let csv = "";
    for await (const chunk of stream!) csv += chunk.toString();
    expect(csv).toContain("Kunci anggaran");
  }
});


test("real API renders the versioned Finance report workflow for an authorized period", async ({ page }) => {
  await signIn(page, approverUsername);
  await page.goto("/operations/finance/report-workflow");
  await expect(page.getByRole("heading", { name: "Workflow Laporan Keuangan" })).toBeVisible();
  await expect(page.getByLabel("Periode", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Daftar laporan" })).toBeVisible();
  await expect(page.getByText("Belum ada laporan pada periode ini.")).toBeVisible();
});


test("real API completes Finance report workflow with separate preparer, Chair reviewer, and Pembina approver", async ({ browser }) => {
  const preparerPage = await browser.newPage();
  const reviewerPage = await browser.newPage();
  const approverPage = await browser.newPage();
  const reportTitle = `Finance workflow E2E ${Date.now()}`;
  const reportKey = `finance-e2e-${Date.now()}`;

  try {
    await signIn(preparerPage, submitterUsername);
    await preparerPage.goto("/operations/finance/report-workflow");
    await expect(preparerPage.getByRole("heading", { name: "Workflow Laporan Keuangan" })).toBeVisible();
    await preparerPage.getByLabel("Kode laporan").fill(reportKey);
    await preparerPage.getByLabel("Judul", { exact: true }).fill(reportTitle);
    await preparerPage.getByLabel("Catatan versi").fill("Snapshot untuk pengujian alur laporan.");
    await preparerPage.getByRole("button", { name: "Buat draft snapshot" }).click();
    await expect(preparerPage.getByText("Draft laporan berhasil dibuat dari snapshot Cashbook.")).toBeVisible();
    await expect(preparerPage.getByRole("heading", { name: "Versi laporan" })).toBeVisible();
    await expect(preparerPage.getByText(/Versi terbaru: #1 · Draft/)).toBeVisible();

    await preparerPage.getByLabel("Alasan review/keputusan").fill("Snapshot siap ditinjau Ketua.");
    await preparerPage.getByRole("button", { name: "Ajukan ke Ketua" }).click();
    await expect(preparerPage.getByText("Laporan diajukan ke Ketua.")).toBeVisible();

    await signIn(reviewerPage, reviewerUsername);
    await reviewerPage.goto("/operations/finance/report-workflow");
    const reviewerRow = reviewerPage.getByRole("row").filter({ hasText: reportTitle });
    await expect(reviewerRow).toBeVisible();
    await reviewerRow.getByRole("button", { name: "Buka" }).click();
    await expect(reviewerPage.getByText(/Versi terbaru: #1 · Diajukan/)).toBeVisible();
    await reviewerPage.getByLabel("Alasan review/keputusan").fill("Review administratif Ketua selesai.");
    await reviewerPage.getByRole("button", { name: "Simpan review Ketua" }).click();
    await expect(reviewerPage.getByText("Review Ketua tersimpan.")).toBeVisible();

    await signIn(approverPage, approverUsername);
    await approverPage.goto("/operations/finance/report-workflow");
    const approverRow = approverPage.getByRole("row").filter({ hasText: reportTitle });
    await expect(approverRow).toBeVisible();
    await approverRow.getByRole("button", { name: "Buka" }).click();
    await expect(approverPage.getByText(/Versi terbaru: #1 · Ditinjau Ketua/)).toBeVisible();
    await approverPage.getByLabel("Alasan review/keputusan").fill("Pemeriksaan akhir Pembina selesai.");
    await approverPage.getByRole("button", { name: "Setujui sebagai Pembina" }).click();
    await expect(approverPage.getByText("Laporan disetujui Pembina.")).toBeVisible();
    await expect(approverPage.getByText(/Versi terbaru: #1 · Disetujui Pembina/)).toBeVisible();
    await expect(approverPage.getByText("version_created", { exact: true })).toBeVisible();
    await expect(approverPage.getByText("submitted", { exact: true })).toBeVisible();
    await expect(approverPage.getByText("reviewed", { exact: true })).toBeVisible();
    await expect(approverPage.getByText("approved", { exact: true })).toBeVisible();
  } finally {
    await preparerPage.close();
    await reviewerPage.close();
    await approverPage.close();
  }
});
