"use client";

import { useEffect, useState } from "react";

type Period = { id: string; period_code: string; name: string; status: string };
type ListResponse<T> = { items: T[] };
const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function loadPeriods(): Promise<Period[]> {
  const response = await fetch(API_BASE + "/api/v1/operations/finance/periods?permission=finance.budget.read", { credentials: "include", cache: "no-store" });
  if (!response.ok) throw new Error(response.status === 401 ? "Silakan masuk kembali." : response.status === 403 ? "Tidak memiliki izin membaca periode Finance." : "Gagal memuat periode.");
  return ((await response.json()) as ListResponse<Period>).items;
}

export default function FinanceWorkspacePage() {
  const [periods, setPeriods] = useState<Period[]>([]);
  const [error, setError] = useState("");
  useEffect(() => { void loadPeriods().then(setPeriods).catch((e: unknown) => setError(e instanceof Error ? e.message : "Gagal memuat periode.")); }, []);
  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "960px" }}>
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/operations/prokers">← Operasional</a>
        <p className="auth-eyebrow">Operasional · Finance</p>
        <h1>Ruang Kerja Keuangan</h1>
        <p className="auth-description">Pilih modul keuangan sesuai kewenangan. Setiap modul memeriksa izin dan periode kembali di API.</p>
        {error && <p className="auth-error" role="alert">{error}</p>}
        <nav className="member-detail-section" aria-label="Modul Finance">
          <ul>
            <li><a href="/operations/budgets">Anggaran dan revisi →</a></li>
            <li><a href="/operations/fund-requests">Permintaan dana →</a></li>
            <li><a href="/operations/cashbook">Buku kas →</a></li>
            <li><a href="/operations/finance/reports">Laporan buku kas →</a></li>
            <li><a href="/operations/finance/report-workflow">Workflow laporan & persetujuan →</a></li>
            <li><a href="/operations/finance/budget-vs-actual">Budget vs Actual →</a></li>
          </ul>
        </nav>
        <section className="member-detail-section" aria-label="Periode tersedia">
          <h2>Periode yang dapat diakses</h2>
          {periods.length === 0 ? <p>Periode dibaca berdasarkan izin anggaran. Jika daftar kosong, minta administrator memeriksa assignment akses.</p> : (
            <ul>{periods.map((period) => <li key={period.id}>{period.period_code} · {period.name} ({period.status})</li>)}</ul>
          )}
        </section>
        <p className="placement-footnote">Nominal, cadence iuran, jatuh tempo, pengecualian, denda, dan katalog akun tidak ditentukan oleh halaman ini.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
