"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

type Proker = { id: string; code: string; title: string };
type Activity = { id: string; title: string; starts_at: string | null; ends_at: string | null; status: string };
type Milestone = { id: string; title: string; starts_on: string | null; due_on: string | null; status: string };
type Task = { id: string; title: string; due_at: string | null; status: string };
type ListResponse<T> = { items: T[] };
type EntryKind = "activity" | "milestone" | "task";
type CalendarEntry = {
  id: string;
  kind: EntryKind;
  title: string;
  prokerCode: string;
  prokerTitle: string;
  startsAt: string;
  endsAt: string | null;
  status: string;
};

class ApiError extends Error {
  constructor(readonly status: number) {
    super(`Permintaan gagal (HTTP ${status}).`);
  }
}

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const kindLabels: Record<EntryKind, string> = {
  activity: "Kegiatan",
  milestone: "Milestone",
  task: "Tugas",
};

async function apiGet<T>(path: string): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    credentials: "include",
    cache: "no-store",
    headers: { Accept: "application/json" },
  });
  if (!response.ok) throw new ApiError(response.status);
  return (await response.json()) as T;
}

function parseDate(value: string): number {
  return Date.parse(/^\d{4}-\d{2}-\d{2}$/.test(value) ? `${value}T00:00:00` : value);
}

function formatDate(value: string): string {
  const date = new Date(/^\d{4}-\d{2}-\d{2}$/.test(value) ? `${value}T00:00:00` : value);
  if (!Number.isFinite(date.getTime())) return value;
  const hasTime = !/^\d{4}-\d{2}-\d{2}$/.test(value);
  return new Intl.DateTimeFormat("id-ID", hasTime
    ? { dateStyle: "medium", timeStyle: "short" }
    : { dateStyle: "medium" }).format(date);
}

function isDateOnly(value: string): boolean { return /^\d{4}-\d{2}-\d{2}$/.test(value); }

function localDateKey(value: string): string {
  if (isDateOnly(value)) return value;
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  return [date.getFullYear(), String(date.getMonth() + 1).padStart(2, "0"), String(date.getDate()).padStart(2, "0")].join("-");
}

function icsDate(value: string): string {
  if (isDateOnly(value)) return "VALUE=DATE:" + value.replace(/-/g, "");
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  return date.toISOString().replace(/[-:]/g, "").replace(/\.\d{3}Z$/, "Z");
}

function nextICSDate(value: string): string {
  const date = new Date(value + "T00:00:00Z");
  date.setUTCDate(date.getUTCDate() + 1);
  return date.toISOString().slice(0, 10).replace(/-/g, "");
}

function escapeICS(value: string): string {
  return value.replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/g, "").replace(/\\/g, "\\\\").replace(/\r?\n/g, "\\n").replace(/,/g, "\\,").replace(/;/g, "\\;");
}

function foldICSLine(line: string): string {
  const encoder = new TextEncoder();
  const chunks: string[] = [];
  let current = "";
  let bytes = 0;
  for (const character of line) {
    const size = encoder.encode(character).length;
    if (bytes + size > 75) {
      chunks.push(current);
      current = " " + character;
      bytes = 1 + size;
    } else {
      current += character;
      bytes += size;
    }
  }
  chunks.push(current);
  return chunks.join("\r\n");
}

function buildICS(entries: CalendarEntry[]): string {
  const stamp = new Date().toISOString().replace(/[-:]/g, "").replace(/\.\d{3}Z$/, "Z");
  const events = entries.map((entry) => {
    const start = icsDate(entry.startsAt);
    if (!start) return "";
    const lines = [
      "BEGIN:VEVENT",
      "UID:" + escapeICS(entry.id) + "@oweb",
      "DTSTAMP:" + stamp,
      "DTSTART" + (start.startsWith("VALUE=DATE:") ? ";" + start : ":" + start),
      "SUMMARY:" + escapeICS(entry.title),
      "DESCRIPTION:" + escapeICS(entry.prokerCode + " · " + entry.prokerTitle + " · " + entry.status),
      "CATEGORIES:" + kindLabels[entry.kind],
    ];
    if (entry.endsAt && entry.endsAt !== entry.startsAt) {
      const end = isDateOnly(entry.endsAt) ? "VALUE=DATE:" + nextICSDate(entry.endsAt) : icsDate(entry.endsAt);
      if (end) lines.push("DTEND" + (end.startsWith("VALUE=DATE:") ? ";" + end : ":" + end));
    } else if (isDateOnly(entry.startsAt) && entry.kind !== "task") {
      lines.push("DTEND;VALUE=DATE:" + nextICSDate(entry.startsAt));
    }
    lines.push("END:VEVENT");
    return lines.join("\r\n");
  }).filter(Boolean);
  return ["BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//OWEB//Operations Calendar//ID", "CALSCALE:GREGORIAN", "METHOD:PUBLISH", "X-WR-CALNAME:OWEB Proker", ...events, "END:VCALENDAR", ""].flatMap((line) => line.split("\r\n")).map(foldICSLine).join("\r\n");
}

function sourcePath(prokerID: string, source: "activities" | "milestones" | "tasks") {
  return `/api/v1/operations/prokers/${encodeURIComponent(prokerID)}/${source}`;
}

export default function OperationsCalendarPage() {
  const [entries, setEntries] = useState<CalendarEntry[]>([]);
  const [kind, setKind] = useState<"all" | EntryKind>("all");
  const [query, setQuery] = useState("");
  const [fromDate, setFromDate] = useState("");
  const [toDate, setToDate] = useState("");
  const [prokerFilter, setProkerFilter] = useState("all");
  const [statusFilter, setStatusFilter] = useState("all");
  const [sortOrder, setSortOrder] = useState<"date_asc" | "date_desc" | "title" | "proker">("date_asc");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [warning, setWarning] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    setError("");
    setWarning("");
    try {
      const prokerResponse = await apiGet<ListResponse<Proker>>("/api/v1/operations/prokers");
      const result: CalendarEntry[] = [];
      let hadSourceFailure = false;

      const readSource = async <T,>(path: string): Promise<T[]> => {
        try {
          const response = await apiGet<ListResponse<T>>(path);
          return response.items;
        } catch (cause) {
          if (cause instanceof ApiError && cause.status === 403) return [];
          if (cause instanceof ApiError && cause.status === 401) throw cause;
          hadSourceFailure = true;
          return [];
        }
      };

      // Keep fan-out bounded: every source request still passes through its
      // existing project-scoped permission gate on the API.
      const batchSize = 4;
      for (let offset = 0; offset < prokerResponse.items.length; offset += batchSize) {
        const batch = prokerResponse.items.slice(offset, offset + batchSize);
        const batchEntries = await Promise.all(batch.map(async (proker) => {
          const [activities, milestones, tasks] = await Promise.all([
            readSource<Activity>(sourcePath(proker.id, "activities")),
            readSource<Milestone>(sourcePath(proker.id, "milestones")),
            readSource<Task>(sourcePath(proker.id, "tasks")),
          ]);
          const items: CalendarEntry[] = [];

          for (const activity of activities) {
            const startsAt = activity.starts_at ?? activity.ends_at;
            if (!startsAt) continue;
            items.push({
              id: `activity:${activity.id}`, kind: "activity", title: activity.title,
              prokerCode: proker.code, prokerTitle: proker.title,
              startsAt, endsAt: activity.ends_at, status: activity.status,
            });
          }
          for (const milestone of milestones) {
            const startsAt = milestone.starts_on ?? milestone.due_on;
            if (!startsAt) continue;
            items.push({
              id: `milestone:${milestone.id}`, kind: "milestone", title: milestone.title,
              prokerCode: proker.code, prokerTitle: proker.title,
              startsAt, endsAt: milestone.due_on, status: milestone.status,
            });
          }
          for (const task of tasks) {
            if (!task.due_at) continue;
            items.push({
              id: `task:${task.id}`, kind: "task", title: task.title,
              prokerCode: proker.code, prokerTitle: proker.title,
              startsAt: task.due_at, endsAt: null, status: task.status,
            });
          }
          return items;
        }));
        result.push(...batchEntries.flat());
      }

      result.sort((left, right) => parseDate(left.startsAt) - parseDate(right.startsAt));
      setEntries(result);
      if (hadSourceFailure) {
        setWarning("Sebagian sumber jadwal gagal dimuat. Data dari sumber lain yang berhasil diakses tetap ditampilkan.");
      }
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 401) {
        setError("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
      } else if (cause instanceof ApiError && cause.status === 403) {
        setError("Akun ini belum memiliki izin membaca daftar Proker pada periode aktif.");
      } else {
        setError("Jadwal gagal dimuat. Periksa koneksi lalu coba muat ulang.");
      }
      setEntries([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void refresh(); }, [refresh]);

  const prokerOptions = useMemo(() => Array.from(new Map(entries.map((entry) => [entry.prokerCode, entry.prokerTitle])).entries()).sort(([a], [b]) => a.localeCompare(b, "id")), [entries]);
  const statusOptions = useMemo(() => Array.from(new Set(entries.map((entry) => entry.status))).sort((a, b) => a.localeCompare(b, "id")), [entries]);
  const visibleEntries = useMemo(() => {
    const normalized = query.trim().toLocaleLowerCase("id-ID");
    const filtered = entries.filter((entry) => {
      if (kind !== "all" && entry.kind !== kind) return false;
      if (prokerFilter !== "all" && entry.prokerCode !== prokerFilter) return false;
      if (statusFilter !== "all" && entry.status !== statusFilter) return false;
      const entryDate = parseDate(entry.startsAt);
      const entryDay = localDateKey(entry.startsAt);
      if (!Number.isFinite(entryDate) || !entryDay) return false;
      if (fromDate && entryDay < fromDate) return false;
      if (toDate && entryDay > toDate) return false;
      if (!normalized) return true;
      return [entry.title, entry.prokerCode, entry.prokerTitle, entry.status]
        .some((value) => value.toLocaleLowerCase("id-ID").includes(normalized));
    });
    return filtered.sort((a, b) => {
      if (sortOrder === "title") return a.title.localeCompare(b.title, "id") || a.id.localeCompare(b.id);
      if (sortOrder === "proker") return a.prokerCode.localeCompare(b.prokerCode, "id") || parseDate(a.startsAt) - parseDate(b.startsAt) || a.id.localeCompare(b.id);
      const dateOrder = parseDate(a.startsAt) - parseDate(b.startsAt);
      return (sortOrder === "date_desc" ? -dateOrder : dateOrder) || a.id.localeCompare(b.id);
    });
  }, [entries, kind, query, fromDate, toDate, prokerFilter, statusFilter, sortOrder]);
  const kindCounts = useMemo(() => ({
    activity: entries.filter((entry) => entry.kind === "activity").length,
    milestone: entries.filter((entry) => entry.kind === "milestone").length,
    task: entries.filter((entry) => entry.kind === "task").length,
  }), [entries]);
  const resetFilters = () => { setKind("all"); setQuery(""); setFromDate(""); setToDate(""); setProkerFilter("all"); setStatusFilter("all"); setSortOrder("date_asc"); };

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1100px" }}>
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/operations/prokers">← Daftar Proker</a>
        <p className="auth-eyebrow">Operasional · Jadwal</p>
        <h1>Jadwal & tenggat Proker</h1>
        <p className="auth-description">
          Tampilan baca-saja dari kegiatan, milestone, dan tenggat tugas yang dapat dibaca akun ini.
          Waktu ditampilkan mengikuti zona waktu perangkat.
        </p>

        <section className="member-detail-section" aria-label="Filter jadwal">
          <div className="directory-pagination">
            <label htmlFor="calendar-kind">Jenis</label>
            <select id="calendar-kind" value={kind} onChange={(event) => setKind(event.target.value as "all" | EntryKind)}>
              <option value="all">Semua</option>
              <option value="activity">Kegiatan</option>
              <option value="milestone">Milestone</option>
              <option value="task">Tugas</option>
            </select>
            <label htmlFor="calendar-search">Cari</label>
            <input id="calendar-search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Judul, kode, status, atau Proker" />
            <label htmlFor="calendar-proker">Proker</label>
            <select id="calendar-proker" value={prokerFilter} onChange={(event) => setProkerFilter(event.target.value)}><option value="all">Semua Proker</option>{prokerOptions.map(([code, title]) => <option key={code} value={code}>{code} · {title}</option>)}</select>
            <label htmlFor="calendar-status">Status</label>
            <select id="calendar-status" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}><option value="all">Semua status</option>{statusOptions.map((status) => <option key={status} value={status}>{status}</option>)}</select>
            <label htmlFor="calendar-sort">Urutkan</label>
            <select id="calendar-sort" value={sortOrder} onChange={(event) => setSortOrder(event.target.value as typeof sortOrder)}><option value="date_asc">Tanggal terdekat</option><option value="date_desc">Tanggal terjauh</option><option value="title">Judul A–Z</option><option value="proker">Kode Proker</option></select>
            <label htmlFor="calendar-from">Dari</label>
            <input id="calendar-from" type="date" max={toDate || undefined} value={fromDate} onChange={(event) => setFromDate(event.target.value)} />
            <label htmlFor="calendar-to">Sampai</label>
            <input id="calendar-to" type="date" min={fromDate || undefined} value={toDate} onChange={(event) => setToDate(event.target.value)} />
            <button type="button" onClick={resetFilters}>Reset filter</button>
            <button type="button" onClick={() => void refresh()} disabled={loading}>Muat ulang</button>
            <button type="button" disabled={visibleEntries.length === 0} onClick={() => {
              const blob = new Blob([buildICS(visibleEntries)], { type: "text/calendar;charset=utf-8" });
              const url = URL.createObjectURL(blob);
              const anchor = document.createElement("a");
              anchor.href = url; anchor.download = "oweb-proker.ics"; anchor.click();
              window.setTimeout(() => URL.revokeObjectURL(url), 1000);
            }}>Ekspor kalender (.ics)</button>
          </div>
        </section>

        {loading && <p role="status">Memuat jadwal dari sumber Proker yang dapat diakses…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {warning && <p className="auth-warning" role="status">{warning}</p>}

        {!loading && !error && (
          <section className="member-detail-section" aria-label="Daftar jadwal Proker">
            <p role="status">{visibleEntries.length} dari {entries.length} item jadwal · {kindCounts.activity} kegiatan · {kindCounts.milestone} milestone · {kindCounts.task} tugas</p>
            {visibleEntries.length === 0 ? (
              <p className="directory-empty">Tidak ada kegiatan atau tenggat yang cocok dengan filter ini.</p>
            ) : (
              <div style={{ overflowX: "auto" }}>
                <table>
                  <thead>
                    <tr><th>Waktu</th><th>Jenis</th><th>Agenda</th><th>Proker</th><th>Status</th></tr>
                  </thead>
                  <tbody>
                    {visibleEntries.map((entry) => (
                      <tr key={entry.id}>
                        <td>
                          {formatDate(entry.startsAt)}
                          {entry.endsAt && entry.endsAt !== entry.startsAt && <><br />s.d. {formatDate(entry.endsAt)}</>}
                        </td>
                        <td>{kindLabels[entry.kind]}</td>
                        <td>{entry.title}</td>
                        <td><strong>{entry.prokerCode}</strong><br />{entry.prokerTitle}</td>
                        <td>{entry.status}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        )}

        <p className="placement-footnote">
          Setiap daftar sumber diminta melalui endpoint Proker yang sudah memiliki pemeriksaan izin dan lingkup.
          Sumber yang tidak diizinkan tidak ditampilkan. Halaman ini tidak mengubah data, menambah izin,
          menggabungkan periode, atau menampilkan deskripsi tugas, kebutuhan, dan informasi privat lainnya.
        </p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
