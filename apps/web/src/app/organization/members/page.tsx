"use client";

import { useEffect, useMemo, useState } from "react";

type Member = {
  member_id: string;
  member_number: string | null;
  full_name: string;
  member_status: string;
  membership_status: string;
  appointments: Array<{ position: string; division: string | null }>;
};

type MemberList = { items: Member[]; limit: number; offset: number; total: number };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function request<T>(path: string): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    credentials: "include",
    headers: { "Content-Type": "application/json" },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun ini tidak memiliki akses ke direktori anggota.");
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `Gagal memuat direktori (HTTP ${response.status}).`);
  }
  return (await response.json()) as T;
}

export default function MemberDirectoryPage() {
  const [items, setItems] = useState<Member[]>([]);
  const [offset, setOffset] = useState(0);
  const [total, setTotal] = useState(0);
  const [query, setQuery] = useState("");
  const [canExecutePlacement, setCanExecutePlacement] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    setCanExecutePlacement(false);
    request<{ can_execute: boolean }>("/api/v1/organization/division-placement/capability")
      .then((result) => { if (!cancelled) setCanExecutePlacement(result.can_execute); })
      .catch(() => { if (!cancelled) setCanExecutePlacement(false); });
    request<MemberList>(`/api/v1/organization/members?limit=50&offset=${offset}`)
      .then((result) => {
        if (cancelled) return;
        setItems(result.items);
        setTotal(result.total);
      })
      .catch((cause) => {
        if (!cancelled) setError(cause instanceof Error ? cause.message : "Gagal memuat direktori anggota.");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => { cancelled = true; };
  }, [offset]);

  const filteredItems = useMemo(() => {
    const normalized = query.trim().toLocaleLowerCase("id-ID");
    if (!normalized) return items;
    return items.filter((item) =>
      item.full_name.toLocaleLowerCase("id-ID").includes(normalized)
      || (item.member_number ?? "").toLocaleLowerCase("id-ID").includes(normalized),
    );
  }, [items, query]);

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" aria-labelledby="directory-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Organisasi · Keanggotaan</p>
        <h1 id="directory-title">Direktori anggota</h1>
        <a className="directory-back-link" href="/organization/structure">Lihat struktur organisasi →</a>
        <a className="directory-back-link" href="/organization/member-change-requests">Permintaan perubahan keanggotaan →</a>
        <p className="auth-description">
          Daftar anggota aktif pada periode organisasi yang sedang berjalan.
          Hasil pencarian hanya mencakup halaman yang sedang dimuat.
        </p>

        <label className="directory-search-label" htmlFor="member-search">Cari nama atau nomor anggota</label>
        <input id="member-search" className="directory-search" value={query}
          onChange={(event) => setQuery(event.target.value)} placeholder="Ketik nama atau nomor anggota…" />

        {loading && <p className="placement-message" role="status">Memuat anggota…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {!loading && !error && filteredItems.length === 0 && (
          <p className="directory-empty">{items.length === 0 ? "Belum ada anggota aktif pada periode ini." : "Tidak ada anggota yang cocok pada halaman ini."}</p>
        )}

        {!loading && !error && filteredItems.length > 0 && (
          <div className="directory-list">
            {filteredItems.map((member) => (
              <article className="directory-item" key={member.member_id}>
                <div className="directory-item-heading">
                  <div>
                    <a className="directory-member-link" href={`/organization/members/${encodeURIComponent(member.member_id)}`}>{member.full_name}</a>
                    <span>{member.member_number ? `No. anggota: ${member.member_number}` : "Nomor anggota belum tersedia"}</span>
                  </div>
                  <span className="directory-status">{member.membership_status}</span>
                </div>
                {member.appointments.length > 0 ? (
                  <ul className="directory-appointments">
                    {member.appointments.map((appointment, index) => (
                      <li key={index}>{appointment.position} · {appointment.division ?? "Tanpa divisi"}</li>
                    ))}
                  </ul>
                ) : <p className="directory-no-appointment">Belum memiliki penempatan aktif.</p>}
                {canExecutePlacement && (
                  <a className="directory-action" href={`/organization/members/${encodeURIComponent(member.member_id)}/division-placement`}>
                    Buka penempatan divisi →
                  </a>
                )}
              </article>
            ))}
          </div>
        )}

        <div className="directory-pagination">
          <button type="button" onClick={() => setOffset(Math.max(0, offset - 50))}
            disabled={loading || offset === 0}>Sebelumnya</button>
          <span>{total === 0 ? "0 anggota" : `${offset + 1}–${Math.min(offset + 50, total)} dari ${total} anggota`}</span>
          <button type="button" onClick={() => setOffset(offset + 50)}
            disabled={loading || offset + 50 >= total}>Berikutnya</button>
        </div>
        <p className="placement-footnote">
          Akses direktori mengikuti izin `member.read`. Tautan penempatan divisi tetap diperiksa ulang oleh server
          dan hanya dapat digunakan oleh Ketua OSIS atau Sekretaris BPH dengan kewenangan aktif.
        </p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
