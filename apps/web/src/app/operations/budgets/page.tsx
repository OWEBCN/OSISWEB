"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";

type Period = { id: string; period_code: string; name: string; status: string };
type DivisionOption = { id: string; code: string; name: string; status: string };
type ProkerOption = { id: string; division_id?: string; code: string; title: string; status: string };
type BudgetScopeOptions = { period_id: string; divisions: DivisionOption[]; prokers: ProkerOption[] };
type Plan = { id: string; scope_type: string; division_id?: string; proker_id?: string; plan_key: string; title: string; description: string; latest_revision: number; latest_status: string };
type Revision = { id: string; revision_number: number; currency_code: string; status: string; change_reason?: string; reviewed_by?: string; submitted_by?: string; decided_by?: string };
type Line = { id: string; line_key: string; category_code: string; description: string; planned_amount: string; sort_order: number };
type Event = { id: string; event_type: string; reason: string; actor_user_id: string; created_at: string; after_state: Record<string, unknown> };
type ListResponse<T> = { items: T[]; limit?: number; offset?: number; has_more?: boolean };
type PlanDraft = { scope_type: string; division_id: string; proker_id: string; plan_key: string; title: string; description: string; currency_code: string };
type LineDraft = { line_key: string; category_code: string; description: string; planned_amount: string; sort_order: string };
class ApiError extends Error { constructor(readonly status: number) { super("HTTP " + status); } }
const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const emptyPlan: PlanDraft = { scope_type: "organization", division_id: "", proker_id: "", plan_key: "", title: "", description: "", currency_code: "" };
const emptyLine: LineDraft = { line_key: "", category_code: "", description: "", planned_amount: "", sort_order: "0" };
const labels: Record<string, string> = { draft: "Draft", submitted: "Diajukan", approved: "Disetujui", rejected: "Ditolak", revision_required: "Perlu revisi" };
async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(API_BASE + path, { ...init, credentials: "include", cache: "no-store", headers: { Accept: "application/json", ...(init?.body ? { "Content-Type": "application/json" } : {}), ...init?.headers } });
  if (!response.ok) throw new ApiError(response.status);
  if (response.status === 204) return undefined as T;
  return await response.json() as T;
}
function message(error: unknown): string {
  if (!(error instanceof ApiError)) return "Gangguan jaringan. Coba muat ulang.";
  if (error.status === 401) return "Sesi login berakhir. Masuk kembali.";
  if (error.status === 403) return "Akun tidak memiliki izin untuk tindakan ini.";
  if (error.status === 409) return "Perubahan tidak dapat dilakukan pada status atau periode saat ini.";
  return "Permintaan gagal (HTTP " + error.status + ").";
}
function path(period: string, suffix: string) { return "/api/v1/operations/periods/" + encodeURIComponent(period) + suffix; }

export default function BudgetWorkspacePage() {
  const [periods, setPeriods] = useState<Period[]>([]);
  const [periodID, setPeriodID] = useState("");
  const [scopeOptions, setScopeOptions] = useState<BudgetScopeOptions>({ period_id: "", divisions: [], prokers: [] });
  const [scopeLookupLoading, setScopeLookupLoading] = useState(false);
  const [scopeLookupError, setScopeLookupError] = useState("");
  const [plans, setPlans] = useState<Plan[]>([]);
  const [plansLoading, setPlansLoading] = useState(false);
  const [planOffset, setPlanOffset] = useState(0);
  const [hasMorePlans, setHasMorePlans] = useState(false);
  const planLoadSequence = useRef(0);
  const [planID, setPlanID] = useState("");
  const [revisions, setRevisions] = useState<Revision[]>([]);
  const [revisionID, setRevisionID] = useState("");
  const [revisionOffset, setRevisionOffset] = useState(0);
  const [revisionHasMore, setRevisionHasMore] = useState(false);
  const revisionLoadSequence = useRef(0);
  const [lineOffset, setLineOffset] = useState(0);
  const [lineHasMore, setLineHasMore] = useState(false);
  const [eventOffset, setEventOffset] = useState(0);
  const [eventHasMore, setEventHasMore] = useState(false);
  const detailLoadSequence = useRef(0);
  const [lines, setLines] = useState<Line[]>([]);
  const [events, setEvents] = useState<Event[]>([]);
  const [planDraft, setPlanDraft] = useState<PlanDraft>(emptyPlan);
  const [lineDraft, setLineDraft] = useState<LineDraft>(emptyLine);
  const [revisionReason, setRevisionReason] = useState("");
  const [reviewReason, setReviewReason] = useState("");
  const [decisionReason, setDecisionReason] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [planSearch, setPlanSearch] = useState("");
  const [planScopeFilter, setPlanScopeFilter] = useState("all");
  const [planStatusFilter, setPlanStatusFilter] = useState("all");
  const [planSort, setPlanSort] = useState("title_asc");
  const visiblePlans = plans.filter((plan) => {
    const query = planSearch.trim().toLocaleLowerCase("id-ID");
    const matchesSearch = !query || [plan.title, plan.plan_key, plan.description, plan.scope_type,
      plan.latest_status, labels[plan.latest_status] ?? plan.latest_status]
      .some((value) => value.toLocaleLowerCase("id-ID").includes(query));
    return matchesSearch && (planScopeFilter === "all" || plan.scope_type === planScopeFilter) &&
      (planStatusFilter === "all" || plan.latest_status === planStatusFilter);
  }).sort((a, b) => {
    if (planSort === "title_desc") return b.title.localeCompare(a.title, "id-ID") || a.plan_key.localeCompare(b.plan_key) || a.id.localeCompare(b.id);
    if (planSort === "revision_desc") return b.latest_revision - a.latest_revision || a.plan_key.localeCompare(b.plan_key) || a.id.localeCompare(b.id);
    if (planSort === "revision_asc") return a.latest_revision - b.latest_revision || a.plan_key.localeCompare(b.plan_key) || a.id.localeCompare(b.id);
    return a.title.localeCompare(b.title, "id-ID") || a.plan_key.localeCompare(b.plan_key) || a.id.localeCompare(b.id);
  });
  const hasPlanFilters = planSearch.trim() !== "" || planScopeFilter !== "all" || planStatusFilter !== "all";
  const planStatusCounts = plans.reduce<Record<string, number>>((counts, plan) => {
    counts[plan.latest_status] = (counts[plan.latest_status] ?? 0) + 1;
    return counts;
  }, {});
  const planScopeCounts = plans.reduce<Record<string, number>>((counts, plan) => {
    counts[plan.scope_type] = (counts[plan.scope_type] ?? 0) + 1;
    return counts;
  }, {});
  function resetPlanFilters() {
    setPlanSearch(""); setPlanScopeFilter("all"); setPlanStatusFilter("all"); setPlanSort("title_asc");
  }
  function exportPlansCSV() {
    const fields = ["Kunci anggaran", "Nama anggaran", "Deskripsi", "Cakupan", "Revisi terakhir", "Status"];
    const cell = (value: string | number) => {
      let text = String(value ?? "");
      if (/^[\s\u0000-\u001f]*[=+@-]/.test(text)) text = "'" + text;
      return '"' + text.replace(/"/g, '""') + '"';
    };
    const rows = visiblePlans.map((plan) => [
      plan.plan_key, plan.title, plan.description, plan.scope_type, plan.latest_revision,
      labels[plan.latest_status] ?? plan.latest_status,
    ]);
    const csv = "\uFEFF" + [fields, ...rows].map((row) => row.map(cell).join(",")).join("\r\n") + "\r\n";
    const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
    const anchor = document.createElement("a"); anchor.href = url; anchor.download = "daftar-anggaran.csv";
    document.body.appendChild(anchor); anchor.click(); anchor.remove(); URL.revokeObjectURL(url);
  }

  const selectedPlan = useMemo(() => plans.find((x) => x.id === planID), [plans, planID]);
  const selectedRevision = useMemo(() => revisions.find((x) => x.id === revisionID), [revisions, revisionID]);
  const selectedPeriod = useMemo(() => periods.find((x) => x.id === periodID), [periods, periodID]);

  const loadPeriods = useCallback(async () => {
    setLoading(true); setError("");
    try {
      const result = await api<ListResponse<Period>>("/api/v1/operations/finance/periods?permission=finance.budget.read");
      setPeriods(result.items); setPeriodID((current) => result.items.some((p) => p.id === current) ? current : result.items[0]?.id ?? "");
    } catch (e) { setPeriods([]); setPeriodID(""); setError(message(e)); }
    finally { setLoading(false); }
  }, []);
  const loadScopeOptions = useCallback(async (target: string) => {
    if (!target) {
      setScopeOptions({ period_id: "", divisions: [], prokers: [] });
      setScopeLookupError("");
      return;
    }
    setScopeLookupLoading(true);
    setScopeLookupError("");
    setScopeOptions({ period_id: target, divisions: [], prokers: [] });
    try {
      const result = await api<BudgetScopeOptions>(path(target, "/budget-scopes"));
      setScopeOptions(result);
    } catch (e) {
      setScopeOptions({ period_id: target, divisions: [], prokers: [] });
      setScopeLookupError(message(e));
    } finally {
      setScopeLookupLoading(false);
    }
  }, []);
  const loadPlans = useCallback(async (target: string, offset = 0) => {
    const sequence = ++planLoadSequence.current;
    if (!target) { setPlans([]); setPlanID(""); setHasMorePlans(false); setPlansLoading(false); return; }
    setPlansLoading(true);
    try {
      const result = await api<ListResponse<Plan>>(path(target, "/budgets?limit=100&offset=" + offset));
      if (sequence === planLoadSequence.current) {
        setPlans(result.items);
        setHasMorePlans(result.has_more === true);
        setPlanID((current) => result.items.some((p) => p.id === current) ? current : result.items[0]?.id ?? "");
      }
    } catch (e) {
      if (sequence === planLoadSequence.current) { setPlans([]); setPlanID(""); setHasMorePlans(false); setError(message(e)); }
    } finally {
      if (sequence === planLoadSequence.current) setPlansLoading(false);
    }
  }, []);
  const loadRevision = useCallback(async (targetPeriod: string, targetPlan: string, offset = revisionOffset) => {
    const sequence = ++revisionLoadSequence.current;
    if (!targetPeriod || !targetPlan) { setRevisions([]); setRevisionID(""); setRevisionHasMore(false); setLines([]); setEvents([]); return; }
    try {
      const result = await api<ListResponse<Revision>>(path(targetPeriod, "/budgets/" + encodeURIComponent(targetPlan) + "/revisions?limit=100&offset=" + offset));
      if (sequence === revisionLoadSequence.current) {
        setRevisions(result.items); setRevisionHasMore(result.has_more === true);
        setRevisionID((current) => result.items.some((r) => r.id === current) ? current : result.items[0]?.id ?? "");
      }
    } catch (e) { if (sequence === revisionLoadSequence.current) { setRevisions([]); setRevisionID(""); setRevisionHasMore(false); setLines([]); setEvents([]); setError(message(e)); } }
  }, [revisionOffset]);
  const loadDetails = useCallback(async (targetPeriod: string, targetRevision: string, linePage = lineOffset, eventPage = eventOffset) => {
    const sequence = ++detailLoadSequence.current;
    if (!targetPeriod || !targetRevision) { setLines([]); setLineHasMore(false); setEvents([]); setEventHasMore(false); return; }
    try {
      const [lineResult, eventResult] = await Promise.all([
        api<ListResponse<Line>>(path(targetPeriod, "/budget-revisions/" + encodeURIComponent(targetRevision) + "/lines?limit=100&offset=" + linePage)),
        api<ListResponse<Event>>(path(targetPeriod, "/budget-revisions/" + encodeURIComponent(targetRevision) + "/history?limit=100&offset=" + eventPage)),
      ]);
      if (sequence === detailLoadSequence.current) { setLines(lineResult.items); setLineHasMore(lineResult.has_more === true); setEvents(eventResult.items); setEventHasMore(eventResult.has_more === true); }
    } catch (e) { if (sequence === detailLoadSequence.current) { setLines([]); setLineHasMore(false); setEvents([]); setEventHasMore(false); setError(message(e)); } }
  }, [lineOffset, eventOffset]);
  useEffect(() => { void loadPeriods(); }, [loadPeriods]);
  useEffect(() => { void loadScopeOptions(periodID); }, [periodID, loadScopeOptions]);
  useEffect(() => { setPlanID(""); setPlanOffset(0); setRevisionID(""); setLines([]); setEvents([]); setPlanSearch(""); setPlanScopeFilter("all"); setPlanStatusFilter("all"); setPlanSort("title_asc"); }, [periodID]);
  useEffect(() => { void loadPlans(periodID, planOffset); }, [periodID, planOffset, loadPlans]);
  useEffect(() => { setRevisionID(""); setRevisionOffset(0); }, [periodID, planID]);
  useEffect(() => { void loadRevision(periodID, planID, revisionOffset); }, [periodID, planID, revisionOffset, loadRevision]);
  useEffect(() => { setLineOffset(0); setEventOffset(0); }, [periodID, revisionID]);
  useEffect(() => { void loadDetails(periodID, revisionID, lineOffset, eventOffset); }, [periodID, revisionID, lineOffset, eventOffset, loadDetails]);

  async function refresh(targetOffset = planOffset) { await loadPlans(periodID, targetOffset); if (planID) await loadRevision(periodID, planID); if (revisionID) await loadDetails(periodID, revisionID); }
  async function mutate(action: () => Promise<unknown>, success: string, targetOffset = planOffset) {
    if (busy) return; setBusy(true); setError(""); setNotice("");
    try { await action(); setNotice(success); if (targetOffset !== planOffset) setPlanOffset(targetOffset); await refresh(targetOffset); }
    catch (e) { setError(message(e)); }
    finally { setBusy(false); }
  }
  async function createPlan(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!periodID) return;
    const draft = planDraft;
    if ((draft.scope_type === "division" && !draft.division_id.trim()) || (draft.scope_type === "proker" && !draft.proker_id.trim())) { setError("ID divisi/Proker wajib untuk scope tersebut."); return; }
    await mutate(async () => {
      await api(path(periodID, "/budgets"), { method: "POST", body: JSON.stringify({
        scope_type: draft.scope_type, division_id: draft.scope_type === "division" ? draft.division_id.trim() : null,
        proker_id: draft.scope_type === "proker" ? draft.proker_id.trim() : null, plan_key: draft.plan_key.trim(),
        title: draft.title.trim(), description: draft.description.trim(), currency_code: draft.currency_code.trim().toUpperCase(),
      }) });
      setPlanDraft(emptyPlan);
    }, "Anggaran dibuat.", 0);
  }
  async function createLine(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!periodID || !revisionID) return;
    const amountText = lineDraft.planned_amount.trim(), order = Number(lineDraft.sort_order);
    let amount: bigint;
    try { amount = BigInt(amountText); } catch { setError("Nominal harus bilangan bulat positif."); return; }
    if (amount <= BigInt(0) || amount > BigInt("9223372036854775807") || !Number.isSafeInteger(order) || order < 0) { setError("Nominal harus integer positif dalam rentang BIGINT; urutan harus integer non-negatif."); return; }
    await mutate(() => api(path(periodID, "/budget-revisions/" + encodeURIComponent(revisionID) + "/lines"), { method: "POST", body: JSON.stringify({ line_key: lineDraft.line_key.trim(), category_code: lineDraft.category_code.trim(), description: lineDraft.description.trim(), planned_amount: amountText, sort_order: order }) }), "Baris anggaran ditambahkan.");
    setLineDraft(emptyLine);
  }
  const actionButton = (label: string, action: () => Promise<unknown>, success: string) => <button type="button" disabled={busy} onClick={() => void mutate(action, success)}>{busy ? "Memproses…" : label}</button>;
  const base = periodID && revisionID ? path(periodID, "/budget-revisions/" + encodeURIComponent(revisionID)) : "";

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1180px" }}>
        <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/finance">← Ruang Kerja Finance</a>
        <p className="auth-eyebrow">Finance · Anggaran</p><h1>Anggaran dan Revisi</h1>
        <p className="auth-description">Anggaran per periode, revisi, rincian baris, keputusan, dan jejak audit. Semua tindakan tetap diputuskan API berdasarkan permission.</p>
        {loading ? <p role="status">Memuat periode…</p> : <section className="member-detail-section"><label htmlFor="budget-period">Periode</label><select id="budget-period" value={periodID} onChange={(e) => { setPeriodID(e.target.value); setPlanID(""); setRevisionID(""); }}><option value="">Pilih periode</option>{periods.map((p) => <option key={p.id} value={p.id}>{p.period_code} · {p.name} ({p.status})</option>)}</select></section>}
        {error && <p className="auth-error" role="alert">{error} {error.includes("Sesi login") && <a href="/login">Masuk kembali</a>}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}
        {periodID && <section className="member-detail-section"><h2>Buat anggaran</h2><form className="auth-form" onSubmit={createPlan}>
          <label htmlFor="budget-scope">Cakupan</label><select id="budget-scope" value={planDraft.scope_type} onChange={(e) => setPlanDraft((x) => ({ ...x, scope_type: e.target.value, division_id: "", proker_id: "" }))}><option value="organization">Organisasi</option><option value="division">Divisi</option><option value="psdm">PSDM</option><option value="proker">Proker</option></select>
          {planDraft.scope_type === "division" && <>
            <label htmlFor="budget-division">Divisi anggaran</label>
            {scopeOptions.divisions.length > 0 ? <select id="budget-division" required value={planDraft.division_id} onChange={(e) => setPlanDraft((x) => ({ ...x, division_id: e.target.value }))}>
              <option value="">Pilih divisi…</option>{scopeOptions.divisions.map((item) => <option key={item.id} value={item.id}>{item.code} · {item.name}{item.status === "inactive" ? " (nonaktif)" : ""}</option>)}
            </select> : <input id="budget-division" required value={planDraft.division_id} onChange={(e) => setPlanDraft((x) => ({ ...x, division_id: e.target.value }))} placeholder="Masukkan ID divisi" />}
          </>}
          {planDraft.scope_type === "proker" && <>
            <label htmlFor="budget-proker">Program kerja</label>
            {scopeOptions.prokers.length > 0 ? <select id="budget-proker" required value={planDraft.proker_id} onChange={(e) => setPlanDraft((x) => ({ ...x, proker_id: e.target.value }))}>
              <option value="">Pilih Proker…</option>{scopeOptions.prokers.map((item) => <option key={item.id} value={item.id}>{item.code} · {item.title} ({item.status})</option>)}
            </select> : <input id="budget-proker" required value={planDraft.proker_id} onChange={(e) => setPlanDraft((x) => ({ ...x, proker_id: e.target.value }))} placeholder="Masukkan ID Proker" />}
          </>}
          {scopeLookupLoading && <p role="status">Memuat katalog divisi dan Proker untuk periode ini…</p>}
          {scopeLookupError && <p className="auth-note" role="status">Katalog tidak tersedia ({scopeLookupError}). ID divisi/Proker tetap dapat dimasukkan secara manual.</p>}
          <label htmlFor="budget-key">Kunci anggaran</label><input id="budget-key" maxLength={64} required value={planDraft.plan_key} onChange={(e) => setPlanDraft((x) => ({ ...x, plan_key: e.target.value }))} />
          <label htmlFor="budget-title">Nama anggaran</label><input id="budget-title" maxLength={180} required value={planDraft.title} onChange={(e) => setPlanDraft((x) => ({ ...x, title: e.target.value }))} />
          <label htmlFor="budget-description">Deskripsi</label><textarea id="budget-description" maxLength={8000} value={planDraft.description} onChange={(e) => setPlanDraft((x) => ({ ...x, description: e.target.value }))} />
          <label htmlFor="budget-currency">Mata uang (kode ISO)</label><input id="budget-currency" minLength={3} maxLength={3} required value={planDraft.currency_code} onChange={(e) => setPlanDraft((x) => ({ ...x, currency_code: e.target.value.toUpperCase() }))} />
          <button type="submit" disabled={busy}>Buat anggaran</button>
        </form></section>}
        {periodID && <section className="member-detail-section"><div className="directory-pagination"><h2>Daftar anggaran</h2><button type="button" onClick={() => void loadPlans(periodID, planOffset)} disabled={plansLoading}>{plansLoading ? "Memuat…" : "Muat ulang"}</button></div>
          <div className="directory-summary" aria-label="Ringkasan daftar anggaran">
            <p>Halaman <strong>{Math.floor(planOffset / 100) + 1}</strong> · Total dimuat: <strong>{plans.length}</strong> · Ditampilkan: <strong>{visiblePlans.length}</strong></p>
            <p>Filter dan ekspor CSV berlaku pada halaman yang sedang dimuat.</p>
            <p>Cakupan · Organisasi {planScopeCounts.organization ?? 0} · Divisi {planScopeCounts.division ?? 0} · Proker {planScopeCounts.proker ?? 0}</p>
            <p>Status · Draft {planStatusCounts.draft ?? 0} · Diajukan {planStatusCounts.submitted ?? 0} · Disetujui {planStatusCounts.approved ?? 0} · Ditolak {planStatusCounts.rejected ?? 0} · Perlu revisi {planStatusCounts.revision_required ?? 0}</p>
          </div>
          <div className="auth-form" aria-label="Filter daftar anggaran">
            <label htmlFor="budget-plan-search">Cari anggaran</label><input id="budget-plan-search" value={planSearch} onChange={(e) => setPlanSearch(e.target.value)} />
            <label htmlFor="budget-plan-scope-filter">Cakupan anggaran</label><select id="budget-plan-scope-filter" value={planScopeFilter} onChange={(e) => setPlanScopeFilter(e.target.value)}><option value="all">Semua cakupan</option><option value="organization">Organisasi</option><option value="division">Divisi</option><option value="proker">Proker</option></select>
            <label htmlFor="budget-plan-status-filter">Status anggaran</label><select id="budget-plan-status-filter" value={planStatusFilter} onChange={(e) => setPlanStatusFilter(e.target.value)}><option value="all">Semua status</option><option value="draft">Draft</option><option value="submitted">Diajukan</option><option value="approved">Disetujui</option><option value="rejected">Ditolak</option><option value="revision_required">Perlu revisi</option></select>
            <label htmlFor="budget-plan-sort">Urutkan</label><select id="budget-plan-sort" value={planSort} onChange={(e) => setPlanSort(e.target.value)}><option value="title_asc">Nama A–Z</option><option value="title_desc">Nama Z–A</option><option value="revision_desc">Revisi terbaru</option><option value="revision_asc">Revisi terlama</option></select>
            <div><button type="button" onClick={resetPlanFilters}>Reset filter</button><button type="button" onClick={exportPlansCSV} disabled={visiblePlans.length === 0}>Ekspor CSV halaman ini ({visiblePlans.length})</button></div>
          </div>
          {plansLoading ? <p role="status">Memuat daftar anggaran…</p> : plans.length === 0 && !hasPlanFilters ? <p>Belum ada anggaran atau akun tidak memiliki akses baca.</p> : visiblePlans.length === 0 ? <p>Tidak ada anggaran yang cocok dengan filter.</p> : <div style={{ overflowX: "auto" }}><table><thead><tr><th>Anggaran</th><th>Scope</th><th>Revisi</th><th>Status</th></tr></thead><tbody>{visiblePlans.map((p) => <tr key={p.id}><td><button type="button" onClick={() => setPlanID(p.id)}>{p.title}</button><br /><small>{p.plan_key}</small></td><td>{p.scope_type}</td><td>{p.latest_revision}</td><td>{labels[p.latest_status] ?? p.latest_status}</td></tr>)}</tbody></table></div>}
          <div className="directory-pagination" aria-label="Navigasi halaman anggaran">
            <button type="button" onClick={() => setPlanOffset((current) => Math.max(0, current - 100))} disabled={plansLoading || planOffset === 0}>Sebelumnya</button>
            <span>Halaman {Math.floor(planOffset / 100) + 1}</span>
            <button type="button" onClick={() => setPlanOffset((current) => current + 100)} disabled={plansLoading || !hasMorePlans || planOffset >= 10000}>Berikutnya</button>
          </div>
          {hasMorePlans && planOffset >= 10000 && <p role="status">Batas penelusuran halaman tercapai; hubungi pengelola Finance untuk daftar yang lebih luas.</p>}
        </section>}
        {selectedPlan && <section className="member-detail-section"><h2>{selectedPlan.title}</h2><p>{selectedPlan.description}</p><div className="directory-pagination"><label htmlFor="budget-revision">Revisi · Halaman {Math.floor(revisionOffset / 100) + 1} ({revisions.length} dimuat)</label><div><button type="button" onClick={() => setRevisionOffset((value) => Math.max(0,value-100))} disabled={revisionOffset===0||busy}>Revisi sebelumnya</button><button type="button" onClick={() => setRevisionOffset((value) => value+100)} disabled={!revisionHasMore||busy||revisionOffset>=10000}>Revisi berikutnya</button></div></div><select id="budget-revision" value={revisionID} onChange={(e) => setRevisionID(e.target.value)}>{revisions.map((r) => <option key={r.id} value={r.id}>#{r.revision_number} · {labels[r.status] ?? r.status} · {r.currency_code}</option>)}</select>
          {selectedRevision && <p>Status: <strong>{labels[selectedRevision.status] ?? selectedRevision.status}</strong> · Mata uang: {selectedRevision.currency_code}</p>}
          {selectedRevision && (selectedRevision.status === "draft" || selectedRevision.status === "revision_required") && <>
            <h3>Tambah baris anggaran</h3><form className="auth-form" onSubmit={createLine}>
              <label htmlFor="line-key">Kunci baris</label><input id="line-key" maxLength={64} required value={lineDraft.line_key} onChange={(e) => setLineDraft((x) => ({ ...x, line_key: e.target.value }))} />
              <label htmlFor="line-category">Kode kategori</label><input id="line-category" maxLength={48} required value={lineDraft.category_code} onChange={(e) => setLineDraft((x) => ({ ...x, category_code: e.target.value }))} />
              <label htmlFor="line-description">Deskripsi</label><input id="line-description" maxLength={2000} required value={lineDraft.description} onChange={(e) => setLineDraft((x) => ({ ...x, description: e.target.value }))} />
              <label htmlFor="line-amount">Nominal rencana (integer)</label><input id="line-amount" type="text" inputMode="numeric" pattern="[0-9]*" maxLength={19} required value={lineDraft.planned_amount} onChange={(e) => setLineDraft((x) => ({ ...x, planned_amount: e.target.value }))} />
              <label htmlFor="line-order">Urutan</label><input id="line-order" type="number" min="0" step="1" required value={lineDraft.sort_order} onChange={(e) => setLineDraft((x) => ({ ...x, sort_order: e.target.value }))} />
              <button type="submit" disabled={busy}>Tambah baris</button>
            </form>
            {actionButton("Ajukan revisi", () => api(base + "/submit", { method: "POST" }), "Anggaran diajukan untuk pemeriksaan.")}
          </>}
          {selectedRevision?.status === "approved" || selectedRevision?.status === "rejected" ? <div><label htmlFor="revision-reason">Alasan revisi baru</label><textarea id="revision-reason" value={revisionReason} onChange={(e) => setRevisionReason(e.target.value)} /><button type="button" disabled={busy || !revisionReason.trim()} onClick={() => void mutate(async () => { await api(path(periodID, "/budgets/" + encodeURIComponent(planID) + "/revisions"), { method: "POST", body: JSON.stringify({ change_reason: revisionReason.trim() }) }); setRevisionReason(""); }, "Revisi baru dibuat.")}>Buat revisi</button></div> : null}
          {selectedRevision?.status === "submitted" && !selectedRevision.reviewed_by && <div><label htmlFor="budget-review-reason">Catatan pemeriksaan (opsional)</label><textarea id="budget-review-reason" value={reviewReason} onChange={(e) => setReviewReason(e.target.value)} /><button type="button" disabled={busy} onClick={() => void mutate(() => api(base + "/review", { method: "POST", body: JSON.stringify({ action: "review", reason: reviewReason }) }), "Anggaran ditandai telah diperiksa.")}>Tandai diperiksa</button><button type="button" disabled={busy || !reviewReason.trim()} onClick={() => void mutate(() => api(base + "/review", { method: "POST", body: JSON.stringify({ action: "request_changes", reason: reviewReason }) }), "Perbaikan diminta.")}>Minta perbaikan</button></div>}
          {selectedRevision?.status === "submitted" && !!selectedRevision.reviewed_by && <div><label htmlFor="budget-decision-reason">Alasan keputusan (wajib jika ditolak)</label><textarea id="budget-decision-reason" value={decisionReason} onChange={(e) => setDecisionReason(e.target.value)} /><button type="button" disabled={busy} onClick={() => void mutate(() => api(base + "/decision", { method: "POST", body: JSON.stringify({ decision: "approve", reason: decisionReason }) }), "Anggaran disetujui.")}>Setujui</button><button type="button" disabled={busy || !decisionReason.trim()} onClick={() => void mutate(() => api(base + "/decision", { method: "POST", body: JSON.stringify({ decision: "reject", reason: decisionReason }) }), "Anggaran ditolak.")}>Tolak</button></div>}
          <div className="directory-pagination"><h3>Rincian baris · Halaman {Math.floor(lineOffset / 100) + 1} ({lines.length} dimuat)</h3><div><button type="button" onClick={() => setLineOffset((value) => Math.max(0,value-100))} disabled={lineOffset===0||busy}>Baris sebelumnya</button><button type="button" onClick={() => setLineOffset((value) => value+100)} disabled={!lineHasMore||busy||lineOffset>=10000}>Baris berikutnya</button></div></div>{lines.length === 0 ? <p>Belum ada baris.</p> : <div style={{ overflowX: "auto" }}><table><thead><tr><th>Baris</th><th>Kategori</th><th>Deskripsi</th><th>Nominal</th></tr></thead><tbody>{lines.map((l) => <tr key={l.id}><td>{l.line_key}</td><td>{l.category_code}</td><td>{l.description}</td><td>{new Intl.NumberFormat("id-ID").format(BigInt(l.planned_amount))} {selectedRevision?.currency_code ?? ""}</td></tr>)}</tbody></table></div>}
          <h3>Riwayat</h3><div style={{display:"flex",gap:".5rem",alignItems:"center",flexWrap:"wrap"}}><span>Halaman riwayat · {eventOffset+1}–{eventOffset+events.length}</span><button type="button" onClick={() => setEventOffset((value) => Math.max(0,value-100))} disabled={eventOffset===0||busy}>Riwayat sebelumnya</button><button type="button" onClick={() => setEventOffset((value) => value+100)} disabled={!eventHasMore||busy||eventOffset>=10000}>Riwayat berikutnya</button></div>{events.map((e) => <p key={e.id}><strong>{e.event_type}</strong> · {new Date(e.created_at).toLocaleString("id-ID")} · {e.reason || "—"}</p>)}
        </section>}
        <p className="placement-footnote">Tidak ada nominal, cadence iuran, jatuh tempo, pengecualian, denda, atau role grant yang diasumsikan. Setiap mutasi tunduk pada periode writable, separation of duties, permission API, dan audit immutable.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
