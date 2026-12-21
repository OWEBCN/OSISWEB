"use client";

import { useCallback, useEffect, useState } from "react";

type MeResponse = { user_id: string; username: string; must_change_password: boolean };
type Assignment = {
  assignment_id: string;
  user_id: string;
  username: string;
  full_name?: string;
  account_status: string;
  role_code: string;
  scope_type: string;
  period_id: string;
  division_id?: string;
  starts_at: string;
  ends_at?: string;
  assigned_by: string;
  assigned_by_name?: string;
  reason: string;
  created_at: string;
  revoked_at?: string;
  revoked_by?: string;
  revocation_reason?: string;
};
type ListResponse = { items: Assignment[]; limit: number; offset: number };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const PAGE_SIZE = 50;

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    cache: "no-store",
    headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    if (response.status === 401) throw new Error("Sesi tidak aktif. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akses ditolak. Pastikan akun Ketua memiliki kewenangan pada periode/divisi yang dipilih dan password sudah diperbarui.");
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
  const [periodID, setPeriodID] = useState("");
  const [divisionID, setDivisionID] = useState("");
  const [status, setStatus] = useState<"active" | "revoked" | "all">("active");
  const [items, setItems] = useState<Assignment[]>([]);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [targetUserID, setTargetUserID] = useState("");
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
    void apiRequest<MeResponse>("/api/v1/auth/me")
      .then((current) => { if (active) setMe(current); })
      .catch((cause) => { if (active) setError(cause instanceof Error ? cause.message : "Gagal memeriksa sesi."); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  const scopeReady = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(periodID.trim())
    && (!divisionID.trim() || /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(divisionID.trim()));

  const loadAssignments = useCallback(async (nextOffset = 0) => {
    if (!scopeReady) {
      setError("Masukkan UUID periode yang valid; UUID divisi opsional untuk membatasi tampilan.");
      return;
    }
    setBusy(true); setError(""); setNotice("");
    const params = new URLSearchParams({ period_id: periodID.trim(), status, limit: String(PAGE_SIZE), offset: String(nextOffset) });
    if (divisionID.trim()) params.set("division_id", divisionID.trim());
    try {
      const result = await apiRequest<ListResponse>(`/api/v1/admin/role-assignments?${params.toString()}`);
      setItems(result.items ?? []);
      setOffset(result.offset);
      setHasMore((result.items ?? []).length === result.limit);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Daftar penugasan gagal dimuat.");
      setItems([]);
      setHasMore(false);
    } finally { setBusy(false); }
  }, [scopeReady, periodID, divisionID, status]);

  async function createAssignment() {
    const target = targetUserID.trim();
    const role = roleCode.trim().toLowerCase();
    const reasonBytes = new TextEncoder().encode(reason.trim()).length;
    if (!scopeReady) { setError("Periksa UUID periode dan divisi."); return; }
    if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(target)) {
      setError("Masukkan UUID akun target yang valid."); return;
    }
    if (!/^[a-z][a-z0-9_]{0,63}$/.test(role)) { setError("Kode role harus berupa huruf kecil, angka, atau garis bawah; diawali huruf."); return; }
    if (reasonBytes < 10 || reasonBytes > 500) { setError("Alasan harus terdiri dari 10–500 byte."); return; }
    if (startsAt && endsAt && new Date(endsAt) <= new Date(startsAt)) { setError("Waktu akhir harus setelah waktu mulai."); return; }
    setBusy(true); setError(""); setNotice("");
    const body: Record<string, unknown> = {
      target_user_id: target,
      role_code: role,
      scope_type: divisionID.trim() ? "division" : "period",
      period_id: periodID.trim(),
      division_id: divisionID.trim(),
      reason: reason.trim(),
    };
    if (startsAt) body.starts_at = new Date(startsAt).toISOString();
    if (endsAt) body.ends_at = new Date(endsAt).toISOString();
    try {
      await apiRequest<{ assignment_id: string }>("/api/v1/admin/role-assignments", {
        method: "POST", body: JSON.stringify(body),
      });
      setNotice("Penugasan role berhasil dibuat dan dicatat dalam audit log.");
      setTargetUserID(""); setRoleCode(""); setStartsAt(""); setEndsAt(""); setReason("");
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

  if (loading) {
    return <main className="auth-page role-management-page"><section className="auth-card role-management-card"><p role="status">Memeriksa sesi…</p></section></main>;
  }
  if (!me || me.must_change_password) {
    return (
      <main className="auth-page role-management-page">
        <section className="auth-card role-management-card">
          <a className="auth-brand" href="/">OWEB</a>
          <h1>Pengelolaan role</h1>
          <p className="auth-error" role="alert">{error || "Ganti password terlebih dahulu sebelum menggunakan fitur ini."}</p>
          <a className="review-back-link" href="/login">Kembali ke halaman masuk</a>
        </section>
      </main>
    );
  }

  return (
    <main className="auth-page role-management-page">
      <section className="auth-card role-management-card" aria-labelledby="role-management-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Area Ketua OSIS · Otorisasi organisasi</p>
        <h1 id="role-management-title">Pengelolaan role</h1>
        <p className="auth-description">Masuk sebagai <strong>{me.username}</strong>. Pengelolaan dibatasi pada periode atau divisi yang memang berada dalam kewenangan akun ini.</p>
        <div className="admin-recovery-warning">
          <strong>Batas kewenangan</strong>
          <p>Admin teknis tidak memperoleh kewenangan organisasi. Role Admin dan Pembina tidak dapat diberikan melalui halaman ini. Penugasan dan pencabutan akan diperiksa kembali oleh API serta dicatat dalam audit log.</p>
        </div>
        {error && <p className="auth-error" role="alert">{error}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}

        <section className="admin-recovery-section" aria-labelledby="scope-title">
          <h2 id="scope-title">Pilih scope pengelolaan</h2>
          <p>Masukkan UUID periode. Isi UUID divisi jika hanya ingin melihat dan mengelola penugasan periode-wide serta divisi tersebut.</p>
          <label htmlFor="period-id">UUID periode</label>
          <input id="period-id" value={periodID} onChange={(event) => setPeriodID(event.target.value)} placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" autoComplete="off" />
          <label htmlFor="division-id">UUID divisi (opsional)</label>
          <input id="division-id" value={divisionID} onChange={(event) => setDivisionID(event.target.value)} placeholder="Kosongkan untuk seluruh scope periode" autoComplete="off" />
          <label htmlFor="assignment-status">Status penugasan</label>
          <select id="assignment-status" value={status} onChange={(event) => setStatus(event.target.value as typeof status)}>
            <option value="active">Aktif saat ini</option>
            <option value="revoked">Sudah dicabut</option>
            <option value="all">Semua riwayat</option>
          </select>
          <button type="button" onClick={() => void loadAssignments(0)} disabled={busy || !scopeReady}>
            {busy ? "Memuat…" : "Tampilkan penugasan"}
          </button>
        </section>

        <section className="admin-recovery-section" aria-labelledby="create-role-title">
          <h2 id="create-role-title">Tambahkan penugasan role</h2>
          <p>Target harus merupakan akun aktif dengan keanggotaan pada periode dan, jika dipilih, appointment aktif pada divisi terkait. Ketua tidak dapat menetapkan role untuk dirinya sendiri.</p>
          <label htmlFor="target-user-id">UUID akun target</label>
          <input id="target-user-id" value={targetUserID} onChange={(event) => setTargetUserID(event.target.value)} placeholder="UUID akun OWEB" autoComplete="off" />
          <label htmlFor="role-code">Kode role</label>
          <input id="role-code" value={roleCode} onChange={(event) => setRoleCode(event.target.value)} placeholder="contoh: sekretaris" autoComplete="off" />
          <label htmlFor="starts-at">Mulai berlaku (opsional)</label>
          <input id="starts-at" type="datetime-local" value={startsAt} onChange={(event) => setStartsAt(event.target.value)} />
          <label htmlFor="ends-at">Berakhir (opsional)</label>
          <input id="ends-at" type="datetime-local" value={endsAt} onChange={(event) => setEndsAt(event.target.value)} />
          <label htmlFor="assignment-reason">Alasan penugasan (10–500 byte)</label>
          <textarea id="assignment-reason" rows={3} maxLength={500} value={reason} onChange={(event) => setReason(event.target.value)} placeholder="Tuliskan dasar penetapan role." />
          <button type="button" onClick={() => void createAssignment()} disabled={busy || !scopeReady || !targetUserID.trim() || !roleCode.trim() || reason.trim().length < 10}>
            {busy ? "Memproses…" : "Buat penugasan"}
          </button>
        </section>

        <section className="admin-recovery-section" aria-labelledby="assignment-list-title">
          <div className="role-list-heading">
            <h2 id="assignment-list-title">Daftar penugasan</h2>
            <span>{items.length} ditampilkan</span>
          </div>
          {items.length === 0 ? (
            <p className="review-empty">Belum ada data untuk scope dan filter yang dipilih. Muat daftar setelah memasukkan UUID scope.</p>
          ) : (
            <div className="role-assignment-list">
              {items.map((item) => (
                <article className="role-assignment-item" key={item.assignment_id}>
                  <div className="role-assignment-title">
                    <div><strong>{item.role_code}</strong><span>{item.username}{item.full_name ? ` · ${item.full_name}` : ""}</span></div>
                    <span className={item.revoked_at ? "role-state role-state-revoked" : "role-state"}>{item.revoked_at ? "Dicabut" : item.account_status === "active" ? "Aktif" : item.account_status}</span>
                  </div>
                  <dl className="review-details">
                    <div><dt>Scope</dt><dd>{item.scope_type} · {item.period_id}{item.division_id ? ` · ${item.division_id}` : ""}</dd></div>
                    <div><dt>Mulai</dt><dd>{dateLabel(item.starts_at)}</dd></div>
                    <div><dt>Berakhir</dt><dd>{dateLabel(item.ends_at)}</dd></div>
                    <div><dt>Ditugaskan oleh</dt><dd>{item.assigned_by_name || item.assigned_by}</dd></div>
                    <div><dt>Dibuat</dt><dd>{dateLabel(item.created_at)}</dd></div>
                    <div><dt>Dicabut</dt><dd>{dateLabel(item.revoked_at)}</dd></div>
                  </dl>
                  <p className="role-assignment-reason"><strong>Alasan:</strong> {item.reason}</p>
                  {item.revoked_at && item.revocation_reason && <p className="role-assignment-reason"><strong>Alasan pencabutan:</strong> {item.revocation_reason}</p>}
                  {!item.revoked_at && (
                    <div className="role-revoke-controls">
                      <label htmlFor={`revoke-${item.assignment_id}`}>Alasan pencabutan (10–500 byte)</label>
                      <textarea id={`revoke-${item.assignment_id}`} rows={2} maxLength={500}
                        value={revokeReasons[item.assignment_id] ?? ""}
                        onChange={(event) => setRevokeReasons((current) => ({ ...current, [item.assignment_id]: event.target.value }))}
                        placeholder="Jelaskan alasan pencabutan role." />
                      <button type="button" className="review-reject" disabled={busy || (revokeReasons[item.assignment_id] ?? "").trim().length < 10}
                        onClick={() => void revokeAssignment(item)}>Cabut penugasan</button>
                    </div>
                  )}
                </article>
              ))}
            </div>
          )}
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
