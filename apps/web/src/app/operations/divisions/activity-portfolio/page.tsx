"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

type Division = { id: string; code: string; name: string };
type Proker = { id: string; division_id: string | null; code: string; title: string };
type Activity = { id: string; title: string; concept: string; starts_at: string | null; ends_at: string | null; venue: string; status: string; readiness_percent: number };
type Task = { id: string; title: string; description: string; priority: string; status: string; progress_percent: number; due_at: string | null };
type Milestone = { id: string; title: string; description: string; starts_on: string | null; due_on: string | null; status: string; sort_order: number };
type PortfolioKind = "activities" | "tasks" | "milestones";
type PortfolioRow = { id: string; kind: PortfolioKind; title: string; context: string; status: string; progress: number; starts_at: string | null; ends_at: string | null; location: string; priority: string; division_code: string; division_name: string; proker_code: string; proker_title: string };
type List<T> = { items: T[] };
class ApiError extends Error { constructor(readonly status: number, message: string) { super(message); } }
const API = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function getList<T>(path: string): Promise<T[]> {
  const response = await fetch(API + path, { credentials: "include", cache: "no-store", headers: { Accept: "application/json" } });
  if (!response.ok) {
    const message = response.status === 401 ? "Sesi login berakhir. Silakan masuk kembali." :
      response.status === 403 ? "Akses ke sumber proyek ini tidak diberikan." :
      "Permintaan gagal (HTTP " + response.status + ").";
    throw new ApiError(response.status, message);
  }
  const result = await response.json() as List<T>;
  return Array.isArray(result.items) ? result.items : [];
}

async function inBatches<T, R>(items: T[], size: number, mapper: (item: T) => Promise<R>): Promise<R[]> {
  const results: R[] = [];
  for (let index = 0; index < items.length; index += size) {
    results.push(...await Promise.all(items.slice(index, index + size).map(mapper)));
  }
  return results;
}
function csvCell(value: unknown): string {
  let text = String(value ?? "");
  if (/^[\s]*[=+@-]/.test(text) || /^[\t\r]/.test(text)) text = "'" + text;
  return '"' + text.replace(/"/g, '""') + '"';
}
function dateLabel(value: string | null): string { return value ? new Date(value).toLocaleString("id-ID") : "Belum dijadwalkan"; }
function kindLabel(kind: PortfolioKind): string { return kind === "activities" ? "Kegiatan" : kind === "tasks" ? "Tugas" : "Milestone"; }
function statusLabel(value: string): string {
  const labels: Record<string, string> = { planned: "Direncanakan", preparing: "Persiapan", ready: "Siap", running: "Berjalan", completed: "Selesai", cancelled: "Dibatalkan", todo: "Belum dimulai", in_progress: "Berjalan", blocked: "Terhambat", done: "Selesai", pending: "Menunggu" };
  return labels[value] ?? value.replaceAll("_", " ");
}
const STATUS_OPTIONS: Record<PortfolioKind, { value: string; label: string }[]> = {
  activities: [{ value: "planned", label: "Direncanakan" }, { value: "preparing", label: "Persiapan" }, { value: "ready", label: "Siap" }, { value: "running", label: "Berjalan" }, { value: "completed", label: "Selesai" }, { value: "cancelled", label: "Dibatalkan" }],
  tasks: [{ value: "todo", label: "Belum dimulai" }, { value: "in_progress", label: "Berjalan" }, { value: "blocked", label: "Terhambat" }, { value: "done", label: "Selesai" }, { value: "cancelled", label: "Dibatalkan" }],
  milestones: [{ value: "pending", label: "Menunggu" }, { value: "in_progress", label: "Berjalan" }, { value: "done", label: "Selesai" }, { value: "cancelled", label: "Dibatalkan" }],
};

export default function DivisionActivityPortfolioPage() {
  const [rows, setRows] = useState<PortfolioRow[]>([]);
  const [divisions, setDivisions] = useState<Division[]>([]);
  const [kind, setKind] = useState<PortfolioKind>("activities");
  const [divisionFilter, setDivisionFilter] = useState("all");
  const [statusFilter, setStatusFilter] = useState("all");
  const [query, setQuery] = useState("");
  const [fromDate, setFromDate] = useState("");
  const [toDate, setToDate] = useState("");
  const [sort, setSort] = useState("date");
  const [deniedSources, setDeniedSources] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);

  const load = useCallback(async () => {
    setLoading(true); setError("");
    try {
      const [nextDivisions, prokers] = await Promise.all([
        getList<Division>("/api/v1/operations/divisions"),
        getList<Proker>("/api/v1/operations/prokers"),
      ]);
      const divisionByID = new Map(nextDivisions.map((item) => [item.id, item]));
      const scopedProkers = prokers.filter((item) => item.division_id && divisionByID.has(item.division_id));
      let denied = 0;
      const grouped = await inBatches(scopedProkers, 3, async (proker) => {
        const division = divisionByID.get(proker.division_id!)!;
        const base = { division_code: division.code, division_name: division.name, proker_code: proker.code, proker_title: proker.title };
        const readSource = async <T,>(path: string, convert: (items: T[]) => PortfolioRow[]): Promise<PortfolioRow[]> => {
          try { return convert(await getList<T>(path)); }
          catch (cause) { if (cause instanceof ApiError && cause.status === 403) { denied += 1; return []; } throw cause; }
        };
        const [activities, tasks, milestones] = await Promise.all([
          readSource<Activity>("/api/v1/operations/prokers/" + encodeURIComponent(proker.id) + "/activities", (items) => items.map((item) => ({ ...base, id: item.id, kind: "activities", title: item.title, context: item.concept, status: item.status, progress: item.readiness_percent, starts_at: item.starts_at, ends_at: item.ends_at, location: item.venue, priority: "" }))),
          readSource<Task>("/api/v1/operations/prokers/" + encodeURIComponent(proker.id) + "/tasks", (items) => items.map((item) => ({ ...base, id: item.id, kind: "tasks", title: item.title, context: item.description, status: item.status, progress: item.progress_percent, starts_at: item.due_at, ends_at: null, location: "", priority: item.priority }))),
          readSource<Milestone>("/api/v1/operations/prokers/" + encodeURIComponent(proker.id) + "/milestones", (items) => items.map((item) => ({ ...base, id: item.id, kind: "milestones", title: item.title, context: item.description, status: item.status, progress: item.status === "done" ? 100 : 0, starts_at: item.starts_on, ends_at: item.due_on, location: "", priority: "" }))),
        ]);
        return [...activities, ...tasks, ...milestones];
      });
      setDivisions(nextDivisions); setRows(grouped.flat()); setDeniedSources(denied);
    } catch (cause) {
      setRows([]); setDivisions([]);
      setError(cause instanceof Error ? cause.message : "Portofolio operasional gagal dimuat.");
    } finally { setLoading(false); }
  }, []);

  useEffect(() => { void load(); }, [load, refreshKey]);

  const kindRows = useMemo(() => rows.filter((item) => item.kind === kind), [rows, kind]);
  const visible = useMemo(() => {
    const q = query.trim().toLocaleLowerCase("id-ID");
    return kindRows.filter((item) => {
      if (divisionFilter !== "all" && item.division_code !== divisionFilter) return false;
      if (statusFilter !== "all" && item.status !== statusFilter) return false;
      const haystack = [item.title, item.context, item.location, item.proker_code, item.proker_title, item.division_name].join(" ").toLocaleLowerCase("id-ID");
      if (q && !haystack.includes(q)) return false;
      const date = item.starts_at ? item.starts_at.slice(0, 10) : "";
      if (fromDate && (!date || date < fromDate)) return false;
      if (toDate && (!date || date > toDate)) return false;
      return true;
    }).sort((a, b) => {
      if (sort === "progress") return b.progress - a.progress || a.title.localeCompare(b.title, "id");
      if (sort === "title") return a.title.localeCompare(b.title, "id");
      return (a.starts_at ?? "9999").localeCompare(b.starts_at ?? "9999") || a.title.localeCompare(b.title, "id");
    });
  }, [kindRows, divisionFilter, statusFilter, query, fromDate, toDate, sort]);

  const summary = useMemo(() => ({
    total: kindRows.length,
    completed: kindRows.filter((item) => item.status === "done" || item.status === "completed").length,
    scheduled: kindRows.filter((item) => item.starts_at !== null).length,
    average: kindRows.length ? Math.round(kindRows.reduce((sum, item) => sum + item.progress, 0) / kindRows.length) : 0,
  }), [kindRows]);

  function resetFilters() { setDivisionFilter("all"); setStatusFilter("all"); setQuery(""); setFromDate(""); setToDate(""); setSort("date"); }
  function exportCSV() {
    const data: unknown[][] = [
      ["Portofolio Operasional Divisi OWEB", kindLabel(kind)],
      ["Divisi", "Kode Proker", "Proker", "Jenis", "Item", "Status", "Progres (%)", "Tanggal", "Batas akhir", "Prioritas", "Lokasi"],
      ...visible.map((item) => [item.division_name, item.proker_code, item.proker_title, kindLabel(item.kind), item.title, statusLabel(item.status), item.progress, item.starts_at ?? "", item.ends_at ?? "", item.priority, item.location]),
    ];
    const csv = "\uFEFF" + data.map((row) => row.map(csvCell).join(",")).join("\r\n");
    const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
    const anchor = document.createElement("a"); anchor.href = url; anchor.download = "portofolio-operasional-divisi-" + kind + ".csv";
    document.body.appendChild(anchor); anchor.click(); anchor.remove(); URL.revokeObjectURL(url);
  }

  return <main className="auth-page directory-page"><section className="auth-card directory-card" style={{ maxWidth: "1240px" }}>
    <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/divisions">← Ruang kerja divisi</a>
    <p className="auth-eyebrow">M2.6 · Shared division portfolio</p><h1>Portofolio Operasional Divisi</h1>
    <p className="auth-description">Satu workspace baca-saja untuk kegiatan, tugas, dan milestone HUMAS, PSDM, MENFOKOM, KESBUD, dan BUMF. Semua data berasal dari Proker kanonis dan setiap sumber tetap diperiksa melalui izin project-scope masing-masing.</p>
    {loading && <p role="status">Memuat kegiatan, tugas, dan milestone dari Proker yang dapat diakses…</p>}
    {error && <p className="auth-error" role="alert">{error} {error.includes("Sesi login") && <a href="/login">Masuk kembali</a>}</p>}
    {!loading && !error && <>
      <section className="member-detail-section" aria-label="Ringkasan portofolio"><h2>Ringkasan {kindLabel(kind)}</h2><div className="directory-pagination">
        <label>Total item</label><strong>{summary.total}</strong><label>Selesai</label><strong>{summary.completed}</strong><label>Memiliki tanggal</label><strong>{summary.scheduled}</strong><label>Rata-rata progres</label><strong>{summary.average}%</strong>
      </div></section>
      <section className="member-detail-section" aria-label="Jenis data portofolio">
        <h2>Jenis data</h2><label htmlFor="portfolio-kind">Tampilkan</label>
        <select id="portfolio-kind" value={kind} onChange={(event) => { setKind(event.target.value as PortfolioKind); setStatusFilter("all"); }}>
          <option value="activities">Kegiatan</option><option value="tasks">Tugas</option><option value="milestones">Milestone</option>
        </select>
      </section>
      <section className="member-detail-section" aria-label="Filter portofolio operasional"><h2>Filter {kindLabel(kind).toLowerCase()}</h2>
        <label htmlFor="portfolio-division">Divisi</label><select id="portfolio-division" value={divisionFilter} onChange={(event) => setDivisionFilter(event.target.value)}>
          <option value="all">Semua divisi</option>{divisions.map((item) => <option key={item.id} value={item.code}>{item.code} · {item.name}</option>)}
        </select>
        <label htmlFor="portfolio-search">Cari</label><input id="portfolio-search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Nama, deskripsi, Proker, atau lokasi" />
        <label htmlFor="portfolio-status">Status</label><select id="portfolio-status" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}>
          <option value="all">Semua status</option>{STATUS_OPTIONS[kind].map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}
        </select>
        <label htmlFor="portfolio-from">Tanggal dari</label><input id="portfolio-from" type="date" value={fromDate} onChange={(event) => setFromDate(event.target.value)} />
        <label htmlFor="portfolio-to">Tanggal sampai</label><input id="portfolio-to" type="date" value={toDate} onChange={(event) => setToDate(event.target.value)} />
        <label htmlFor="portfolio-sort">Urutkan</label><select id="portfolio-sort" value={sort} onChange={(event) => setSort(event.target.value)}><option value="date">Tanggal</option><option value="progress">Progres tertinggi</option><option value="title">Nama A–Z</option></select>
        <button type="button" onClick={resetFilters}>Reset filter</button><button type="button" onClick={() => setRefreshKey((value) => value + 1)} disabled={loading}>Muat ulang</button><button type="button" onClick={exportCSV} disabled={visible.length === 0}>Ekspor CSV</button>
        <p role="status">{visible.length} dari {kindRows.length} item ditampilkan.</p>
      </section>
      {deniedSources > 0 && <p className="auth-note" role="status">{deniedSources} sumber proyek tidak dapat dibaca oleh akun ini. Sumber tersebut tidak diambil melalui jalur tanpa scope.</p>}
      <section className="member-detail-section" aria-label="Daftar portofolio"><h2>Daftar {kindLabel(kind)}</h2>
        {visible.length === 0 ? <p className="directory-empty">Tidak ada item yang cocok dengan filter atau tidak ada item yang dapat diakses.</p> :
          <div style={{ overflowX: "auto" }}><table><thead><tr><th>Divisi</th><th>Proker</th><th>Item</th><th>Status</th><th>Progres</th><th>Tanggal</th><th>Batas akhir</th><th>Prioritas</th><th>Lokasi</th></tr></thead><tbody>
            {visible.map((item) => <tr key={item.kind + ":" + item.id}><td>{item.division_code} · {item.division_name}</td><td>{item.proker_code}<br />{item.proker_title}</td><td><strong>{item.title}</strong>{item.context && <p>{item.context}</p>}</td><td>{statusLabel(item.status)}</td><td>{item.progress}%</td><td>{dateLabel(item.starts_at)}</td><td>{dateLabel(item.ends_at)}</td><td>{item.priority || "—"}</td><td>{item.location || "—"}</td></tr>)}
          </tbody></table></div>}
      </section>
    </>}
    <p className="placement-footnote">Workspace ini hanya membaca sumber Proker yang diizinkan. Tidak ada data coaching, absensi, kontak privat, publikasi otomatis, inventaris, reservasi, pendapatan, atau mutasi Cashbook. Setiap endpoint mempertahankan permission dan scope sumbernya.</p>
  </section><footer className="auth-footer">OWEB · Versi pengembangan</footer></main>;
}
