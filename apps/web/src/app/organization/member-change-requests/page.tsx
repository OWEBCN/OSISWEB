"use client";

import { useCallback, useEffect, useState } from "react";

type ChangeRequest = {
  request_id: string;
  member_id: string;
  full_name: string;
  changes: Record<string, string>;
  reason: string;
  status: string;
  created_at: string;
  updated_at: string;
};
type RequestList = { items: ChangeRequest[]; limit: number; offset: number; total: number };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const statusLabel: Record<string, string> = {
  awaiting_approval: "Menunggu keputusan Pembina",
  needs_revision: "Perlu revisi",
  approved: "Disetujui",
  rejected: "Ditolak",
  cancelled: "Dibatalkan",
  applied: "Diterapkan",
  submitted: "Diajukan",
  draft: "Draf",
};
const fieldLabel: Record<string, string> = {
  membership_status: "Perubahan status keanggotaan",
  full_name: "Perubahan nama lengkap",
  member_number: "Perubahan nomor anggota",
};
const valueLabel: Record<string, string> = {
  inactive: "Nonaktif",
  completed: "Selesai",
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: { "Content-Type": "application/json", ...(init?.headers ?? {}) },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun tidak memiliki izin untuk tindakan ini.");
    const body = await response.json().catch(() => null) as { error?: string } | null;
    throw new Error(body?.error ?? `Permintaan gagal (HTTP ${response.status}).`);
  }
  return (await response.json()) as T;
}

function dateTime(value: string) {
  return new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}

export default function MemberChangeRequestsPage() {
  const [mine, setMine] = useState<ChangeRequest[]>([]);
  const [queue, setQueue] = useState<ChangeRequest[]>([]);
  const [mineTotal, setMineTotal] = useState(0);
  const [queueTotal, setQueueTotal] = useState(0);
  const [queueMessage, setQueueMessage] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reviewReasons, setReviewReasons] = useState<Record<string, string>>({});
  const [reviewBusy, setReviewBusy] = useState("");
  const [notice, setNotice] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const own = await request<RequestList>("/api/v1/organization/member-change-requests/mine?limit=50&offset=0");
      setMine(own.items);
      setMineTotal(own.total);
      try {
        const review = await request<RequestList>("/api/v1/organization/member-change-requests/review-queue?limit=50&offset=0");
        setQueue(review.items);
        setQueueTotal(review.total);
        setQueueMessage("");
      } catch (cause) {
        setQueue([]);
        setQueueTotal(0);
        setQueueMessage(cause instanceof Error && cause.message.includes("izin")
          ? "Antrean hanya tersedia bagi Pembina yang memiliki kewenangan persetujuan."
          : cause instanceof Error ? cause.message : "Antrean keputusan tidak dapat dimuat.");
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Gagal memuat permintaan perubahan.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);

  async function decide(requestID: string, decision: "approve" | "reject" | "needs_revision") {
    const reason = (reviewReasons[requestID] ?? "").trim();
    if (reason.length < 10) {
      setNotice("Alasan keputusan wajib diisi minimal 10 karakter.");
      return;
    }
    setReviewBusy(requestID);
    setNotice("");
    try {
      await request(`/api/v1/organization/member-change-requests/${encodeURIComponent(requestID)}/decision`, {
        method: "POST",
        body: JSON.stringify({ decision, reason }),
      });
      setNotice("Keputusan berhasil dicatat.");
      setReviewReasons((current) => ({ ...current, [requestID]: "" }));
      await refresh();
    } catch (cause) {
      setNotice(cause instanceof Error ? cause.message : "Keputusan gagal disimpan.");
    } finally {
      setReviewBusy("");
    }
  }

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" aria-labelledby="requests-title">
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/organization/members">← Kembali ke direktori anggota</a>
        <p className="auth-eyebrow">Organisasi · Administrasi</p>
        <h1 id="requests-title">Permintaan perubahan keanggotaan</h1>
        <p className="auth-description">Pantau permintaan yang kamu ajukan. Pembina yang berwenang dapat memproses antrean persetujuan di halaman ini.</p>
        {loading && <p className="placement-message" role="status">Memuat permintaan…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}

        {!loading && !error && (
          <>
            <section className="member-detail-section">
              <h2>Permintaan saya ({mineTotal})</h2>
              {mine.length === 0 ? <p className="directory-empty">Belum ada permintaan yang kamu ajukan pada periode aktif.</p> : (
                <ul className="member-history-list">
                  {mine.map((item) => {
                    const [field, value] = Object.entries(item.changes)[0] ?? ["", ""];
                    return (
                      <li key={item.request_id}>
                        <div>
                          <strong>{item.full_name}</strong>
                          <span>{fieldLabel[field] ?? field}: {valueLabel[value] ?? value}</span>
                          <small>Alasan: {item.reason}</small>
                          <small>Diajukan: {dateTime(item.created_at)}</small>
                        </div>
                        <span className={item.status === "approved" || item.status === "applied" ? "directory-status" : "member-history-status"}>{statusLabel[item.status] ?? item.status}</span>
                      </li>
                    );
                  })}
                </ul>
              )}
            </section>

            <section className="member-detail-section">
              <h2>Antrean keputusan Pembina ({queueTotal})</h2>
              {queueMessage ? <p className="directory-empty" role="status">{queueMessage}</p> : queue.length === 0 ? <p className="directory-empty">Tidak ada permintaan yang menunggu keputusan.</p> : (
                <div className="directory-list">
                  {queue.map((item) => {
                    const [field, value] = Object.entries(item.changes)[0] ?? ["", ""];
                    return (
                      <article className="directory-item" key={item.request_id}>
                        <div className="directory-item-heading">
                          <div>
                            <strong>{item.full_name}</strong>
                            <span>{fieldLabel[field] ?? field}: {valueLabel[value] ?? value}</span>
                          </div>
                          <span className="member-history-status">Menunggu</span>
                        </div>
                        <p className="member-history-note">Alasan pengajuan: {item.reason}</p>
                        <label className="directory-search-label" htmlFor={`review-reason-${item.request_id}`}>Alasan keputusan Pembina</label>
                        <textarea id={`review-reason-${item.request_id}`} className="directory-search" rows={3}
                          value={reviewReasons[item.request_id] ?? ""}
                          onChange={(event) => setReviewReasons((current) => ({ ...current, [item.request_id]: event.target.value }))}
                          placeholder="Tuliskan alasan minimal 10 karakter…" />
                        <div className="directory-pagination">
                          <button type="button" disabled={reviewBusy === item.request_id} onClick={() => void decide(item.request_id, "approve")}>Setujui</button>
                          <button type="button" disabled={reviewBusy === item.request_id} onClick={() => void decide(item.request_id, "needs_revision")}>Minta revisi</button>
                          <button type="button" disabled={reviewBusy === item.request_id} onClick={() => void decide(item.request_id, "reject")}>Tolak</button>
                        </div>
                      </article>
                    );
                  })}
                </div>
              )}
            </section>
            <button type="button" className="directory-action" onClick={() => void refresh()}>Muat ulang</button>
          </>
        )}
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
