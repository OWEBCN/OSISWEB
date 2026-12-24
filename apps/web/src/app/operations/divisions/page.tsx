"use client";

import { useEffect, useMemo, useState } from "react";

type Division = { id: string; code: string; name: string };
type Proker = { id: string; division_id: string | null; code: string; title: string; status: string; workflow_status: string; progress_percent: number; starts_on: string | null; ends_on: string | null };
type ListResponse<T> = { items: T[] };
const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function readList<T>(path: string): Promise<T[]> {
  const response = await fetch(`${API_BASE}${path}`, { credentials: "include", cache: "no-store", headers: { Accept: "application/json" } });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun belum memiliki izin membaca data divisi dan Proker pada periode aktif.");
    throw new Error(`Data divisi gagal dimuat (HTTP ${response.status}).`);
  }
  const result = await response.json() as ListResponse<T>;
  return Array.isArray(result.items) ? result.items : [];
}

function average(values: number[]): number { return values.length ? Math.round(values.reduce((sum, value) => sum + value, 0) / values.length) : 0; }

export default function DivisionWorkspacePage() {
  const [divisions, setDivisions] = useState<Division[]>([]);
  const [prokers, setProkers] = useState<Proker[]>([]);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let active = true;
    setLoading(true); setError("");
    Promise.all([
      readList<Division>("/api/v1/operations/divisions"),
      readList<Proker>("/api/v1/operations/prokers"),
    ]).then(([nextDivisions, nextProkers]) => {
      if (!active) return;
      setDivisions(nextDivisions); setProkers(nextProkers);
    }).catch((cause: unknown) => {
      if (!active) return;
      setDivisions([]); setProkers([]);
      setError(cause instanceof Error ? cause.message : "Data divisi gagal dimuat.");
    }).finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [refreshKey]);

  const visible = useMemo(() => {
    const normalized = query.trim().toLocaleLowerCase("id-ID");
    return divisions.filter((division) => !normalized || [division.code, division.name].some((value) => value.toLocaleLowerCase("id-ID").includes(normalized)));
  }, [divisions, query]);

  const summary = useMemo(() => ({
    divisions: divisions.length,
    prokers: prokers.length,
    active: prokers.filter((item) => !["completed", "cancelled", "archived"].includes((item.workflow_status || item.status).toLowerCase())).length,
  }), [divisions, prokers]);

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1100px" }}>
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/operations/prokers">← Daftar Proker</a>
        <p className="auth-eyebrow">Operasional · M2.6</p>
        <h1>Ruang kerja divisi</h1>
        <p className="auth-description">Ringkasan baca-saja divisi dan Proker dari sumber data operasional yang sudah ada. Akses setiap daftar tetap mengikuti izin dan periode aktif akun.</p>
        <section className="member-detail-section" aria-label="Ringkasan operasional">
          <div className="directory-pagination">
            <label>Divisi terjangkau</label><strong>{summary.divisions}</strong>
            <label>Proker terjangkau</label><strong>{summary.prokers}</strong>
            <label>Proker berjalan</label><strong>{summary.active}</strong>
          </div>
        </section>
        <section className="member-detail-section" aria-label="Cari divisi">
          <label htmlFor="division-search">Cari divisi</label>
          <input id="division-search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Nama atau kode divisi" />
          <button type="button" onClick={() => setRefreshKey((value) => value + 1)} disabled={loading}>Muat ulang</button>
        </section>
        {loading && <p role="status">Memuat divisi dan Proker yang dapat diakses…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {!loading && !error && (
          <section className="member-detail-section" aria-label="Daftar ruang kerja divisi">\n            <h2>Daftar ruang kerja divisi</h2>
            {visible.length === 0 ? <p className="directory-empty">Tidak ada divisi yang cocok dengan pencarian.</p> :
              <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: "1rem" }}>
                {visible.map((division) => {
                  const items = prokers.filter((item) => item.division_id === division.id);
                  const progress = average(items.map((item) => Math.max(0, Math.min(100, Number(item.progress_percent) || 0))));
                  return (
                    <article key={division.id} className="member-detail-section">
                      <p className="auth-eyebrow">{division.code}</p>
                      <h2>{division.name}</h2>
                      <p>{items.length} Proker dalam cakupan baca akun ini</p>
                      <p>Rata-rata progres tercatat: {items.length ? `${progress}%` : "—"}</p>
                      <a className="directory-back-link" href="/operations/prokers">Buka daftar Proker →</a>
                    </article>
                  );
                })}
              </div>}
          </section>
        )}
        <p className="placement-footnote">Halaman ini hanya merangkum daftar divisi dan Proker dari endpoint canonical. Tidak ada data anggota, kontak, coaching, inventaris, pendapatan, atau catatan privat divisi yang ditambahkan. Tidak ada tindakan tulis atau perluasan izin.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
