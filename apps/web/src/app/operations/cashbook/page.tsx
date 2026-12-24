"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";

type Period = { id: string; period_code: string; name: string; starts_on: string; ends_on?: string; status: string };
type CashbookEntry = {
  id: string; transaction_number: number; transaction_type: string; direction: "in" | "out";
  amount: number; currency_code: string; account_code: string; category_code: string;
  description: string; occurred_at: string; created_by: string; created_at: string;
  running_balance: string; source_fund_request_id?: string; reverses_transaction_id?: string;
};
type CashbookEvent = { id: string; event_type: string; after_state: Record<string, unknown>; actor_user_id: string; created_at: string };
type ListResponse<T> = { items: T[] };
type IncomeDraft = { amount: string; currency_code: string; account_code: string; category_code: string; description: string; occurred_at: string };
type ReversalDraft = { reason: string; occurred_at: string; confirmed: boolean };

class ApiError extends Error {
  constructor(readonly status: number) { super("Permintaan gagal (HTTP " + status + ")."); }
}

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const emptyIncome: IncomeDraft = { amount: "", currency_code: "", account_code: "", category_code: "", description: "", occurred_at: "" };

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(API_BASE + path, {
    ...init, credentials: "include", cache: "no-store",
    headers: { Accept: "application/json", ...(init?.body ? { "Content-Type": "application/json" } : {}), ...init?.headers },
  });
  if (!response.ok) throw new ApiError(response.status);
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

function formatDate(value: string): string {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return value;
  return new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" }).format(date);
}
function formatAmount(value: number | string, currency: string): string {
  const numeric = typeof value === "string" ? Number(value) : value;
  return new Intl.NumberFormat("id-ID").format(numeric) + " " + currency;
}
function errorMessage(cause: unknown): string {
  if (!(cause instanceof ApiError)) return "Terjadi gangguan jaringan. Coba muat ulang.";
  if (cause.status === 401) return "Sesi login tidak tersedia atau sudah berakhir. Silakan masuk kembali.";
  if (cause.status === 403) return "Akun ini tidak memiliki izin untuk tindakan tersebut.";
  if (cause.status === 409) return "Kunci idempotensi sudah digunakan atau periode tidak dapat diubah. Muat ulang buku kas.";
  return "Permintaan gagal (HTTP " + cause.status + ").";
}

export default function OperationsCashbookPage() {
  const [periods, setPeriods] = useState<Period[]>([]);
  const [periodID, setPeriodID] = useState("");
  const [entries, setEntries] = useState<CashbookEntry[]>([]);
  const [income, setIncome] = useState<IncomeDraft>(emptyIncome);
  const [idempotencyKey, setIdempotencyKey] = useState("");
  const [history, setHistory] = useState<Record<string, CashbookEvent[]>>({});
  const [historyOpen, setHistoryOpen] = useState<Record<string, boolean>>({});
  const [reversalOpen, setReversalOpen] = useState<Record<string, boolean>>({});
  const [reversalDrafts, setReversalDrafts] = useState<Record<string, ReversalDraft>>({});
  const [reversalKeys, setReversalKeys] = useState<Record<string, string>>({});
  const [loadingPeriods, setLoadingPeriods] = useState(true);
  const [loadingEntries, setLoadingEntries] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const selectedPeriod = useMemo(() => periods.find((period) => period.id === periodID), [periods, periodID]);

  const loadPeriods = useCallback(async () => {
    setLoadingPeriods(true);
    setError("");
    try {
      const response = await apiRequest<ListResponse<Period>>("/api/v1/operations/finance/periods?permission=finance.cashbook.read");
      setPeriods(response.items);
      setPeriodID((current) => response.items.some((period) => period.id === current) ? current : response.items[0]?.id ?? "");
    } catch (cause) {
      setPeriods([]); setPeriodID(""); setError(errorMessage(cause));
    } finally { setLoadingPeriods(false); }
  }, []);

  const loadEntries = useCallback(async (targetPeriodID: string) => {
    if (!targetPeriodID) { setEntries([]); return; }
    setLoadingEntries(true); setError("");
    try {
      const response = await apiRequest<ListResponse<CashbookEntry>>("/api/v1/operations/periods/" + encodeURIComponent(targetPeriodID) + "/cashbook");
      setEntries(response.items);
    } catch (cause) { setEntries([]); setError(errorMessage(cause)); }
    finally { setLoadingEntries(false); }
  }, []);

  useEffect(() => { void loadPeriods(); }, [loadPeriods]);
  useEffect(() => { void loadEntries(periodID); }, [loadEntries, periodID]);

  async function postIncome(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!periodID || saving) return;
    const amount = Number(income.amount);
    const occurredAt = new Date(income.occurred_at);
    if (!Number.isSafeInteger(amount) || amount <= 0 || !Number.isFinite(occurredAt.getTime())) {
      setError("Nominal harus bilangan bulat positif dan waktu transaksi harus valid."); return;
    }
    const key = idempotencyKey || "cashbook-income-" + crypto.randomUUID();
    setIdempotencyKey(key); setSaving(true); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/periods/" + encodeURIComponent(periodID) + "/cashbook/income", {
        method: "POST",
        body: JSON.stringify({
          amount, currency_code: income.currency_code.trim().toUpperCase(),
          account_code: income.account_code.trim(), category_code: income.category_code.trim(),
          description: income.description.trim(), occurred_at: occurredAt.toISOString(), idempotency_key: key,
        }),
      });
      setIncome(emptyIncome); setIdempotencyKey(""); setNotice("Pemasukan berhasil dicatat ke buku kas.");
      await loadEntries(periodID);
    } catch (cause) { setError(errorMessage(cause)); }
    finally { setSaving(false); }
  }

  async function toggleHistory(transactionID: string) {
    const opening = !historyOpen[transactionID];
    setHistoryOpen((current) => ({ ...current, [transactionID]: opening }));
    if (!opening || history[transactionID]) return;
    try {
      const response = await apiRequest<ListResponse<CashbookEvent>>(
        "/api/v1/operations/periods/" + encodeURIComponent(periodID) + "/cashbook/" + encodeURIComponent(transactionID) + "/history",
      );
      setHistory((current) => ({ ...current, [transactionID]: response.items }));
    } catch (cause) {
      setError(errorMessage(cause)); setHistoryOpen((current) => ({ ...current, [transactionID]: false }));
    }
  }

  async function reverseIncome(entry: CashbookEntry, event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const draft = reversalDrafts[entry.id] ?? { reason: "", occurred_at: "", confirmed: false };
    const occurredAt = new Date(draft.occurred_at);
    if (!periodID || !draft.reason.trim() || !Number.isFinite(occurredAt.getTime()) || !draft.confirmed || saving) {
      setError("Isi alasan, waktu reversal, dan konfirmasi sebelum melanjutkan."); return;
    }
    const key = reversalKeys[entry.id] ?? "cashbook-reversal-" + crypto.randomUUID();
    setReversalKeys((current) => ({ ...current, [entry.id]: key }));
    setSaving(true); setError(""); setNotice("");
    try {
      const result = await apiRequest<{ id: string; transaction_number: number; transaction_type: string }>(
        "/api/v1/operations/periods/" + encodeURIComponent(periodID) + "/cashbook/" + encodeURIComponent(entry.id) + "/reverse",
        { method: "POST", body: JSON.stringify({ reason: draft.reason.trim(), occurred_at: occurredAt.toISOString(), idempotency_key: key }) },
      );
      setNotice("Pemasukan #" + entry.transaction_number + " dibalik melalui transaksi reversal #" + result.transaction_number + ". Riwayat asli tetap dipertahankan.");
      setReversalOpen((current) => ({ ...current, [entry.id]: false }));
      setReversalDrafts((current) => { const next = { ...current }; delete next[entry.id]; return next; });
      setReversalKeys((current) => { const next = { ...current }; delete next[entry.id]; return next; });
      await loadEntries(periodID);
    } catch (cause) { setError(errorMessage(cause)); }
    finally { setSaving(false); }
  }

  return (
    <main className="auth-page directory-page">
      <section className="auth-card directory-card" style={{ maxWidth: "1180px" }}>
        <a className="auth-brand" href="/">OWEB</a>
        <a className="directory-back-link" href="/operations/finance">← Ruang Kerja Finance</a><nav aria-label="Modul Finance"><a href="/operations/budgets">Anggaran</a> · <a href="/operations/fund-requests">Permintaan dana</a> · <a href="/operations/finance/reports">Laporan</a></nav>
        <p className="auth-eyebrow">Finance · Buku Kas</p>
        <h1>Buku Kas</h1>
        <p className="auth-description">Ledger per periode dengan saldo terpisah menurut akun dan mata uang. Riwayat transaksi bersifat append-only.</p>

        {loadingPeriods ? <p role="status">Memuat periode yang dapat diakses…</p> : (
          <section className="member-detail-section" aria-label="Pilih periode buku kas">
            <label htmlFor="cashbook-period">Periode</label>
            <select id="cashbook-period" value={periodID} onChange={(event) => {
              setPeriodID(event.target.value); setHistory({}); setHistoryOpen({}); setReversalOpen({}); setReversalDrafts({}); setReversalKeys({}); setNotice("");
            }}>
              <option value="">Pilih periode…</option>
              {periods.map((period) => <option key={period.id} value={period.id}>{period.period_code} · {period.name} ({period.status})</option>)}
            </select>
            {periods.length === 0 && <p className="directory-empty">Tidak ada periode yang dapat diakses dengan izin finance.cashbook.read.</p>}
          </section>
        )}

        {error && <p className="auth-error" role="alert">{error} {error.includes("Sesi login") && <a href="/login">Masuk kembali</a>}</p>}
        {notice && <p className="auth-note" role="status">{notice}</p>}

        {selectedPeriod && selectedPeriod.status !== "archived" && (
          <section className="member-detail-section" aria-label="Catat pemasukan">
            <h2>Catat pemasukan</h2>
            <p className="auth-note">Kode akun dan kategori harus diisi eksplisit sesuai kebijakan organisasi. Tidak ada nilai akun/kategori bawaan.</p>
            <form className="auth-form" onSubmit={postIncome}>
              <label htmlFor="cashbook-amount">Nominal</label>
              <input id="cashbook-amount" type="number" min="1" step="1" required value={income.amount} onChange={(event) => setIncome((current) => ({ ...current, amount: event.target.value }))} />
              <label htmlFor="cashbook-currency">Mata uang (kode ISO)</label>
              <input id="cashbook-currency" maxLength={3} minLength={3} required value={income.currency_code} onChange={(event) => setIncome((current) => ({ ...current, currency_code: event.target.value.toUpperCase() }))} />
              <label htmlFor="cashbook-account">Kode akun</label>
              <input id="cashbook-account" maxLength={48} required value={income.account_code} onChange={(event) => setIncome((current) => ({ ...current, account_code: event.target.value }))} />
              <label htmlFor="cashbook-category">Kode kategori</label>
              <input id="cashbook-category" maxLength={48} required value={income.category_code} onChange={(event) => setIncome((current) => ({ ...current, category_code: event.target.value }))} />
              <label htmlFor="cashbook-description">Keterangan</label>
              <textarea id="cashbook-description" maxLength={2000} required value={income.description} onChange={(event) => setIncome((current) => ({ ...current, description: event.target.value }))} />
              <label htmlFor="cashbook-occurred-at">Waktu transaksi</label>
              <input id="cashbook-occurred-at" type="datetime-local" required value={income.occurred_at} onChange={(event) => setIncome((current) => ({ ...current, occurred_at: event.target.value }))} />
              <button type="submit" disabled={saving}>{saving ? "Menyimpan…" : "Catat pemasukan"}</button>
            </form>
          </section>
        )}

        {selectedPeriod && (
          <section className="member-detail-section" aria-label="Daftar transaksi buku kas">
            <div className="directory-pagination">
              <h2>Transaksi</h2>
              <button type="button" onClick={() => void loadEntries(periodID)} disabled={loadingEntries}>{loadingEntries ? "Memuat…" : "Muat ulang"}</button>
            </div>
            {loadingEntries ? <p role="status">Memuat transaksi…</p> : entries.length === 0 ? (
              <p className="directory-empty">Belum ada transaksi pada periode ini.</p>
            ) : (
              <div style={{ overflowX: "auto" }}>
                <table>
                  <thead><tr><th>No.</th><th>Waktu</th><th>Arah</th><th>Nominal</th><th>Saldo berjalan</th><th>Akun / Kategori</th><th>Keterangan</th><th>Aksi</th></tr></thead>
                  <tbody>
                    {entries.map((entry) => (
                      <tr key={entry.id}>
                        <td>{entry.transaction_number}</td><td>{formatDate(entry.occurred_at)}</td>
                        <td>{entry.direction === "in" ? "Masuk" : "Keluar"} · {entry.transaction_type}</td>
                        <td>{formatAmount(entry.amount, entry.currency_code)}</td><td>{formatAmount(entry.running_balance, entry.currency_code)}</td>
                        <td>{entry.account_code}<br />{entry.category_code}</td><td>{entry.description}</td>
                        <td><button type="button" onClick={() => void toggleHistory(entry.id)}>{historyOpen[entry.id] ? "Tutup riwayat" : "Riwayat"}</button>
                          {entry.transaction_type === "income" && !entries.some((candidate) => candidate.reverses_transaction_id === entry.id) && <button type="button" onClick={() => setReversalOpen((current) => ({ ...current, [entry.id]: !current[entry.id] }))}>{reversalOpen[entry.id] ? "Tutup reversal" : "Buat reversal"}</button>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {entries.filter((entry) => historyOpen[entry.id]).map((entry) => (
                  <section key={entry.id} className="member-detail-section" aria-label={"Riwayat transaksi " + entry.transaction_number}>
                    <h3>Riwayat transaksi #{entry.transaction_number}</h3>
                    {(history[entry.id] ?? []).map((item) => <p key={item.id}><strong>{item.event_type}</strong> · {formatDate(item.created_at)} · {item.actor_user_id}</p>)}
                  </section>
                ))}
                {entries.filter((entry) => reversalOpen[entry.id] && entry.transaction_type === "income").map((entry) => {
                  const draft = reversalDrafts[entry.id] ?? { reason: "", occurred_at: "", confirmed: false };
                  return <section key={entry.id} className="member-detail-section" aria-label={"Form reversal transaksi " + entry.transaction_number}>
                    <h3>Reversal pemasukan #{entry.transaction_number}</h3>
                    <p>Reversal membuat transaksi baru dengan arah berlawanan. Transaksi asli tidak dihapus atau diubah. Reversal hanya dapat dibuat satu kali.</p>
                    <form className="auth-form" onSubmit={(event) => void reverseIncome(entry, event)}>
                      <label htmlFor={"cashbook-reversal-reason-" + entry.id}>Alasan reversal</label>
                      <textarea id={"cashbook-reversal-reason-" + entry.id} maxLength={1900} required value={draft.reason} onChange={(event) => setReversalDrafts((current) => ({ ...current, [entry.id]: { ...draft, reason: event.target.value } }))} />
                      <label htmlFor={"cashbook-reversal-time-" + entry.id}>Waktu reversal</label>
                      <input id={"cashbook-reversal-time-" + entry.id} type="datetime-local" required value={draft.occurred_at} onChange={(event) => setReversalDrafts((current) => ({ ...current, [entry.id]: { ...draft, occurred_at: event.target.value } }))} />
                      <label><input type="checkbox" checked={draft.confirmed} onChange={(event) => setReversalDrafts((current) => ({ ...current, [entry.id]: { ...draft, confirmed: event.target.checked } }))} /> Saya memahami reversal menambah transaksi baru dan tidak mengubah transaksi asli.</label>
                      <button type="submit" disabled={saving || !draft.reason.trim() || !draft.occurred_at || !draft.confirmed}>{saving ? "Memproses…" : "Konfirmasi reversal"}</button>
                    </form>
                  </section>;
                })}
              </div>
            )}
          </section>
        )}
        <p className="placement-footnote">Setiap pembacaan dan penulisan tetap divalidasi API berdasarkan permission serta periode tersimpan. Halaman ini tidak membuat transfer bank, iuran otomatis, katalog akun, atau perubahan transaksi lama.</p>
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
