"use client";

import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";

type Correspondence = {
  id: string; direction: "incoming" | "outgoing"; reference_number: string | null;
  subject: string; counterparty_name: string; correspondence_date: string | null;
  received_at: string | null; sent_at: string | null; status: string; notes: string;
};
type DocumentRecord = {
  id: string; title: string; category: string; description: string;
  correspondence_id?: string; version_count: number; latest_version: number; created_at?: string;
};
type EventRecord = {
  id: string; event_type: string; actor_user_id: string; created_at: string;
  reason: string; after_state: Record<string, unknown>;
};
type VersionRecord = {
  id: string; version_number: number; file_name: string; media_type: string;
  byte_size?: number; checksum_sha256?: string; metadata_note: string; recorded_at: string;
};

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function request<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    method, credentials: "include", cache: "no-store",
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun belum memiliki izin untuk register Sekretariat ini.");
    if (response.status === 409) throw new Error("Nomor referensi sudah digunakan pada periode dan arah surat tersebut.");
    throw new Error(`Permintaan gagal (HTTP ${response.status}).`);
  }
  return (await response.json()) as T;
}

export default function SecretariatRegistersPage() {
  const [periodID, setPeriodID] = useState("");
  const [correspondence, setCorrespondence] = useState<Correspondence[]>([]);
  const [documents, setDocuments] = useState<DocumentRecord[]>([]);
  const [correspondenceOffset, setCorrespondenceOffset] = useState(0);
  const [correspondenceHasMore, setCorrespondenceHasMore] = useState(false);
  const [documentOffset, setDocumentOffset] = useState(0);
  const [documentHasMore, setDocumentHasMore] = useState(false);
  const [history, setHistory] = useState<Record<string, EventRecord[]>>({});
  const [versions, setVersions] = useState<Record<string, VersionRecord[]>>({});
  const [historyOffset, setHistoryOffset] = useState<Record<string, number>>({});
  const [historyHasMore, setHistoryHasMore] = useState<Record<string, boolean>>({});
  const [versionOffset, setVersionOffset] = useState<Record<string, number>>({});
  const [versionHasMore, setVersionHasMore] = useState<Record<string, boolean>>({});
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [correspondenceQuery, setCorrespondenceQuery] = useState("");
  const [correspondenceFilter, setCorrespondenceFilter] = useState<"all" | "incoming" | "outgoing">("all");
  const [documentQuery, setDocumentQuery] = useState("");
  const [correspondenceFrom, setCorrespondenceFrom] = useState("");
  const [correspondenceTo, setCorrespondenceTo] = useState("");
  const [correspondenceSort, setCorrespondenceSort] = useState<"date_desc" | "date_asc" | "subject" | "reference">("date_desc");
  const [documentCategoryFilter, setDocumentCategoryFilter] = useState("all");
  const [documentSort, setDocumentSort] = useState<"newest" | "title" | "category">("newest");

  const [direction, setDirection] = useState<"incoming" | "outgoing">("incoming");
  const [reference, setReference] = useState("");
  const [subject, setSubject] = useState("");
  const [counterparty, setCounterparty] = useState("");
  const [letterDate, setLetterDate] = useState("");
  const [receiptOrDispatchDate, setReceiptOrDispatchDate] = useState("");
  const [notes, setNotes] = useState("");

  const [documentTitle, setDocumentTitle] = useState("");
  const [documentCategory, setDocumentCategory] = useState("correspondence");
  const [documentDescription, setDocumentDescription] = useState("");
  const [documentCorrespondenceID, setDocumentCorrespondenceID] = useState("");
  const [versionDocumentID, setVersionDocumentID] = useState("");
  const [fileName, setFileName] = useState("");
  const [mediaType, setMediaType] = useState("application/pdf");
  const [byteSize, setByteSize] = useState("");
  const [checksum, setChecksum] = useState("");
  const [versionNote, setVersionNote] = useState("");

  const base = periodID ? `/api/v1/operations/periods/${periodID}` : "";

  const normalizedCorrespondenceQuery = correspondenceQuery.trim().toLocaleLowerCase("id-ID");
  const filteredCorrespondence = correspondence.filter((item) => {
    const matchesDirection = correspondenceFilter === "all" || item.direction === correspondenceFilter;
    const searchable = [item.reference_number ?? "", item.subject, item.counterparty_name, item.status]
      .join(" ").toLocaleLowerCase("id-ID");
    const date = item.correspondence_date ?? "";
    const matchesFrom = !correspondenceFrom || (date !== "" && date >= correspondenceFrom);
    const matchesTo = !correspondenceTo || (date !== "" && date <= correspondenceTo);
    return matchesDirection && matchesFrom && matchesTo && (!normalizedCorrespondenceQuery || searchable.includes(normalizedCorrespondenceQuery));
  }).sort((a, b) => {
    if (correspondenceSort === "subject") return a.subject.localeCompare(b.subject, "id");
    if (correspondenceSort === "reference") return (a.reference_number ?? "").localeCompare(b.reference_number ?? "", "id");
    const comparison = (a.correspondence_date ?? "").localeCompare(b.correspondence_date ?? "");
    return correspondenceSort === "date_asc" ? comparison : -comparison;
  });
  const normalizedDocumentQuery = documentQuery.trim().toLocaleLowerCase("id-ID");
  const filteredDocuments = documents.filter((item) =>
    (documentCategoryFilter === "all" || item.category === documentCategoryFilter) &&
    [item.title, item.category, item.description].join(" ").toLocaleLowerCase("id-ID").includes(normalizedDocumentQuery)
  ).sort((a, b) => {
    if (documentSort === "title") return a.title.localeCompare(b.title, "id");
    if (documentSort === "category") return a.category.localeCompare(b.category, "id") || a.title.localeCompare(b.title, "id");
    return (b.created_at ?? "").localeCompare(a.created_at ?? "");
  });
  const documentCategories = Array.from(new Set(documents.map((item) => item.category))).sort((a, b) => a.localeCompare(b, "id"));
  const incomingCount = correspondence.filter((item) => item.direction === "incoming").length;
  const outgoingCount = correspondence.filter((item) => item.direction === "outgoing").length;

  function exportRegisterCSV(kind: "correspondence" | "documents") {
    const rows = kind === "correspondence"
      ? [
          ["Arah", "Nomor referensi", "Perihal", "Pihak", "Tanggal surat", "Tanggal diterima", "Tanggal dikirim", "Status", "Catatan"],
          ...filteredCorrespondence.map((item) => [item.direction === "incoming" ? "Masuk" : "Keluar", item.reference_number ?? "", item.subject, item.counterparty_name, item.correspondence_date ?? "", item.received_at ?? "", item.sent_at ?? "", item.status, item.notes]),
        ]
      : [
          ["Judul", "Kategori", "Deskripsi", "Jumlah versi", "Versi terbaru", "Dibuat"],
          ...filteredDocuments.map((item) => [item.title, item.category, item.description, String(item.version_count), String(item.latest_version), item.created_at ?? ""]),
        ];
    const csv = rows.map((row) => row.map((value) => {
      const safe = /^\s*[=+\-@\t\r]/.test(value) ? "'" + value : value;
      return '"' + safe.replace(/"/g, '""') + '"';
    }).join(",")).join("\r\n");
    const blob = new Blob(["\uFEFF", csv], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = kind === "correspondence" ? "register-surat.csv" : "register-dokumen.csv";
    link.click();
    URL.revokeObjectURL(url);
  }

  function resetRegisterFilters() {
    setCorrespondenceQuery("");
    setCorrespondenceFilter("all");
    setCorrespondenceFrom("");
    setCorrespondenceTo("");
    setCorrespondenceSort("date_desc");
    setDocumentQuery("");
    setDocumentCategoryFilter("all");
    setDocumentSort("newest");
  }

  const refresh = useCallback(async () => {
    if (!periodID) return;
    const [letters, files] = await Promise.all([
      request<{ items: Correspondence[]; has_more?: boolean }>(base + "/correspondence?limit=100&offset=" + correspondenceOffset),
      request<{ items: DocumentRecord[]; has_more?: boolean }>(base + "/documents?limit=100&offset=" + documentOffset),
    ]);
    setCorrespondence(letters.items);
    setCorrespondenceHasMore(letters.has_more === true);
    setDocuments(files.items);
    setDocumentHasMore(files.has_more === true);
  }, [periodID, base, correspondenceOffset, documentOffset]);

  useEffect(() => {
    let active = true;
    void (async () => {
      try {
        setError("");
        const overview = await request<{ period_id: string }>("/api/v1/operations/secretariat/overview");
        if (!active) return;
        setPeriodID(overview.period_id);
      } catch (cause) {
        if (active) setError(cause instanceof Error ? cause.message : "Register gagal dimuat.");
      }
    })();
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (!periodID) return;
    void refresh().catch((cause) => setError(cause instanceof Error ? cause.message : "Register gagal dimuat."));
  }, [periodID, refresh]);

  async function submitCorrespondence(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError(""); setNotice("");
    try {
      await request(`${base}/correspondence`, "POST", {
        direction, reference_number: reference || null, subject, counterparty_name: counterparty,
        correspondence_date: letterDate || null,
        received_at: direction === "incoming" ? receiptOrDispatchDate || null : null,
        sent_at: direction === "outgoing" ? receiptOrDispatchDate || null : null,
        notes,
      });
      setReference(""); setSubject(""); setCounterparty(""); setLetterDate(""); setReceiptOrDispatchDate(""); setNotes("");
      await refresh(); setNotice("Surat berhasil dicatat.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Surat gagal dicatat."); }
    finally { setBusy(false); }
  }

  async function submitDocument(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError(""); setNotice("");
    try {
      await request(`${base}/documents`, "POST", {
        title: documentTitle, category: documentCategory, description: documentDescription,
        correspondence_id: documentCorrespondenceID || null,
      });
      setDocumentTitle(""); setDocumentDescription(""); setDocumentCorrespondenceID("");
      await refresh(); setNotice("Metadata dokumen berhasil dicatat. Belum ada berkas yang diunggah.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Dokumen gagal dicatat."); }
    finally { setBusy(false); }
  }

  async function submitVersion(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); setError(""); setNotice("");
    try {
      await request(`${base}/documents/${versionDocumentID}/versions`, "POST", {
        file_name: fileName, media_type: mediaType,
        byte_size: byteSize ? Number(byteSize) : null, checksum_sha256: checksum || null,
        metadata_note: versionNote,
      });
      setFileName(""); setByteSize(""); setChecksum(""); setVersionNote("");
      await refresh(); await loadVersions(versionDocumentID, 0);
      setNotice("Metadata versi berhasil dicatat; sistem belum menyimpan file fisik.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Versi gagal dicatat."); }
    finally { setBusy(false); }
  }

  async function loadHistory(id: string, offset = historyOffset[id] ?? 0) {
    setError("");
    try {
      const result = await request<{ items: EventRecord[]; has_more?: boolean }>(`${base}/correspondence/${id}/history?limit=100&offset=${offset}`);
      setHistory((current) => ({ ...current, [id]: result.items }));
      setHistoryOffset((current) => ({ ...current, [id]: offset }));
      setHistoryHasMore((current) => ({ ...current, [id]: result.has_more === true }));
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Riwayat gagal dimuat."); }
  }

  async function loadVersions(id: string, offset = versionOffset[id] ?? 0) {
    setError("");
    try {
      const result = await request<{ items: VersionRecord[]; has_more?: boolean }>(`${base}/documents/${id}/versions?limit=100&offset=${offset}`);
      setVersions((current) => ({ ...current, [id]: result.items }));
      setVersionOffset((current) => ({ ...current, [id]: offset }));
      setVersionHasMore((current) => ({ ...current, [id]: result.has_more === true }));
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Versi gagal dimuat."); }
  }

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1120px" }}>
        <header className="auth-header">
          <a className="auth-brand" href="/">OWEB</a>
          <a className="directory-back-link" href="/operations/secretariat">← Dashboard Sekretariat</a>
          <p className="auth-eyebrow">Operasional · Administrasi</p>
          <h1>Register Surat & Dokumen</h1>
          <p>Register metadata terbatas pada periode aktif. Nomor surat tidak dibuat otomatis dan berkas fisik belum diunggah.</p>
          <div className="directory-pagination" aria-label="Ringkasan register">
            <span>{correspondence.length} surat · {incomingCount} masuk · {outgoingCount} keluar · {documents.length} dokumen · Halaman surat {Math.floor(correspondenceOffset / 100) + 1}, dokumen {Math.floor(documentOffset / 100) + 1}</span>
            <button type="button" onClick={resetRegisterFilters}>Reset semua filter</button>
          </div>
        </header>

        {error && <p role="alert" className="auth-error">{error}</p>}
        {notice && <p role="status" className="member-detail-section">{notice}</p>}

        <section className="member-detail-section">
          <h2>Catat surat masuk / keluar</h2>
          <form onSubmit={submitCorrespondence} className="auth-form">
            <label>Arah surat
              <select value={direction} onChange={(event) => setDirection(event.target.value as "incoming" | "outgoing")}>
                <option value="incoming">Surat masuk</option><option value="outgoing">Surat keluar</option>
              </select>
            </label>
            <label>Nomor referensi (opsional)<input value={reference} onChange={(event) => setReference(event.target.value)} maxLength={100} /></label>
            <label>Perihal<input required value={subject} onChange={(event) => setSubject(event.target.value)} maxLength={240} /></label>
            <label>Pengirim / penerima<input value={counterparty} onChange={(event) => setCounterparty(event.target.value)} maxLength={180} /></label>
            <label>Tanggal surat<input type="date" value={letterDate} onChange={(event) => setLetterDate(event.target.value)} /></label>
            <label>{direction === "incoming" ? "Tanggal diterima" : "Tanggal dikirim"}<input type="date" value={receiptOrDispatchDate} onChange={(event) => setReceiptOrDispatchDate(event.target.value)} /></label>
            <label>Catatan<textarea value={notes} onChange={(event) => setNotes(event.target.value)} maxLength={8000} /></label>
            <button type="submit" disabled={busy || !periodID}>Simpan surat</button>
          </form>
        </section>

        <section className="member-detail-section">
          <div className="directory-pagination"><h2>Daftar surat ({filteredCorrespondence.length} cocok dari {correspondence.length} dimuat)</h2><button type="button" onClick={() => void refresh()} disabled={busy}>Muat ulang</button></div>
          <p>Filter, urutan, ringkasan, dan ekspor CSV berlaku pada halaman surat yang sedang dimuat.</p>
          <div className="directory-pagination"><button type="button" onClick={() => setCorrespondenceOffset((value) => Math.max(0,value-100))} disabled={correspondenceOffset===0||busy}>Surat sebelumnya</button><button type="button" onClick={() => setCorrespondenceOffset((value) => value+100)} disabled={!correspondenceHasMore||busy||correspondenceOffset>=10000}>Surat berikutnya</button></div>
          <div className="auth-form">
            <label>Cari surat<input value={correspondenceQuery} onChange={(event) => setCorrespondenceQuery(event.target.value)} placeholder="Nomor, perihal, pihak, atau status" /></label>
            <label htmlFor="register-direction-filter">Filter arah<select id="register-direction-filter" value={correspondenceFilter} onChange={(event) => setCorrespondenceFilter(event.target.value as "all" | "incoming" | "outgoing")}>
              <option value="all">Semua surat</option><option value="incoming">Surat masuk</option><option value="outgoing">Surat keluar</option>
            </select></label>
            <label htmlFor="register-date-from">Tanggal dari<input id="register-date-from" type="date" value={correspondenceFrom} onChange={(event) => setCorrespondenceFrom(event.target.value)} /></label>
            <label htmlFor="register-date-to">Tanggal sampai<input id="register-date-to" type="date" min={correspondenceFrom || undefined} value={correspondenceTo} onChange={(event) => setCorrespondenceTo(event.target.value)} /></label>
            <label htmlFor="register-sort">Urutkan<select id="register-sort" value={correspondenceSort} onChange={(event) => setCorrespondenceSort(event.target.value as typeof correspondenceSort)}>
              <option value="date_desc">Tanggal terbaru</option><option value="date_asc">Tanggal terlama</option><option value="subject">Perihal A–Z</option><option value="reference">Nomor referensi</option>
            </select></label>
            <button type="button" onClick={() => exportRegisterCSV("correspondence")} disabled={filteredCorrespondence.length === 0}>Ekspor CSV surat</button>
          </div>
          {correspondence.length === 0 ? <p>Belum ada surat tercatat.</p> : filteredCorrespondence.length === 0 ? <p>Tidak ada surat yang cocok dengan pencarian dan filter.</p> : (
            <div style={{ overflowX: "auto" }}><table><thead><tr><th>Arah</th><th>Nomor</th><th>Perihal</th><th>Pihak</th><th>Tanggal</th><th>Status</th><th>Riwayat</th></tr></thead>
              <tbody>{filteredCorrespondence.map((item) => <tr key={item.id}>
                <td>{item.direction === "incoming" ? "Masuk" : "Keluar"}</td><td>{item.reference_number ?? "—"}</td>
                <td>{item.subject}</td><td>{item.counterparty_name || "—"}</td><td>{item.correspondence_date ?? "—"}</td><td>{item.status}</td>
                <td><button type="button" onClick={() => void loadHistory(item.id,0)}>Lihat riwayat</button>
                  {history[item.id]?.map((entry) => <p key={entry.id}>{entry.event_type} · {new Date(entry.created_at).toLocaleString("id-ID")}</p>)}
                  {history[item.id] && <div className="directory-pagination"><button type="button" onClick={() => void loadHistory(item.id,Math.max(0,(historyOffset[item.id] ?? 0)-100))} disabled={(historyOffset[item.id] ?? 0)===0}>Riwayat sebelumnya</button><button type="button" onClick={() => void loadHistory(item.id,(historyOffset[item.id] ?? 0)+100)} disabled={!historyHasMore[item.id]||(historyOffset[item.id] ?? 0)>=10000}>Riwayat berikutnya</button></div>}</td>
              </tr>)}</tbody>
            </table></div>
          )}
        </section>

        <section className="member-detail-section">
          <h2>Daftarkan metadata dokumen</h2>
          <form onSubmit={submitDocument} className="auth-form">
            <label>Judul dokumen<input required value={documentTitle} onChange={(event) => setDocumentTitle(event.target.value)} maxLength={240} /></label>
            <label>Kategori<input required value={documentCategory} onChange={(event) => setDocumentCategory(event.target.value)} maxLength={48} /></label>
            <label>Hubungkan ke surat (opsional)<select value={documentCorrespondenceID} onChange={(event) => setDocumentCorrespondenceID(event.target.value)}>
              <option value="">Tidak dihubungkan</option>{correspondence.map((item) => <option key={item.id} value={item.id}>{item.subject}</option>)}
            </select></label>
            <label>Deskripsi<textarea value={documentDescription} onChange={(event) => setDocumentDescription(event.target.value)} maxLength={8000} /></label>
            <button type="submit" disabled={busy || !periodID}>Simpan metadata dokumen</button>
          </form>
        </section>

        <section className="member-detail-section">
          <div className="directory-pagination"><h2>Daftar dokumen ({filteredDocuments.length} cocok dari {documents.length} dimuat)</h2><button type="button" onClick={() => exportRegisterCSV("documents")} disabled={filteredDocuments.length === 0}>Ekspor CSV dokumen</button></div>
          <p>Filter, urutan, kategori, dan ekspor CSV berlaku pada halaman dokumen yang sedang dimuat.</p>
          <div className="directory-pagination"><button type="button" onClick={() => setDocumentOffset((value) => Math.max(0,value-100))} disabled={documentOffset===0||busy}>Dokumen sebelumnya</button><button type="button" onClick={() => setDocumentOffset((value) => value+100)} disabled={!documentHasMore||busy||documentOffset>=10000}>Dokumen berikutnya</button></div>
          <div className="auth-form">
            <label htmlFor="register-document-search">Cari dokumen<input id="register-document-search" value={documentQuery} onChange={(event) => setDocumentQuery(event.target.value)} placeholder="Judul, kategori, atau deskripsi" /></label>
            <label htmlFor="register-document-category">Kategori<select id="register-document-category" value={documentCategoryFilter} onChange={(event) => setDocumentCategoryFilter(event.target.value)}>
              <option value="all">Semua kategori</option>{documentCategories.map((category) => <option key={category} value={category}>{category}</option>)}
            </select></label>
            <label htmlFor="register-document-sort">Urutkan<select id="register-document-sort" value={documentSort} onChange={(event) => setDocumentSort(event.target.value as typeof documentSort)}>
              <option value="newest">Terbaru</option><option value="title">Judul A–Z</option><option value="category">Kategori</option>
            </select></label>
          </div>
          {documents.length === 0 ? <p>Belum ada dokumen tercatat.</p> : filteredDocuments.length === 0 ? <p>Tidak ada dokumen yang cocok dengan pencarian.</p> : (
            <div style={{ overflowX: "auto" }}><table><thead><tr><th>Judul</th><th>Kategori</th><th>Versi</th><th>Riwayat versi</th></tr></thead>
              <tbody>{filteredDocuments.map((item) => <tr key={item.id}><td>{item.title}</td><td>{item.category}</td>
                <td>{item.version_count} versi · terbaru {item.latest_version || "—"}</td>
                <td><button type="button" onClick={() => { setVersionDocumentID(item.id); void loadVersions(item.id,0); }}>Lihat versi</button>
                  {versions[item.id]?.map((version) => <p key={version.id}>
                    v{version.version_number} · {version.file_name} · {version.media_type}
                    {version.byte_size !== undefined ? " · " + version.byte_size.toLocaleString("id-ID") + " byte" : ""}
                    {version.recorded_at ? " · " + new Date(version.recorded_at).toLocaleString("id-ID") : ""}
                    {version.checksum_sha256 ? " · SHA-256 " + version.checksum_sha256 : ""}
                    {version.metadata_note ? " · " + version.metadata_note : ""}
                  </p>)}
                  {versions[item.id] && <div className="directory-pagination"><button type="button" onClick={() => void loadVersions(item.id,Math.max(0,(versionOffset[item.id] ?? 0)-100))} disabled={(versionOffset[item.id] ?? 0)===0}>Versi sebelumnya</button><button type="button" onClick={() => void loadVersions(item.id,(versionOffset[item.id] ?? 0)+100)} disabled={!versionHasMore[item.id]||(versionOffset[item.id] ?? 0)>=10000}>Versi berikutnya</button></div>}</td>
              </tr>)}</tbody>
            </table></div>
          )}
        </section>

        <section className="member-detail-section">
          <h2>Catat metadata versi dokumen</h2>
          <form onSubmit={submitVersion} className="auth-form">
            <label>Dokumen<select required value={versionDocumentID} onChange={(event) => setVersionDocumentID(event.target.value)}>
              <option value="">Pilih dokumen</option>{documents.map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}
            </select></label>
            <label>Nama berkas<input required value={fileName} onChange={(event) => setFileName(event.target.value)} maxLength={240} /></label>
            <label>Media type<input required value={mediaType} onChange={(event) => setMediaType(event.target.value)} maxLength={120} /></label>
            <label>Ukuran byte (opsional)<input type="number" min="0" max="10000000000" value={byteSize} onChange={(event) => setByteSize(event.target.value)} /></label>
            <label>Checksum SHA-256 (opsional)<input value={checksum} onChange={(event) => setChecksum(event.target.value)} maxLength={64} /></label>
            <label>Catatan versi<textarea value={versionNote} onChange={(event) => setVersionNote(event.target.value)} maxLength={8000} /></label>
            <p>Ini hanya mencatat metadata versi. File tidak diunggah, disimpan, atau dapat diunduh.</p>
            <button type="submit" disabled={busy || !versionDocumentID}>Catat versi</button>
          </form>
        </section>
      </section>
    </main>
  );
}
