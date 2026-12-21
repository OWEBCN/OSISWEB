"use client";

import { useEffect, useState } from "react";

type MeResponse = {
  user_id: string;
  username: string;
  must_change_password: boolean;
};

type VerificationMethod = "in_person" | "phone" | "school_admin" | "other";
type RecoveryUser = { user_id: string; username: string; full_name: string; status: "active" | "locked" };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const verificationOptions: { value: VerificationMethod; label: string }[] = [
  { value: "in_person", label: "Tatap muka" },
  { value: "phone", label: "Telepon" },
  { value: "school_admin", label: "Admin sekolah" },
  { value: "other", label: "Metode lainnya" },
];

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
    if (response.status === 403) throw new Error("Akses ditolak. Fitur ini khusus Admin dengan MFA aktif. Admin tidak dapat memulihkan akunnya sendiri.");
    throw new Error(body?.error ?? `Permintaan gagal (HTTP ${response.status}).`);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

export default function AdminAccountRecoveryPage() {
  const [me, setMe] = useState<MeResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [targetUserID, setTargetUserID] = useState("");
  const [targetUser, setTargetUser] = useState<RecoveryUser | null>(null);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState<RecoveryUser[]>([]);
  const [searchBusy, setSearchBusy] = useState(false);
  const [searchHasMore, setSearchHasMore] = useState(false);
  const [verificationMethod, setVerificationMethod] = useState<VerificationMethod>("in_person");
  const [mfaReason, setMfaReason] = useState("");
  const [passwordReason, setPasswordReason] = useState("");
  const [temporaryPassword, setTemporaryPassword] = useState("");
  const [busy, setBusy] = useState<"mfa" | "password" | "">("");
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

  async function searchAccounts() {
    const query = searchQuery.trim();
    if (new TextEncoder().encode(query).length < 3 || new TextEncoder().encode(query).length > 64) {
      setError("Pencarian harus terdiri dari 3–64 byte.");
      return;
    }
    setSearchBusy(true); setError(""); setSearchResults([]); setSearchHasMore(false);
    try {
      const result = await apiRequest<{ users: RecoveryUser[]; has_more: boolean }>(
        `/api/v1/admin/users?q=${encodeURIComponent(query)}`,
      );
      setSearchResults(result.users ?? []);
      setSearchHasMore(Boolean(result.has_more));
      if (!result.users?.length) setNotice("Tidak ditemukan akun aktif atau terkunci yang cocok.");
      else setNotice("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Pencarian akun gagal.");
    } finally { setSearchBusy(false); }
  }

  function selectTarget(user: RecoveryUser) {
    setTargetUser(user);
    setTargetUserID(user.user_id);
    setSearchResults([]);
    setNotice(`Akun target dipilih: ${user.username}.`);
    setError("");
  }

  function validateTarget(): string | null {
    const target = targetUserID.trim();
    if (!target) return "ID akun target wajib diisi.";
    if (me && target.toLowerCase() === me.user_id.toLowerCase()) {
      return "Admin tidak boleh memulihkan atau meminta reset MFA untuk akunnya sendiri.";
    }
    return null;
  }

  async function submitMFAReset() {
    const targetError = validateTarget();
    if (targetError) { setError(targetError); return; }
    if (new TextEncoder().encode(mfaReason.trim()).length < 10 || new TextEncoder().encode(mfaReason.trim()).length > 500) {
      setError("Alasan reset MFA harus terdiri dari 10–500 byte.");
      return;
    }
    setBusy("mfa"); setError(""); setNotice("");
    try {
      const result = await apiRequest<{ request_id: string; status: string; expires_in_hours: number }>(
        `/api/v1/admin/users/${encodeURIComponent(targetUserID.trim())}/mfa-reset-requests`,
        { method: "POST", body: JSON.stringify({ reason: mfaReason.trim(), verification_method: verificationMethod }) },
      );
      setNotice(`Permintaan reset MFA tercatat (ID: ${result.request_id}) dan menunggu persetujuan Pembina. Berlaku ${result.expires_in_hours} jam.`);
      setMfaReason("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Permintaan reset MFA gagal.");
    } finally { setBusy(""); }
  }

  async function submitPasswordReset() {
    const targetError = validateTarget();
    if (targetError) { setError(targetError); return; }
    const passwordBytes = new TextEncoder().encode(temporaryPassword).length;
    const reasonBytes = new TextEncoder().encode(passwordReason.trim()).length;
    if (passwordBytes < 12 || passwordBytes > 1024) {
      setError("Password sementara harus 12–1024 byte.");
      return;
    }
    if (reasonBytes < 10 || reasonBytes > 500) {
      setError("Alasan reset password harus terdiri dari 10–500 byte.");
      return;
    }
    setBusy("password"); setError(""); setNotice("");
    try {
      await apiRequest<{ recovered: boolean; must_change_password: boolean }>(
        `/api/v1/admin/users/${encodeURIComponent(targetUserID.trim())}/recover-password`,
        { method: "POST", body: JSON.stringify({
          new_password: temporaryPassword,
          reason: passwordReason.trim(),
          verification_method: verificationMethod,
        }) },
      );
      setNotice("Password akun berhasil direset. Pengguna wajib mengganti password saat masuk berikutnya; seluruh sesi lama telah dicabut.");
      setTemporaryPassword("");
      setPasswordReason("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Reset password gagal.");
    } finally { setBusy(""); }
  }

  if (loading) {
    return <main className="auth-page recovery-review-page"><section className="auth-card admin-recovery-card"><p role="status">Memeriksa sesi Admin…</p></section></main>;
  }

  if (!me || me.must_change_password) {
    return (
      <main className="auth-page recovery-review-page">
        <section className="auth-card admin-recovery-card">
          <a className="auth-brand" href="/">OWEB</a>
          <h1>Akses pemulihan akun</h1>
          <p className="auth-error" role="alert">{error || "Ganti password terlebih dahulu sebelum menggunakan fitur ini."}</p>
          <a className="review-back-link" href="/login">Kembali ke halaman masuk</a>
        </section>
      </main>
    );
  }

  return (
    <main className="auth-page recovery-review-page">
      <section className="auth-card admin-recovery-card" aria-labelledby="admin-recovery-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Area Admin · Keamanan akun</p>
        <h1 id="admin-recovery-title">Pemulihan akun</h1>
        <p className="auth-description">
          Masuk sebagai <strong>{me.username}</strong>. Gunakan fitur ini hanya setelah identitas pemilik akun diverifikasi melalui prosedur sekolah.
        </p>
        {error && <p className="auth-error" role="alert">{error}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}

        <div className="admin-recovery-warning">
          <strong>Batas kewenangan</strong>
          <p>Admin dapat mereset password atau mengajukan reset MFA. Reset MFA baru berlaku setelah disetujui Pembina. Admin tidak dapat memulihkan akunnya sendiri.</p>
        </div>

        <div className="auth-form">
          <label htmlFor="account-search">Cari akun berdasarkan username atau nama anggota</label>
          <div className="admin-account-search">
            <input id="account-search" value={searchQuery} onChange={(event) => setSearchQuery(event.target.value)}
              onKeyDown={(event) => { if (event.key === "Enter") { event.preventDefault(); void searchAccounts(); } }}
              placeholder="Ketik minimal 3 karakter" autoComplete="off" />
            <button type="button" onClick={() => void searchAccounts()} disabled={searchBusy || searchQuery.trim().length < 3}>
              {searchBusy ? "Mencari…" : "Cari akun"}
            </button>
          </div>
          {searchResults.length > 0 && (
            <div className="admin-account-results" aria-label="Hasil pencarian akun">
              {searchResults.map((user) => (
                <button type="button" key={user.user_id} onClick={() => selectTarget(user)}>
                  <span><strong>{user.username}</strong>{user.full_name ? ` · ${user.full_name}` : ""}</span>
                  <small>{user.status === "active" ? "Aktif" : "Terkunci"}</small>
                </button>
              ))}
            </div>
          )}
          {searchHasMore && <p className="review-footnote">Hasil dibatasi 20 akun. Persempit kata pencarian.</p>}
          {targetUser && (
            <div className="admin-selected-target">
              <span>Akun target terpilih</span>
              <strong>{targetUser.username}{targetUser.full_name ? ` · ${targetUser.full_name}` : ""}</strong>
              <small>{targetUser.status === "active" ? "Aktif" : "Terkunci"} · ID: {targetUser.user_id}</small>
              <button type="button" onClick={() => { setTargetUser(null); setTargetUserID(""); }}>Ganti akun</button>
            </div>
          )}
          <label htmlFor="verification-method">Metode verifikasi identitas</label>
          <select id="verification-method" value={verificationMethod}
            onChange={(event) => setVerificationMethod(event.target.value as VerificationMethod)}>
            {verificationOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
          </select>
        </div>

        <section className="admin-recovery-section" aria-labelledby="mfa-reset-title">
          <h2 id="mfa-reset-title">Ajukan reset MFA</h2>
          <p>Permintaan dikirim ke antrean Pembina dan kedaluwarsa setelah 24 jam jika belum ditinjau.</p>
          <label htmlFor="mfa-reason">Alasan dan catatan verifikasi (10–500 byte)</label>
          <textarea id="mfa-reason" rows={3} maxLength={500} value={mfaReason}
            onChange={(event) => setMfaReason(event.target.value)} placeholder="Jelaskan alasan pengguna kehilangan akses MFA dan cara identitasnya diverifikasi." />
          <button type="button" onClick={() => void submitMFAReset()} disabled={Boolean(busy) || !targetUserID.trim() || mfaReason.trim().length < 10}>
            {busy === "mfa" ? "Mengirim permintaan…" : "Kirim permintaan ke Pembina"}
          </button>
        </section>

        <section className="admin-recovery-section" aria-labelledby="password-reset-title">
          <h2 id="password-reset-title">Reset password</h2>
          <p>Atur password sementara melalui kanal aman yang disetujui sekolah. Password baru tidak akan ditampilkan kembali setelah dikirim.</p>
          <label htmlFor="temporary-password">Password sementara (minimal 12 byte)</label>
          <input id="temporary-password" type="password" autoComplete="new-password" value={temporaryPassword}
            onChange={(event) => setTemporaryPassword(event.target.value)} />
          <label htmlFor="password-reason">Alasan reset password (10–500 byte)</label>
          <textarea id="password-reason" rows={3} maxLength={500} value={passwordReason}
            onChange={(event) => setPasswordReason(event.target.value)} placeholder="Tuliskan alasan dan dasar tindakan pemulihan." />
          <button type="button" onClick={() => void submitPasswordReset()} disabled={Boolean(busy) || !targetUserID.trim() || !temporaryPassword || passwordReason.trim().length < 10}>
            {busy === "password" ? "Memproses reset…" : "Reset password pengguna"}
          </button>
        </section>

        <p className="review-footnote">Setiap tindakan dicatat dalam audit log. Reset password mencabut sesi aktif dan mewajibkan penggantian password saat login berikutnya.</p>
        <a className="review-back-link" href="/login">Kembali ke halaman masuk</a>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
