"use client";

import { useEffect, useState } from "react";
import { useParams } from "next/navigation";
import type { FormEvent } from "react";

type PlacementOptions = {
  member_id: string;
  full_name: string;
  appointments: Array<{ position: string; division_id: string | null; division: string | null }>;
  divisions: Array<{ id: string; name: string }>;
};

type MutationResult = { request_id: string; status: string };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...init?.headers,
    },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun ini tidak memiliki kewenangan untuk menjalankan perpindahan divisi.");
    if (response.status === 404) throw new Error("Anggota atau periode aktif tidak ditemukan.");
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `Permintaan gagal (HTTP ${response.status}).`);
  }
  return (await response.json()) as T;
}

export default function DivisionPlacementPage() {
  const params = useParams<{ memberID: string }>();
  const memberID = params.memberID;
  const [options, setOptions] = useState<PlacementOptions | null>(null);
  const [divisionID, setDivisionID] = useState("");
  const [reason, setReason] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState<MutationResult | null>(null);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    request<PlacementOptions>(`/api/v1/organization/members/${encodeURIComponent(memberID)}/division-placement`)
      .then((result) => {
        if (cancelled) return;
        setOptions(result);
        setDivisionID("");
      })
      .catch((cause) => {
        if (!cancelled) setError(cause instanceof Error ? cause.message : "Gagal memuat data perpindahan.");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => { cancelled = true; };
  }, [memberID]);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!options || !divisionID || !reason.trim() || !confirmed) return;
    setBusy(true);
    setError("");
    setSuccess(null);
    try {
      const result = await request<MutationResult>(
        `/api/v1/organization/members/${encodeURIComponent(memberID)}/change-requests/division-placement`,
        {
          method: "POST",
          body: JSON.stringify({ division_id: divisionID, reason: reason.trim() }),
        },
      );
      setSuccess(result);
      setConfirmed(false);
      setReason("");
      const refreshed = await request<PlacementOptions>(
        `/api/v1/organization/members/${encodeURIComponent(memberID)}/division-placement`,
      );
      setOptions(refreshed);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Perpindahan divisi gagal diproses.");
    } finally {
      setBusy(false);
    }
  }

  const firstDivisionID = options?.appointments[0]?.division_id ?? null;
  const allAppointmentsAlreadyInOneDivision = Boolean(firstDivisionID)
    && (options?.appointments.length ?? 0) > 0
    && options?.appointments.every((item) => item.division_id === firstDivisionID);
  const availableDivisions = options?.divisions.filter(
    (item) => !(allAppointmentsAlreadyInOneDivision && item.id === firstDivisionID),
  ) ?? [];

  return (
    <main className="auth-page placement-page">
      <section className="auth-card placement-card" aria-labelledby="placement-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Pengelolaan organisasi · Penempatan divisi</p>
        <h1 id="placement-title">Perpindahan divisi</h1>
        <p className="auth-description">
          Proses ini memindahkan seluruh penempatan aktif anggota pada periode berjalan.
          Jabatan tetap dipertahankan dan riwayat penempatan lama tidak dihapus.
        </p>

        {loading && <p className="placement-message" role="status">Memuat data anggota dan divisi…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {success && (
          <div className="placement-success" role="status">
            <strong>Perpindahan berhasil diterapkan.</strong>
            <span>Nomor catatan: {success.request_id}</span>
            <span>Status: {success.status}</span>
          </div>
        )}

        {!loading && options && (
          <>
            <section className="placement-member">
              <span className="placement-label">Anggota</span>
              <strong>{options.full_name}</strong>
              <span className="placement-label">Penempatan aktif saat ini</span>
              {options.appointments.length === 0 ? (
                <p className="placement-warning">Tidak ada penempatan aktif yang dapat dipindahkan.</p>
              ) : (
                <ul className="placement-appointments">
                  {options.appointments.map((item, index) => (
                    <li key={index}>
                      <strong>{item.position}</strong>
                      <span>{item.division ?? "Belum ditempatkan pada divisi"}</span>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <form className="auth-form placement-form" onSubmit={handleSubmit}>
              <label htmlFor="target-division">Divisi tujuan</label>
              <select id="target-division" value={divisionID}
                onChange={(event) => { setDivisionID(event.target.value); setConfirmed(false); }}
                required disabled={busy || options.appointments.length === 0}>
                <option value="">Pilih divisi tujuan</option>
                {availableDivisions.map((division) => (
                  <option key={division.id} value={division.id}>{division.name}</option>
                ))}
              </select>
              {availableDivisions.length === 0 && (
                <p className="placement-hint">Tidak ada divisi tujuan lain yang tersedia pada periode aktif.</p>
              )}

              <label htmlFor="placement-reason">Alasan perpindahan</label>
              <textarea id="placement-reason" rows={3} minLength={10} maxLength={1000}
                value={reason} onChange={(event) => setReason(event.target.value)}
                placeholder="Tuliskan alasan dan pertimbangan kebutuhan organisasi."
                required disabled={busy || options.appointments.length === 0} />

              <label className="placement-confirm">
                <input type="checkbox" checked={confirmed}
                  onChange={(event) => setConfirmed(event.target.checked)} disabled={busy} />
                <span>Saya memastikan keputusan ini telah dipertimbangkan oleh BPH/Kadiv dan memahami bahwa seluruh penempatan aktif anggota akan dipindahkan bersama.</span>
              </label>

              <button type="submit" disabled={busy || !divisionID || reason.trim().length < 10 || !confirmed || options.appointments.length === 0}>
                {busy ? "Memproses perpindahan…" : "Terapkan perpindahan divisi"}
              </button>
            </form>
          </>
        )}
        <p className="placement-footnote">
          Akses dibatasi kepada Ketua OSIS dan Sekretaris BPH yang memiliki kewenangan pada periode aktif.
          Perpindahan tidak memerlukan persetujuan Pembina.
        </p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
