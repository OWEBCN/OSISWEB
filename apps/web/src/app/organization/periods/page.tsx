"use client";

import { useCallback, useEffect, useState } from "react";

type Period = {
  id: string;
  period_code: string;
  name: string;
  starts_on: string;
  ends_on?: string;
  status: string;
};
type PeriodList = { items: Period[] };

class ApiError extends Error {
  constructor(readonly status: number) { super("Permintaan gagal (HTTP " + status + ")."); }
}
const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(API_BASE + path, {
    ...init,
    credentials: "include",
    cache: "no-store",
    headers: { Accept: "application/json", ...(init?.body ? { "Content-Type": "application/json" } : {}), ...init?.headers },
  });
  if (!response.ok) throw new ApiError(response.status);
  return response.status === 204 ? undefined as T : await response.json() as T;
}
function message(error: unknown): string {
  if (!(error instanceof ApiError)) return "Koneksi bermasalah. Muat ulang halaman.";
  if (error.status === 401) return "Sesi login tidak tersedia atau telah berakhir.";
  if (error.status === 403) return "Hanya Ketua OSIS atau Pembina yang berwenang menutup periode ini.";
  if (error.status === 409) return "Periode tidak lagi aktif atau sudah ditutup. Muat ulang daftar.";
  return "Permintaan gagal (HTTP " + error.status + ").";
}

export default function OrganizationPeriodsPage() {
  const [periods, setPeriods] = useState<Period[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyID, setBusyID] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const result = await apiRequest<PeriodList>("/api/v1/organization/periods/closable");
      setPeriods(result.items);
    } catch (cause) {
      setError(message(cause));
      setPeriods([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  async function closePeriod(period: Period) {
    const confirmed = window.confirm(
      "Tutup periode " + period.period_code + " · " + period.name + "?\n\nPenutupan bersifat final, tidak dapat dibuka kembali, dan tidak menghapus pekerjaan atau riwayat yang masih tertunda."
    );
    if (!confirmed || busyID) return;
    setBusyID(period.id);
    setError("");
    setNotice("");
    try {
      const result = await apiRequest<{ closed_at: string }>(
        "/api/v1/organization/periods/" + encodeURIComponent(period.id) + "/close",
        { method: "POST" },
      );
      setNotice("Periode " + period.period_code + " berhasil ditutup pada " + new Date(result.closed_at).toLocaleString("id-ID") + ". Riwayat tetap tersimpan dan periode tidak dapat dibuka kembali.");
      await load();
    } catch (cause) {
      setError(message(cause));
    } finally {
      setBusyID("");
    }
  }

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "900px" }}>
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/organization/structure">← Struktur Organisasi</a>
        <p className="auth-eyebrow">Organisasi · Tata Kelola Periode</p>
        <h1>Penutupan Periode</h1>
        <p className="auth-description">Daftar hanya menampilkan periode aktif yang dapat ditutup oleh akun yang sedang masuk. Penutupan dilakukan oleh Ketua OSIS atau Pembina secara mandiri.</p>
        {error && <p className="auth-error" role="alert">{error} {error.includes("Sesi login") && <a href="/login">Masuk kembali</a>}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}
        <section className="member-detail-section" aria-label="Periode yang dapat ditutup">
          <div className="directory-pagination">
            <h2>Periode aktif</h2>
            <button type="button" onClick={() => void load()} disabled={loading || Boolean(busyID)}>{loading ? "Memuat…" : "Muat ulang"}</button>
          </div>
          {loading ? <p role="status">Memuat periode yang dapat ditutup…</p> : periods.length === 0 ? (
            <p className="directory-empty">Tidak ada periode aktif yang dapat ditutup oleh akun ini.</p>
          ) : periods.map((period) => (
            <article key={period.id} className="member-detail-section">
              <h3>{period.period_code} · {period.name}</h3>
              <p>Mulai: {period.starts_on}{period.ends_on ? " · Selesai: " + period.ends_on : ""}</p>
              <p>Status: {period.status}</p>
              <button type="button" onClick={() => void closePeriod(period)} disabled={Boolean(busyID)}>
                {busyID === period.id ? "Menutup periode…" : "Tutup periode secara permanen"}
              </button>
            </article>
          ))}
        </section>
        <p className="placement-footnote">Penutupan tidak menyelesaikan, membatalkan, menghapus, atau memindahkan pekerjaan yang masih tertunda. Data periode lama tetap terikat pada periodenya dan perubahan biasa setelah penutupan ditolak oleh API/database.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
