"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";

type Member = {
  member_id: string;
  public_id: string;
  period_person_number: number;
  member_number: string | null;
  full_name: string;
  member_status: string;
  membership_status: string;
  appointments: Array<{ position: string; division: string | null }>;
};

type AppointmentHistoryItem = {
  appointment_id: string;
  public_code: string | null;
  position_id: string;
  position: string;
  division_id: string | null;
  division: string | null;
  status: string;
  starts_on: string | null;
  ends_on: string | null;
};

type AppointmentHistory = { member_id: string; items: AppointmentHistoryItem[]; limit: number; offset: number; total: number };
type MembershipChangeEvent = {
  event_type: string;
  from_status: string | null;
  to_status: string;
  reason: string | null;
  created_at: string;
};
type MembershipChangeItem = {
  request_id: string;
  changes: Record<string, string>;
  reason: string;
  status: string;
  decision_reason: string | null;
  created_at: string;
  updated_at: string;
  submitted_at: string | null;
  decided_at: string | null;
  applied_at: string | null;
  events: MembershipChangeEvent[];
};
type MembershipChangeHistory = { member_id: string; items: MembershipChangeItem[]; limit: number; offset: number; total: number };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const HISTORY_PAGE_SIZE = 25;

async function request<T>(path: string): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    credentials: "include",
    headers: { "Content-Type": "application/json" },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun ini tidak memiliki akses ke detail dan riwayat anggota.");
    if (response.status === 404) throw new Error("Anggota tidak ditemukan pada periode aktif.");
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `Gagal memuat data anggota (HTTP ${response.status}).`);
  }
  return (await response.json()) as T;
}

function dateLabel(value: string | null): string {
  if (!value) return "Tidak ditentukan";
  return new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeZone: "UTC" }).format(new Date(value.includes("T") ? value : `${value}T00:00:00Z`));
}

function dateTimeLabel(value: string): string {
  return new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}

function changeLabel(changes: Record<string, string>): string {
  const [field, value] = Object.entries(changes)[0] ?? ["perubahan", ""];
  const labels: Record<string, string> = {
    full_name: "Nama lengkap",
    member_number: "Nomor anggota",
    membership_status: "Status keanggotaan",
    division_id: "Penempatan divisi diperbarui",
  };
  if (field === "division_id") return labels[field];
  return `${labels[field] ?? field}: ${value}`;
}

const statusLabels: Record<string, string> = {
  draft: "Draf",
  submitted: "Diajukan",
  needs_revision: "Perlu revisi",
  awaiting_approval: "Menunggu persetujuan",
  approved: "Disetujui",
  applied: "Diterapkan",
  rejected: "Ditolak",
  cancelled: "Dibatalkan",
};

const eventLabels: Record<string, string> = {
  created: "Permintaan dibuat",
  submitted: "Permintaan diajukan",
  revision_requested: "Revisi diminta",
  changes_updated: "Perubahan diperbarui",
  resubmitted: "Permintaan diajukan ulang",
  approved: "Permintaan disetujui",
  rejected: "Permintaan ditolak",
  cancelled: "Permintaan dibatalkan",
  applied: "Perubahan diterapkan",
};

export default function MemberDetailPage() {
  const params = useParams<{ memberID: string }>();
  const memberID = params.memberID;
  const [member, setMember] = useState<Member | null>(null);
  const [history, setHistory] = useState<AppointmentHistoryItem[]>([]);
  const [membershipHistory, setMembershipHistory] = useState<MembershipChangeItem[]>([]);
  const [historyPage, setHistoryPage] = useState(0);
  const [membershipHistoryPage, setMembershipHistoryPage] = useState(0);
  const [historyTotal, setHistoryTotal] = useState(0);
  const [membershipHistoryTotal, setMembershipHistoryTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    Promise.all([
      request<Member>(`/api/v1/organization/members/${encodeURIComponent(memberID)}`),
      request<AppointmentHistory>(`/api/v1/organization/members/${encodeURIComponent(memberID)}/appointment-history?limit=${HISTORY_PAGE_SIZE}&offset=${historyPage * HISTORY_PAGE_SIZE}`),
      request<MembershipChangeHistory>(`/api/v1/organization/members/${encodeURIComponent(memberID)}/membership-change-history?limit=${HISTORY_PAGE_SIZE}&offset=${membershipHistoryPage * HISTORY_PAGE_SIZE}`),
    ]).then(([memberResult, historyResult, membershipHistoryResult]) => {
      if (cancelled) return;
      setMember(memberResult);
      setHistory(historyResult.items);
      setHistoryTotal(historyResult.total);
      setMembershipHistory(membershipHistoryResult.items);
      setMembershipHistoryTotal(membershipHistoryResult.total);
    }).catch((cause) => {
      if (!cancelled) setError(cause instanceof Error ? cause.message : "Gagal memuat detail anggota.");
    }).finally(() => {
      if (!cancelled) setLoading(false);
    });
    return () => { cancelled = true; };
  }, [memberID, historyPage, membershipHistoryPage]);

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" aria-labelledby="member-detail-title">
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/organization/members">← Kembali ke direktori anggota</a>
        <p className="auth-eyebrow">Organisasi · Keanggotaan</p>
        <h1 id="member-detail-title">Detail anggota</h1>
        {loading && <p className="placement-message" role="status">Memuat detail dan riwayat…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {!loading && !error && member && (
          <>
            <section className="member-detail-summary">
              <h2>{member.full_name}</h2>
              <p>ID anggota permanen: {member.public_id}</p>
              <p>Nomor anggota: {member.member_number ?? "Belum tersedia"}</p>
              <p>Nomor urut periode: {String(member.period_person_number).padStart(2, "0")}</p>
              <div className="member-detail-status">
                <span>Status data: {member.member_status}</span>
                <span>Status keanggotaan: {member.membership_status}</span>
              </div>
            </section>

            <section className="member-detail-section">
              <h2>Penempatan aktif</h2>
              {member.appointments.length === 0 ? (
                <p className="directory-empty">Belum memiliki penempatan aktif.</p>
              ) : (
                <ul className="member-history-list">
                  {member.appointments.map((item, index) => (
                    <li key={index}><strong>{item.position}</strong><span>{item.division ?? "Tanpa divisi"}</span></li>
                  ))}
                </ul>
              )}
            </section>

            <section className="member-detail-section">
              <h2>Riwayat jabatan dan divisi</h2>
              <p className="member-history-note">Riwayat pada periode organisasi aktif. Catatan lama ditampilkan apa adanya dan tidak dapat diubah dari halaman ini.</p>
              {history.length === 0 ? (
                <p className="directory-empty">Belum ada riwayat penempatan.</p>
              ) : (
                <ol className="member-history-list">
                  {history.map((item) => (
                    <li key={item.appointment_id}>
                      <div><strong>{item.position}</strong><span>{item.division ?? "Tanpa divisi"}</span>{item.public_code && <small>Kode jabatan: {item.public_code}</small>}</div>
                      <span className={item.status === "active" ? "directory-status" : "member-history-status"}>{item.status}</span>
                      <small>{dateLabel(item.starts_on)} — {dateLabel(item.ends_on)}</small>
                    </li>
                  ))}
                </ol>
              )}
              <div className="member-history-pagination" aria-label="Navigasi halaman riwayat jabatan">
                <button type="button" className="secondary-button" onClick={() => setHistoryPage((page) => Math.max(0, page - 1))} disabled={historyPage === 0}>Sebelumnya</button>
                <span>Halaman {historyPage + 1} dari {Math.max(1, Math.ceil(historyTotal / HISTORY_PAGE_SIZE))} · {historyTotal} catatan</span>
                <button type="button" className="secondary-button" onClick={() => setHistoryPage((page) => page + 1)} disabled={(historyPage + 1) * HISTORY_PAGE_SIZE >= historyTotal}>Berikutnya</button>
              </div>
            </section>

            <section className="member-detail-section">
              <h2>Riwayat perubahan keanggotaan</h2>
              <p className="member-history-note">Menampilkan permintaan perubahan data dan status keanggotaan beserta jejak keputusannya pada periode aktif.</p>
              {membershipHistory.length === 0 ? (
                <p className="directory-empty">Belum ada permintaan perubahan keanggotaan.</p>
              ) : (
                <ol className="member-history-list">
                  {membershipHistory.map((item) => (
                    <li key={item.request_id}>
                      <div>
                        <strong>{changeLabel(item.changes)}</strong>
                        <span>{statusLabels[item.status] ?? item.status}</span>
                      </div>
                      <small>Dibuat: {dateTimeLabel(item.created_at)}</small>
                      <small>Alasan pengajuan: {item.reason}</small>
                      {item.decision_reason && <small>Catatan keputusan: {item.decision_reason}</small>}
                      {item.events.length > 0 && (
                        <ul className="member-history-events">
                          {item.events.map((event, index) => (
                            <li key={`${item.request_id}-${index}`}>
                              <span>{eventLabels[event.event_type] ?? event.event_type}</span>
                              <small>{dateTimeLabel(event.created_at)}</small>
                              {event.reason && <small>{event.reason}</small>}
                            </li>
                          ))}
                        </ul>
                      )}
                    </li>
                  ))}
                </ol>
              )}
              <div className="member-history-pagination" aria-label="Navigasi halaman riwayat perubahan keanggotaan">
                <button type="button" className="secondary-button" onClick={() => setMembershipHistoryPage((page) => Math.max(0, page - 1))} disabled={membershipHistoryPage === 0}>Sebelumnya</button>
                <span>Halaman {membershipHistoryPage + 1} dari {Math.max(1, Math.ceil(membershipHistoryTotal / HISTORY_PAGE_SIZE))} · {membershipHistoryTotal} catatan</span>
                <button type="button" className="secondary-button" onClick={() => setMembershipHistoryPage((page) => page + 1)} disabled={(membershipHistoryPage + 1) * HISTORY_PAGE_SIZE >= membershipHistoryTotal}>Berikutnya</button>
              </div>
            </section>
          </>
        )}
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
