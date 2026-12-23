"use client";

import { useCallback, useEffect, useState } from "react";

type MeResponse = { user_id: string; username: string; must_change_password: boolean };
type Period = { id: string; period_code: string; name: string; starts_on: string; ends_on?: string; status: string };
type Division = { id: string; period_id: string; division_code: string; name: string; description?: string; sort_order: number };
type Candidate = { user_id: string; username: string; full_name: string; member_number?: string };
type Assignment = {
  assignment_id: string; user_id: string; username: string; full_name?: string;
  account_status: string; role_code: string; scope_type: string; period_id: string;
  division_id?: string; starts_at: string; ends_at?: string; assigned_by: string;
  assigned_by_name?: string; reason: string; created_at: string; revoked_at?: string;
  revoked_by?: string; revocation_reason?: string;
};
type ListResponse<T> = { items: T[]; limit: number; offset: number };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const PAGE_SIZE = 50;

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init, credentials: "include", cache: "no-store",
    headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    if (response.status === 401) throw new Error("Sesi tidak aktif. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akses ditolak. Akun ini tidak memiliki kewenangan pada scope yang dipilih atau password perlu diperbarui.");
    throw new Error(body?.error ?? `Permintaan gagal (HTTP ${response.status}).`);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

function dateLabel(value?: string) {
  if (!value) return "—";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString("id-ID");
}

export default function KetuaRoleManagementPage() {
  const [me, setMe] = useState<MeResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [periods, setPeriods] = useState<Period[]>([]);
  const [divisions, setDivisions] = useState<Division[]>([]);
  const [periodID, setPeriodID] = useState("");
  const [divisionID, setDivisionID] = useState("");
  const [catalogLoading, setCatalogLoading] = useState(false);
  const [status, setStatus] = useState<"active" | "revoked" | "all">("active");
  const [items, setItems] = useState<Assignment[]>([]);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [targetSearch, setTargetSearch] = useState("");
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [candidateLoading, setCandidateLoading] = useState(false);
  const [selectedTarget, setSelectedTarget] = useState<Candidate | null>(null);
  const [roleCode, setRoleCode] = useState("");
  const [startsAt, setStartsAt] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [reason, setReason] = useState("");
  const [revokeReasons, setRevokeReasons] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let active = true;
    Promise.all([apiRequest<MeResponse>("/api/v1/auth/me"), apiRequest<ListResponse<Period>>("/api/v1/admin/catalog/periods")])
      .then(([current, catalog]) => {
        if (!active) return;
        setMe(current);
        setPeriods(catalog.items ?? []);
      })
      .catch((cause) => { if (active) setError(cause instanceof Error ? cause.message : "Gagal memuat sesi dan katalog periode."); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (!periodID) { setDivisions([]); setDivisionID(""); setCatalogLoading(false); return; }
    let active = true;
    setCatalogLoading(true);
    setDivisionID("");
    setSelectedTarget(null);
    setTargetSearch("");
    setCandidates([]);
    const params = new URLSearchParams({ period_id: periodID });
    apiRequest<ListResponse<Division> | { items: Division[] }>(`/api/v1/admin/catalog/divisions?${params}`)
      .then((result) => { if (active) setDivisions(result.items ?? []); })
      .catch((cause) => { if (active) { setDivisions([]); setError(cause instanceof Error ? cause.message : "Katalog divisi gagal dimuat."); } })
      .finally(() => { if (active) setCatalogLoading(false); });
    return () => { active = false; };
  }, [periodID]);

  useEffect(() => {
    if (!periodID || targetSearch.trim().length < 2) { setCandidates([]); setCandidateLoading(false); return; }
    let active = true;
    const params = new URLSearchParams({ period_id: periodID, q: targetSearch.trim(), limit: "25", offset: "0" });
    if (divisionID) params.set("division_id", divisionID);
    setCandidateLoading(true);
    apiRequest<ListResponse<Candidate>>(`/api/v1/admin/catalog/assignment-candidates?${params}`)
      .then((result) => { if (active) setCandidates(result.items ?? []); })
      .catch((cause) => { if (active) { setCandidates([]); setError(cause instanceof Error ? cause.message : "Pencarian akun gagal."); } })
      .finally(() => { if (active) setCandidateLoading(false); });
    return () => { active = false; };
  }, [periodID, divisionID, targetSearch]);

  const scopeReady = Boolean(periodID);
  const selectedPeriod = periods.find((period) => period.id === periodID);
  const selectedDivision = divisions.find((division) => division.id === divisionID);

  const loadAssignments = useCallback(async (nextOffset = 0) => {
    if (!periodID) { setError("Pilih periode terlebih dahulu."); return; }
    setBusy(true); setError(""); setNotice("");
    const params = new URLSearchParams({ period_id: periodID, status, limit: String(PAGE_SIZE), offset: String(nextOffset) });
    if (divisionID) params.set("division_id", divisionID);
    try {
      const result = await apiRequest<ListResponse<Assignment>>(`/api/v1/admin/role-assignments?${params}`);
      setItems(result.items ?? []);
      setOffset(result.offset);
      setHasMore((result.items ?? []).length === result.limit);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Daftar penugasan gagal dimuat.");
      setItems([]); setHasMore(false);
    } finally { setBusy(false); }
  }, [periodID, divisionID, status]);

  async function createAssignment() {
    const role = roleCode.trim().toLowerCase();
    const reasonBytes = new TextEncoder().encode(reason.trim()).length;
    if (!periodID || !selectedTarget) { setError("Pilih periode dan akun anggota dari hasil pencarian."); return; }
    if (!/^[a-z][a-z0-9_]{0,63}$/.test(role)) { setError("Kode role harus berupa huruf kecil, angka, atau garis bawah; diawali huruf."); return; }
    if (reasonBytes < 10 || reasonBytes > 500) { setError("Alasan harus terdiri dari 10–500 byte."); return; }
    if (startsAt && endsAt && new Date(endsAt) <= new Date(startsAt)) { setError("Waktu akhir harus setelah waktu mulai."); return; }
    setBusy(true); setError(""); setNotice("");
    const body: Record<string, unknown> = {
      target_user_id: selectedTarget.user_id, role_code: role,
      scope_type: divisionID ? "division" : "period", period_id: periodID,
      division_id: divisionID, reason: reason.trim(),
    };
    if (startsAt) body.starts_at = new Date(startsAt).toISOString();
    if (endsAt) body.ends_at = new Date(endsAt).toISOString();
    try {
      await apiRequest<{ assignment_id: string }>("/api/v1/admin/role-assignments", { method: "POST", body: JSON.stringify(body) });
      setNotice("Penugasan role berhasil dibuat dan dicatat dalam audit log.");
      setSelectedTarget(null); setTargetSearch(""); setCandidates([]);
      setRoleCode(""); setStartsAt(""); setEndsAt(""); setReason("");
      await loadAssignments(0);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Penugasan role gagal dibuat.");
    } finally { setBusy(false); }
  }

  async function revokeAssignment(item: Assignment) {
    const revokeReason = (revokeReasons[item.assignment_id] ?? "").trim();
    const bytes = new TextEncoder().encode(revokeReason).length;
    if (bytes < 10 || bytes > 500) { setError("Alasan pencabutan harus terdiri dari 10–500 byte."); return; }
    if (!window.confirm(`Cabut role ${item.role_code} dari akun ${item.username}?`)) return;
    setBusy(true); setError(""); setNotice("");
    try {
      await apiRequest<void>(`/api/v1/admin/role-assignments/${encodeURIComponent(item.assignment_id)}/revoke`, {
        method: "POST", body: JSON.stringify({ reason: revokeReason }),
      });
      setNotice(`Penugasan ${item.role_code} untuk ${item.username} berhasil dicabut.`);
      setRevokeReasons((current) => ({ ...current, [item.assignment_id]: "" }));
      await loadAssignments(offset);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Pencabutan role gagal.");
    } finally { setBusy(false); }
  }

  if (loading) return <main className="auth-page role-management-page"><section className="auth-card role-management-card"><p role="status">Memeriksa sesi dan katalog…</p></section></main>;
  if (!me || me.must_change_password) {
    return <main className="auth-page role-management-page"><section className="auth-card role-management-card">
      <a className="auth-brand" href="/">OWEB</a><h1>Pengelolaan role</h1>
      <p className="auth-error" role="alert">{error || "Ganti password terlebih dahulu sebelum menggunakan fitur ini."}</p>
      <a className="review-back-link" href="/login">Kembali ke halaman masuk</a>
    </section></main>;
  }

  return (
    <main className="auth-page role-management-page">
      <section className="auth-card role-management-card" aria-labelledby="role-management-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Area Ketua OSIS · Otorisasi organisasi</p>
        <h1 id="role-management-title">Pengelolaan role</h1>
        <p className="auth-description">Masuk sebagai <strong>{me.username}</strong>. Pilihan katalog hanya menampilkan periode dan divisi yang dapat dikelola akun ini.</p>
        <div className="admin-recovery-warning"><strong>Batas kewenangan</strong>
          <p>Admin teknis tidak memperoleh kewenangan organisasi. Role Admin dan Pembina tidak dapat diberikan melalui halaman ini. Penugasan dan pencabutan tetap diperiksa server serta dicatat dalam audit log.</p>
        </div>
        {error && <p className="auth-error" role="alert">{error}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}

        <section className="admin-recovery-section" aria-labelledby="scope-title">
          <h2 id="scope-title">Pilih scope pengelolaan</h2>
          <p>Pilih periode aktif yang tersedia. Divisi bersifat opsional; tanpa divisi, daftar mencakup scope periode.</p>
          <label htmlFor="period-id">Periode</label>
          <select id="period-id" value={periodID} onChange={(event) => { setPeriodID(event.target.value); setDivisionID(""); setSelectedTarget(null); setTargetSearch(""); setCandidates([]); setItems([]); setOffset(0); setError(""); setNotice(""); }}>
            <option value="">Pilih periode…</option>
            {periods.map((period) => <option key={period.id} value={period.id}>{period.period_code} · {period.name}</option>)}
          </select>
          <label htmlFor="division-id">Divisi (opsional)</label>
          <select id="division-id" value={divisionID} onChange={(event) => { setDivisionID(event.target.value); setItems([]); setOffset(0); setSelectedTarget(null); setTargetSearch(""); }}>
            <option value="">Semua scope divisi dalam periode</option>
            {divisions.map((division) => <option key={division.id} value={division.id}>{division.division_code} · {division.name}</option>)}
          </select>
          {catalogLoading && <p role="status">Memuat divisi…</p>}
          {periods.length === 0 && <p>Belum ada periode aktif yang berada dalam kewenangan akun ini.</p>}
          <label htmlFor="assignment-status">Status penugasan</label>
          <select id="assignment-status" value={status} onChange={(event) => setStatus(event.target.value as typeof status)}>
            <option value="active">Aktif saat ini</option><option value="revoked">Sudah dicabut</option><option value="all">Semua riwayat</option>
          </select>
          <button type="button" onClick={() => void loadAssignments(0)} disabled={busy || !scopeReady}>{busy ? "Memuat…" : "Tampilkan penugasan"}</button>
        </section>

        <section className="admin-recovery-section" aria-labelledby="create-role-title">
          <h2 id="create-role-title">Tambahkan penugasan role</h2>
          <p>Target harus merupakan akun aktif dengan keanggotaan aktif pada periode dan, jika dipilih, appointment aktif pada divisi terkait. Ketua tidak dapat menetapkan role untuk dirinya sendiri.</p>
          <label htmlFor="target-search">Cari akun anggota</label>
          <input id="target-search" value={targetSearch} onChange={(event) => { setTargetSearch(event.target.value); setSelectedTarget(null); }}
            placeholder="Minimal 2 karakter: nama, username, atau nomor anggota" autoComplete="off" disabled={!scopeReady} />
          {selectedTarget ? <div className="admin-selected-target">
            <span>Akun target terpilih</span><strong>{selectedTarget.full_name} · @{selectedTarget.username}</strong>
            {selectedTarget.member_number && <small>No. anggota: {selectedTarget.member_number}</small>}
            <button type="button" onClick={() => { setSelectedTarget(null); setTargetSearch(""); }}>Ganti akun</button>
          </div> : targetSearch.trim().length >= 2 && <div className="admin-account-results" aria-live="polite">
            {candidateLoading ? <p>Mencari akun…</p> : candidates.length === 0 ? <p>Tidak ada akun anggota yang cocok pada scope ini.</p> :
              candidates.map((candidate) => <button type="button" key={candidate.user_id} onClick={() => setSelectedTarget(candidate)}>
                <span><strong>{candidate.full_name}</strong><br /><small>@{candidate.username}{candidate.member_number ? ` · ${candidate.member_number}` : ""}</small></span>
                <small>Pilih</small>
              </button>)}
          </div>}
          <label htmlFor="role-code">Kode role</label>
          <input id="role-code" value={roleCode} onChange={(event) => setRoleCode(event.target.value)} placeholder="contoh: sekretaris" autoComplete="off" />
          <label htmlFor="starts-at">Mulai berlaku (opsional)</label>
          <input id="starts-at" type="datetime-local" value={startsAt} onChange={(event) => setStartsAt(event.target.value)} />
          <label htmlFor="ends-at">Berakhir (opsional)</label>
          <input id="ends-at" type="datetime-local" value={endsAt} onChange={(event) => setEndsAt(event.target.value)} />
          <label htmlFor="assignment-reason">Alasan penugasan (10–500 byte)</label>
          <textarea id="assignment-reason" rows={3} maxLength={500} value={reason} onChange={(event) => setReason(event.target.value)} placeholder="Tuliskan dasar penetapan role." />
          <button type="button" onClick={() => void createAssignment()} disabled={busy || !scopeReady || !selectedTarget || !roleCode.trim() || reason.trim().length < 10}>
            {busy ? "Memproses…" : "Buat penugasan"}
          </button>
        </section>

        <section className="admin-recovery-section" aria-labelledby="assignment-list-title">
          <div className="role-list-heading"><h2 id="assignment-list-title">Daftar penugasan</h2><span>{items.length} ditampilkan</span></div>
          {items.length === 0 ? <p className="review-empty">Belum ada data yang dimuat. Pilih scope, lalu tekan “Tampilkan penugasan”.</p> :
            <div className="role-assignment-list">{items.map((item) => <article className="role-assignment-item" key={item.assignment_id}>
              <div className="role-assignment-title">
                <div><strong>{item.role_code}</strong><span>{item.username}{item.full_name ? ` · ${item.full_name}` : ""}</span></div>
                <span className={item.revoked_at ? "role-state role-state-revoked" : "role-state"}>{item.revoked_at ? "Dicabut" : item.account_status === "active" ? "Aktif" : item.account_status}</span>
              </div>
              <dl className="review-details">
                <div><dt>Scope</dt><dd>{item.scope_type} · {selectedPeriod?.name ?? item.period_id}{item.division_id ? ` · ${selectedDivision?.name ?? item.division_id}` : ""}</dd></div>
                <div><dt>Mulai</dt><dd>{dateLabel(item.starts_at)}</dd></div><div><dt>Berakhir</dt><dd>{dateLabel(item.ends_at)}</dd></div>
                <div><dt>Ditugaskan oleh</dt><dd>{item.assigned_by_name || item.assigned_by}</dd></div><div><dt>Dibuat</dt><dd>{dateLabel(item.created_at)}</dd></div><div><dt>Dicabut</dt><dd>{dateLabel(item.revoked_at)}</dd></div>
              </dl>
              <p className="role-assignment-reason"><strong>Alasan:</strong> {item.reason}</p>
              {item.revoked_at && item.revocation_reason && <p className="role-assignment-reason"><strong>Alasan pencabutan:</strong> {item.revocation_reason}</p>}
              {!item.revoked_at && <div className="role-revoke-controls">
                <label htmlFor={`revoke-${item.assignment_id}`}>Alasan pencabutan (10–500 byte)</label>
                <textarea id={`revoke-${item.assignment_id}`} rows={2} maxLength={500} value={revokeReasons[item.assignment_id] ?? ""}
                  onChange={(event) => setRevokeReasons((current) => ({ ...current, [item.assignment_id]: event.target.value }))} placeholder="Jelaskan alasan pencabutan role." />
                <button type="button" className="review-reject" disabled={busy || (revokeReasons[item.assignment_id] ?? "").trim().length < 10}
                  onClick={() => void revokeAssignment(item)}>Cabut penugasan</button>
              </div>}
            </article>)}</div>}
          <div className="role-pagination">
            <button type="button" className="review-refresh" disabled={busy || offset === 0} onClick={() => void loadAssignments(Math.max(0, offset - PAGE_SIZE))}>Sebelumnya</button>
            <span>Offset {offset}</span>
            <button type="button" className="review-refresh" disabled={busy || !hasMore} onClick={() => void loadAssignments(offset + PAGE_SIZE)}>Berikutnya</button>
          </div>
        </section>
        <p className="review-footnote">Halaman ini menggunakan API terautentikasi. Izin setiap operasi tetap ditentukan server; menyembunyikan kontrol di UI bukan pengganti pemeriksaan otorisasi.</p>
        <a className="review-back-link" href="/">Kembali ke beranda</a>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
