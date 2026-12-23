"use client";

import { useState } from "react";
import type { FormEvent } from "react";

type SearchResult = { member_id: string; full_name: string };
type SearchResponse = { items: SearchResult[] };

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function searchMembers(query: string): Promise<SearchResponse> {
  const response = await fetch(
    `${API_BASE}/api/v1/organization/division-placement/member-search?q=${encodeURIComponent(query)}`,
    { credentials: "include", headers: { "Content-Type": "application/json" } },
  );
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun ini tidak memiliki kewenangan untuk mengelola penempatan divisi.");
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `Pencarian gagal (HTTP ${response.status}).`);
  }
  return (await response.json()) as SearchResponse;
}

export default function DivisionPlacementSearchPage() {
  const [query, setQuery] = useState("");
  const [items, setItems] = useState<SearchResult[]>([]);
  const [searched, setSearched] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function handleSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = query.trim();
    if (value.length < 2) {
      setError("Masukkan minimal 2 karakter nama atau nomor anggota.");
      return;
    }
    setBusy(true);
    setError("");
    setSearched(false);
    try {
      const result = await searchMembers(value);
      setItems(result.items);
      setSearched(true);
    } catch (cause) {
      setItems([]);
      setError(cause instanceof Error ? cause.message : "Pencarian anggota gagal.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="auth-page placement-page">
      <section className="auth-card placement-card" aria-labelledby="placement-search-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Pengelolaan organisasi · Penempatan divisi</p>
        <h1 id="placement-search-title">Cari anggota</h1>
        <p className="auth-description">
          Cari anggota aktif berdasarkan nama atau nomor anggota. Pencarian ini hanya
          menampilkan maksimal 10 kecocokan dan tidak membuka direktori anggota umum.
        </p>

        <form className="auth-form placement-search-form" onSubmit={handleSearch}>
          <label htmlFor="placement-member-query">Nama atau nomor anggota</label>
          <input id="placement-member-query" type="search" value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Masukkan minimal 2 karakter" minLength={2} maxLength={80} required />
          <button type="submit" disabled={busy || query.trim().length < 2}>
            {busy ? "Mencari…" : "Cari anggota"}
          </button>
        </form>

        {error && <p className="auth-error" role="alert">{error}</p>}
        {searched && items.length === 0 && (
          <p className="directory-empty">Tidak ditemukan anggota aktif yang cocok.</p>
        )}
        {items.length > 0 && (
          <div className="directory-list">
            {items.map((member) => (
              <article className="directory-item" key={member.member_id}>
                <strong>{member.full_name}</strong>
                <a className="directory-action" href={`/organization/members/${encodeURIComponent(member.member_id)}/division-placement`}>
                  Lihat penempatan dan lanjutkan →
                </a>
              </article>
            ))}
          </div>
        )}
        <p className="placement-footnote">
          Pencarian ini merupakan akses terbatas khusus untuk pelaksanaan penempatan divisi.
          Tidak menampilkan nomor anggota, kontak pribadi, atau daftar seluruh anggota.
        </p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
