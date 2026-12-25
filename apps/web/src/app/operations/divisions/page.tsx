"use client";

import { useEffect, useMemo, useState } from "react";

type Division = { id: string; code: string; name: string };
type Proker = { id: string; division_id: string | null; code: string; title: string; status: string; workflow_status: string; progress_percent: number; starts_on: string | null; ends_on: string | null };
type ListResponse<T> = { items: T[] };
const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const FINAL_STATES = ["completed", "cancelled", "archived"];

async function readList<T>(path: string): Promise<T[]> {
  const response = await fetch(API_BASE + path, { credentials: "include", cache: "no-store", headers: { Accept: "application/json" } });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun belum memiliki izin membaca data divisi dan Proker pada periode aktif.");
    throw new Error("Data divisi gagal dimuat (HTTP " + response.status + ").");
  }
  const result = await response.json() as ListResponse<T>;
  return Array.isArray(result.items) ? result.items : [];
}
function stateOf(item: Proker): string { return (item.workflow_status || item.status || "unknown").toLowerCase(); }
function progressOf(item: Proker): number { return Math.max(0, Math.min(100, Number(item.progress_percent) || 0)); }
function average(values: number[]): number { return values.length ? Math.round(values.reduce((sum, value) => sum + value, 0) / values.length) : 0; }
function stateLabel(state: string): string {
  const labels: Record<string, string> = { draft: "Draf", submitted: "Diajukan", in_review: "Ditinjau", approved: "Disetujui", active: "Berjalan", in_progress: "Berjalan", completed: "Selesai", cancelled: "Dibatalkan", archived: "Diarsipkan", rejected: "Ditolak", revision_required: "Perlu revisi" };
  return labels[state] ?? state.replaceAll("_", " ");
}

export default function DivisionWorkspacePage() {
  const [divisions, setDivisions] = useState<Division[]>([]);
  const [prokers, setProkers] = useState<Proker[]>([]);
  const [divisionQuery, setDivisionQuery] = useState("");
  const [prokerQuery, setProkerQuery] = useState("");
  const [divisionFilter, setDivisionFilter] = useState("all");
  const [statusFilter, setStatusFilter] = useState("all");
  const [sort, setSort] = useState("recent");
  const [fromDate, setFromDate] = useState("");
  const [toDate, setToDate] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let active = true;
    setLoading(true); setError("");
    Promise.all([readList<Division>("/api/v1/operations/divisions"), readList<Proker>("/api/v1/operations/prokers")])
      .then(([nextDivisions, nextProkers]) => { if (active) { setDivisions(nextDivisions); setProkers(nextProkers); } })
      .catch((cause: unknown) => { if (active) { setDivisions([]); setProkers([]); setError(cause instanceof Error ? cause.message : "Data divisi gagal dimuat."); } })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [refreshKey]);

  const visibleDivisions = useMemo(() => {
    const q = divisionQuery.trim().toLocaleLowerCase("id-ID");
    return divisions.filter((item) => !q || (item.code + " " + item.name).toLocaleLowerCase("id-ID").includes(q));
  }, [divisions, divisionQuery]);

  const visibleProkers = useMemo(() => {
    const q = prokerQuery.trim().toLocaleLowerCase("id-ID");
    const result = prokers.filter((item) => {
      const state = stateOf(item);
      if (divisionFilter !== "all" && item.division_id !== divisionFilter) return false;
      if (statusFilter === "active" && FINAL_STATES.includes(state)) return false;
      if (statusFilter !== "all" && statusFilter !== "active" && state !== statusFilter) return false;
      if (q && !(item.code + " " + item.title).toLocaleLowerCase("id-ID").includes(q)) return false;
      if (fromDate && item.starts_on && item.starts_on < fromDate) return false;
      if (toDate && item.starts_on && item.starts_on > toDate) return false;
      return true;
    });
    return result.sort((a, b) => {
      if (sort === "progress") return progressOf(b) - progressOf(a) || a.title.localeCompare(b.title, "id");
      if (sort === "title") return a.title.localeCompare(b.title, "id");
      return (b.starts_on ?? "").localeCompare(a.starts_on ?? "") || a.title.localeCompare(b.title, "id");
    });
  }, [prokers, prokerQuery, divisionFilter, statusFilter, sort, fromDate, toDate]);

  const summary = useMemo(() => ({
    divisions: divisions.length,
    prokers: prokers.length,
    active: prokers.filter((item) => !FINAL_STATES.includes(stateOf(item))).length,
    completed: prokers.filter((item) => stateOf(item) === "completed").length,
  }), [divisions, prokers]);

  function resetFilters() {
    setDivisionQuery(""); setProkerQuery(""); setDivisionFilter("all"); setStatusFilter("all"); setSort("recent"); setFromDate(""); setToDate("");
  }

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1180px" }}>
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/operations/prokers">← Daftar Proker</a>
        <p className="division-workspace-shortcuts"><a href="/operations/divisions/event-readiness">Buka kesiapan kegiatan →</a> · <a href="/operations/divisions/activity-portfolio">Buka portofolio operasional →</a></p>
        <p className="auth-eyebrow">Operasional · M2.6</p>
        <h1>Ruang kerja divisi</h1>
        <p className="auth-description">Ringkasan baca-saja divisi dan Proker dari sumber data operasional canonical. Akses mengikuti izin dan periode aktif akun.</p>
        <section className="member-detail-section" aria-label="Ringkasan operasional">
          <div className="directory-pagination">
            <label>Divisi terjangkau</label><strong>{summary.divisions}</strong>
            <label>Proker terjangkau</label><strong>{summary.prokers}</strong>
            <label>Proker berjalan</label><strong>{summary.active}</strong>
            <label>Proker selesai</label><strong>{summary.completed}</strong>
          </div>
        </section>
        <section className="member-detail-section" aria-label="Cari divisi">
          <label htmlFor="division-search">Cari divisi</label>
          <input id="division-search" value={divisionQuery} onChange={(event) => setDivisionQuery(event.target.value)} placeholder="Nama atau kode divisi" />
          <button type="button" onClick={() => setRefreshKey((value) => value + 1)} disabled={loading}>Muat ulang</button>
        </section>
        {loading && <p role="status">Memuat divisi dan Proker yang dapat diakses…</p>}
        {error && <p className="auth-error" role="alert">{error} {error.includes("Sesi login") && <a href="/login">Masuk kembali</a>}</p>}
        {!loading && !error && (
          <>
            <section className="member-detail-section" aria-label="Daftar ruang kerja divisi">
              <h2>Daftar ruang kerja divisi</h2>
              {visibleDivisions.length === 0 ? <p className="directory-empty">Tidak ada divisi yang cocok dengan pencarian.</p> :
                <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: "1rem" }}>
                  {visibleDivisions.map((division) => {
                    const items = prokers.filter((item) => item.division_id === division.id);
                    const progress = average(items.map(progressOf));
                    const active = items.filter((item) => !FINAL_STATES.includes(stateOf(item))).length;
                    const completed = items.filter((item) => stateOf(item) === "completed").length;
                    return <article key={division.id} className="member-detail-section">
                      <p className="auth-eyebrow">{division.code}</p><h3>{division.name}</h3>
                      <p>{items.length} Proker dalam cakupan baca akun ini</p>
                      <p>{active} berjalan · {completed} selesai</p>
                      <p>Rata-rata progres tercatat: {items.length ? progress + "%" : "—"}</p>
                      <div role="progressbar" aria-label={"Rata-rata progres " + division.name} aria-valuemin={0} aria-valuemax={100} aria-valuenow={progress} style={{ height: "8px", background: "var(--surface-muted, #e5e7eb)", borderRadius: "999px", overflow: "hidden" }}>
                        <div style={{ width: progress + "%", height: "100%", background: "var(--accent, #2563eb)" }} />
                      </div>
                      <button type="button" onClick={() => { setDivisionFilter(division.id); setStatusFilter("all"); }}>Lihat Proker divisi</button>
                    </article>;
                  })}
                </div>}
            </section>
            <section className="member-detail-section" aria-label="Daftar Proker lintas divisi">
              <h2>Daftar Proker lintas divisi</h2>
              <label htmlFor="proker-search">Cari Proker</label>
              <input id="proker-search" value={prokerQuery} onChange={(event) => setProkerQuery(event.target.value)} placeholder="Kode atau judul Proker" />
              <label htmlFor="proker-division-filter">Filter divisi</label>
              <select id="proker-division-filter" value={divisionFilter} onChange={(event) => setDivisionFilter(event.target.value)}>
                <option value="all">Semua divisi</option>{divisions.map((item) => <option key={item.id} value={item.id}>{item.code} · {item.name}</option>)}
              </select>
              <label htmlFor="proker-status-filter">Status Proker</label>
              <select id="proker-status-filter" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}>
                <option value="all">Semua status</option><option value="active">Belum final</option><option value="completed">Selesai</option><option value="cancelled">Dibatalkan</option><option value="archived">Diarsipkan</option>
              </select>
              <label htmlFor="proker-from-date">Mulai dari</label><input id="proker-from-date" type="date" value={fromDate} onChange={(event) => setFromDate(event.target.value)} />
              <label htmlFor="proker-to-date">Mulai sampai</label><input id="proker-to-date" type="date" value={toDate} onChange={(event) => setToDate(event.target.value)} />
              <label htmlFor="proker-sort">Urutkan</label>
              <select id="proker-sort" value={sort} onChange={(event) => setSort(event.target.value)}><option value="recent">Tanggal mulai terbaru</option><option value="progress">Progres tertinggi</option><option value="title">Judul A–Z</option></select>
              <button type="button" onClick={resetFilters}>Reset filter</button>
              <p role="status">{visibleProkers.length} dari {prokers.length} Proker ditampilkan.</p>
              {visibleProkers.length === 0 ? <p className="directory-empty">Tidak ada Proker yang cocok dengan filter.</p> :
                <div style={{ overflowX: "auto" }}><table><thead><tr><th>Kode</th><th>Proker</th><th>Divisi</th><th>Status</th><th>Progres</th><th>Mulai</th><th>Selesai</th><th>Aksi</th></tr></thead>
                  <tbody>{visibleProkers.map((item) => {
                    const division = divisions.find((value) => value.id === item.division_id);
                    return <tr key={item.id}><td>{item.code}</td><td>{item.title}</td><td>{division?.name ?? "Organisasi / belum ditautkan"}</td><td>{stateLabel(stateOf(item))}</td><td>{progressOf(item)}%</td><td>{item.starts_on ?? "—"}</td><td>{item.ends_on ?? "—"}</td><td><a href="/operations/prokers">Buka Proker</a></td></tr>;
                  })}</tbody>
                </table></div>}
            </section>
          </>
        )}
        <p className="placement-footnote">Halaman ini hanya membaca divisi dan Proker dari endpoint canonical. Tidak ada data anggota, kontak, coaching, inventaris, pendapatan, atau catatan privat yang ditambahkan. Tidak ada tindakan tulis atau perluasan izin.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
