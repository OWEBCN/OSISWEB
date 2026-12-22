"use client";

import { useEffect, useState } from "react";
import type { FormEvent } from "react";

type ChecklistItem = {
  id: string;
  item_key: string;
  title: string;
  description: string;
  is_required: boolean;
  status: "not_started" | "in_progress" | "submitted" | "accepted" | "needs_revision";
  due_on: string | null;
  owner_membership_id: string | null;
  updated_at: string;
};
type ChecklistSummary = { required_total: number; required_accepted: number; required_complete: boolean };
type ChecklistEvent = {
  id: string;
  event_type: string;
  actor_user_id: string;
  reason: string;
  created_at: string;
};

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: { "Content-Type": "application/json" },
  });
  if (!response.ok) {
    if (response.status === 401) throw new Error("Sesi login berakhir. Silakan masuk kembali.");
    if (response.status === 403) throw new Error("Akun belum memiliki izin checklist administrasi Proker.");
    if (response.status === 409) throw new Error("Checklist berubah atau transisi status tidak diizinkan. Muat ulang data.");
    throw new Error(`Checklist gagal diproses (HTTP ${response.status}).`);
  }
  return (await response.json()) as T;
}

const nextStates: Record<ChecklistItem["status"], ChecklistItem["status"][]> = {
  not_started: ["in_progress", "submitted"],
  in_progress: ["submitted"],
  submitted: ["accepted", "needs_revision"],
  needs_revision: ["in_progress", "submitted"],
  accepted: [],
};

export function ProkerChecklistPanel({ prokerId }: { prokerId: string }) {
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<ChecklistItem[]>([]);
  const [summary, setSummary] = useState<ChecklistSummary>({ required_total: 0, required_accepted: 0, required_complete: false });
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [history, setHistory] = useState<Record<string, ChecklistEvent[]>>({});
  const [historyOpen, setHistoryOpen] = useState<Record<string, boolean>>({});
  const [draft, setDraft] = useState({ item_key: "", title: "", description: "", is_required: true, due_on: "" });

  async function load() {
    setLoading(true);
    setError("");
    try {
      const result = await request<{ items: ChecklistItem[]; summary: ChecklistSummary }>(`/api/v1/operations/prokers/${encodeURIComponent(prokerId)}/checklist`);
      setItems(result.items);
      setSummary(result.summary);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Checklist gagal dimuat.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (open && items.length === 0) void load();
    // Loading is intentionally triggered only when the panel is opened for the first time.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, prokerId]);

  async function createItem(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draft.item_key.trim() || !draft.title.trim()) {
      setError("Kode item dan judul checklist wajib diisi.");
      return;
    }
    setBusy("create");
    setError("");
    setNotice("");
    try {
      await request(`/api/v1/operations/prokers/${encodeURIComponent(prokerId)}/checklist`, {
        method: "POST",
        body: JSON.stringify({
          ...draft,
          item_key: draft.item_key.trim(),
          title: draft.title.trim(),
          description: draft.description.trim(),
          due_on: draft.due_on || null,
          status: "not_started",
        }),
      });
      setDraft({ item_key: "", title: "", description: "", is_required: true, due_on: "" });
      await load();
      setNotice("Item checklist berhasil ditambahkan.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Item checklist gagal dibuat.");
    } finally {
      setBusy(null);
    }
  }

  async function changeStatus(item: ChecklistItem, status: ChecklistItem["status"]) {
    setBusy(item.id);
    setError("");
    setNotice("");
    try {
      await request(`/api/v1/operations/prokers/${encodeURIComponent(prokerId)}/checklist/${encodeURIComponent(item.id)}`, {
        method: "PUT",
        body: JSON.stringify({
          title: item.title,
          description: item.description,
          status,
          owner_membership_id: item.owner_membership_id,
          due_on: item.due_on,
          expected_updated_at: item.updated_at,
        }),
      });
      await load();
      setNotice("Status checklist berhasil diperbarui.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Status checklist gagal diperbarui.");
    } finally {
      setBusy(null);
    }
  }

  async function toggleHistory(item: ChecklistItem) {
    const next = !historyOpen[item.id];
    setHistoryOpen((current) => ({ ...current, [item.id]: next }));
    if (!next || history[item.id]) return;
    try {
      const result = await request<{ items: ChecklistEvent[] }>(
        `/api/v1/operations/prokers/${encodeURIComponent(prokerId)}/checklist/${encodeURIComponent(item.id)}/history`,
      );
      setHistory((current) => ({ ...current, [item.id]: result.items }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Riwayat checklist gagal dimuat.");
      setHistoryOpen((current) => ({ ...current, [item.id]: false }));
    }
  }

  return (
    <section className="member-detail-section" aria-label="Checklist administrasi Proker">
      <div className="directory-pagination">
        <button className="directory-action" type="button" onClick={() => setOpen((value) => !value)}>
          {open ? "Tutup checklist administrasi" : "Checklist administrasi"}
        </button>
      </div>
      {open && (
        <div>
          <h3>Checklist administrasi</h3>
          <p role="status">Kelengkapan item wajib: {summary.required_accepted} dari {summary.required_total} diterima{summary.required_complete ? " · Lengkap" : ""}.</p>
          {error && <p role="alert">{error}</p>}
          {notice && <p role="status">{notice}</p>}
          {loading ? <p>Memuat checklist…</p> : items.length === 0 ? <p>Belum ada item checklist.</p> : (
            items.map((item) => (
              <article className="directory-item" key={item.id}>
                <div className="directory-item-heading">
                  <strong>{item.title}</strong>
                  <span className="directory-status">{item.status.replaceAll("_", " ")}</span>
                </div>
                {item.description && <p>{item.description}</p>}
                <p className="directory-no-appointment">
                  {item.is_required ? "Wajib" : "Opsional"} · Tenggat: {item.due_on ?? "Belum ditentukan"} · Kode: {item.item_key}
                </p>
                <div className="directory-pagination">
                  {nextStates[item.status].map((status) => (
                    <button className="directory-action" type="button" key={status}
                      disabled={busy !== null} onClick={() => void changeStatus(item, status)}>
                      {status === "in_progress" ? "Mulai dikerjakan" :
                        status === "submitted" ? "Ajukan pemeriksaan" :
                        status === "accepted" ? "Terima" : "Minta revisi"}
                    </button>
                  ))}
                  <button className="directory-action" type="button" onClick={() => void toggleHistory(item)}>
                    {historyOpen[item.id] ? "Tutup riwayat" : "Riwayat"}
                  </button>
                </div>
                {historyOpen[item.id] && (
                  <ol>
                    {(history[item.id] ?? []).map((entry) => (
                      <li key={entry.id}>
                        {entry.event_type.replaceAll("_", " ")} · {new Date(entry.created_at).toLocaleString("id-ID")}
                      </li>
                    ))}
                  </ol>
                )}
              </article>
            ))
          )}
          <form className="auth-form" onSubmit={createItem}>
            <h3>Tambah item checklist</h3>
            <label className="auth-label">Kode item
              <input required maxLength={64} value={draft.item_key} onChange={(event) => setDraft((current) => ({ ...current, item_key: event.target.value }))} />
            </label>
            <label className="auth-label">Nama dokumen/kebutuhan
              <input required maxLength={180} value={draft.title} onChange={(event) => setDraft((current) => ({ ...current, title: event.target.value }))} />
            </label>
            <label className="auth-label">Keterangan
              <textarea rows={2} value={draft.description} onChange={(event) => setDraft((current) => ({ ...current, description: event.target.value }))} />
            </label>
            <label className="auth-label">Tenggat
              <input type="date" value={draft.due_on} onChange={(event) => setDraft((current) => ({ ...current, due_on: event.target.value }))} />
            </label>
            <label className="auth-label">
              <input type="checkbox" checked={draft.is_required} onChange={(event) => setDraft((current) => ({ ...current, is_required: event.target.checked }))} />
              Item wajib
            </label>
            <button className="directory-action" type="submit" disabled={busy !== null}>
              {busy === "create" ? "Menyimpan…" : "Tambah item"}
            </button>
          </form>
        </div>
      )}
    </section>
  );
}
