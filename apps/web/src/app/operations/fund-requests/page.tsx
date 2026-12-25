"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";

type Period = { id: string; period_code: string; name: string; status: string };
type Request = { id: string; budget_plan_id: string; budget_revision_id: string; budget_line_id: string; purpose: string; category_code: string; requested_amount: string; evidence_status: string; status: string; created_by: string; created_at: string; submitted_by?: string; reviewed_by?: string; decided_by?: string; verified_by?: string; disbursed_by?: string; disbursement_reference?: string };
type Event = { id: string; event_type: string; reason: string; actor_user_id: string; created_at: string; after_state: Record<string, unknown> };
type EvidenceVersion = { id: string; version_number: number; original_file_name: string; media_type: string; byte_size: number; scan_status: string; uploaded_at: string; scanned_at?: string };
type EvidenceItem = { id: string; label: string; created_at: string; versions: EvidenceVersion[] };
type ListResponse<T> = { items: T[]; limit?: number; offset?: number; has_more?: boolean };
type Draft = { budget_revision_id: string; budget_line_id: string; purpose: string; category_code: string; requested_amount: string };
type BudgetPlan = { id: string; title: string; plan_key: string; latest_revision: number; latest_status: string };
type BudgetRevision = { id: string; revision_number: number; currency_code: string; status: string };
type BudgetLine = { id: string; line_key: string; category_code: string; description: string; planned_amount: string };
class ApiError extends Error { constructor(readonly status: number) { super("HTTP " + status); } }
const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const emptyDraft: Draft = { budget_revision_id: "", budget_line_id: "", purpose: "", category_code: "", requested_amount: "" };
const statusLabels: Record<string, string> = { draft: "Draft", submitted: "Diajukan", revision_required: "Perlu perbaikan", approved: "Disetujui", rejected: "Ditolak", cancelled: "Dibatalkan", verified: "Terverifikasi", disbursed: "Dicairkan" };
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
  if (error.status === 404) return "Data tidak ditemukan pada periode ini.";
  if (error.status === 409) return "Transisi ditolak: periksa status, bukti, batas anggaran, atau pemisahan aktor.";
  return "Permintaan gagal (HTTP " + error.status + ").";
}
function periodPath(period: string, suffix: string) { return "/api/v1/operations/periods/" + encodeURIComponent(period) + suffix; }

export default function FundRequestWorkspacePage() {
  const [periods, setPeriods] = useState<Period[]>([]);
  const [periodID, setPeriodID] = useState("");
  const [budgetPlans, setBudgetPlans] = useState<BudgetPlan[]>([]);
  const [budgetPlanID, setBudgetPlanID] = useState("");
  const [approvedRevisions, setApprovedRevisions] = useState<BudgetRevision[]>([]);
  const [budgetRevisionID, setBudgetRevisionID] = useState("");
  const [budgetLines, setBudgetLines] = useState<BudgetLine[]>([]);
  const [budgetLineID, setBudgetLineID] = useState("");
  const [budgetLookupUnavailable, setBudgetLookupUnavailable] = useState(false);
  const [budgetLookupLoading, setBudgetLookupLoading] = useState(false);
  const [items, setItems] = useState<Request[]>([]);
  const [requestOffset, setRequestOffset] = useState(0);
  const [requestHasMore, setRequestHasMore] = useState(false);
  const requestLoadSequence = useRef(0);
  const [draft, setDraft] = useState<Draft>(emptyDraft);
  const [reasons, setReasons] = useState<Record<string, string>>({});
  const [references, setReferences] = useState<Record<string, string>>({});
  const [accounts, setAccounts] = useState<Record<string, string>>({});
  const [evidenceLabels, setEvidenceLabels] = useState<Record<string, string>>({});
  const [evidenceFiles, setEvidenceFiles] = useState<Record<string, File | undefined>>({});
  const [evidence, setEvidence] = useState<Record<string, EvidenceItem[]>>({});
  const [evidenceOpen, setEvidenceOpen] = useState<Record<string, boolean>>({});
  const [evidenceOffset, setEvidenceOffset] = useState<Record<string, number>>({});
  const [evidenceHasMore, setEvidenceHasMore] = useState<Record<string, boolean>>({});
  const [history, setHistory] = useState<Record<string, Event[]>>({});
  const [historyOpen, setHistoryOpen] = useState<Record<string, boolean>>({});
  const [historyOffset, setHistoryOffset] = useState<Record<string, number>>({});
  const [historyHasMore, setHistoryHasMore] = useState<Record<string, boolean>>({});
  const [loading, setLoading] = useState(true);
  const [busyID, setBusyID] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [requestSearch, setRequestSearch] = useState("");
  const [requestStatus, setRequestStatus] = useState("all");
  const [evidenceStatus, setEvidenceStatus] = useState("all");
  const [requestSort, setRequestSort] = useState("newest");

  const loadPeriods = useCallback(async () => {
    setLoading(true); setError("");
    try {
      const result = await api<ListResponse<Period>>("/api/v1/operations/finance/periods?permission=finance.fund_request.read");
      setPeriods(result.items); setPeriodID((current) => result.items.some((p) => p.id === current) ? current : result.items[0]?.id ?? "");
    } catch (e) { setPeriods([]); setPeriodID(""); setError(message(e)); }
    finally { setLoading(false); }
  }, []);
  const loadRequests = useCallback(async (target: string, offset = requestOffset) => {
    const sequence = ++requestLoadSequence.current;
    if (!target) { setItems([]); setRequestHasMore(false); return; }
    try {
      const result = await api<ListResponse<Request>>(periodPath(target, "/fund-requests?limit=100&offset=" + offset));
      if (sequence === requestLoadSequence.current) {
        setItems(result.items);
        setRequestHasMore(result.has_more === true);
      }
    } catch (e) {
      if (sequence === requestLoadSequence.current) { setItems([]); setRequestHasMore(false); setError(message(e)); }
    }
  }, [requestOffset]);
  useEffect(() => { void loadPeriods(); }, [loadPeriods]);

  const loadBudgetPlans = useCallback(async (target: string) => {
    setBudgetLookupLoading(true); setBudgetLookupUnavailable(false);
    setBudgetPlans([]); setBudgetPlanID(""); setApprovedRevisions([]); setBudgetRevisionID(""); setBudgetLines([]); setBudgetLineID("");
    if (!target) { setBudgetLookupLoading(false); return; }
    try {
      const all: BudgetPlan[] = [];
      for (let offset = 0; offset <= 10000; offset += 100) {
        const result = await api<ListResponse<BudgetPlan>>(periodPath(target, "/budgets?limit=100&offset=" + offset));
        all.push(...result.items);
        if (result.has_more !== true) break;
        if (offset === 10000) throw new Error("Daftar anggaran melebihi batas penelusuran aman. Hubungi pengelola Finance.");
      }
      setBudgetPlans(all);
      setBudgetPlanID(all[0]?.id ?? "");
    } catch (e) {
      if (e instanceof ApiError && e.status === 403) setBudgetLookupUnavailable(true);
      else setError(e instanceof Error ? e.message : message(e));
    } finally { setBudgetLookupLoading(false); }
  }, []);
  const loadApprovedRevisions = useCallback(async (target: string, planID: string) => {
    setApprovedRevisions([]); setBudgetRevisionID(""); setBudgetLines([]); setBudgetLineID("");
    setDraft((x) => ({ ...x, budget_revision_id: "", budget_line_id: "" }));
    if (!target || !planID) return;
    try {
      const result = await api<ListResponse<BudgetRevision>>(periodPath(target, "/budgets/" + encodeURIComponent(planID) + "/revisions"));
      const approved = result.items.filter((x) => x.status === "approved");
      setApprovedRevisions(approved);
      setBudgetRevisionID(approved[0]?.id ?? "");
      if (approved[0]) setDraft((x) => ({ ...x, budget_revision_id: approved[0].id, budget_line_id: "" }));
    } catch (e) { setError(message(e)); }
  }, []);
  const loadBudgetLines = useCallback(async (target: string, revisionID: string) => {
    setBudgetLines([]); setBudgetLineID("");
    setDraft((x) => ({ ...x, budget_revision_id: revisionID, budget_line_id: "" }));
    if (!target || !revisionID) return;
    try {
      const result = await api<ListResponse<BudgetLine>>(periodPath(target, "/budget-revisions/" + encodeURIComponent(revisionID) + "/lines"));
      setBudgetLines(result.items);
      setBudgetLineID(result.items[0]?.id ?? "");
      if (result.items[0]) setDraft((x) => ({ ...x, budget_revision_id: revisionID, budget_line_id: result.items[0].id, category_code: result.items[0].category_code }));
    } catch (e) { setError(message(e)); }
  }, []);
  useEffect(() => { void loadBudgetPlans(periodID); }, [periodID, loadBudgetPlans]);
  useEffect(() => { if (budgetPlanID) void loadApprovedRevisions(periodID, budgetPlanID); }, [periodID, budgetPlanID, loadApprovedRevisions]);
  useEffect(() => { if (budgetRevisionID) void loadBudgetLines(periodID, budgetRevisionID); }, [periodID, budgetRevisionID, loadBudgetLines]);

  useEffect(() => { setHistory({}); setHistoryOpen({}); setEvidence({}); setEvidenceOpen({}); setEvidenceOffset({}); setEvidenceHasMore({}); setRequestOffset(0); }, [periodID]);
  useEffect(() => { void loadRequests(periodID, requestOffset); }, [periodID, requestOffset, loadRequests]);

  async function mutate(id: string, action: () => Promise<unknown>, success: string) {
    if (busyID) return; setBusyID(id); setError(""); setNotice("");
    try { await action(); setNotice(success); await loadRequests(periodID, requestOffset); }
    catch (e) { setError(message(e)); }
    finally { setBusyID(""); }
  }
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!periodID) return;
    const amountText = draft.requested_amount.trim();
    let amount: bigint;
    try { amount = BigInt(amountText); } catch { setError("Nominal harus bilangan bulat positif."); return; }
    if (amount <= BigInt(0) || amount > BigInt("9223372036854775807")) { setError("Nominal harus integer positif dalam rentang BIGINT."); return; }
    await mutate("new", async () => {
      await api(periodPath(periodID, "/fund-requests"), { method: "POST", body: JSON.stringify({
        budget_revision_id: draft.budget_revision_id.trim(), budget_line_id: draft.budget_line_id.trim(),
        purpose: draft.purpose.trim(), category_code: draft.category_code.trim(), requested_amount: amountText,
      }) });
      setDraft(emptyDraft);
    }, "Permintaan dana dibuat sebagai draft.");
  }

  async function uploadEvidence(item: Request) {
    const file = evidenceFiles[item.id];
    const label = (evidenceLabels[item.id] ?? "").trim();
    if (!file || !label) { setError("Pilih file dan isi label bukti."); return; }
    if (file.size <= 0 || file.size > 5_000_000) { setError("File harus berukuran 1 byte sampai 5 MB."); return; }
    if (busyID) return;
    setBusyID(item.id); setError(""); setNotice("");
    try {
      const evidence = await api<{ id: string }>(periodPath(periodID, "/fund-requests/" + encodeURIComponent(item.id) + "/evidence"), {
        method: "POST", body: JSON.stringify({ label }),
      });
      const session = await api<{ id: string; upload_path: string; max_bytes: number }>(
        periodPath(periodID, "/fund-requests/" + encodeURIComponent(item.id) + "/evidence/" + encodeURIComponent(evidence.id) + "/upload-sessions"),
        { method: "POST", body: JSON.stringify({ file_name: file.name }) },
      );
      if (file.size > session.max_bytes) throw new Error("File melebihi batas upload dari server.");
      const uploaded = await fetch(API_BASE + session.upload_path, {
        method: "PUT", credentials: "include", cache: "no-store",
        headers: { "Content-Type": file.type || "application/octet-stream" }, body: file,
      });
      if (!uploaded.ok) throw new ApiError(uploaded.status);
      await api("/api/v1/operations/evidence-upload-sessions/" + encodeURIComponent(session.id) + "/uploaded", { method: "POST" });
      const finalized = await api<{ state: string; version_id?: string }>("/api/v1/operations/evidence-upload-sessions/" + encodeURIComponent(session.id) + "/finalize", { method: "POST" });
      setNotice(finalized.state === "completed" ? "Bukti berhasil diunggah dan lolos pemeriksaan konten/scanner." : "Bukti ditolak oleh pemeriksaan keamanan. Unggah ulang dengan file yang valid.");
      setEvidenceFiles((x) => ({ ...x, [item.id]: undefined }));
      setEvidenceLabels((x) => ({ ...x, [item.id]: "" }));
      setEvidence((x) => { const next = { ...x }; delete next[item.id]; return next; });
      setEvidenceOffset((x) => ({ ...x, [item.id]: 0 }));
      setEvidenceHasMore((x) => ({ ...x, [item.id]: false }));
      setEvidenceOpen((x) => ({ ...x, [item.id]: false }));
      await loadRequests(periodID, requestOffset);
    } catch (e) {
      setError(message(e));
    } finally { setBusyID(""); }
  }


  async function loadEvidence(item: Request, offset = evidenceOffset[item.id] ?? 0) {
    try {
      const result = await api<ListResponse<EvidenceItem>>(periodPath(periodID,
        "/fund-requests/" + encodeURIComponent(item.id) + "/evidence?limit=100&offset=" + offset));
      setEvidence((x) => ({ ...x, [item.id]: result.items }));
      setEvidenceOffset((x) => ({ ...x, [item.id]: offset }));
      setEvidenceHasMore((x) => ({ ...x, [item.id]: result.has_more === true }));
    } catch (e) { setError(message(e)); }
  }
  async function toggleEvidence(item: Request) {
    const open = !evidenceOpen[item.id]; setEvidenceOpen((x) => ({ ...x, [item.id]: open }));
    if (!open || evidence[item.id]) return;
    await loadEvidence(item, 0);
  }
  async function downloadEvidence(item: Request, evidenceID: string, versionID: string) {
    try {
      const result = await api<{ download_url: string }>(periodPath(periodID,
        "/fund-requests/" + encodeURIComponent(item.id) + "/evidence/" + encodeURIComponent(evidenceID) + "/versions/" + encodeURIComponent(versionID) + "/download"));
      window.location.assign(result.download_url);
    } catch (e) { setError(message(e)); }
  }

  async function loadHistory(item: Request, offset = historyOffset[item.id] ?? 0) {
    try {
      const result = await api<ListResponse<Event>>(periodPath(periodID, "/fund-requests/" + encodeURIComponent(item.id) + "/history?limit=100&offset=" + offset));
      setHistory((x) => ({ ...x, [item.id]: result.items }));
      setHistoryOffset((x) => ({ ...x, [item.id]: offset }));
      setHistoryHasMore((x) => ({ ...x, [item.id]: result.has_more === true }));
    } catch (e) { setError(message(e)); }
  }
  async function toggleHistory(item: Request) {
    const open = !historyOpen[item.id]; setHistoryOpen((x) => ({ ...x, [item.id]: open }));
    if (!open) await loadHistory(item, 0);
  }
  const filteredItems = items.filter((item) => {
    const query = requestSearch.trim().toLocaleLowerCase("id-ID");
    const matchesSearch = !query || [item.purpose, item.category_code, item.status, statusLabels[item.status] ?? item.status]
      .some((value) => value.toLocaleLowerCase("id-ID").includes(query));
    return matchesSearch && (requestStatus === "all" || item.status === requestStatus) &&
      (evidenceStatus === "all" || item.evidence_status === evidenceStatus);
  }).sort((a, b) => {
    if (requestSort === "oldest") return a.created_at.localeCompare(b.created_at) || a.id.localeCompare(b.id);
    if (requestSort === "amount_asc") return (BigInt(a.requested_amount) < BigInt(b.requested_amount) ? -1 : BigInt(a.requested_amount) > BigInt(b.requested_amount) ? 1 : 0) || a.id.localeCompare(b.id);
    if (requestSort === "amount_desc") return (BigInt(b.requested_amount) < BigInt(a.requested_amount) ? -1 : BigInt(b.requested_amount) > BigInt(a.requested_amount) ? 1 : 0) || a.id.localeCompare(b.id);
    return b.created_at.localeCompare(a.created_at) || a.id.localeCompare(b.id);
  });
  const requestCounts = items.reduce<Record<string, number>>((counts, item) => {
    counts[item.status] = (counts[item.status] ?? 0) + 1;
    return counts;
  }, {});
  const visibleAmount = filteredItems.reduce((total, item) => total + BigInt(item.requested_amount), BigInt(0));
  const hasRequestFilters = requestSearch.trim() !== "" || requestStatus !== "all" || evidenceStatus !== "all";
  function exportRequestsCSV() {
    const fields = ["Keperluan", "Kategori", "Nominal", "Status", "Status bukti", "Dibuat"];
    const cell = (value: string | number) => {
      let text = String(value ?? "");
      if (/^[\s\u0000-\u001f]*[=+@-]/.test(text)) text = "'" + text;
      return '"' + text.replace(/"/g, '""') + '"';
    };
    const rows = filteredItems.map((item) => [
      item.purpose, item.category_code, item.requested_amount, statusLabels[item.status] ?? item.status,
      item.evidence_status === "provided" ? "Tersedia" : "Menunggu bukti",
      new Date(item.created_at).toISOString(),
    ]);
    const csv = "\uFEFF" + [fields, ...rows].map((row) => row.map(cell).join(",")).join("\r\n") + "\r\n";
    const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
    const anchor = document.createElement("a");
    anchor.href = url; anchor.download = "permintaan-dana.csv"; anchor.click();
    URL.revokeObjectURL(url);
  }

  const run = (item: Request, suffix: string, body: unknown, success: string) =>
    mutate(item.id, () => api(periodPath(periodID, "/fund-requests/" + encodeURIComponent(item.id) + suffix), { method: "POST", ...(body === undefined ? {} : { body: JSON.stringify(body) }) }), success);

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1180px" }}>
        <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/finance">← Ruang Kerja Finance</a>
        <p className="auth-eyebrow">Finance · Permintaan dana</p><h1>Permintaan Dana</h1>
        <p className="auth-description">Satu alur draft, pengajuan, review, keputusan, verifikasi, dan pencairan. Pemisahan aktor dan pencatatan Cashbook tetap ditegakkan API/database.</p>
        {loading ? <p role="status">Memuat periode…</p> : <section className="member-detail-section"><label htmlFor="fund-period">Periode</label><select id="fund-period" value={periodID} onChange={(e) => setPeriodID(e.target.value)}><option value="">Pilih periode</option>{periods.map((p) => <option key={p.id} value={p.id}>{p.period_code} · {p.name} ({p.status})</option>)}</select></section>}
        {error && <p className="auth-error" role="alert">{error} {error.includes("Sesi login") && <a href="/login">Masuk kembali</a>}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}
        {periodID && <section className="member-detail-section"><h2>Buat permintaan dana</h2><p className="auth-note">Gunakan ID revisi anggaran yang sudah disetujui dan ID baris dari ruang Anggaran. API memvalidasi keterkaitan periode, batas nominal tersisa, dan status revisi.</p>
          <form className="auth-form" onSubmit={create}>
            <p className="auth-note">Pilih anggaran yang telah disetujui. Jika izin baca anggaran tidak tersedia, ID tetap dapat dimasukkan secara manual; server tetap memvalidasi relasi dan batasnya.</p>
            {budgetLookupLoading && <p role="status">Memuat anggaran yang disetujui…</p>}
            {!budgetLookupUnavailable && budgetPlans.length > 0 && <>
              <label htmlFor="fund-budget-plan">Rencana anggaran</label><select id="fund-budget-plan" value={budgetPlanID} onChange={(e) => setBudgetPlanID(e.target.value)}><option value="">Pilih rencana…</option>{budgetPlans.map((x) => <option key={x.id} value={x.id}>{x.title} · {x.plan_key}</option>)}</select>
              <label htmlFor="fund-budget-revision-select">Revisi disetujui</label><select id="fund-budget-revision-select" value={budgetRevisionID} onChange={(e) => setBudgetRevisionID(e.target.value)}><option value="">Pilih revisi…</option>{approvedRevisions.map((x) => <option key={x.id} value={x.id}>Revisi {x.revision_number} · {x.currency_code}</option>)}</select>
              <label htmlFor="fund-budget-line-select">Baris anggaran</label><select id="fund-budget-line-select" value={budgetLineID} onChange={(e) => { const line=budgetLines.find((x)=>x.id===e.target.value); setBudgetLineID(e.target.value); setDraft((x)=>({...x,budget_revision_id:budgetRevisionID,budget_line_id:e.target.value,category_code:line?.category_code??x.category_code})); }}><option value="">Pilih baris…</option>{budgetLines.map((x)=><option key={x.id} value={x.id}>{x.category_code} · {x.description} · {new Intl.NumberFormat("id-ID").format(BigInt(x.planned_amount))}</option>)}</select>
              {approvedRevisions.find((x)=>x.id===budgetRevisionID) && <p className="placement-footnote">Mata uang revisi: {approvedRevisions.find((x)=>x.id===budgetRevisionID)?.currency_code}. Nominal permintaan tetap diisi secara terpisah.</p>}
              {approvedRevisions.length===0 && budgetPlanID && <p className="directory-empty">Rencana ini belum memiliki revisi yang disetujui.</p>}
            </>}
            {budgetLookupUnavailable && <p className="auth-note">Lookup anggaran tidak tersedia untuk akun ini. Gunakan ID manual atau minta akses finance.budget.read.</p>}
            <details open={budgetLookupUnavailable || budgetPlans.length===0 || approvedRevisions.length===0 || budgetLines.length===0}><summary>Masukkan ID anggaran secara manual</summary>
              <label htmlFor="fund-budget-revision">ID revisi anggaran disetujui</label><input id="fund-budget-revision" required value={draft.budget_revision_id} onChange={(e) => { setBudgetRevisionID(""); setBudgetLineID(""); setDraft((x) => ({ ...x, budget_revision_id: e.target.value, budget_line_id: "" })); }} />
              <label htmlFor="fund-budget-line">ID baris anggaran</label><input id="fund-budget-line" required value={draft.budget_line_id} onChange={(e) => { setBudgetLineID(""); setDraft((x) => ({ ...x, budget_line_id: e.target.value })); }} />
            </details>
            <label htmlFor="fund-purpose">Keperluan</label><textarea id="fund-purpose" maxLength={4000} required value={draft.purpose} onChange={(e) => setDraft((x) => ({ ...x, purpose: e.target.value }))} />
            <label htmlFor="fund-category">Kode kategori</label><input id="fund-category" maxLength={48} required value={draft.category_code} onChange={(e) => setDraft((x) => ({ ...x, category_code: e.target.value }))} />
            <label htmlFor="fund-amount">Nominal (integer)</label><input id="fund-amount" type="text" inputMode="numeric" pattern="[0-9]*" maxLength={19} required value={draft.requested_amount} onChange={(e) => setDraft((x) => ({ ...x, requested_amount: e.target.value }))} />
            <button type="submit" disabled={!!busyID}>Buat draft</button>
          </form>
        </section>}
        {periodID && <section className="member-detail-section"><div className="directory-pagination"><h2>Daftar permintaan</h2><button type="button" onClick={() => void loadRequests(periodID, requestOffset)} disabled={!!busyID}>Muat ulang</button></div>
          <div className="directory-summary" aria-label="Ringkasan permintaan dana">
            <p>Halaman <strong>{Math.floor(requestOffset / 100) + 1}</strong> · Total: <strong>{items.length}</strong> dimuat · Ditampilkan: <strong>{filteredItems.length}</strong> cocok di halaman ini · Nominal terlihat: <strong>{new Intl.NumberFormat("id-ID").format(visibleAmount)}</strong></p>
            <p>Filter, ringkasan status, dan ekspor CSV berlaku pada halaman yang sedang dimuat.</p>
            <div className="directory-pagination"><button type="button" onClick={() => setRequestOffset((value) => Math.max(0, value - 100))} disabled={requestOffset === 0 || !!busyID}>Sebelumnya</button><button type="button" onClick={() => setRequestOffset((value) => value + 100)} disabled={!requestHasMore || !!busyID || requestOffset >= 10000}>Berikutnya</button></div>
            <p>Draft {requestCounts.draft ?? 0} · Diajukan {requestCounts.submitted ?? 0} · Perlu perbaikan {requestCounts.revision_required ?? 0} · Disetujui {requestCounts.approved ?? 0} · Terverifikasi {requestCounts.verified ?? 0} · Dicairkan {requestCounts.disbursed ?? 0} · Ditolak {requestCounts.rejected ?? 0} · Dibatalkan {requestCounts.cancelled ?? 0}</p>
          </div>
          <div className="auth-form" aria-label="Filter permintaan dana">
            <label htmlFor="fund-request-search">Cari keperluan/kategori/status</label><input id="fund-request-search" value={requestSearch} onChange={(e) => setRequestSearch(e.target.value)} />
            <label htmlFor="fund-request-status">Status permintaan</label><select id="fund-request-status" value={requestStatus} onChange={(e) => setRequestStatus(e.target.value)}>
              <option value="all">Semua status</option>{Object.entries(statusLabels).map(([value,label]) => <option key={value} value={value}>{label}</option>)}
            </select>
            <label htmlFor="fund-request-evidence-status">Status bukti</label><select id="fund-request-evidence-status" value={evidenceStatus} onChange={(e) => setEvidenceStatus(e.target.value)}>
              <option value="all">Semua bukti</option><option value="provided">Tersedia</option><option value="waiting_for_evidence">Menunggu bukti</option>
            </select>
            <label htmlFor="fund-request-sort">Urutkan</label><select id="fund-request-sort" value={requestSort} onChange={(e) => setRequestSort(e.target.value)}>
              <option value="newest">Terbaru</option><option value="oldest">Terlama</option><option value="amount_desc">Nominal terbesar</option><option value="amount_asc">Nominal terkecil</option>
            </select>
            <div><button type="button" onClick={() => { setRequestSearch(""); setRequestStatus("all"); setEvidenceStatus("all"); setRequestSort("newest"); }}>Reset filter</button>
              <button type="button" onClick={exportRequestsCSV} disabled={filteredItems.length === 0}>Ekspor CSV ({filteredItems.length})</button></div>
          </div>
          {items.length === 0 && !hasRequestFilters ? <p>Belum ada permintaan dana pada periode ini.</p> : filteredItems.length === 0 ? <p>Tidak ada permintaan yang cocok dengan filter.</p> : <div style={{ overflowX: "auto" }}><table><thead><tr><th>Keperluan</th><th>Nominal</th><th>Status</th><th>Bukti</th><th>Waktu</th><th>Aksi</th></tr></thead><tbody>
            {filteredItems.map((item) => <tr key={item.id}>
              <td>{item.purpose}<br /><small>{item.category_code}</small></td><td>{new Intl.NumberFormat("id-ID").format(BigInt(item.requested_amount))}</td>
              <td>{statusLabels[item.status] ?? item.status}</td><td>{item.evidence_status === "provided" ? "Tersedia" : "Menunggu bukti"}</td><td>{new Date(item.created_at).toLocaleString("id-ID")}</td>
              <td>

                {["draft", "revision_required"].includes(item.status) && <details>
                  <summary>Unggah bukti private</summary>
                  <p>PDF, JPG/JPEG, atau PNG; maksimum 5 MB. Server memvalidasi isi file dan menjalankan security scan sebelum bukti menjadi aman.</p>
                  <label htmlFor={"evidence-label-" + item.id}>Label bukti</label>
                  <input id={"evidence-label-" + item.id} maxLength={240} required value={evidenceLabels[item.id] ?? ""} onChange={(e) => setEvidenceLabels((x) => ({ ...x, [item.id]: e.target.value }))} />
                  <label htmlFor={"evidence-file-" + item.id}>File bukti</label>
                  <input id={"evidence-file-" + item.id} type="file" accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png" onChange={(e) => setEvidenceFiles((x) => ({ ...x, [item.id]: e.target.files?.[0] }))} />
                  <button type="button" disabled={!!busyID || !evidenceFiles[item.id] || !(evidenceLabels[item.id] ?? "").trim()} onClick={() => void uploadEvidence(item)}>{busyID === item.id ? "Mengunggah & memindai…" : "Unggah dan pindai"}</button>
                </details>}

                {["draft", "revision_required"].includes(item.status) && <>
                  <button type="button" disabled={!!busyID} onClick={() => void run(item, "/submit", undefined, "Permintaan diajukan.")}>Ajukan</button>
                  <input aria-label={"Alasan pembatalan " + item.purpose} placeholder="Alasan pembatalan" value={reasons[item.id] ?? ""} onChange={(e) => setReasons((x) => ({ ...x, [item.id]: e.target.value }))} />
                  <button type="button" disabled={!!busyID || !(reasons[item.id] ?? "").trim()} onClick={() => void run(item, "/cancel", { reason: reasons[item.id] }, "Permintaan dibatalkan.")}>Batalkan</button>
                </>}
                {item.status === "submitted" && !item.reviewed_by && <>
                  <input aria-label={"Catatan review " + item.purpose} placeholder="Catatan review/perbaikan" value={reasons[item.id] ?? ""} onChange={(e) => setReasons((x) => ({ ...x, [item.id]: e.target.value }))} />
                  <button type="button" disabled={!!busyID} onClick={() => void run(item, "/review", { action: "review", reason: reasons[item.id] ?? "" }, "Review dicatat.")}>Review</button>
                  <button type="button" disabled={!!busyID || !(reasons[item.id] ?? "").trim()} onClick={() => void run(item, "/review", { action: "request_changes", reason: reasons[item.id] }, "Perbaikan diminta.")}>Minta perbaikan</button>
                </>}
                {item.status === "submitted" && !!item.reviewed_by && <>
                  <input aria-label={"Alasan keputusan " + item.purpose} placeholder="Alasan keputusan" value={reasons[item.id] ?? ""} onChange={(e) => setReasons((x) => ({ ...x, [item.id]: e.target.value }))} />
                  <button type="button" disabled={!!busyID} onClick={() => void run(item, "/decision", { decision: "approve", reason: reasons[item.id] ?? "" }, "Permintaan disetujui.")}>Setujui</button>
                  <button type="button" disabled={!!busyID || !(reasons[item.id] ?? "").trim()} onClick={() => void run(item, "/decision", { decision: "reject", reason: reasons[item.id] }, "Permintaan ditolak.")}>Tolak</button>
                </>}
                {item.status === "approved" && <button type="button" disabled={!!busyID} onClick={() => void run(item, "/verify", undefined, "Verifikasi dicatat.")}>Verifikasi</button>}
                {item.status === "verified" && item.evidence_status === "provided" && <>
                  <input aria-label={"Referensi pencairan " + item.purpose} placeholder="Referensi pencairan" value={references[item.id] ?? ""} onChange={(e) => setReferences((x) => ({ ...x, [item.id]: e.target.value }))} />
                  <input aria-label={"Kode akun " + item.purpose} placeholder="Kode akun eksplisit" value={accounts[item.id] ?? ""} onChange={(e) => setAccounts((x) => ({ ...x, [item.id]: e.target.value }))} />
                  <button type="button" disabled={!!busyID || !(references[item.id] ?? "").trim() || !(accounts[item.id] ?? "").trim()} onClick={() => void run(item, "/disburse", { reference: references[item.id], account_code: accounts[item.id] }, "Pencairan dicatat ke Cashbook.")}>Catat pencairan</button>
                </>}
                {item.status === "verified" && item.evidence_status !== "provided" && <p>Bukti wajib tersedia sebelum pencairan.</p>}

                <button type="button" onClick={() => void toggleEvidence(item)}>{evidenceOpen[item.id] ? "Tutup bukti" : "Bukti & versi"}</button>
                {evidenceOpen[item.id] && <>
                  {(evidence[item.id] ?? []).map((proof) => <section key={proof.id} aria-label={"Bukti " + proof.label}>
                    <strong>{proof.label}</strong>
                    {proof.versions.length === 0 && <p>Belum ada versi file.</p>}
                    {proof.versions.map((version) => <p key={version.id}>
                      v{version.version_number} · {version.original_file_name} · {Math.ceil(version.byte_size / 1024)} KB · {version.scan_status}
                      {version.scan_status === "clean" && <button type="button" onClick={() => void downloadEvidence(item, proof.id, version.id)}>Unduh private</button>}
                    </p>)}
                  </section>)}
                  <div className="directory-pagination"><span>Halaman bukti · {(evidenceOffset[item.id] ?? 0)+1}–{(evidenceOffset[item.id] ?? 0)+(evidence[item.id]?.length ?? 0)}</span><button type="button" onClick={() => void loadEvidence(item,Math.max(0,(evidenceOffset[item.id] ?? 0)-100))} disabled={(evidenceOffset[item.id] ?? 0)===0}>Bukti sebelumnya</button><button type="button" onClick={() => void loadEvidence(item,(evidenceOffset[item.id] ?? 0)+100)} disabled={!evidenceHasMore[item.id]||(evidenceOffset[item.id] ?? 0)>=10000}>Bukti berikutnya</button></div>
                </>}

                <button type="button" onClick={() => void toggleHistory(item)}>{historyOpen[item.id] ? "Tutup riwayat" : "Riwayat"}</button>
                {historyOpen[item.id] && <>
                  <p>Halaman riwayat {Math.floor((historyOffset[item.id] ?? 0) / 100) + 1} · {history[item.id]?.length ?? 0} peristiwa dimuat.</p>
                  {(history[item.id] ?? []).map((event) => <p key={event.id}><strong>{event.event_type}</strong> · {new Date(event.created_at).toLocaleString("id-ID")} · {event.reason || "—"}</p>)}
                  <div className="directory-pagination"><button type="button" onClick={() => void loadHistory(item, Math.max(0,(historyOffset[item.id] ?? 0)-100))} disabled={(historyOffset[item.id] ?? 0)===0}>Riwayat sebelumnya</button><button type="button" onClick={() => void loadHistory(item,(historyOffset[item.id] ?? 0)+100)} disabled={!historyHasMore[item.id]}>Riwayat berikutnya</button></div>
                </>}
              </td>
            </tr>)}
          </tbody></table></div>}
        </section>}
        <p className="placement-footnote">Bukti keuangan diunggah melalui API private, divalidasi dari byte aktual, dan harus lolos security scanning sebelum status menjadi provided. Pencairan tetap diblokir sampai status bukti provided. Tidak ada account code atau nominal iuran bawaan.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
