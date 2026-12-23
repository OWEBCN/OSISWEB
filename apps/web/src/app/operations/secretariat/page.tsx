"use client";

import { useCallback, useEffect, useState } from "react";

type Summary = {
  total_prokers: number;
  awaiting_admin_review: number;
  awaiting_decision: number;
  changes_requested: number;
  incomplete_checklists: number;
  checklists_not_initialized: number;
  overdue_checklist_items: number;
};
type QueueItem = {
  id: string;
  code: string;
  title: string;
  division_name: string | null;
  workflow_status: string;
  starts_on: string | null;
  ends_on: string | null;
  required_total: number;
  required_accepted: number;
  required_complete: boolean;
  overdue_checklist_items: number;
  next_checklist_due_on: string | null;
  updated_at: string;
};
type Overview = {
  summary: Summary;
  items: QueueItem[];
  pagination: { page: number; page_size: number; returned: number; offset: number; total: number; total_pages: number };
  queue: string;
};

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const queueLabels: Record<string, string> = {
  all: "Semua Proker",
  admin_review: "Menunggu pemeriksaan Sekretariat",
  decision: "Menunggu keputusan",
  changes_requested: "Perlu perbaikan",
  incomplete: "Checklist belum lengkap",
  not_initialized: "Belum memiliki checklist wajib",
  overdue: "Checklist melewati tenggat",
};
const workflowLabels: Record<string, string> = {
  draft: "Draft",
  submitted: "Menunggu pemeriksaan",
  admin_reviewed: "Menunggu keputusan",
  changes_requested: "Perlu perbaikan",
  approved: "Disetujui",
  rejected: "Ditolak",
  cancelled: "Dibatalkan",
};

async function loadOverview(queue: string, page: number): Promise<Overview> {
  const params = new URLSearchParams({ queue, page: String(page), page_size: "25" });
  const response = await fetch(`${API_BASE}/api/v1/operations/secretariat/overview?${params}`, {
    credentials: "include",
    cache: "no-store",
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun belum memiliki izin membaca checklist administrasi pada periode aktif.");
    throw new Error(`Dashboard Sekretariat gagal dimuat (HTTP ${response.status}).`);
  }
  return (await response.json()) as Overview;
}

function Metric({ label, value }: { label: string; value: number }) {
  return <article className="member-detail-section"><p>{label}</p><strong style={{ fontSize: "1.65rem" }}>{value.toLocaleString("id-ID")}</strong></article>;
}

export default function SecretariatDashboardPage() {
  const [queue, setQueue] = useState("all");
  const [page, setPage] = useState(1);
  const [data, setData] = useState<Overview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setData(await loadOverview(queue, page));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Dashboard gagal dimuat.");
    } finally {
      setLoading(false);
    }
  }, [queue, page]);

  useEffect(() => { void refresh(); }, [refresh]);

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1100px" }}>
        <header className="auth-header">
          <a className="auth-brand" href="/">OWEB</a>
          <a className="directory-back-link" href="/">← Beranda</a>
          <p className="auth-eyebrow">Operasional · Administrasi</p>
          <h1>Dashboard Sekretariat</h1>
          <p>Ringkasan antrean administrasi dan kelengkapan Proker pada periode aktif.</p>
          <nav className="directory-pagination" aria-label="Navigasi operasional">
            <a href="/operations/prokers">Daftar Proker</a>
            <a href="/operations/secretariat/registers">Register Surat & Dokumen</a>
          </nav>
        </header>

        {error && <p role="alert" className="auth-error">{error}</p>}
        {data && (
          <section aria-label="Ringkasan periode" style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: "12px" }}>
            <Metric label="Total Proker" value={data.summary.total_prokers} />
            <Metric label="Menunggu pemeriksaan" value={data.summary.awaiting_admin_review} />
            <Metric label="Menunggu keputusan" value={data.summary.awaiting_decision} />
            <Metric label="Perlu perbaikan" value={data.summary.changes_requested} />
            <Metric label="Checklist belum lengkap" value={data.summary.incomplete_checklists} />
            <Metric label="Belum memiliki checklist wajib" value={data.summary.checklists_not_initialized} />
            <Metric label="Item checklist wajib terlambat" value={data.summary.overdue_checklist_items} />
          </section>
        )}

        <section className="member-detail-section" aria-labelledby="secretariat-queue-title">
          <div className="directory-pagination">
            <h2 id="secretariat-queue-title">Antrean administrasi</h2>
            <label htmlFor="secretariat-queue-filter">Tampilkan</label>
            <select id="secretariat-queue-filter" value={queue} onChange={(event) => { setQueue(event.target.value); setPage(1); }}>
              {Object.entries(queueLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
            <button type="button" onClick={() => void refresh()} disabled={loading}>Muat ulang</button>
          </div>

          {loading && <p role="status">Memuat antrean…</p>}
          {!loading && data && data.items.length === 0 && <p>Tidak ada Proker pada antrean ini.</p>}
          {!loading && data && data.items.length > 0 && (
            <div style={{ overflowX: "auto" }}>
              <table>
                <thead><tr><th>Proker</th><th>Divisi</th><th>Status</th><th>Checklist wajib</th><th>Terlambat</th><th>Tenggat berikutnya</th></tr></thead>
                <tbody>
                  {data.items.map((item) => (
                    <tr key={item.id}>
                      <td><strong>{item.code}</strong><br />{item.title}</td>
                      <td>{item.division_name ?? "Umum"}</td>
                      <td>{workflowLabels[item.workflow_status] ?? item.workflow_status}</td>
                      <td>{item.required_accepted}/{item.required_total} diterima</td>
                      <td>{item.overdue_checklist_items}</td>
                      <td>{item.next_checklist_due_on ? new Date(`${item.next_checklist_due_on}T00:00:00`).toLocaleDateString("id-ID") : "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {data && (
            <div className="directory-pagination">
              <span>Halaman {data.pagination.page} dari {Math.max(data.pagination.total_pages, 1)} · {data.pagination.total} Proker</span>
              <button type="button" onClick={() => setPage((value) => Math.max(1, value - 1))} disabled={loading || page <= 1}>Sebelumnya</button>
              <button type="button" onClick={() => setPage((value) => value + 1)} disabled={loading || page >= data.pagination.total_pages}>Berikutnya</button>
            </div>
          )}
        </section>
        <p className="placement-footnote">Dashboard ini hanya membaca data Proker dan checklist yang sudah ada. Ringkasan kelengkapan tidak mengubah status persetujuan Proker dan tidak memberikan kewenangan tindakan administratif.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
