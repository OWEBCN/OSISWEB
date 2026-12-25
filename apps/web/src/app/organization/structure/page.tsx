"use client";

import { useEffect, useState } from "react";

type StructureItem = {
  id: string;
  code: string;
  name: string;
  description: string | null;
  status: "active" | "inactive";
  sort_order: number;
};

type Structure = {
  period_id: string;
  period_name: string;
  divisions: StructureItem[];
  positions: StructureItem[];
};

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function loadStructure(): Promise<Structure> {
  const response = await fetch(`${API_BASE}/api/v1/organization/structure`, {
    credentials: "include",
    headers: { "Content-Type": "application/json" },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun ini tidak memiliki akses untuk melihat struktur organisasi.");
    throw new Error(`Gagal memuat struktur organisasi (HTTP ${response.status}).`);
  }
  return (await response.json()) as Structure;
}

function StructureList({ title, items }: { title: string; items: StructureItem[] }) {
  return (
    <section className="member-detail-section">
      <h2>{title}</h2>
      {items.length === 0 ? (
        <p className="directory-empty">Belum ada data.</p>
      ) : (
        <ul className="member-history-list">
          {items.map((item) => (
            <li key={item.id}>
              <div>
                <strong>{item.name}</strong>
                <span>{item.code}{item.description ? ` · ${item.description}` : ""}</span>
              </div>
              <span className={item.status === "active" ? "directory-status" : "member-history-status"}>
                {item.status === "active" ? "Aktif" : "Nonaktif"}
              </span>
              <small>Urutan: {item.sort_order}</small>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export default function OrganizationStructurePage() {
  const [structure, setStructure] = useState<Structure | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    loadStructure()
      .then((result) => { if (!cancelled) setStructure(result); })
      .catch((cause) => { if (!cancelled) setError(cause instanceof Error ? cause.message : "Gagal memuat struktur organisasi."); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, []);

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" aria-labelledby="structure-title">
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/organization/members">← Kembali ke direktori anggota</a>
        <nav aria-label="Tata kelola organisasi"><a href="/organization/periods">Penutupan periode</a></nav>
        <p className="auth-eyebrow">Organisasi · Struktur</p>
        <h1 id="structure-title">Struktur organisasi</h1>
        <p className="auth-description">
          Katalog divisi dan jabatan untuk periode aktif. Halaman ini hanya menampilkan data; perubahan struktur belum tersedia.
        </p>
        {loading && <p className="placement-message" role="status">Memuat struktur organisasi…</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}
        {structure && !error && (
          <>
            <p className="auth-note">Periode: <strong>{structure.period_name}</strong></p>
            <StructureList title="Divisi" items={structure.divisions} />
            <StructureList title="Jabatan" items={structure.positions} />
          </>
        )}
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
