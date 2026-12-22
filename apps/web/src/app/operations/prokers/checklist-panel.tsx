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
type TemplateItem = { id: string; item_key: string; title: string; description: string; is_required: boolean; due_offset_days: number | null; sort_order: number };
type ChecklistTemplate = { id: string; period_id: string; template_key: string; version_number: number; name: string; description: string; status: "draft" | "published" | "retired"; items: TemplateItem[] };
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

export function ProkerChecklistPanel({ prokerId, periodId }: { prokerId: string; periodId: string }) {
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
  const [templates, setTemplates] = useState<ChecklistTemplate[]>([]);
  const [templateDraft, setTemplateDraft] = useState({ template_key: "", name: "", description: "" });
  const [templateItemDrafts, setTemplateItemDrafts] = useState<Record<string, { item_key: string; title: string; description: string; is_required: boolean; due_offset_days: string; sort_order: string }>>({});
  const [templateItemEdits, setTemplateItemEdits] = useState<Record<string, { item_key: string; title: string; description: string; is_required: boolean; due_offset_days: string; sort_order: string }>>({});
  const [templateBusy, setTemplateBusy] = useState<string | null>(null);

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

  async function loadTemplates() {
    const result = await request<{ items: ChecklistTemplate[] }>(
      `/api/v1/operations/periods/${encodeURIComponent(periodId)}/checklist-templates`,
    );
    setTemplates(result.items);
  }

  async function createTemplate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setTemplateBusy("create");
    setError(""); setNotice("");
    try {
      await request(`/api/v1/operations/periods/${encodeURIComponent(periodId)}/checklist-templates`, {
        method: "POST", body: JSON.stringify(templateDraft),
      });
      setTemplateDraft({ template_key: "", name: "", description: "" });
      await loadTemplates();
      setNotice("Template checklist berhasil dibuat sebagai draft.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Template gagal dibuat."); }
    finally { setTemplateBusy(null); }
  }

  function emptyTemplateItem() {
    return { item_key: "", title: "", description: "", is_required: true, due_offset_days: "", sort_order: "0" };
  }

  async function saveTemplateItem(template: ChecklistTemplate) {
    const value = templateItemDrafts[template.id] ?? emptyTemplateItem();
    setTemplateBusy(template.id); setError(""); setNotice("");
    try {
      await request(`/api/v1/operations/periods/${encodeURIComponent(periodId)}/checklist-templates/${encodeURIComponent(template.id)}/items`, {
        method: "POST",
        body: JSON.stringify({ ...value, due_offset_days: value.due_offset_days === "" ? null : Number(value.due_offset_days), sort_order: Number(value.sort_order) }),
      });
      setTemplateItemDrafts((current) => ({ ...current, [template.id]: emptyTemplateItem() }));
      await loadTemplates(); setNotice("Item template berhasil ditambahkan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Item template gagal disimpan."); }
    finally { setTemplateBusy(null); }
  }

  async function updateTemplateItem(template: ChecklistTemplate, item: TemplateItem) {
    const value = templateItemEdits[item.id];
    if (!value) return;
    setTemplateBusy(item.id); setError(""); setNotice("");
    try {
      await request(`/api/v1/operations/periods/${encodeURIComponent(periodId)}/checklist-templates/${encodeURIComponent(template.id)}/items/${encodeURIComponent(item.id)}`, {
        method: "PUT",
        body: JSON.stringify({ ...value, due_offset_days: value.due_offset_days === "" ? null : Number(value.due_offset_days), sort_order: Number(value.sort_order) }),
      });
      setTemplateItemEdits((current) => { const next = { ...current }; delete next[item.id]; return next; });
      await loadTemplates(); setNotice("Item template berhasil diperbarui.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Item template gagal diperbarui."); }
    finally { setTemplateBusy(null); }
  }

  async function publishTemplate(template: ChecklistTemplate) {
    setTemplateBusy(template.id); setError(""); setNotice("");
    try {
      await request(`/api/v1/operations/periods/${encodeURIComponent(periodId)}/checklist-templates/${encodeURIComponent(template.id)}/publish`, { method: "POST", body: "{}" });
      await loadTemplates(); setNotice("Template diterbitkan. Versi sebelumnya otomatis diarsipkan.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Template gagal diterbitkan."); }
    finally { setTemplateBusy(null); }
  }

  async function createTemplateVersion(template: ChecklistTemplate) {
    setTemplateBusy(template.id); setError(""); setNotice("");
    try {
      await request(`/api/v1/operations/periods/${encodeURIComponent(periodId)}/checklist-templates/${encodeURIComponent(template.id)}/versions`, { method: "POST", body: "{}" });
      await loadTemplates(); setNotice("Draft versi baru dibuat dari item versi sebelumnya.");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Versi baru gagal dibuat."); }
    finally { setTemplateBusy(null); }
  }

  async function applyTemplate(template: ChecklistTemplate) {
    setTemplateBusy(template.id); setError(""); setNotice("");
    try {
      const result = await request<{ created_items: number }>(
        `/api/v1/operations/prokers/${encodeURIComponent(prokerId)}/checklist/apply-template`,
        { method: "POST", body: JSON.stringify({ template_id: template.id }) },
      );
      await load(); setNotice(`${result.created_items} item checklist berhasil dibuat dari template.`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Template gagal diterapkan."); }
    finally { setTemplateBusy(null); }
  }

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
          <section className="directory-item" aria-label="Template checklist periode">
            <h3>Template checklist periode ini</h3>
            <p>Template yang diterbitkan dapat diterapkan ke Proker. Setiap penerapan membuat salinan mandiri; perubahan versi berikutnya tidak mengubah checklist yang sudah ada.</p>
            {templates.map((template) => (
              <article className="directory-item" key={template.id}>
                <div className="directory-item-heading">
                  <strong>{template.name} · {template.template_key} · v{template.version_number}</strong>
                  <span className="directory-status">{template.status}</span>
                </div>
                {template.description && <p>{template.description}</p>}
                <ol>
                  {template.items.map((item) => (
                    <li key={item.id}>
                      {item.title} · {item.is_required ? "Wajib" : "Opsional"} · {item.due_offset_days === null ? "Tanpa offset tenggat" : `+${item.due_offset_days} hari`}
                      {template.status === "draft" && (
                        <button className="directory-action" type="button" onClick={() => setTemplateItemEdits((current) => ({
                          ...current,
                          [item.id]: {
                            item_key: item.item_key, title: item.title, description: item.description,
                            is_required: item.is_required, due_offset_days: item.due_offset_days === null ? "" : String(item.due_offset_days),
                            sort_order: String(item.sort_order),
                          },
                        }))}>Edit</button>
                      )}
                      {templateItemEdits[item.id] && (
                        <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void updateTemplateItem(template, item); }}>
                          <label className="auth-label">Kode item<input required value={templateItemEdits[item.id].item_key} onChange={(event) => setTemplateItemEdits((current) => ({ ...current, [item.id]: { ...current[item.id], item_key: event.target.value } }))} /></label>
                          <label className="auth-label">Judul<input required value={templateItemEdits[item.id].title} onChange={(event) => setTemplateItemEdits((current) => ({ ...current, [item.id]: { ...current[item.id], title: event.target.value } }))} /></label>
                          <label className="auth-label">Keterangan<textarea value={templateItemEdits[item.id].description} onChange={(event) => setTemplateItemEdits((current) => ({ ...current, [item.id]: { ...current[item.id], description: event.target.value } }))} /></label>
                          <label className="auth-label">Offset tenggat (hari)<input type="number" min="0" max="3650" value={templateItemEdits[item.id].due_offset_days} onChange={(event) => setTemplateItemEdits((current) => ({ ...current, [item.id]: { ...current[item.id], due_offset_days: event.target.value } }))} /></label>
                          <label className="auth-label"><input type="checkbox" checked={templateItemEdits[item.id].is_required} onChange={(event) => setTemplateItemEdits((current) => ({ ...current, [item.id]: { ...current[item.id], is_required: event.target.checked } }))} /> Item wajib</label>
                          <label className="auth-label">Urutan<input type="number" min="0" max="1000000" value={templateItemEdits[item.id].sort_order} onChange={(event) => setTemplateItemEdits((current) => ({ ...current, [item.id]: { ...current[item.id], sort_order: event.target.value } }))} /></label>
                          <button className="directory-action" type="submit" disabled={templateBusy !== null}>Simpan perubahan</button>
                        </form>
                      )}
                    </li>
                  ))}
                </ol>
                {template.status === "draft" && (
                  <form className="auth-form" onSubmit={(event) => { event.preventDefault(); void saveTemplateItem(template); }}>
                    <h4>Tambah item ke draft</h4>
                    {(() => { const value = templateItemDrafts[template.id] ?? emptyTemplateItem(); return (
                      <>
                        <label className="auth-label">Kode item<input required value={value.item_key} onChange={(event) => setTemplateItemDrafts((current) => ({ ...current, [template.id]: { ...value, item_key: event.target.value } }))} /></label>
                        <label className="auth-label">Judul<input required value={value.title} onChange={(event) => setTemplateItemDrafts((current) => ({ ...current, [template.id]: { ...value, title: event.target.value } }))} /></label>
                        <label className="auth-label">Keterangan<textarea value={value.description} onChange={(event) => setTemplateItemDrafts((current) => ({ ...current, [template.id]: { ...value, description: event.target.value } }))} /></label>
                        <label className="auth-label">Offset tenggat (hari)<input type="number" min="0" max="3650" value={value.due_offset_days} onChange={(event) => setTemplateItemDrafts((current) => ({ ...current, [template.id]: { ...value, due_offset_days: event.target.value } }))} /></label>
                        <label className="auth-label"><input type="checkbox" checked={value.is_required} onChange={(event) => setTemplateItemDrafts((current) => ({ ...current, [template.id]: { ...value, is_required: event.target.checked } }))} /> Item wajib</label>
                        <label className="auth-label">Urutan<input type="number" min="0" max="1000000" value={value.sort_order} onChange={(event) => setTemplateItemDrafts((current) => ({ ...current, [template.id]: { ...value, sort_order: event.target.value } }))} /></label>
                        <button className="directory-action" type="submit" disabled={templateBusy !== null}>Tambah item template</button>
                      </>
                    ); })()}
                    <button className="directory-action" type="button" disabled={templateBusy !== null || template.items.length === 0} onClick={() => void publishTemplate(template)}>Terbitkan versi</button>
                  </form>
                )}
                {template.status === "published" && (
                  <button className="directory-action" type="button" disabled={templateBusy !== null} onClick={() => void applyTemplate(template)}>Terapkan ke Proker ini</button>
                )}
                {template.status === "published" && (
                  <button className="directory-action" type="button" disabled={templateBusy !== null} onClick={() => void createTemplateVersion(template)}>Buat versi baru</button>
                )}
              </article>
            ))}
            <form className="auth-form" onSubmit={createTemplate}>
              <h4>Buat template baru</h4>
              <label className="auth-label">Kode template<input required maxLength={64} value={templateDraft.template_key} onChange={(event) => setTemplateDraft((current) => ({ ...current, template_key: event.target.value }))} /></label>
              <label className="auth-label">Nama template<input required maxLength={180} value={templateDraft.name} onChange={(event) => setTemplateDraft((current) => ({ ...current, name: event.target.value }))} /></label>
              <label className="auth-label">Keterangan<textarea value={templateDraft.description} onChange={(event) => setTemplateDraft((current) => ({ ...current, description: event.target.value }))} /></label>
              <button className="directory-action" type="submit" disabled={templateBusy !== null}>Buat draft template</button>
            </form>
          </section>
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
