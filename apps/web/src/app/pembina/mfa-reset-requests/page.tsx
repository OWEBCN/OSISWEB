"use client";

import { useCallback, useEffect, useState } from "react";

type PendingRequest = {
  request_id: string;
  requester_username: string;
  target_username: string;
  reason: string;
  verification_method: "in_person" | "phone" | "school_admin" | "other";
  created_at: string;
  expires_at: string;
};

type ListResponse = { requests: PendingRequest[]; has_more: boolean };
type MeResponse = { user_id: string; username: string; must_change_password: boolean };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const verificationLabels: Record<PendingRequest["verification_method"], string> = {
  in_person: "Tatap muka",
  phone: "Telepon",
  school_admin: "Admin sekolah",
  other: "Metode lainnya",
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: { "Content-Type": "application/json", ...init?.headers },
    cache: "no-store",
  });
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    if (response.status === 401) throw new Error("Sesi tidak aktif. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akses ditolak. Halaman ini khusus Pembina dengan MFA aktif.");
    throw new Error(body?.error ?? `Permintaan gagal (HTTP ${response.status}).`);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat("id-ID", {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Asia/Jakarta",
  }).format(new Date(value));
}

export default function PembinaMFAResetRequestsPage() {
  const [username, setUsername] = useState("");
  const [requests, setRequests] = useState<PendingRequest[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [reviewReasons, setReviewReasons] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [busyID, setBusyID] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const loadRequests = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const me = await request<MeResponse>("/api/v1/auth/me");
      setUsername(me.username);
      if (me.must_change_password) {
        throw new Error("Password harus diganti sebelum menggunakan halaman ini. Silakan buka halaman masuk.");
      }
      const result = await request<ListResponse>("/api/v1/pembina/mfa-reset-requests");
      setRequests(result.requests ?? []);
      setHasMore(Boolean(result.has_more));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Gagal memuat permintaan.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void loadRequests(); }, [loadRequests]);

  async function decide(item: PendingRequest, decision: "approve" | "reject") {
    const reviewReason = (reviewReasons[item.request_id] ?? "").trim();
    if (reviewReason.length < 10) {
      setError("Alasan keputusan wajib diisi minimal 10 karakter.");
      return;
    }
    setBusyID(item.request_id);
    setError("");
    setNotice("");
    try {
      await request<{ status: string }>(
        `/api/v1/pembina/mfa-reset-requests/${encodeURIComponent(item.request_id)}/${decision}`,
        { method: "POST", body: JSON.stringify({ review_reason: reviewReason }) },
      );
      setRequests((current) => current.filter((entry) => entry.request_id !== item.request_id));
      setReviewReasons((current) => {
        const next = { ...current };
        delete next[item.request_id];
        return next;
      });
      setNotice(decision === "approve"
        ? `Permintaan reset MFA untuk ${item.target_username} disetujui. Sesi akun tersebut telah dicabut.`
        : `Permintaan reset MFA untuk ${item.target_username} ditolak.`);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Keputusan gagal disimpan.");
      if (cause instanceof Error && /expired|no longer pending|not found/i.test(cause.message)) {
        await loadRequests();
      }
    } finally {
      setBusyID("");
    }
  }

  return (
    <main className="auth-page recovery-review-page">
      <section className="auth-card recovery-review-card" aria-labelledby="review-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Area Pembina · Keamanan akun</p>
        <h1 id="review-title">Persetujuan reset MFA</h1>
        <p className="auth-description">
          Tinjau permintaan dari Admin. Persetujuan akan menghapus faktor MFA target dan mencabut seluruh sesi aktifnya.
        </p>
        <div className="review-toolbar">
          <span>{username ? `Masuk sebagai ${username}` : "Memeriksa sesi…"}</span>
          <button type="button" className="review-refresh" onClick={() => void loadRequests()} disabled={loading || Boolean(busyID)}>
            Muat ulang
          </button>
        </div>

        {notice && <p className="auth-note" role="status">{notice}</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}

        {loading ? (
          <p className="review-empty" role="status">Memuat permintaan…</p>
        ) : error && requests.length === 0 ? (
          <p className="review-empty">Daftar belum dapat ditampilkan. Periksa sesi dan hak akses Pembina.</p>
        ) : requests.length === 0 ? (
          <p className="review-empty">Tidak ada permintaan reset MFA yang menunggu persetujuan.</p>
        ) : (
          <div className="review-list">
            {requests.map((item) => (
              <article className="review-item" key={item.request_id}>
                <div className="review-item-heading">
                  <div>
                    <p className="review-label">Akun yang diminta reset</p>
                    <h2>{item.target_username}</h2>
                  </div>
                  <span className="review-pending">Menunggu</span>
                </div>
                <dl className="review-details">
                  <div><dt>Diminta oleh</dt><dd>{item.requester_username}</dd></div>
                  <div><dt>Verifikasi identitas</dt><dd>{verificationLabels[item.verification_method] ?? item.verification_method}</dd></div>
                  <div><dt>Dibuat</dt><dd>{formatDate(item.created_at)}</dd></div>
                  <div><dt>Kedaluwarsa</dt><dd>{formatDate(item.expires_at)}</dd></div>
                </dl>
                <div className="review-reason">
                  <span className="review-label">Alasan Admin</span>
                  <p>{item.reason}</p>
                </div>
                <label htmlFor={`review-${item.request_id}`}>Alasan keputusan Pembina (minimal 10 karakter)</label>
                <textarea
                  id={`review-${item.request_id}`}
                  rows={3}
                  maxLength={500}
                  value={reviewReasons[item.request_id] ?? ""}
                  onChange={(event) => setReviewReasons((current) => ({ ...current, [item.request_id]: event.target.value }))}
                  disabled={busyID === item.request_id}
                  placeholder="Tuliskan dasar persetujuan atau penolakan…"
                />
                <div className="review-actions">
                  <button type="button" className="review-reject" onClick={() => void decide(item, "reject")}
                    disabled={Boolean(busyID) || (reviewReasons[item.request_id] ?? "").trim().length < 10}>
                    {busyID === item.request_id ? "Menyimpan…" : "Tolak"}
                  </button>
                  <button type="button" className="review-approve" onClick={() => void decide(item, "approve")}
                    disabled={Boolean(busyID) || (reviewReasons[item.request_id] ?? "").trim().length < 10}>
                    {busyID === item.request_id ? "Menyimpan…" : "Setujui reset"}
                  </button>
                </div>
              </article>
            ))}
          </div>
        )}
        {hasMore && <p className="review-footnote">Masih ada permintaan lain. Selesaikan daftar ini lalu muat ulang untuk melihat berikutnya.</p>}
        <p className="review-footnote">Setiap keputusan dicatat dalam audit log. Permintaan hanya berlaku selama 24 jam.</p>
        <a className="review-back-link" href="/login">Kembali ke halaman masuk</a>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
