"use client";

import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import { ProkerChecklistPanel } from "./checklist-panel";

type Proker = {
  id: string;
  period_id: string;
  division_id: string | null;
  code: string;
  title: string;
  purpose: string;
  description: string;
  starts_on: string | null;
  ends_on: string | null;
  status: string;
  workflow_status: string;
  progress_percent: number;
  outcome: string;
  updated_at: string;
};

type Division = { id: string; code: string; name: string };
type Amendment = {
  id: string; base_version_id: string;
  proposed_snapshot: { title: string; purpose: string; description: string; starts_on: string | null; ends_on: string | null };
  reason: string; status: string; created_at: string;
};
type Task = {
  id: string; proker_id: string; period_id: string; title: string; description: string;
  assignee_membership_id: string | null; priority: string; status: string; progress_percent: number;
  due_at: string | null; completed_at: string | null; updated_at: string;
};
type TaskDraft = { title: string; description: string; priority: string; due_at: string; assignee_membership_id: string };
type Milestone = { id: string; proker_id: string; title: string; description: string; starts_on: string | null; due_on: string | null; status: string; sort_order: number; completed_at: string | null; updated_at: string; depends_on: string[] };

function milestoneTimelineGeometry(milestone: Milestone, all: Milestone[]) {
  const dates = all.flatMap((entry) => [entry.starts_on, entry.due_on])
    .filter((value): value is string => Boolean(value))
    .map((value) => Date.parse(value + "T00:00:00Z"))
    .filter(Number.isFinite);
  if (dates.length === 0) return null;
  const min = Math.min(...dates);
  const rawMax = Math.max(...dates);
  const max = rawMax === min ? min + 86400000 : rawMax;
  const position = (value: string) => Math.max(0, Math.min(100, ((Date.parse(value + "T00:00:00Z") - min) / (max - min)) * 100));
  if (milestone.starts_on && milestone.due_on) {
    const left = position(milestone.starts_on);
    return { left, width: Math.max(1, position(milestone.due_on) - left), point: null };
  }
  const pointDate = milestone.starts_on ?? milestone.due_on;
  return pointDate ? { left: position(pointDate), width: 0, point: position(pointDate) } : null;
}
type CommitteeSection = { id: string; proker_id: string; name: string; description: string; sort_order: number };
type CommitteeMember = { id: string; membership_id: string; member_name: string; member_number: string | null; section_id: string | null; section_name: string | null; role_label: string; is_person_in_charge: boolean; ends_at: string | null };
type CommitteeData = { sections: CommitteeSection[]; members: CommitteeMember[] };
type EligibleMember = { membership_id: string; full_name: string };
type ProkerRole = { id: string; membership_id: string; member_name: string; role_code: string; starts_at: string; ends_at: string | null; ended_reason: string | null };
type Issue = { id: string; title: string; description: string; severity: string; status: string; owner_membership_id: string | null; follow_up: string; resolved_at: string | null; updated_at: string };
type IssueHistory = { event_type: string; actor_user_id: string; before_state?: Record<string, unknown>; after_state: Record<string, unknown>; created_at: string };
type Activity = { id: string; proker_id: string; title: string; concept: string; starts_at: string | null; ends_at: string | null; venue: string; status: string; readiness_percent: number; updated_at: string };
type ActivityNeed = { id: string; item_name: string; description: string; quantity: number | null; unit: string | null; status: string; responsible_membership_id: string | null; updated_at: string };
type RundownItem = { id: string; title: string; description: string; starts_at: string | null; ends_at: string | null; location: string; sort_order: number; updated_at: string };
type ListResponse<T> = { items: T[]; limit?: number; offset?: number; has_more?: boolean };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: { "Content-Type": "application/json" },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun ini belum memiliki kewenangan untuk mengakses atau mengubah Proker.");
    if (response.status === 409) throw new Error("Data Proker berubah atau kode Proker sudah digunakan. Muat ulang data sebelum mencoba lagi.");
    throw new Error(`Permintaan Proker gagal (HTTP ${response.status}).`);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

const emptyForm = {
  code: "",
  title: "",
  purpose: "",
  description: "",
  division_id: "",
  starts_on: "",
  ends_on: "",
};

export default function ProkerPage() {
  const [items, setItems] = useState<Proker[]>([]);
  const [divisions, setDivisions] = useState<Division[]>([]);
  const [form, setForm] = useState(emptyForm);
  const [editing, setEditing] = useState<Proker | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [workflowReasons, setWorkflowReasons] = useState<Record<string, string>>({});
  const [workflowBusy, setWorkflowBusy] = useState<string | null>(null);
  const [historyItems, setHistoryItems] = useState<Record<string, Array<{ id: string; action: string; reason: string; actor_user_id: string; version_number?: number; created_at: string }>>>({});
  const [historyOpen, setHistoryOpen] = useState<Record<string, boolean>>({});
  const [amendmentOpen, setAmendmentOpen] = useState<Record<string, boolean>>({});
  const [amendmentDrafts, setAmendmentDrafts] = useState<Record<string, { reason: string; title: string; purpose: string; description: string; starts_on: string; ends_on: string }>>({});
  const [amendmentBusy, setAmendmentBusy] = useState<string | null>(null);
  const [amendmentListOpen, setAmendmentListOpen] = useState<Record<string, boolean>>({});
  const [amendmentsByProker, setAmendmentsByProker] = useState<Record<string, Amendment[]>>({});
  const [tasksOpen, setTasksOpen] = useState<Record<string, boolean>>({});
  const [tasksByProker, setTasksByProker] = useState<Record<string, Task[]>>({});
  const [taskDrafts, setTaskDrafts] = useState<Record<string, { title: string; description: string; priority: string; due_at: string; assignee_membership_id: string }>>({});
  const [taskBusy, setTaskBusy] = useState<string | null>(null);
  const [committeeOpen, setCommitteeOpen] = useState<Record<string, boolean>>({});
  const [committeeByProker, setCommitteeByProker] = useState<Record<string, CommitteeData>>({});
  const [committeeDrafts, setCommitteeDrafts] = useState<Record<string, { section_name: string; section_description: string; membership_id: string; section_id: string; role_label: string; is_person_in_charge: boolean }>>({});
  const [committeeBusy, setCommitteeBusy] = useState<string | null>(null);
  const [milestonesOpen, setMilestonesOpen] = useState<Record<string, boolean>>({});
  const [milestonesByProker, setMilestonesByProker] = useState<Record<string, Milestone[]>>({});
  const [milestoneDrafts, setMilestoneDrafts] = useState<Record<string, { title: string; description: string; starts_on: string; due_on: string }>>({});
  const [milestoneEditDrafts, setMilestoneEditDrafts] = useState<Record<string, { title: string; description: string; starts_on: string; due_on: string }>>({});
  const [milestoneBusy, setMilestoneBusy] = useState<string | null>(null);
  const [draggedMilestoneID, setDraggedMilestoneID] = useState<string | null>(null);
  const [dependencyDrafts, setDependencyDrafts] = useState<Record<string, string>>({});
  const [activitiesOpen, setActivitiesOpen] = useState<Record<string, boolean>>({});
  const [activitiesByProker, setActivitiesByProker] = useState<Record<string, Activity[]>>({});
  const [activityDrafts, setActivityDrafts] = useState<Record<string, { title: string; concept: string; starts_at: string; ends_at: string; venue: string }>>({});
  const [activityNeeds, setActivityNeeds] = useState<Record<string, ActivityNeed[]>>({});
  const [activityRundowns, setActivityRundowns] = useState<Record<string, RundownItem[]>>({});
  const [activityNeedDrafts, setActivityNeedDrafts] = useState<Record<string, { item_name: string; description: string; quantity: string; unit: string; responsible_membership_id: string }>>({});
  const [rundownDrafts, setRundownDrafts] = useState<Record<string, { title: string; description: string; starts_at: string; ends_at: string; location: string; sort_order: string }>>({});
  const [rundownEditDrafts, setRundownEditDrafts] = useState<Record<string, { title: string; description: string; starts_at: string; ends_at: string; location: string; sort_order: string }>>({});
  const [activityBusy, setActivityBusy] = useState<string | null>(null);
  const [rolesOpen, setRolesOpen] = useState<Record<string, boolean>>({});
  const [rolesByProker, setRolesByProker] = useState<Record<string, ProkerRole[]>>({});
  const [roleDrafts, setRoleDrafts] = useState<Record<string, { membership_id: string; role_code: string }>>({});
  const [issuesOpen, setIssuesOpen] = useState<Record<string, boolean>>({});
  const [issuesByProker, setIssuesByProker] = useState<Record<string, Issue[]>>({});
  const [issueHistoryByID, setIssueHistoryByID] = useState<Record<string, IssueHistory[]>>({});
  const [issueHistoryOpen, setIssueHistoryOpen] = useState<Record<string, boolean>>({});
  const [issueDrafts, setIssueDrafts] = useState<Record<string, { title: string; description: string; severity: string; owner_membership_id?: string }>>({});
  const [operationsBusy, setOperationsBusy] = useState<string | null>(null);
  const [eligibleMembersByProker, setEligibleMembersByProker] = useState<Record<string, EligibleMember[]>>({});

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [prokers, divisionOptions] = await Promise.all([
        apiRequest<ListResponse<Proker>>("/api/v1/operations/prokers"),
        apiRequest<ListResponse<Division>>("/api/v1/operations/divisions"),
      ]);
      setItems(prokers.items);
      setDivisions(divisionOptions.items);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Gagal memuat data Proker.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);
  function updateCommitteeDraft(prokerID: string, field: "section_name" | "section_description" | "membership_id" | "section_id" | "role_label" | "is_person_in_charge", value: string | boolean) {
    setCommitteeDrafts((current) => { const draft = current[prokerID] ?? { section_name: "", section_description: "", membership_id: "", section_id: "", role_label: "Anggota", is_person_in_charge: false }; return { ...current, [prokerID]: { ...draft, [field]: value } }; });
  }
  async function loadCommittee(item: Proker) {
    const data = await apiRequest<CommitteeData>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/committee");
    setCommitteeByProker((current) => ({ ...current, [item.id]: data }));
  }
  async function toggleCommittee(item: Proker) {
    const opening = !committeeOpen[item.id]; setCommitteeOpen((current) => ({ ...current, [item.id]: opening }));
    if (opening) { try { await loadEligibleMembers(item,"committee"); if (!committeeByProker[item.id]) await loadCommittee(item); } catch (cause) { setError(cause instanceof Error ? cause.message : "Data kepanitiaan gagal dimuat."); setCommitteeOpen((current) => ({ ...current, [item.id]: false })); } }
  }
  async function createCommitteeSection(item: Proker) {
    const d=committeeDrafts[item.id] ?? {section_name:"",section_description:"",membership_id:"",section_id:"",role_label:"Anggota",is_person_in_charge:false};
    if(!d.section_name.trim()){setError("Nama seksi wajib diisi.");return;}
    setCommitteeBusy(item.id);setError("");setNotice("");
    try { await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/committee/sections",{method:"POST",body:JSON.stringify({name:d.section_name,description:d.section_description,sort_order:(committeeByProker[item.id]?.sections.length??0)+1})}); await loadCommittee(item);updateCommitteeDraft(item.id,"section_name","");updateCommitteeDraft(item.id,"section_description","");setNotice("Seksi berhasil dibuat."); }
    catch(cause){setError(cause instanceof Error?cause.message:"Seksi gagal dibuat.");}finally{setCommitteeBusy(null);}
  }
  async function assignCommitteeMember(item: Proker) {
    const d=committeeDrafts[item.id] ?? {section_name:"",section_description:"",membership_id:"",section_id:"",role_label:"Anggota",is_person_in_charge:false};
    if(!d.membership_id.trim()||!d.role_label.trim()){setError("ID keanggotaan dan peran wajib diisi.");return;}
    setCommitteeBusy(item.id);setError("");setNotice("");
    try { await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/committee/members",{method:"POST",body:JSON.stringify({membership_id:d.membership_id.trim(),section_id:d.section_id||null,role_label:d.role_label,is_person_in_charge:d.is_person_in_charge})});await loadCommittee(item);updateCommitteeDraft(item.id,"membership_id","");setNotice("Anggota ditambahkan ke kepanitiaan."); }
    catch(cause){setError(cause instanceof Error?cause.message:"Anggota gagal ditambahkan.");}finally{setCommitteeBusy(null);}
  }
  async function endCommitteeMember(item: Proker, member: CommitteeMember) {
    if(!window.confirm("Akhiri penugasan "+member.member_name+"? Riwayat tetap disimpan."))return;
    setCommitteeBusy(member.id);setError("");setNotice("");
    try{await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/committee/members/"+encodeURIComponent(member.id)+"/end",{method:"POST",body:"{}"});await loadCommittee(item);setNotice("Penugasan diakhiri; riwayat tetap tersimpan.");}
    catch(cause){setError(cause instanceof Error?cause.message:"Penugasan gagal diakhiri.");}finally{setCommitteeBusy(null);}
  }

  async function loadMilestones(item: Proker) {
    const result = await apiRequest<ListResponse<Milestone>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/milestones");
    setMilestonesByProker((current) => ({ ...current, [item.id]: result.items }));
  }
  async function toggleMilestones(item: Proker) {
    const opening = !milestonesOpen[item.id]; setMilestonesOpen((current) => ({ ...current, [item.id]: opening }));
    if (opening && !milestonesByProker[item.id]) { try { await loadMilestones(item); } catch (cause) { setError(cause instanceof Error ? cause.message : "Timeline gagal dimuat."); setMilestonesOpen((current) => ({ ...current, [item.id]: false })); } }
  }
  async function changeMilestoneDependency(item: Proker, milestone: Milestone, dependencyID: string, remove = false) {
    if (!dependencyID) { setError("Pilih milestone dependensi terlebih dahulu."); return; }
    setMilestoneBusy(milestone.id); setError(""); setNotice("");
    try {
      const url = "/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/milestones/" + encodeURIComponent(milestone.id) + "/dependencies/" + encodeURIComponent(dependencyID);
      await apiRequest(url, { method: remove ? "DELETE" : "POST", body: remove ? undefined : "{}" });
      await loadMilestones(item); setDependencyDrafts((current) => ({ ...current, [milestone.id]: "" }));
      setNotice(remove ? "Dependensi diakhiri; riwayat tetap disimpan." : "Dependensi milestone ditambahkan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Dependensi gagal diperbarui."); }
    finally { setMilestoneBusy(null); }
  }
  async function createMilestone(item: Proker) {
    const draft = milestoneDrafts[item.id] ?? { title: "", description: "", starts_on: "", due_on: "" };
    if (!draft.title.trim()) { setError("Nama milestone wajib diisi."); return; }
    if (draft.starts_on && draft.due_on && draft.due_on < draft.starts_on) { setError("Tanggal mulai tidak boleh melewati tenggat."); return; }
    setMilestoneBusy(item.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/milestones", { method: "POST", body: JSON.stringify({ title: draft.title, description: draft.description, starts_on: draft.starts_on || null, due_on: draft.due_on || null }) });
      await loadMilestones(item); setMilestoneDrafts((current) => ({ ...current, [item.id]: { title: "", description: "", starts_on: "", due_on: "" } })); setNotice("Milestone berhasil dibuat.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Milestone gagal dibuat."); }
    finally { setMilestoneBusy(null); }
  }
  async function reorderMilestones(item: Proker, draggedID: string, targetID: string) {
    if (draggedID === targetID || milestoneBusy !== null) return;
    const current = milestonesByProker[item.id] ?? [];
    const from = current.findIndex((entry) => entry.id === draggedID);
    const to = current.findIndex((entry) => entry.id === targetID);
    if (from < 0 || to < 0) return;
    const reordered = [...current];
    const [moved] = reordered.splice(from, 1);
    reordered.splice(to, 0, moved);
    setMilestoneBusy(item.id); setError(""); setNotice("");
    try {
      await apiRequest<{ items: Milestone[] }>(
        "/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/milestones/reorder",
        {
          method: "PUT",
          body: JSON.stringify({
            items: reordered.map((milestone) => ({
              id: milestone.id,
              expected_updated_at: milestone.updated_at,
            })),
          }),
        },
      );
      await loadMilestones(item);
      setNotice("Urutan timeline diperbarui dan setiap perubahan tercatat dalam riwayat.");
    } catch (cause) {
      try { await loadMilestones(item); } catch { /* Keep the original failure visible. */ }
      setError(cause instanceof Error ? cause.message : "Urutan milestone gagal diperbarui. Data dimuat ulang.");
    } finally { setMilestoneBusy(null); setDraggedMilestoneID(null); }
  }

  function moveMilestone(item: Proker, milestone: Milestone, offset: number) {
    const list = milestonesByProker[item.id] ?? [];
    const index = list.findIndex((entry) => entry.id === milestone.id);
    const target = list[index + offset];
    if (target) void reorderMilestones(item, milestone.id, target.id);
  }

  function beginMilestoneEdit(milestone: Milestone) {
    setMilestoneEditDrafts((current) => ({
      ...current,
      [milestone.id]: {
        title: milestone.title,
        description: milestone.description,
        starts_on: milestone.starts_on ?? "",
        due_on: milestone.due_on ?? "",
      },
    }));
  }

  async function saveMilestoneEdit(item: Proker, milestone: Milestone) {
    const draft = milestoneEditDrafts[milestone.id];
    if (!draft || !draft.title.trim()) { setError("Nama milestone wajib diisi."); return; }
    if (draft.starts_on && draft.due_on && draft.due_on < draft.starts_on) { setError("Tanggal mulai tidak boleh melewati tenggat."); return; }
    setMilestoneBusy(milestone.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/milestones/" + encodeURIComponent(milestone.id), {
        method: "PUT",
        body: JSON.stringify({
          title: draft.title.trim(),
          description: draft.description,
          starts_on: draft.starts_on || null,
          due_on: draft.due_on || null,
          status: milestone.status,
          expected_updated_at: milestone.updated_at,
        }),
      });
      await loadMilestones(item);
      setMilestoneEditDrafts((current) => { const next = { ...current }; delete next[milestone.id]; return next; });
      setNotice("Detail milestone diperbarui; riwayat perubahan tetap tersimpan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Detail milestone gagal diperbarui."); }
    finally { setMilestoneBusy(null); }
  }

  async function changeMilestoneStatus(item: Proker, milestone: Milestone, status: string) {
    setMilestoneBusy(milestone.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/milestones/" + encodeURIComponent(milestone.id), { method: "PUT", body: JSON.stringify({ title: milestone.title, description: milestone.description, starts_on: milestone.starts_on, due_on: milestone.due_on, status, expected_updated_at: milestone.updated_at }) });
      await loadMilestones(item); setNotice("Status milestone diperbarui.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Status milestone gagal diperbarui."); }
    finally { setMilestoneBusy(null); }
  }

  async function loadActivities(item: Proker) {
    const result = await apiRequest<ListResponse<Activity>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities");
    setActivitiesByProker((current) => ({ ...current, [item.id]: result.items }));
    await Promise.all(result.items.map(async (activity) => {
      const [needs, rundown] = await Promise.all([
        apiRequest<ListResponse<ActivityNeed>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/needs"),
        apiRequest<ListResponse<RundownItem>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/rundown"),
      ]);
      setActivityNeeds((current) => ({ ...current, [activity.id]: needs.items }));
      setActivityRundowns((current) => ({ ...current, [activity.id]: rundown.items }));
    }));
  }
  async function toggleActivities(item: Proker) {
    const opening = !activitiesOpen[item.id]; setActivitiesOpen((current) => ({ ...current, [item.id]: opening }));
    if (opening) { try { await loadEligibleMembers(item, "activities"); } catch { /* Read-only activity viewers may not have activity.manage. */ } }
    if (opening && !activitiesByProker[item.id]) { try { await loadActivities(item); } catch (cause) { setError(cause instanceof Error ? cause.message : "Aktivitas gagal dimuat."); setActivitiesOpen((current) => ({ ...current, [item.id]: false })); } }
  }
  async function createActivity(item: Proker) {
    const d = activityDrafts[item.id] ?? { title: "", concept: "", starts_at: "", ends_at: "", venue: "" };
    if (!d.title.trim()) { setError("Nama aktivitas wajib diisi."); return; }
    setActivityBusy(item.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities", { method: "POST", body: JSON.stringify({ title: d.title, concept: d.concept, starts_at: d.starts_at ? new Date(d.starts_at).toISOString() : null, ends_at: d.ends_at ? new Date(d.ends_at).toISOString() : null, venue: d.venue }) });
      await loadActivities(item); setActivityDrafts((current) => ({ ...current, [item.id]: { title: "", concept: "", starts_at: "", ends_at: "", venue: "" } })); setNotice("Aktivitas berhasil dibuat.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Aktivitas gagal dibuat."); }
    finally { setActivityBusy(null); }
  }
  async function updateActivityStatus(item: Proker, activity: Activity, status: string) {
    setActivityBusy(activity.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id), { method: "PUT", body: JSON.stringify({ title: activity.title, concept: activity.concept, starts_at: activity.starts_at, ends_at: activity.ends_at, venue: activity.venue, status, expected_updated_at: activity.updated_at }) });
      await loadActivities(item); setNotice("Status aktivitas diperbarui.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Status aktivitas gagal diperbarui."); }
    finally { setActivityBusy(null); }
  }
  async function createActivityNeed(item: Proker, activity: Activity) {
    const d = activityNeedDrafts[activity.id] ?? { item_name: "", description: "", quantity: "", unit: "", responsible_membership_id: "" };
    if (!d.item_name.trim()) { setError("Nama kebutuhan wajib diisi."); return; }
    setActivityBusy(activity.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/needs", { method: "POST", body: JSON.stringify({ item_name: d.item_name, description: d.description, quantity: d.quantity ? Number(d.quantity) : null, unit: d.unit, status: "needed", responsible_membership_id: d.responsible_membership_id || null }) });
      const result = await apiRequest<ListResponse<ActivityNeed>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/needs");
      setActivityNeeds((current) => ({ ...current, [activity.id]: result.items })); setActivityNeedDrafts((current) => ({ ...current, [activity.id]: { item_name: "", description: "", quantity: "", unit: "", responsible_membership_id: "" } })); setNotice("Kebutuhan aktivitas ditambahkan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Kebutuhan gagal ditambahkan."); }
    finally { setActivityBusy(null); }
  }
  async function updateActivityNeed(item: Proker, activity: Activity, need: ActivityNeed, status: string, responsibleMembershipID = need.responsible_membership_id) {
    setActivityBusy(need.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/needs/" + encodeURIComponent(need.id), { method: "PUT", body: JSON.stringify({ item_name: need.item_name, description: need.description, quantity: need.quantity, unit: need.unit, status, responsible_membership_id: responsibleMembershipID, expected_updated_at: need.updated_at }) });
      const result = await apiRequest<ListResponse<ActivityNeed>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/needs");
      setActivityNeeds((current) => ({ ...current, [activity.id]: result.items }));
      setNotice("Status kebutuhan diperbarui; kesiapan aktivitas dihitung ulang.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Status kebutuhan gagal diperbarui."); }
    finally { setActivityBusy(null); }
  }
  function beginRundownEdit(entry: RundownItem) {
    const toLocalInput = (value: string | null) => {
      if (!value) return "";
      const date = new Date(value);
      if (Number.isNaN(date.getTime())) return "";
      const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
      return local.toISOString().slice(0, 16);
    };
    setRundownEditDrafts((current) => ({
      ...current,
      [entry.id]: {
        title: entry.title,
        description: entry.description,
        starts_at: toLocalInput(entry.starts_at),
        ends_at: toLocalInput(entry.ends_at),
        location: entry.location,
        sort_order: String(entry.sort_order),
      },
    }));
    setError("");
    setNotice("");
  }

  async function updateRundown(item: Proker, activity: Activity, entry: RundownItem) {
    const draft = rundownEditDrafts[entry.id];
    if (!draft) return;
    const sort_order = Number(draft.sort_order);
    const startsAt = draft.starts_at ? new Date(draft.starts_at) : null;
    const endsAt = draft.ends_at ? new Date(draft.ends_at) : null;
    if (!draft.title.trim() || !Number.isInteger(sort_order) || sort_order < 0) {
      setError("Nama agenda dan urutan (bilangan bulat 0 atau lebih) wajib valid.");
      return;
    }
    if ((startsAt && Number.isNaN(startsAt.getTime())) || (endsAt && Number.isNaN(endsAt.getTime())) || (startsAt && endsAt && endsAt <= startsAt)) {
      setError("Waktu selesai harus lebih akhir daripada waktu mulai.");
      return;
    }
    setActivityBusy(activity.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/rundown/" + encodeURIComponent(entry.id), {
        method: "PUT",
        body: JSON.stringify({
          title: draft.title.trim(), description: draft.description,
          starts_at: startsAt ? startsAt.toISOString() : null,
          ends_at: endsAt ? endsAt.toISOString() : null,
          location: draft.location, sort_order, expected_updated_at: entry.updated_at,
        }),
      });
      const result = await apiRequest<ListResponse<RundownItem>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/rundown");
      setActivityRundowns((current) => ({ ...current, [activity.id]: result.items }));
      setRundownEditDrafts((current) => { const next = { ...current }; delete next[entry.id]; return next; });
      setNotice("Agenda rundown diperbarui; riwayat perubahan tetap tersimpan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Rundown gagal diperbarui."); }
    finally { setActivityBusy(null); }
  }

  async function createRundown(item: Proker, activity: Activity) {
    const d = rundownDrafts[activity.id] ?? { title: "", description: "", starts_at: "", ends_at: "", location: "", sort_order: String((activityRundowns[activity.id] ?? []).length + 1) };
    if (!d.title.trim()) { setError("Nama agenda rundown wajib diisi."); return; }
    setActivityBusy(activity.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/rundown", { method: "POST", body: JSON.stringify({ title: d.title, description: d.description, starts_at: d.starts_at ? new Date(d.starts_at).toISOString() : null, ends_at: d.ends_at ? new Date(d.ends_at).toISOString() : null, location: d.location, sort_order: Number(d.sort_order) }) });
      const result = await apiRequest<ListResponse<RundownItem>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/activities/" + encodeURIComponent(activity.id) + "/rundown");
      setActivityRundowns((current) => ({ ...current, [activity.id]: result.items })); setRundownDrafts((current) => ({ ...current, [activity.id]: { title: "", description: "", starts_at: "", ends_at: "", location: "", sort_order: String(result.items.length + 1) } })); setNotice("Agenda rundown ditambahkan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Rundown gagal ditambahkan."); }
    finally { setActivityBusy(null); }
  }

  async function loadEligibleMembers(item: Proker, scope: "roles" | "committee" | "issues" | "tasks" | "activities") {
    const cacheKey = item.id + ":" + scope;
    if (eligibleMembersByProker[cacheKey]) return;
    const url = "/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/eligible-members/" + scope;
    const all: EligibleMember[] = [];
    for (let offset = 0; offset <= 10000; offset += 100) {
      const result = await apiRequest<ListResponse<EligibleMember>>(url + "?limit=100&offset=" + offset);
      all.push(...result.items);
      if (!result.has_more) {
        setEligibleMembersByProker((current) => ({ ...current, [cacheKey]: all }));
        return;
      }
      if (offset >= 10000) throw new Error("Daftar anggota aktif melebihi batas pengambilan aman; hasil tidak ditampilkan sebagian.");
    }
  }
  async function loadRoles(item: Proker) { const result=await apiRequest<ListResponse<ProkerRole>>("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/roles");setRolesByProker((current)=>({...current,[item.id]:result.items})); }
  async function toggleRoles(item: Proker) { const opening=!rolesOpen[item.id];setRolesOpen((current)=>({...current,[item.id]:opening}));if(opening){try{await loadEligibleMembers(item,"roles");if(!rolesByProker[item.id])await loadRoles(item);}catch(cause){setError(cause instanceof Error?cause.message:"Peran Proker gagal dimuat.");setRolesOpen((current)=>({...current,[item.id]:false}));}}}
  async function assignRole(item: Proker) { const d=roleDrafts[item.id]??{membership_id:"",role_code:"ketua_pelaksana"};if(!d.membership_id.trim()){setError("ID keanggotaan wajib diisi.");return;}setOperationsBusy(item.id);setError("");setNotice("");try{await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/roles",{method:"POST",body:JSON.stringify(d)});await loadRoles(item);setRoleDrafts((current)=>({...current,[item.id]:{membership_id:"",role_code:d.role_code}}));setNotice("Peran pelaksana ditetapkan.");}catch(cause){setError(cause instanceof Error?cause.message:"Peran gagal ditetapkan.");}finally{setOperationsBusy(null);}}
  async function endRole(item: Proker, role: ProkerRole) { const reason=window.prompt("Alasan mengakhiri penugasan (minimal 10 karakter):");if(!reason||reason.trim().length<10)return;setOperationsBusy(role.id);setError("");setNotice("");try{await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/roles/"+encodeURIComponent(role.id)+"/end",{method:"POST",body:JSON.stringify({reason})});await loadRoles(item);setNotice("Penugasan peran diakhiri; riwayat dipertahankan.");}catch(cause){setError(cause instanceof Error?cause.message:"Peran gagal diakhiri.");}finally{setOperationsBusy(null);}}
  async function loadIssues(item: Proker) { const result=await apiRequest<ListResponse<Issue>>("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/issues");setIssuesByProker((current)=>({...current,[item.id]:result.items})); }
  async function toggleIssues(item: Proker) { const opening=!issuesOpen[item.id];setIssuesOpen((current)=>({...current,[item.id]:opening}));if(opening){try{if(!issuesByProker[item.id])await loadIssues(item);try{await loadEligibleMembers(item,"issues");}catch{/* Read-only issue viewers may not have issue.manage; keep the issue list visible. */}}catch(cause){setError(cause instanceof Error?cause.message:"Laporan masalah gagal dimuat.");setIssuesOpen((current)=>({...current,[item.id]:false}));}}}
  async function createIssue(item: Proker) { const d=issueDrafts[item.id]??{title:"",description:"",severity:"medium",owner_membership_id:""};if(!d.title.trim()){setError("Judul masalah wajib diisi.");return;}setOperationsBusy(item.id);setError("");setNotice("");try{await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/issues",{method:"POST",body:JSON.stringify({...d,owner_membership_id:d.owner_membership_id||null})});await loadIssues(item);setIssueDrafts((current)=>({...current,[item.id]:{title:"",description:"",severity:"medium",owner_membership_id:""}}));setNotice("Masalah berhasil dilaporkan.");}catch(cause){setError(cause instanceof Error?cause.message:"Laporan masalah gagal dibuat.");}finally{setOperationsBusy(null);}}
  async function toggleIssueHistory(item: Proker, issue: Issue) {
    const opening = !issueHistoryOpen[issue.id];
    setIssueHistoryOpen((current) => ({ ...current, [issue.id]: opening }));
    if (!opening || issueHistoryByID[issue.id]) return;
    try {
      const result = await apiRequest<ListResponse<IssueHistory>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/issues/" + encodeURIComponent(issue.id) + "/history");
      setIssueHistoryByID((current) => ({ ...current, [issue.id]: result.items }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Riwayat masalah gagal dimuat.");
      setIssueHistoryOpen((current) => ({ ...current, [issue.id]: false }));
    }
  }

  async function assignIssueOwner(item: Proker, issue: Issue, ownerMembershipID: string) {
    setOperationsBusy(issue.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/issues/" + encodeURIComponent(issue.id), {
        method: "PUT",
        body: JSON.stringify({
          title: issue.title, description: issue.description, severity: issue.severity,
          status: issue.status, owner_membership_id: ownerMembershipID || null,
          follow_up: issue.follow_up, expected_updated_at: issue.updated_at,
        }),
      });
      await loadIssues(item);
      setNotice("Penanggung jawab masalah diperbarui.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Penanggung jawab gagal diperbarui."); }
    finally { setOperationsBusy(null); }
  }

  async function changeIssue(item: Proker, issue: Issue, status: string) { setOperationsBusy(issue.id);setError("");setNotice("");try{await apiRequest("/api/v1/operations/prokers/"+encodeURIComponent(item.id)+"/issues/"+encodeURIComponent(issue.id),{method:"PUT",body:JSON.stringify({title:issue.title,description:issue.description,severity:issue.severity,status,owner_membership_id:issue.owner_membership_id,follow_up:status==="resolved"||status==="closed"?(issue.follow_up||"Tindak lanjut selesai dan diverifikasi."):issue.follow_up,expected_updated_at:issue.updated_at})});await loadIssues(item);setNotice("Status masalah diperbarui.");}catch(cause){setError(cause instanceof Error?cause.message:"Status masalah gagal diperbarui.");}finally{setOperationsBusy(null);}}

  function updateTaskDraft(prokerID: string, field: keyof TaskDraft, value: string) {
    setTaskDrafts((current) => {
      const draft = current[prokerID] ?? { title: "", description: "", priority: "normal", due_at: "", assignee_membership_id: "" };
      return { ...current, [prokerID]: { ...draft, [field]: value } };
    });
  }


  function beginEdit(item: Proker) {
    setEditing(item);
    setForm({
      ...emptyForm,
      title: item.title,
      purpose: item.purpose,
      description: item.description,
      division_id: item.division_id ?? "",
      starts_on: item.starts_on ?? "",
      ends_on: item.ends_on ?? "",
    });
    setNotice("");
  }

  async function runWorkflowAction(item: Proker, action: string, requiresReason = false) {
    const reason = (workflowReasons[item.id] ?? "").trim();
    if (requiresReason && !reason) {
      setError("Alasan wajib diisi untuk tindakan ini.");
      return;
    }
    setWorkflowBusy(`${item.id}:${action}`);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/api/v1/operations/prokers/${encodeURIComponent(item.id)}/${action}`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      setWorkflowReasons((current) => ({ ...current, [item.id]: "" }));
      setNotice("Tindakan alur Proker berhasil dicatat.");
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Tindakan alur Proker gagal.");
    } finally {
      setWorkflowBusy(null);
    }
  }

  async function toggleTasks(item: Proker) {
    const nextOpen = !tasksOpen[item.id];
    setTasksOpen((current) => ({ ...current, [item.id]: nextOpen }));
    if (!nextOpen || tasksByProker[item.id]) return;
    try { await loadEligibleMembers(item, "tasks"); } catch { /* Read-only task viewers may not have task.manage. */ }
    try {
      const result = await apiRequest<ListResponse<Task>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/tasks");
      setTasksByProker((current) => ({ ...current, [item.id]: result.items }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Daftar tugas gagal dimuat.");
      setTasksOpen((current) => ({ ...current, [item.id]: false }));
    }
  }

  async function createTask(item: Proker) {
    const draft = taskDrafts[item.id] ?? { title: "", description: "", priority: "normal", due_at: "", assignee_membership_id: "" };
    if (!draft.title.trim()) { setError("Nama tugas wajib diisi."); return; }
    setTaskBusy(item.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/tasks", {
        method: "POST",
        body: JSON.stringify({
          title: draft.title, description: draft.description, priority: draft.priority,
          due_at: draft.due_at ? new Date(draft.due_at).toISOString() : null,
          assignee_membership_id: draft.assignee_membership_id.trim() || null,
        }),
      });
      const result = await apiRequest<ListResponse<Task>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/tasks");
      setTasksByProker((current) => ({ ...current, [item.id]: result.items }));
      setTaskDrafts((current) => ({ ...current, [item.id]: { title: "", description: "", priority: "normal", due_at: "", assignee_membership_id: "" } }));
      setNotice("Tugas berhasil ditambahkan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Tugas gagal dibuat."); }
    finally { setTaskBusy(null); }
  }

  async function changeTaskStatus(item: Proker, task: Task, status: string) {
    const progress = status === "done" ? 100 : status === "todo" ? 0 : Math.min(task.progress_percent, 99);
    setTaskBusy(task.id); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/tasks/" + encodeURIComponent(task.id), {
        method: "PUT",
        body: JSON.stringify({
          title: task.title, description: task.description,
          assignee_membership_id: task.assignee_membership_id,
          priority: task.priority, status, progress_percent: progress,
          due_at: task.due_at, expected_updated_at: task.updated_at,
        }),
      });
      const result = await apiRequest<ListResponse<Task>>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/tasks");
      setTasksByProker((current) => ({ ...current, [item.id]: result.items }));
      setNotice("Status tugas berhasil diperbarui.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Status tugas gagal diperbarui."); }
    finally { setTaskBusy(null); }
  }

  async function toggleAmendmentList(item: Proker) {
    const nextOpen = !amendmentListOpen[item.id];
    setAmendmentListOpen((current) => ({ ...current, [item.id]: nextOpen }));
    if (!nextOpen || amendmentsByProker[item.id]) return;
    try {
      const result = await apiRequest<{ items: Amendment[] }>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/amendments");
      setAmendmentsByProker((current) => ({ ...current, [item.id]: result.items }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Daftar amendemen gagal dimuat.");
      setAmendmentListOpen((current) => ({ ...current, [item.id]: false }));
    }
  }

  async function runAmendmentAction(item: Proker, amendment: Amendment, action: string, requiresReason = false) {
    const reason = (workflowReasons[amendment.id] ?? "").trim();
    if (requiresReason && !reason) { setError("Alasan wajib diisi untuk tindakan amendemen ini."); return; }
    setAmendmentBusy(amendment.id);
    setError("");
    setNotice("");
    try {
      await apiRequest("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/amendments/" + encodeURIComponent(amendment.id) + "/" + action, {
        method: "POST", body: JSON.stringify({ reason }),
      });
      setWorkflowReasons((current) => ({ ...current, [amendment.id]: "" }));
      const result = await apiRequest<{ items: Amendment[] }>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/amendments");
      setAmendmentsByProker((current) => ({ ...current, [item.id]: result.items }));
      setNotice("Tindakan amendemen berhasil dicatat.");
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Tindakan amendemen gagal.");
    } finally { setAmendmentBusy(null); }
  }

  async function submitAmendment(item: Proker) {
    const draft = amendmentDrafts[item.id] ?? {
      reason: "", title: item.title, purpose: item.purpose, description: item.description,
      starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "",
    };
    if (!draft.reason.trim() || !draft.title.trim()) {
      setError("Alasan amendemen dan nama Proker wajib diisi.");
      return;
    }
    setAmendmentBusy(item.id);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/api/v1/operations/prokers/${encodeURIComponent(item.id)}/amendments`, {
        method: "POST",
        body: JSON.stringify({
          reason: draft.reason, title: draft.title, purpose: draft.purpose,
          description: draft.description, starts_on: draft.starts_on || null,
          ends_on: draft.ends_on || null,
        }),
      });
      setNotice("Usulan amendemen tersimpan dan menunggu pemeriksaan administratif.");
      setAmendmentOpen((current) => ({ ...current, [item.id]: false }));
      const amendments = await apiRequest<{ items: Amendment[] }>("/api/v1/operations/prokers/" + encodeURIComponent(item.id) + "/amendments");
      setAmendmentsByProker((current) => ({ ...current, [item.id]: amendments.items }));
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Gagal mengajukan amendemen.");
    } finally {
      setAmendmentBusy(null);
    }
  }

  async function toggleHistory(item: Proker) {
    const nextOpen = !historyOpen[item.id];
    setHistoryOpen((current) => ({ ...current, [item.id]: nextOpen }));
    if (!nextOpen || historyItems[item.id]) return;
    try {
      const result = await apiRequest<{ items: Array<{ id: string; action: string; reason: string; actor_user_id: string; version_number?: number; created_at: string }> }>(
        `/api/v1/operations/prokers/${encodeURIComponent(item.id)}/history`,
      );
      setHistoryItems((current) => ({ ...current, [item.id]: result.items }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Riwayat Proker gagal dimuat.");
      setHistoryOpen((current) => ({ ...current, [item.id]: false }));
    }
  }

  function resetForm() {
    setEditing(null);
    setForm(emptyForm);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    setError("");
    setNotice("");
    try {
      if (editing) {
        await apiRequest(`/api/v1/operations/prokers/${encodeURIComponent(editing.id)}`, {
          method: "PUT",
          body: JSON.stringify({
            title: form.title,
            purpose: form.purpose,
            description: form.description,
            starts_on: form.starts_on || null,
            ends_on: form.ends_on || null,
            expected_updated_at: editing.updated_at,
          }),
        });
        setNotice("Perubahan Proker berhasil disimpan.");
      } else {
        const query = form.division_id ? `?division_id=${encodeURIComponent(form.division_id)}` : "";
        await apiRequest(`/api/v1/operations/prokers${query}`, {
          method: "POST",
          body: JSON.stringify({
            code: form.code,
            title: form.title,
            purpose: form.purpose,
            description: form.description,
            division_id: form.division_id || null,
            starts_on: form.starts_on || null,
            ends_on: form.ends_on || null,
          }),
        });
        setNotice("Proker berhasil dibuat dalam status draft.");
      }
      resetForm();
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Gagal menyimpan Proker.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" aria-labelledby="proker-title">
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/operations/divisions">Ruang kerja divisi →</a>
        <a className="directory-back-link" href="/">← Beranda</a>
        <p className="auth-eyebrow">Operasional · Program kerja</p>
        <h1 id="proker-title">Program kerja</h1>
        <p className="auth-description">
          Kelola daftar Proker pada periode aktif. Perubahan data mengikuti izin dan lingkup organisasi akun.
        </p>
        <p><a className="directory-back-link" href="/operations/secretariat">Buka Dashboard Sekretariat →</a></p>
        <p><a className="directory-back-link" href="/operations/calendar">Lihat Jadwal & Tenggat Proker →</a></p>
        <p><a className="directory-back-link" href="/operations/finance">Buka Ruang Kerja Finance →</a></p>

        {loading && <p className="placement-message" role="status">Memuat Proker…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}

        {!loading && !error && (
          <section className="member-detail-section" aria-labelledby="proker-list-title">
            <h2 id="proker-list-title">Daftar Proker</h2>
            {items.length === 0 ? (
              <p className="directory-empty">Belum ada Proker pada periode aktif.</p>
            ) : (
              <div className="directory-list">
                {items.map((item) => (
                  <article className="directory-item" key={item.id}>
                    <div className="directory-item-heading">
                      <div>
                        <strong>{item.title}</strong>
                        <span>{item.code} · {divisions.find((division) => division.id === item.division_id)?.name ?? "Program umum"}</span>
                      </div>
                      <span className="directory-status">{item.workflow_status.replaceAll("_", " ")}</span>
                    </div>
                    {item.purpose && <p>{item.purpose}</p>}
                    <p className="directory-no-appointment">
                      {item.starts_on ?? "Tanggal mulai belum ditentukan"}
                      {item.ends_on ? ` – ${item.ends_on}` : ""}
                    </p>
                    {item.status === "draft" && ["draft", "changes_requested"].includes(item.workflow_status) && (
                      <button className="directory-action" type="button" onClick={() => beginEdit(item)}>
                        Ubah informasi Proker
                      </button>
                    )}
                    <div className="directory-pagination">
                      {["draft", "changes_requested"].includes(item.workflow_status) && (
                        <button className="directory-action" type="button" disabled={workflowBusy !== null}
                          onClick={() => void runWorkflowAction(item, "submit")}>Kirim untuk pemeriksaan</button>
                      )}
                      {item.workflow_status === "submitted" && (
                        <>
                          <button className="directory-action" type="button" disabled={workflowBusy !== null}
                            onClick={() => void runWorkflowAction(item, "administrative-review")}>Lolos pemeriksaan administratif</button>
                          <button className="directory-action" type="button" disabled={workflowBusy !== null}
                            onClick={() => void runWorkflowAction(item, "request-changes", true)}>Minta revisi</button>
                        </>
                      )}
                      {item.workflow_status === "admin_reviewed" && (
                        <>
                          <button className="directory-action" type="button" disabled={workflowBusy !== null}
                            onClick={() => void runWorkflowAction(item, "decision", true)}>Setujui Proker</button>
                          <button className="directory-action" type="button" disabled={workflowBusy !== null}
                            onClick={() => void runWorkflowAction(item, "reject", true)}>Tolak Proker</button>
                          <button className="directory-action" type="button" disabled={workflowBusy !== null}
                            onClick={() => void runWorkflowAction(item, "request-changes", true)}>Minta revisi</button>
                        </>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button"
                          onClick={() => {
                            setAmendmentOpen((current) => ({ ...current, [item.id]: !current[item.id] }));
                            setAmendmentDrafts((current) => current[item.id] ? current : ({
                              ...current,
                              [item.id]: { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" },
                            }));
                          }}>
                          {amendmentOpen[item.id] ? "Tutup amendemen" : "Ajukan amendemen"}
                        </button>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button" onClick={() => void toggleCommittee(item)}>
                          {committeeOpen[item.id] ? "Tutup kepanitiaan" : "Kelola kepanitiaan"}
                        </button>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button" onClick={() => void toggleMilestones(item)}>
                          {milestonesOpen[item.id] ? "Tutup timeline" : "Kelola timeline"}
                        </button>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button" onClick={() => void toggleActivities(item)}>
                          {activitiesOpen[item.id] ? "Tutup aktivitas" : "Kelola aktivitas"}
                        </button>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button" onClick={() => void toggleRoles(item)}>{rolesOpen[item.id] ? "Tutup peran" : "Kelola peran pelaksana"}</button>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button" onClick={() => void toggleIssues(item)}>{issuesOpen[item.id] ? "Tutup laporan masalah" : "Kelola masalah"}</button>
                      )}
                      {item.workflow_status === "approved" && (
                        <button className="directory-action" type="button" onClick={() => void toggleTasks(item)}>
                          {tasksOpen[item.id] ? "Tutup tugas" : "Kelola tugas"}
                        </button>
                      )}
                      <button className="directory-action" type="button" onClick={() => void toggleAmendmentList(item)}>
                        {amendmentListOpen[item.id] ? "Tutup daftar amendemen" : "Lihat daftar amendemen"}
                      </button>
                      {!["cancelled", "rejected"].includes(item.workflow_status) && (
                        <button className="directory-action" type="button" disabled={workflowBusy !== null}
                          onClick={() => void runWorkflowAction(item, "cancel", true)}>Batalkan Proker</button>
                      )}
                      <button className="directory-action" type="button" onClick={() => void toggleHistory(item)}>
                        {historyOpen[item.id] ? "Tutup riwayat" : "Lihat riwayat"}
                      </button>
                    </div>
                    {!["cancelled", "rejected"].includes(item.workflow_status) && (
                      <label className="auth-label">
                        Alasan tindakan (wajib untuk revisi, penolakan, pembatalan, dan keputusan)
                        <textarea rows={2} value={workflowReasons[item.id] ?? ""}
                          onChange={(event) => setWorkflowReasons((current) => ({ ...current, [item.id]: event.target.value }))}
                          aria-label={`Alasan tindakan untuk ${item.title}`} />
                      </label>
                    )}
                    <ProkerChecklistPanel prokerId={item.id} periodId={item.period_id} />
                    {rolesOpen[item.id] && (
                      <section className="member-detail-section" aria-label={"Peran Proker " + item.title}>
                        <h3>Penanggung jawab Proker</h3>
                        {(rolesByProker[item.id]??[]).map((role)=><article className="directory-item" key={role.id}><strong>{role.role_code.replaceAll("_"," ")}</strong><p>{role.member_name} · {role.ends_at?"Berakhir":"Aktif"}</p>{!role.ends_at&&<button className="directory-action" type="button" disabled={operationsBusy!==null} onClick={()=>void endRole(item,role)}>Akhiri penugasan</button>}</article>)}
                        <form className="auth-form" onSubmit={(event)=>{event.preventDefault();void assignRole(item);}}>
                          <h3>Tetapkan peran</h3>
                          <label className="auth-label">Anggota aktif<select required value={roleDrafts[item.id]?.membership_id??""} onChange={(event)=>setRoleDrafts((current)=>({...current,[item.id]:{membership_id:event.target.value,role_code:current[item.id]?.role_code??"ketua_pelaksana"}}))}><option value="">Pilih anggota</option>{(eligibleMembersByProker[item.id + ":roles"]??[]).map((member)=><option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select></label>
                          <label className="auth-label">Peran<select value={roleDrafts[item.id]?.role_code??"ketua_pelaksana"} onChange={(event)=>setRoleDrafts((current)=>({...current,[item.id]:{membership_id:current[item.id]?.membership_id??"",role_code:event.target.value}}))}><option value="ketua_pelaksana">Ketua pelaksana</option><option value="wakil_pelaksana">Wakil pelaksana</option><option value="sekretaris_proker">Sekretaris Proker</option></select></label>
                          <button className="directory-action" type="submit" disabled={operationsBusy!==null}>Tetapkan peran</button>
                        </form>
                      </section>
                    )}
                    {issuesOpen[item.id] && (
                      <section className="member-detail-section" aria-label={"Masalah Proker " + item.title}>
                        <h3>Laporan masalah dan tindak lanjut</h3>
                        {(issuesByProker[item.id]??[]).map((issue)=><article className="directory-item" key={issue.id}><div className="directory-item-heading"><strong>{issue.title}</strong><span className="directory-status">{issue.severity} · {issue.status}</span></div>{issue.description&&<p>{issue.description}</p>}<label className="auth-label">Penanggung jawab<select value={issue.owner_membership_id??""} disabled={operationsBusy!==null || !eligibleMembersByProker[item.id + ":issues"]} onChange={(event)=>void assignIssueOwner(item,issue,event.target.value)}><option value="">Belum ditetapkan</option>{(eligibleMembersByProker[item.id + ":issues"]??[]).map((member)=><option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select></label>{issue.follow_up&&<p>Tindak lanjut: {issue.follow_up}</p>}<button className="directory-action" type="button" onClick={()=>void toggleIssueHistory(item,issue)}>{issueHistoryOpen[issue.id]?"Tutup riwayat":"Lihat riwayat"}</button>{issueHistoryOpen[issue.id]&&<ol className="directory-history">{(issueHistoryByID[issue.id]??[]).map((event,index)=><li key={issue.id+"-"+event.created_at+"-"+index}><strong>{event.event_type}</strong><span>{new Date(event.created_at).toLocaleString("id-ID")}</span><small>Aktor: {event.actor_user_id}</small></li>)}</ol>}{issue.status!=="closed"&&<div className="directory-pagination">{issue.status==="open"&&<button className="directory-action" type="button" disabled={operationsBusy!==null} onClick={()=>void changeIssue(item,issue,"in_progress")}>Tangani</button>}{issue.status!=="escalated"&&<button className="directory-action" type="button" disabled={operationsBusy!==null} onClick={()=>void changeIssue(item,issue,"escalated")}>Eskalasi</button>}{!["resolved","closed"].includes(issue.status)&&<button className="directory-action" type="button" disabled={operationsBusy!==null} onClick={()=>void changeIssue(item,issue,"resolved")}>Tandai selesai</button>}{issue.status==="resolved"&&<button className="directory-action" type="button" disabled={operationsBusy!==null} onClick={()=>void changeIssue(item,issue,"closed")}>Tutup</button>}</div>}</article>)}
                        <form className="auth-form" onSubmit={(event)=>{event.preventDefault();void createIssue(item);}}>
                          <h3>Laporkan masalah</h3>
                          <label className="auth-label">Judul<input required maxLength={180} value={issueDrafts[item.id]?.title??""} onChange={(event)=>setIssueDrafts((current)=>({...current,[item.id]:{title:event.target.value,description:current[item.id]?.description??"",severity:current[item.id]?.severity??"medium",owner_membership_id:current[item.id]?.owner_membership_id??""}}))}/></label>
                          <label className="auth-label">Deskripsi<textarea rows={2} value={issueDrafts[item.id]?.description??""} onChange={(event)=>setIssueDrafts((current)=>({...current,[item.id]:{title:current[item.id]?.title??"",description:event.target.value,severity:current[item.id]?.severity??"medium",owner_membership_id:current[item.id]?.owner_membership_id??""}}))}/></label>
                          <label className="auth-label">Tingkat dampak<select value={issueDrafts[item.id]?.severity??"medium"} onChange={(event)=>setIssueDrafts((current)=>({...current,[item.id]:{title:current[item.id]?.title??"",description:current[item.id]?.description??"",severity:event.target.value,owner_membership_id:current[item.id]?.owner_membership_id??""}}))}><option value="low">Rendah</option><option value="medium">Sedang</option><option value="high">Tinggi</option><option value="critical">Kritis</option></select></label>
                          <label className="auth-label">Penanggung jawab (opsional)<select value={issueDrafts[item.id]?.owner_membership_id??""} onChange={(event)=>setIssueDrafts((current)=>({...current,[item.id]:{title:current[item.id]?.title??"",description:current[item.id]?.description??"",severity:current[item.id]?.severity??"medium",owner_membership_id:event.target.value}}))}><option value="">Belum ditetapkan</option>{(eligibleMembersByProker[item.id + ":issues"]??[]).map((member)=><option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select></label>
                          <button className="directory-action" type="submit" disabled={operationsBusy!==null}>Kirim laporan</button>
                        </form>
                      </section>
                    )}
                    {activitiesOpen[item.id] && (
                      <section className="member-detail-section" aria-label={"Aktivitas " + item.title}>
                        <h3>Aktivitas pelaksanaan</h3>
                        {(activitiesByProker[item.id] ?? []).map((activity) => (
                          <article className="directory-item" key={activity.id}>
                            <div className="directory-item-heading"><strong>{activity.title}</strong><span className="directory-status">{activity.status}</span></div>
                            {activity.concept && <p>{activity.concept}</p>}
                            <p className="directory-no-appointment">{activity.venue || "Lokasi belum ditentukan"} · Kesiapan {activity.readiness_percent}%</p><label className="auth-label">Status aktivitas<select value={activity.status} disabled={activityBusy!==null} onChange={(event)=>void updateActivityStatus(item,activity,event.target.value)}><option value="planned">Direncanakan</option><option value="preparing">Persiapan</option><option value="ready">Siap</option><option value="running">Berlangsung</option><option value="completed">Selesai</option><option value="cancelled">Dibatalkan</option></select></label>
                            <h4>Kebutuhan</h4>
                            {(activityNeeds[activity.id] ?? []).map((need) => <div className="directory-item" key={need.id}><p>{need.item_name}{need.quantity !== null ? " · " + need.quantity + " " + (need.unit ?? "") : ""} · {need.status}</p><label className="auth-label">Penanggung jawab<select aria-label={"Penanggung jawab " + need.item_name} value={need.responsible_membership_id ?? ""} disabled={activityBusy !== null || !eligibleMembersByProker[item.id + ":activities"]} onChange={(event) => void updateActivityNeed(item, activity, need, need.status, event.target.value || null)}><option value="">Belum ditetapkan</option>{(eligibleMembersByProker[item.id + ":activities"] ?? []).map((member) => <option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select></label><select aria-label={"Status " + need.item_name} value={need.status} disabled={activityBusy !== null} onChange={(event) => void updateActivityNeed(item, activity, need, event.target.value)}><option value="needed">Dibutuhkan</option><option value="requested">Diminta</option><option value="available">Tersedia</option><option value="fulfilled">Terpenuhi</option><option value="cancelled">Dibatalkan</option></select></div>)}
                            <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void createActivityNeed(item, activity); }}>
                              <label className="auth-label">Nama kebutuhan<input required value={activityNeedDrafts[activity.id]?.item_name ?? ""} onChange={(event) => setActivityNeedDrafts((current) => ({ ...current, [activity.id]: { item_name: event.target.value, description: current[activity.id]?.description ?? "", quantity: current[activity.id]?.quantity ?? "", unit: current[activity.id]?.unit ?? "", responsible_membership_id: current[activity.id]?.responsible_membership_id ?? "" } }))} /></label>
                              <label className="auth-label">Jumlah<input type="number" min="0.01" step="0.01" value={activityNeedDrafts[activity.id]?.quantity ?? ""} onChange={(event) => setActivityNeedDrafts((current) => ({ ...current, [activity.id]: { item_name: current[activity.id]?.item_name ?? "", description: current[activity.id]?.description ?? "", quantity: event.target.value, unit: current[activity.id]?.unit ?? "", responsible_membership_id: current[activity.id]?.responsible_membership_id ?? "" } }))} /></label>
                              <label className="auth-label">Satuan<input value={activityNeedDrafts[activity.id]?.unit ?? ""} onChange={(event) => setActivityNeedDrafts((current) => ({ ...current, [activity.id]: { item_name: current[activity.id]?.item_name ?? "", description: current[activity.id]?.description ?? "", quantity: current[activity.id]?.quantity ?? "", unit: event.target.value, responsible_membership_id: current[activity.id]?.responsible_membership_id ?? "" } }))} /></label>
                              <label className="auth-label">Penanggung jawab (opsional)<select value={activityNeedDrafts[activity.id]?.responsible_membership_id ?? ""} onChange={(event) => setActivityNeedDrafts((current) => ({ ...current, [activity.id]: { item_name: current[activity.id]?.item_name ?? "", description: current[activity.id]?.description ?? "", quantity: current[activity.id]?.quantity ?? "", unit: current[activity.id]?.unit ?? "", responsible_membership_id: event.target.value } }))}><option value="">Belum ditetapkan</option>{(eligibleMembersByProker[item.id + ":activities"] ?? []).map((member) => <option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select></label>
                              <button className="directory-action" type="submit" disabled={activityBusy !== null}>Tambah kebutuhan</button>
                            </form>
                            <h4>Rundown</h4>
                            {(activityRundowns[activity.id] ?? []).map((entry) => {
                              const draft = rundownEditDrafts[entry.id];
                              return <div className="directory-item" key={entry.id}>
                                {!draft ? <>
                                  <p>{entry.sort_order}. {entry.title}{entry.starts_at ? " · " + new Date(entry.starts_at).toLocaleString("id-ID") : ""}{entry.ends_at ? " – " + new Date(entry.ends_at).toLocaleString("id-ID") : ""}</p>
                                  {entry.location && <p>Lokasi: {entry.location}</p>}
                                  <button className="directory-action" type="button" disabled={activityBusy !== null} onClick={() => beginRundownEdit(entry)}>Edit agenda</button>
                                </> : <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void updateRundown(item, activity, entry); }}>
                                  <label className="auth-label">Nama agenda<input required maxLength={180} value={draft.title} onChange={(event) => setRundownEditDrafts((current) => ({ ...current, [entry.id]: { ...current[entry.id], title: event.target.value } }))} /></label>
                                  <label className="auth-label">Deskripsi<textarea rows={2} value={draft.description} onChange={(event) => setRundownEditDrafts((current) => ({ ...current, [entry.id]: { ...current[entry.id], description: event.target.value } }))} /></label>
                                  <label className="auth-label">Waktu mulai<input type="datetime-local" value={draft.starts_at} onChange={(event) => setRundownEditDrafts((current) => ({ ...current, [entry.id]: { ...current[entry.id], starts_at: event.target.value } }))} /></label>
                                  <label className="auth-label">Waktu selesai<input type="datetime-local" value={draft.ends_at} onChange={(event) => setRundownEditDrafts((current) => ({ ...current, [entry.id]: { ...current[entry.id], ends_at: event.target.value } }))} /></label>
                                  <label className="auth-label">Lokasi<input maxLength={180} value={draft.location} onChange={(event) => setRundownEditDrafts((current) => ({ ...current, [entry.id]: { ...current[entry.id], location: event.target.value } }))} /></label>
                                  <label className="auth-label">Urutan<input required type="number" min="0" step="1" value={draft.sort_order} onChange={(event) => setRundownEditDrafts((current) => ({ ...current, [entry.id]: { ...current[entry.id], sort_order: event.target.value } }))} /></label>
                                  <div className="directory-pagination"><button className="directory-action" type="submit" disabled={activityBusy !== null}>Simpan perubahan</button><button className="directory-action" type="button" disabled={activityBusy !== null} onClick={() => setRundownEditDrafts((current) => { const next = { ...current }; delete next[entry.id]; return next; })}>Batal</button></div>
                                </form>}
                              </div>;
                            })}
                            <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void createRundown(item, activity); }}>
                              <label className="auth-label">Agenda<input required value={rundownDrafts[activity.id]?.title ?? ""} onChange={(event) => setRundownDrafts((current) => ({ ...current, [activity.id]: { title: event.target.value, description: current[activity.id]?.description ?? "", starts_at: current[activity.id]?.starts_at ?? "", ends_at: current[activity.id]?.ends_at ?? "", location: current[activity.id]?.location ?? "", sort_order: current[activity.id]?.sort_order ?? "1" } }))} /></label>
                              <label className="auth-label">Waktu mulai<input type="datetime-local" value={rundownDrafts[activity.id]?.starts_at ?? ""} onChange={(event) => setRundownDrafts((current) => ({ ...current, [activity.id]: { title: current[activity.id]?.title ?? "", description: current[activity.id]?.description ?? "", starts_at: event.target.value, ends_at: current[activity.id]?.ends_at ?? "", location: current[activity.id]?.location ?? "", sort_order: current[activity.id]?.sort_order ?? "1" } }))} /></label>
                              <label className="auth-label">Lokasi<input value={rundownDrafts[activity.id]?.location ?? ""} onChange={(event) => setRundownDrafts((current) => ({ ...current, [activity.id]: { title: current[activity.id]?.title ?? "", description: current[activity.id]?.description ?? "", starts_at: current[activity.id]?.starts_at ?? "", ends_at: current[activity.id]?.ends_at ?? "", location: event.target.value, sort_order: current[activity.id]?.sort_order ?? "1" } }))} /></label>
                              <button className="directory-action" type="submit" disabled={activityBusy !== null}>Tambah agenda</button>
                            </form>
                          </article>
                        ))}
                        <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void createActivity(item); }}>
                          <h3>Tambah aktivitas</h3>
                          <label className="auth-label">Nama aktivitas<input required maxLength={180} value={activityDrafts[item.id]?.title ?? ""} onChange={(event) => setActivityDrafts((current) => ({ ...current, [item.id]: { title: event.target.value, concept: current[item.id]?.concept ?? "", starts_at: current[item.id]?.starts_at ?? "", ends_at: current[item.id]?.ends_at ?? "", venue: current[item.id]?.venue ?? "" } }))} /></label>
                          <label className="auth-label">Konsep<textarea rows={2} value={activityDrafts[item.id]?.concept ?? ""} onChange={(event) => setActivityDrafts((current) => ({ ...current, [item.id]: { title: current[item.id]?.title ?? "", concept: event.target.value, starts_at: current[item.id]?.starts_at ?? "", ends_at: current[item.id]?.ends_at ?? "", venue: current[item.id]?.venue ?? "" } }))} /></label>
                          <label className="auth-label">Tempat<input value={activityDrafts[item.id]?.venue ?? ""} onChange={(event) => setActivityDrafts((current) => ({ ...current, [item.id]: { title: current[item.id]?.title ?? "", concept: current[item.id]?.concept ?? "", starts_at: current[item.id]?.starts_at ?? "", ends_at: current[item.id]?.ends_at ?? "", venue: event.target.value } }))} /></label>
                          <button className="directory-action" type="submit" disabled={activityBusy !== null}>Tambah aktivitas</button>
                        </form>
                      </section>
                    )}
                    {milestonesOpen[item.id] && (
                      <section className="member-detail-section" aria-label={"Timeline " + item.title}>
                        <h3>Milestone dan dependensi</h3>
                        <p className="directory-no-appointment">Skala waktu mengikuti rentang tanggal milestone yang tersedia. Batang menunjukkan rentang mulai–tenggat; satu tanggal ditampilkan sebagai penanda.</p>
                        {(milestonesByProker[item.id] ?? []).length === 0 ? <p>Belum ada milestone.</p> : (milestonesByProker[item.id] ?? []).map((milestone) => (
                          <article
                            className="directory-item"
                            key={milestone.id}
                            draggable={milestoneBusy === null}
                            onDragStart={() => setDraggedMilestoneID(milestone.id)}
                            onDragOver={(event) => event.preventDefault()}
                            onDrop={(event) => { event.preventDefault(); if (draggedMilestoneID) void reorderMilestones(item, draggedMilestoneID, milestone.id); }}
                            onDragEnd={() => setDraggedMilestoneID(null)}
                            aria-label={"Milestone " + milestone.title + ". Seret untuk mengubah urutan."}
                          >
                            <div className="directory-item-heading">
                              <strong>{milestone.title}</strong>
                              <span className="directory-status">{milestone.status.replaceAll("_", " ")}</span>
                              <span className="directory-no-appointment" aria-hidden="true">⠿ Seret untuk urutkan</span>
                              <button className="directory-action" type="button" aria-label={"Naikkan " + milestone.title} disabled={milestoneBusy !== null || (milestonesByProker[item.id] ?? []).findIndex((entry) => entry.id === milestone.id) === 0} onClick={() => moveMilestone(item, milestone, -1)}>Naik</button>
                              <button className="directory-action" type="button" aria-label={"Turunkan " + milestone.title} disabled={milestoneBusy !== null || (milestonesByProker[item.id] ?? []).findIndex((entry) => entry.id === milestone.id) === (milestonesByProker[item.id] ?? []).length - 1} onClick={() => moveMilestone(item, milestone, 1)}>Turun</button>
                            </div>
                            {milestone.description && <p>{milestone.description}</p>}
                            {(() => {
                              const geometry = milestoneTimelineGeometry(milestone, milestonesByProker[item.id] ?? []);
                              if (!geometry) return <p className="directory-no-appointment">Tanggal belum ditentukan.</p>;
                              return (
                                <div role="img" aria-label={geometry.point === null ? "Rentang " + (milestone.starts_on ?? "") + " sampai " + (milestone.due_on ?? "") : "Penanda tanggal " + (milestone.starts_on ?? milestone.due_on ?? "")}
                                  style={{ position: "relative", height: 10, margin: "8px 0", borderRadius: 999, background: "var(--surface-tertiary, #e5e7eb)", overflow: "hidden" }}>
                                  {geometry.point === null
                                    ? <div style={{ position: "absolute", left: geometry.left + "%", width: geometry.width + "%", height: "100%", borderRadius: 999, background: "currentColor", opacity: 0.7 }} />
                                    : <div style={{ position: "absolute", left: geometry.point + "%", top: 0, width: 10, height: 10, borderRadius: 999, background: "currentColor", transform: "translateX(-50%)" }} />}
                                </div>
                              );
                            })()}
                            <p className="directory-no-appointment">Mulai: {milestone.starts_on ?? "Belum ditentukan"} · Tenggat: {milestone.due_on ?? "Belum ditentukan"} · Dependensi: {milestone.depends_on.length}</p>
                            {milestoneEditDrafts[milestone.id] ? (
                              <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void saveMilestoneEdit(item, milestone); }}>
                                <label className="auth-label">Nama milestone<input required maxLength={180} value={milestoneEditDrafts[milestone.id].title} onChange={(event) => setMilestoneEditDrafts((current) => ({ ...current, [milestone.id]: { ...current[milestone.id], title: event.target.value } }))} /></label>
                                <label className="auth-label">Deskripsi<textarea rows={2} maxLength={10000} value={milestoneEditDrafts[milestone.id].description} onChange={(event) => setMilestoneEditDrafts((current) => ({ ...current, [milestone.id]: { ...current[milestone.id], description: event.target.value } }))} /></label>
                                <label className="auth-label">Tanggal mulai<input type="date" value={milestoneEditDrafts[milestone.id].starts_on} onChange={(event) => setMilestoneEditDrafts((current) => ({ ...current, [milestone.id]: { ...current[milestone.id], starts_on: event.target.value } }))} /></label>
                                <label className="auth-label">Tenggat<input type="date" value={milestoneEditDrafts[milestone.id].due_on} onChange={(event) => setMilestoneEditDrafts((current) => ({ ...current, [milestone.id]: { ...current[milestone.id], due_on: event.target.value } }))} /></label>
                                <div className="directory-pagination">
                                  <button className="directory-action" type="submit" disabled={milestoneBusy !== null}>{milestoneBusy === milestone.id ? "Menyimpan…" : "Simpan perubahan"}</button>
                                  <button className="directory-action" type="button" onClick={() => setMilestoneEditDrafts((current) => { const next = { ...current }; delete next[milestone.id]; return next; })}>Batal</button>
                                </div>
                              </form>
                            ) : (
                              <button className="directory-action" type="button" disabled={milestoneBusy !== null} onClick={() => beginMilestoneEdit(milestone)}>Edit detail</button>
                            )}
                            {milestone.depends_on.map((dependencyID) => <div className="directory-pagination" key={dependencyID}><span>{(milestonesByProker[item.id] ?? []).find((entry) => entry.id === dependencyID)?.title ?? "Milestone terkait"}</span><button className="directory-action" type="button" disabled={milestoneBusy!==null} onClick={() => void changeMilestoneDependency(item,milestone,dependencyID,true)}>Lepas dependensi</button></div>)}
                            <div className="directory-pagination"><select aria-label={"Tambah dependensi untuk " + milestone.title} value={dependencyDrafts[milestone.id] ?? ""} onChange={(event)=>setDependencyDrafts((current)=>({...current,[milestone.id]:event.target.value}))}><option value="">Pilih dependensi</option>{(milestonesByProker[item.id] ?? []).filter((entry)=>entry.id!==milestone.id&&!milestone.depends_on.includes(entry.id)).map((entry)=><option key={entry.id} value={entry.id}>{entry.title}</option>)}</select><button className="directory-action" type="button" disabled={milestoneBusy!==null||!dependencyDrafts[milestone.id]} onClick={()=>void changeMilestoneDependency(item,milestone,dependencyDrafts[milestone.id]??"")}>Tambah dependensi</button></div>
                            <div className="directory-pagination">
                              {milestone.status === "pending" && <button className="directory-action" type="button" disabled={milestoneBusy !== null} onClick={() => void changeMilestoneStatus(item, milestone, "in_progress")}>Mulai</button>}
                              {milestone.status === "in_progress" && <button className="directory-action" type="button" disabled={milestoneBusy !== null} onClick={() => void changeMilestoneStatus(item, milestone, "done")}>Tandai selesai</button>}
                              {milestone.status === "done" && <button className="directory-action" type="button" disabled={milestoneBusy !== null} onClick={() => void changeMilestoneStatus(item, milestone, "in_progress")}>Buka kembali</button>}
                            </div>
                          </article>
                        ))}
                        <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void createMilestone(item); }}>
                          <h3>Tambah milestone</h3>
                          <label className="auth-label">Nama milestone<input required maxLength={180} value={milestoneDrafts[item.id]?.title ?? ""} onChange={(event) => setMilestoneDrafts((current) => ({ ...current, [item.id]: { title: event.target.value, description: current[item.id]?.description ?? "", starts_on: current[item.id]?.starts_on ?? "", due_on: current[item.id]?.due_on ?? "" } }))} /></label>
                          <label className="auth-label">Deskripsi<textarea rows={2} value={milestoneDrafts[item.id]?.description ?? ""} onChange={(event) => setMilestoneDrafts((current) => ({ ...current, [item.id]: { title: current[item.id]?.title ?? "", description: event.target.value, starts_on: current[item.id]?.starts_on ?? "", due_on: current[item.id]?.due_on ?? "" } }))} /></label>
                          <label className="auth-label">Tanggal mulai<input type="date" value={milestoneDrafts[item.id]?.starts_on ?? ""} onChange={(event) => setMilestoneDrafts((current) => ({ ...current, [item.id]: { title: current[item.id]?.title ?? "", description: current[item.id]?.description ?? "", starts_on: event.target.value, due_on: current[item.id]?.due_on ?? "" } }))} /></label>
                          <label className="auth-label">Tenggat<input type="date" value={milestoneDrafts[item.id]?.due_on ?? ""} onChange={(event) => setMilestoneDrafts((current) => ({ ...current, [item.id]: { title: current[item.id]?.title ?? "", description: current[item.id]?.description ?? "", starts_on: current[item.id]?.starts_on ?? "", due_on: event.target.value } }))} /></label>
                          <button className="directory-action" type="submit" disabled={milestoneBusy !== null}>{milestoneBusy === item.id ? "Menyimpan…" : "Tambah milestone"}</button>
                        </form>
                      </section>
                    )}
                    {committeeOpen[item.id] && (
                      <section className="member-detail-section" aria-label={"Kepanitiaan " + item.title}>
                        <h3>Struktur kepanitiaan</h3>
                        {(committeeByProker[item.id]?.sections ?? []).map((section) => <article className="directory-item" key={section.id}><strong>{section.name}</strong>{section.description && <p>{section.description}</p>}</article>)}
                        <h3>Daftar anggota</h3>
                        {(committeeByProker[item.id]?.members ?? []).map((member) => <article className="directory-item" key={member.id}>
                          <div className="directory-item-heading"><strong>{member.member_name}</strong><span className="directory-status">{member.ends_at ? "Riwayat" : "Aktif"}</span></div>
                          <p>{member.section_name ?? "Belum ditempatkan pada seksi"} · {member.role_label}{member.is_person_in_charge ? " · Penanggung jawab" : ""}</p>
                          {!member.ends_at && <button className="directory-action" type="button" disabled={committeeBusy !== null} onClick={() => void endCommitteeMember(item,member)}>Akhiri penugasan</button>}
                        </article>)}
                        <form className="auth-form" onSubmit={(event) => {event.preventDefault();void createCommitteeSection(item);}}>
                          <h3>Tambah seksi</h3>
                          <label className="auth-label">Nama seksi<input required maxLength={120} value={committeeDrafts[item.id]?.section_name ?? ""} onChange={(event)=>updateCommitteeDraft(item.id,"section_name",event.target.value)}/></label>
                          <label className="auth-label">Deskripsi<textarea rows={2} value={committeeDrafts[item.id]?.section_description ?? ""} onChange={(event)=>updateCommitteeDraft(item.id,"section_description",event.target.value)}/></label>
                          <button className="directory-action" type="submit" disabled={committeeBusy!==null}>Tambah seksi</button>
                        </form>
                        <form className="auth-form" onSubmit={(event)=>{event.preventDefault();void assignCommitteeMember(item);}}>
                          <h3>Tambah anggota</h3>
                          <label className="auth-label">Anggota aktif<select required value={committeeDrafts[item.id]?.membership_id ?? ""} onChange={(event)=>updateCommitteeDraft(item.id,"membership_id",event.target.value)}><option value="">Pilih anggota</option>{(eligibleMembersByProker[item.id + ":committee"]??[]).map((member)=><option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select></label>
                          <label className="auth-label">Seksi<select value={committeeDrafts[item.id]?.section_id ?? ""} onChange={(event)=>updateCommitteeDraft(item.id,"section_id",event.target.value)}><option value="">Tanpa seksi</option>{(committeeByProker[item.id]?.sections ?? []).map((section)=><option key={section.id} value={section.id}>{section.name}</option>)}</select></label>
                          <label className="auth-label">Peran<input required maxLength={100} value={committeeDrafts[item.id]?.role_label ?? "Anggota"} onChange={(event)=>updateCommitteeDraft(item.id,"role_label",event.target.value)}/></label>
                          <label className="auth-label"><input type="checkbox" checked={committeeDrafts[item.id]?.is_person_in_charge ?? false} onChange={(event)=>updateCommitteeDraft(item.id,"is_person_in_charge",event.target.checked)}/> Penanggung jawab seksi</label>
                          <button className="directory-action" type="submit" disabled={committeeBusy!==null}>Tambah anggota</button>
                        </form>
                      </section>
                    )}
                    {tasksOpen[item.id] && (
                      <section className="member-detail-section" aria-label={"Tugas " + item.title}>
                        <h3>Daftar tugas</h3>
                        {(tasksByProker[item.id] ?? []).length === 0 ? <p>Belum ada tugas.</p> :
                          (tasksByProker[item.id] ?? []).map((task) => (
                            <article className="directory-item" key={task.id}>
                              <div className="directory-item-heading">
                                <strong>{task.title}</strong>
                                <span className="directory-status">{task.status.replaceAll("_", " ")}</span>
                              </div>
                              {task.description && <p>{task.description}</p>}
                              <p className="directory-no-appointment">Prioritas: {task.priority} · Progres: {task.progress_percent}% · Tenggat: {task.due_at ? new Date(task.due_at).toLocaleString("id-ID") : "Belum ditentukan"} · Penanggung jawab: {eligibleMembersByProker[item.id + ":tasks"]?.find((member) => member.membership_id === task.assignee_membership_id)?.full_name ?? (task.assignee_membership_id ? "Anggota tidak tersedia" : "Belum ditetapkan")}</p>
                              <div className="directory-pagination">
                                {task.status === "todo" && <button className="directory-action" type="button" disabled={taskBusy !== null} onClick={() => void changeTaskStatus(item, task, "in_progress")}>Mulai</button>}
                                {["todo", "in_progress", "blocked"].includes(task.status) && <button className="directory-action" type="button" disabled={taskBusy !== null} onClick={() => void changeTaskStatus(item, task, "done")}>Tandai selesai</button>}
                                {task.status === "done" && <button className="directory-action" type="button" disabled={taskBusy !== null} onClick={() => void changeTaskStatus(item, task, "in_progress")}>Buka kembali</button>}
                                {task.status !== "cancelled" && task.status !== "done" && <button className="directory-action" type="button" disabled={taskBusy !== null} onClick={() => void changeTaskStatus(item, task, "blocked")}>Tandai terhambat</button>}
                              </div>
                            </article>
                          ))}
                        <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void createTask(item); }}>
                          <h3>Tambah tugas</h3>
                          <label className="auth-label">Nama tugas
                            <input required maxLength={180} value={taskDrafts[item.id]?.title ?? ""} onChange={(event) => updateTaskDraft(item.id, "title", event.target.value)} />
                          </label>
                          <label className="auth-label">Deskripsi
                            <textarea rows={2} value={taskDrafts[item.id]?.description ?? ""} onChange={(event) => updateTaskDraft(item.id, "description", event.target.value)} />
                          </label>
                          <label className="auth-label">Prioritas
                            <select value={taskDrafts[item.id]?.priority ?? "normal"} onChange={(event) => updateTaskDraft(item.id, "priority", event.target.value)}>
                              <option value="low">Rendah</option><option value="normal">Normal</option><option value="high">Tinggi</option><option value="urgent">Mendesak</option>
                            </select>
                          </label>
                          <label className="auth-label">Tenggat
                            <input type="datetime-local" value={taskDrafts[item.id]?.due_at ?? ""} onChange={(event) => updateTaskDraft(item.id, "due_at", event.target.value)} />
                          </label>
                          <label className="auth-label">Penanggung jawab (opsional)
                            <select value={taskDrafts[item.id]?.assignee_membership_id ?? ""} disabled={!eligibleMembersByProker[item.id + ":tasks"]} onChange={(event) => updateTaskDraft(item.id, "assignee_membership_id", event.target.value)}><option value="">Belum ditetapkan</option>{(eligibleMembersByProker[item.id + ":tasks"] ?? []).map((member) => <option key={member.membership_id} value={member.membership_id}>{member.full_name}</option>)}</select>
                          </label>
                          <button className="directory-action" type="submit" disabled={taskBusy !== null}>{taskBusy === item.id ? "Menyimpan…" : "Tambah tugas"}</button>
                        </form>
                      </section>
                    )}
                    {amendmentListOpen[item.id] && (
                      <div className="member-detail-section" aria-label={"Daftar amendemen " + item.title}>
                        {(amendmentsByProker[item.id] ?? []).length === 0 ? <p>Belum ada usulan amendemen.</p> :
                          (amendmentsByProker[item.id] ?? []).map((amendment) => (
                            <article className="directory-item" key={amendment.id}>
                              <div className="directory-item-heading">
                                <strong>{amendment.proposed_snapshot.title}</strong>
                                <span className="directory-status">{amendment.status.replaceAll("_", " ")}</span>
                              </div>
                              <p>{amendment.reason}</p>
                              <p>{amendment.proposed_snapshot.starts_on ?? "Tanggal belum ditentukan"}{amendment.proposed_snapshot.ends_on ? " – " + amendment.proposed_snapshot.ends_on : ""}</p>
                              {amendment.status === "submitted" && (
                                <div className="directory-pagination">
                                  <button className="directory-action" type="button" disabled={amendmentBusy !== null}
                                    onClick={() => void runAmendmentAction(item, amendment, "administrative-review")}>Periksa administratif</button>
                                  <button className="directory-action" type="button" disabled={amendmentBusy !== null}
                                    onClick={() => void runAmendmentAction(item, amendment, "request-changes", true)}>Minta revisi</button>
                                </div>
                              )}
                              {amendment.status === "admin_reviewed" && (
                                <div className="directory-pagination">
                                  <button className="directory-action" type="button" disabled={amendmentBusy !== null}
                                    onClick={() => void runAmendmentAction(item, amendment, "approve")}>Setujui amendemen</button>
                                  <button className="directory-action" type="button" disabled={amendmentBusy !== null}
                                    onClick={() => void runAmendmentAction(item, amendment, "reject", true)}>Tolak amendemen</button>
                                  <button className="directory-action" type="button" disabled={amendmentBusy !== null}
                                    onClick={() => void runAmendmentAction(item, amendment, "request-changes", true)}>Minta revisi</button>
                                </div>
                              )}
                              {["submitted", "admin_reviewed"].includes(amendment.status) && (
                                <label className="auth-label">
                                  Alasan tindakan amendemen
                                  <textarea rows={2} value={workflowReasons[amendment.id] ?? ""}
                                    onChange={(event) => setWorkflowReasons((current) => ({ ...current, [amendment.id]: event.target.value }))} />
                                </label>
                              )}
                            </article>
                          ))}
                      </div>
                    )}
                    {amendmentOpen[item.id] && (
                      <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void submitAmendment(item); }}>
                        <label htmlFor={`amend-${item.id}-reason`}>Alasan perubahan</label>
                        <textarea id={`amend-${item.id}-reason`} required rows={2}
                          value={amendmentDrafts[item.id]?.reason ?? ""}
                          onChange={(event) => setAmendmentDrafts((current) => ({ ...current, [item.id]: { ...(current[item.id] ?? { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" }), reason: event.target.value } }))} />
                        <label htmlFor={`amend-${item.id}-title`}>Nama Proker</label>
                        <input id={`amend-${item.id}-title`} required value={amendmentDrafts[item.id]?.title ?? item.title}
                          onChange={(event) => setAmendmentDrafts((current) => ({ ...current, [item.id]: { ...(current[item.id] ?? { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" }), title: event.target.value } }))} />
                        <label htmlFor={`amend-${item.id}-purpose`}>Tujuan</label>
                        <textarea id={`amend-${item.id}-purpose`} rows={2} value={amendmentDrafts[item.id]?.purpose ?? item.purpose}
                          onChange={(event) => setAmendmentDrafts((current) => ({ ...current, [item.id]: { ...(current[item.id] ?? { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" }), purpose: event.target.value } }))} />
                        <label htmlFor={`amend-${item.id}-description`}>Deskripsi</label>
                        <textarea id={`amend-${item.id}-description`} rows={3} value={amendmentDrafts[item.id]?.description ?? item.description}
                          onChange={(event) => setAmendmentDrafts((current) => ({ ...current, [item.id]: { ...(current[item.id] ?? { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" }), description: event.target.value } }))} />
                        <label htmlFor={`amend-${item.id}-starts`}>Tanggal mulai</label>
                        <input id={`amend-${item.id}-starts`} type="date" value={amendmentDrafts[item.id]?.starts_on ?? item.starts_on ?? ""}
                          onChange={(event) => setAmendmentDrafts((current) => ({ ...current, [item.id]: { ...(current[item.id] ?? { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" }), starts_on: event.target.value } }))} />
                        <label htmlFor={`amend-${item.id}-ends`}>Tanggal selesai</label>
                        <input id={`amend-${item.id}-ends`} type="date" value={amendmentDrafts[item.id]?.ends_on ?? item.ends_on ?? ""}
                          onChange={(event) => setAmendmentDrafts((current) => ({ ...current, [item.id]: { ...(current[item.id] ?? { reason: "", title: item.title, purpose: item.purpose, description: item.description, starts_on: item.starts_on ?? "", ends_on: item.ends_on ?? "" }), ends_on: event.target.value } }))} />
                        <button type="submit" disabled={amendmentBusy !== null}>{amendmentBusy === item.id ? "Mengirim…" : "Kirim usulan amendemen"}</button>
                      </form>
                    )}
                    {historyOpen[item.id] && (
                      <div className="member-detail-section" aria-label={`Riwayat ${item.title}`}>
                        {(historyItems[item.id] ?? []).length === 0 ? <p>Belum ada riwayat atau sedang memuat.</p> : (
                          <ol>
                            {(historyItems[item.id] ?? []).map((entry) => (
                              <li key={entry.id}>
                                <strong>{entry.action.replaceAll("_", " ")}</strong>
                                {entry.version_number ? ` · versi ${entry.version_number}` : ""}
                                <span> · {new Date(entry.created_at).toLocaleString("id-ID")}</span>
                                {entry.reason && <p>{entry.reason}</p>}
                              </li>
                            ))}
                          </ol>
                        )}
                      </div>
                    )}
                  </article>
                ))}
              </div>
            )}
          </section>
        )}

        {!loading && (
          <section className="member-detail-section" aria-labelledby="proker-form-title">
            <h2 id="proker-form-title">{editing ? "Ubah informasi Proker" : "Buat Proker baru"}</h2>
            <form className="auth-form" onSubmit={submit}>
              {!editing && (
                <>
                  <label htmlFor="proker-code">Kode Proker</label>
                  <input id="proker-code" required maxLength={40} value={form.code}
                    onChange={(event) => setForm({ ...form, code: event.target.value })} />
                  <label htmlFor="proker-division">Lingkup divisi</label>
                  <select id="proker-division" value={form.division_id}
                    onChange={(event) => setForm({ ...form, division_id: event.target.value })}>
                    <option value="">Program umum (tingkat periode)</option>
                    {divisions.map((division) => (
                      <option key={division.id} value={division.id}>{division.name} ({division.code})</option>
                    ))}
                  </select>
                </>
              )}
              <label htmlFor="proker-title-input">Nama Proker</label>
              <input id="proker-title-input" required maxLength={180} value={form.title}
                onChange={(event) => setForm({ ...form, title: event.target.value })} />
              <label htmlFor="proker-purpose">Tujuan</label>
              <textarea id="proker-purpose" rows={3} value={form.purpose}
                onChange={(event) => setForm({ ...form, purpose: event.target.value })} />
              <label htmlFor="proker-description">Deskripsi</label>
              <textarea id="proker-description" rows={4} value={form.description}
                onChange={(event) => setForm({ ...form, description: event.target.value })} />
              <label htmlFor="proker-start">Tanggal mulai</label>
              <input id="proker-start" type="date" value={form.starts_on}
                onChange={(event) => setForm({ ...form, starts_on: event.target.value })} />
              <label htmlFor="proker-end">Tanggal selesai</label>
              <input id="proker-end" type="date" value={form.ends_on}
                onChange={(event) => setForm({ ...form, ends_on: event.target.value })} />
              <div className="directory-pagination">
                <button type="submit" disabled={saving}>
                  {saving ? "Menyimpan…" : editing ? "Simpan perubahan" : "Buat Proker"}
                </button>
                {editing && <button type="button" onClick={resetForm} disabled={saving}>Batal</button>}
              </div>
            </form>
          </section>
        )}

        <p className="placement-footnote">
          Pembuatan dan pembaruan memerlukan izin khusus serta Origin tepercaya. Kode, periode, dan divisi Proker yang sudah dibuat tidak dapat diganti melalui formulir perubahan.
        </p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
