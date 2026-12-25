"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";

type Period = { id: string; period_code: string; name: string; starts_on: string; ends_on?: string; status: string };
type CashbookEntry = {
  id: string; transaction_number: number; transaction_type: string; direction: "in" | "out";
  amount: string; currency_code: string; account_code: string; category_code: string;
  description: string; occurred_at: string; created_by: string; created_at: string;
  running_balance: string; source_fund_request_id?: string; reverses_transaction_id?: string;
};
type CashbookEvent = { id: string; event_type: string; after_state: Record<string, unknown>; actor_user_id: string; created_at: string };
type ListResponse<T> = { items: T[]; limit?: number; offset?: number; has_more?: boolean };
type IncomeDraft = { amount: string; currency_code: string; account_code: string; category_code: string; description: string; occurred_at: string };
type ReversalDraft = { reason: string; occurred_at: string; confirmed: boolean };
type AdjustmentDraft = { amount: string; direction: "in" | "out"; currency_code: string; account_code: string; category_code: string; description: string; reason: string; occurred_at: string };

class ApiError extends Error {
  constructor(readonly status: number) { super("Permintaan gagal (HTTP " + status + ")."); }
}

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");
const emptyIncome: IncomeDraft = { amount: "", currency_code: "", account_code: "", category_code: "", description: "", occurred_at: "" };
const emptyAdjustment: AdjustmentDraft = { amount: "", direction: "out", currency_code: "", account_code: "", category_code: "", description: "", reason: "", occurred_at: "" };
const CASHBOOK_PAGE_SIZE = 100;
const CASHBOOK_MAX_OFFSET = 10000;

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(API_BASE + path, {
    ...init, credentials: "include", cache: "no-store",
    headers: { Accept: "application/json", ...(init?.body ? { "Content-Type": "application/json" } : {}), ...init?.headers },
  });
  if (!response.ok) throw new ApiError(response.status);
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

function localDateKey(value: string): string {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "";
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return year + "-" + month + "-" + day;
}

function formatDate(value: string): string {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return value;
  return new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" }).format(date);
}
function formatAmount(value: number | string | bigint, currency: string): string {
  const integer = typeof value === "bigint" ? value : BigInt(value);
  return new Intl.NumberFormat("id-ID").format(integer) + " " + currency;
}
function compareIntegerStrings(a: string, b: string): number {
  const left = BigInt(a);
  const right = BigInt(b);
  return left < right ? -1 : left > right ? 1 : 0;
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
  const [entryOffset, setEntryOffset] = useState(0);
  const [hasMoreEntries, setHasMoreEntries] = useState(false);
  const entryLoadSequence = useRef(0);
  const [income, setIncome] = useState<IncomeDraft>(emptyIncome);
  const [adjustment, setAdjustment] = useState<AdjustmentDraft>(emptyAdjustment);
  const [adjustmentKey, setAdjustmentKey] = useState("");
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
  const [ledgerSearch, setLedgerSearch] = useState("");
  const [ledgerDirection, setLedgerDirection] = useState("all");
  const [ledgerType, setLedgerType] = useState("all");
  const [ledgerCurrency, setLedgerCurrency] = useState("all");
  const [ledgerAccount, setLedgerAccount] = useState("all");
  const [ledgerCategory, setLedgerCategory] = useState("all");
  const [ledgerFrom, setLedgerFrom] = useState("");
  const [ledgerTo, setLedgerTo] = useState("");
  const [ledgerSort, setLedgerSort] = useState("newest");
  const selectedPeriod = useMemo(() => periods.find((period) => period.id === periodID), [periods, periodID]);

  const filteredEntries = entries.filter((entry) => {
    const query = ledgerSearch.trim().toLocaleLowerCase("id-ID");
    const matchesSearch = !query || [
      String(entry.transaction_number), entry.description, entry.account_code, entry.category_code,
      entry.transaction_type, entry.direction === "in" ? "masuk" : "keluar",
    ].some((value) => value.toLocaleLowerCase("id-ID").includes(query));
    const date = localDateKey(entry.occurred_at);
    return matchesSearch &&
      (ledgerDirection === "all" || entry.direction === ledgerDirection) &&
      (ledgerType === "all" || entry.transaction_type === ledgerType) &&
      (ledgerCurrency === "all" || entry.currency_code === ledgerCurrency) &&
      (ledgerAccount === "all" || entry.account_code === ledgerAccount) &&
      (ledgerCategory === "all" || entry.category_code === ledgerCategory) &&
      (!ledgerFrom || (date !== "" && date >= ledgerFrom)) &&
      (!ledgerTo || (date !== "" && date <= ledgerTo));
  }).sort((a, b) => {
    if (ledgerSort === "oldest") return a.occurred_at.localeCompare(b.occurred_at) || a.transaction_number - b.transaction_number || a.id.localeCompare(b.id);
    if (ledgerSort === "amount_desc") return compareIntegerStrings(b.amount, a.amount) || b.transaction_number - a.transaction_number || a.id.localeCompare(b.id);
    if (ledgerSort === "amount_asc") return compareIntegerStrings(a.amount, b.amount) || a.transaction_number - b.transaction_number || a.id.localeCompare(b.id);
    if (ledgerSort === "number_asc") return a.transaction_number - b.transaction_number || a.id.localeCompare(b.id);
    return b.occurred_at.localeCompare(a.occurred_at) || b.transaction_number - a.transaction_number || a.id.localeCompare(b.id);
  });
  const ledgerAmountsValid = filteredEntries.every((entry) => /^\d+$/.test(entry.amount));
  const hasLedgerFilters = ledgerSearch.trim() !== "" || ledgerDirection !== "all" || ledgerType !== "all" ||
    ledgerCurrency !== "all" || ledgerAccount !== "all" || ledgerCategory !== "all" || ledgerFrom !== "" || ledgerTo !== "";
  const ledgerSummary = filteredEntries.reduce<Record<string, { incoming: bigint; outgoing: bigint; count: number }>>((summary, entry) => {
    const currency = entry.currency_code;
    const current = summary[currency] ?? { incoming: BigInt(0), outgoing: BigInt(0), count: 0 };
    current.count += 1;
    if (/^\d+$/.test(entry.amount)) {
      if (entry.direction === "in") current.incoming = current.incoming + BigInt(entry.amount);
      else current.outgoing = current.outgoing + BigInt(entry.amount);
    }
    summary[currency] = current;
    return summary;
  }, {});
  function resetLedgerFilters() {
    setLedgerSearch(""); setLedgerDirection("all"); setLedgerType("all"); setLedgerCurrency("all");
    setLedgerAccount("all"); setLedgerCategory("all"); setLedgerFrom(""); setLedgerTo(""); setLedgerSort("newest");
  }
  function exportLedgerCSV() {
    const fields = ["No. transaksi", "Waktu", "Arah", "Jenis", "Nominal", "Mata uang", "Kode akun", "Kode kategori", "Keterangan"];
    const cell = (value: string | number) => {
      let text = String(value ?? "");
      if (/^[\s\u0000-\u001f]*[=+@-]/.test(text)) text = "'" + text;
      return '"' + text.replace(/"/g, '""') + '"';
    };
    const rows = filteredEntries.map((entry) => [
      entry.transaction_number, Number.isFinite(new Date(entry.occurred_at).getTime()) ? new Date(entry.occurred_at).toISOString() : entry.occurred_at, entry.direction === "in" ? "Masuk" : "Keluar",
      entry.transaction_type, entry.amount, entry.currency_code, entry.account_code, entry.category_code, entry.description,
    ]);
    const csv = "\uFEFF" + [fields, ...rows].map((row) => row.map(cell).join(",")).join("\r\n") + "\r\n";
    const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
    const anchor = document.createElement("a"); anchor.href = url; anchor.download = "buku-kas-transaksi.csv";
    document.body.appendChild(anchor); anchor.click(); anchor.remove(); URL.revokeObjectURL(url);
  }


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

  const loadEntries = useCallback(async (targetPeriodID: string, offset = 0) => {
    const sequence = ++entryLoadSequence.current;
    if (!targetPeriodID) { setEntries([]); setHasMoreEntries(false); setLoadingEntries(false); return; }
    setLoadingEntries(true); setError("");
    try {
      const query = "?limit=" + CASHBOOK_PAGE_SIZE + "&offset=" + offset;
      const response = await apiRequest<ListResponse<CashbookEntry>>("/api/v1/operations/periods/" + encodeURIComponent(targetPeriodID) + "/cashbook" + query);
      if (sequence === entryLoadSequence.current) {
        setEntries(response.items);
        setHasMoreEntries(response.has_more === true);
      }
    } catch (cause) {
      if (sequence === entryLoadSequence.current) { setEntries([]); setHasMoreEntries(false); setError(errorMessage(cause)); }
    } finally {
      if (sequence === entryLoadSequence.current) setLoadingEntries(false);
    }
  }, []);

  useEffect(() => { void loadPeriods(); }, [loadPeriods]);
  useEffect(() => { void loadEntries(periodID, entryOffset); }, [loadEntries, periodID, entryOffset]);

  async function postIncome(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!periodID || saving) return;
    const amountText = income.amount.trim();
    const occurredAt = new Date(income.occurred_at);
    let amount: bigint;
    try {
      if (!/^[0-9]+$/.test(amountText)) throw new Error("invalid integer");
      amount = BigInt(amountText);
    } catch {
      setError("Nominal harus bilangan bulat positif dalam rentang BIGINT."); return;
    }
    if (amount <= BigInt(0) || amount > BigInt("9223372036854775807") || !Number.isFinite(occurredAt.getTime())) {
      setError("Nominal harus bilangan bulat positif dalam rentang BIGINT dan waktu transaksi harus valid."); return;
    }
    const key = idempotencyKey || "cashbook-income-" + crypto.randomUUID();
    setIdempotencyKey(key); setSaving(true); setError(""); setNotice("");
    try {
      await apiRequest("/api/v1/operations/periods/" + encodeURIComponent(periodID) + "/cashbook/income", {
        method: "POST",
        body: JSON.stringify({
          amount: amount.toString(), currency_code: income.currency_code.trim().toUpperCase(),
          account_code: income.account_code.trim(), category_code: income.category_code.trim(),
          description: income.description.trim(), occurred_at: occurredAt.toISOString(), idempotency_key: key,
        }),
      });
      setIncome(emptyIncome); setIdempotencyKey(""); setNotice("Pemasukan berhasil dicatat ke buku kas.");
      setEntryOffset(0);
      await loadEntries(periodID, 0);
    } catch (cause) { setError(errorMessage(cause)); }
    finally { setSaving(false); }
  }

  async function postAdjustment(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!periodID || saving) return;
    const amountText = adjustment.amount.trim();
    const occurredAt = new Date(adjustment.occurred_at);
    let amount: bigint;
    try {
      if (!/^[0-9]+$/.test(amountText)) throw new Error("invalid integer");
      amount = BigInt(amountText);
    } catch {
      setError("Nominal penyesuaian harus bilangan bulat positif dalam rentang BIGINT."); return;
    }
    if (amount <= BigInt(0) || amount > BigInt("9223372036854775807") ||
        !Number.isFinite(occurredAt.getTime()) || !adjustment.reason.trim()) {
      setError("Isi nominal positif, alasan, dan waktu transaksi yang valid."); return;
    }
    const key = adjustmentKey || "cashbook-adjustment-" + crypto.randomUUID();
    setAdjustmentKey(key); setSaving(true); setError(""); setNotice("");
    try {
      const result = await apiRequest<{ transaction_number: number }>(
        "/api/v1/operations/periods/" + encodeURIComponent(periodID) + "/cashbook/adjustments",
        { method: "POST", body: JSON.stringify({
          amount: amount.toString(), direction: adjustment.direction,
          currency_code: adjustment.currency_code.trim().toUpperCase(),
          account_code: adjustment.account_code.trim(), category_code: adjustment.category_code.trim(),
          description: adjustment.description.trim(), reason: adjustment.reason.trim(),
          occurred_at: occurredAt.toISOString(), idempotency_key: key,
        }) },
      );
      setAdjustment(emptyAdjustment); setAdjustmentKey("");
      setNotice("Penyesuaian buku kas berhasil dicatat sebagai transaksi #" + result.transaction_number + ". Riwayat sebelumnya tetap dipertahankan.");
      setEntryOffset(0);
      await loadEntries(periodID, 0);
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
      await loadEntries(periodID, entryOffset);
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
              setPeriodID(event.target.value); setEntryOffset(0); setHistory({}); setHistoryOpen({}); setReversalOpen({}); setReversalDrafts({}); setReversalKeys({}); setNotice("");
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
              <input id="cashbook-amount" type="text" inputMode="numeric" pattern="[0-9]*" required value={income.amount} onChange={(event) => setIncome((current) => ({ ...current, amount: event.target.value }))} />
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

        {selectedPeriod && selectedPeriod.status !== "archived" && (
          <section className="member-detail-section" aria-label="Catat penyesuaian buku kas">
            <h2>Catat penyesuaian</h2>
            <p className="auth-note">Penyesuaian menambahkan satu transaksi masuk atau keluar ke ledger. Ini bukan jurnal debit/kredit berpasangan. Alasan, kode akun, kategori, dan mata uang wajib diisi eksplisit; transaksi yang sudah dicatat tidak dapat diedit atau dihapus.</p>
            <form className="auth-form" onSubmit={postAdjustment}>
              <label htmlFor="cashbook-adjustment-amount">Nominal</label>
              <input id="cashbook-adjustment-amount" type="text" inputMode="numeric" pattern="[0-9]*" required value={adjustment.amount} onChange={(event) => setAdjustment((current) => ({ ...current, amount: event.target.value }))} />
              <label htmlFor="cashbook-adjustment-direction">Arah penyesuaian</label>
              <select id="cashbook-adjustment-direction" value={adjustment.direction} onChange={(event) => setAdjustment((current) => ({ ...current, direction: event.target.value as "in" | "out" }))}>
                <option value="in">Masuk</option><option value="out">Keluar</option>
              </select>
              <label htmlFor="cashbook-adjustment-currency">Mata uang (kode ISO)</label>
              <input id="cashbook-adjustment-currency" maxLength={3} minLength={3} required value={adjustment.currency_code} onChange={(event) => setAdjustment((current) => ({ ...current, currency_code: event.target.value.toUpperCase() }))} />
              <label htmlFor="cashbook-adjustment-account">Kode akun</label>
              <input id="cashbook-adjustment-account" maxLength={48} required value={adjustment.account_code} onChange={(event) => setAdjustment((current) => ({ ...current, account_code: event.target.value }))} />
              <label htmlFor="cashbook-adjustment-category">Kode kategori</label>
              <input id="cashbook-adjustment-category" maxLength={48} required value={adjustment.category_code} onChange={(event) => setAdjustment((current) => ({ ...current, category_code: event.target.value }))} />
              <label htmlFor="cashbook-adjustment-description">Keterangan</label>
              <textarea id="cashbook-adjustment-description" maxLength={1400} required value={adjustment.description} onChange={(event) => setAdjustment((current) => ({ ...current, description: event.target.value }))} />
              <label htmlFor="cashbook-adjustment-reason">Alasan penyesuaian</label>
              <textarea id="cashbook-adjustment-reason" maxLength={500} required value={adjustment.reason} onChange={(event) => setAdjustment((current) => ({ ...current, reason: event.target.value }))} />
              <label htmlFor="cashbook-adjustment-time">Waktu transaksi</label>
              <input id="cashbook-adjustment-time" type="datetime-local" required value={adjustment.occurred_at} onChange={(event) => setAdjustment((current) => ({ ...current, occurred_at: event.target.value }))} />
              <button type="submit" disabled={saving}>{saving ? "Menyimpan…" : "Catat penyesuaian"}</button>
            </form>
          </section>
        )}

        {selectedPeriod && (
          <section className="member-detail-section" aria-label="Daftar transaksi buku kas">
            <div className="directory-pagination">
              <h2>Transaksi</h2>
              <button type="button" onClick={() => void loadEntries(periodID, entryOffset)} disabled={loadingEntries}>{loadingEntries ? "Memuat…" : "Muat ulang"}</button>
            </div>
            <div className="directory-summary" aria-label="Ringkasan transaksi terlihat">
              <p>Halaman <strong>{Math.floor(entryOffset / CASHBOOK_PAGE_SIZE) + 1}</strong> · Dimuat: <strong>{entries.length}</strong> · Cocok di halaman ini: <strong>{filteredEntries.length}</strong></p>
              <p>Filter dan ekspor CSV berlaku pada halaman yang sedang dimuat.</p>
              {Object.entries(ledgerSummary).sort(([a], [b]) => a.localeCompare(b)).map(([currency, summary]) => (
                <p key={currency}>{currency} · {summary.count} transaksi · Masuk {formatAmount(summary.incoming, currency)} · Keluar {formatAmount(summary.outgoing, currency)}</p>
              ))}
            </div>
            <div className="auth-form" aria-label="Filter transaksi buku kas">
              <label htmlFor="cashbook-search">Cari nomor/keterangan/akun/kategori</label><input id="cashbook-search" value={ledgerSearch} onChange={(event) => setLedgerSearch(event.target.value)} />
              <label htmlFor="cashbook-direction-filter">Arah transaksi</label><select id="cashbook-direction-filter" value={ledgerDirection} onChange={(event) => setLedgerDirection(event.target.value)}><option value="all">Semua arah</option><option value="in">Masuk</option><option value="out">Keluar</option></select>
              <label htmlFor="cashbook-type-filter">Jenis transaksi</label><select id="cashbook-type-filter" value={ledgerType} onChange={(event) => setLedgerType(event.target.value)}><option value="all">Semua jenis</option>{Array.from(new Set(entries.map((entry) => entry.transaction_type))).sort().map((value) => <option key={value} value={value}>{value}</option>)}</select>
              <label htmlFor="cashbook-currency-filter">Mata uang</label><select id="cashbook-currency-filter" value={ledgerCurrency} onChange={(event) => setLedgerCurrency(event.target.value)}><option value="all">Semua mata uang</option>{Array.from(new Set(entries.map((entry) => entry.currency_code))).sort().map((value) => <option key={value} value={value}>{value}</option>)}</select>
              <label htmlFor="cashbook-account-filter">Kode akun</label><select id="cashbook-account-filter" value={ledgerAccount} onChange={(event) => setLedgerAccount(event.target.value)}><option value="all">Semua akun</option>{Array.from(new Set(entries.map((entry) => entry.account_code))).sort().map((value) => <option key={value} value={value}>{value}</option>)}</select>
              <label htmlFor="cashbook-category-filter">Kode kategori</label><select id="cashbook-category-filter" value={ledgerCategory} onChange={(event) => setLedgerCategory(event.target.value)}><option value="all">Semua kategori</option>{Array.from(new Set(entries.map((entry) => entry.category_code))).sort().map((value) => <option key={value} value={value}>{value}</option>)}</select>
              <label htmlFor="cashbook-from">Dari tanggal</label><input id="cashbook-from" type="date" value={ledgerFrom} onChange={(event) => setLedgerFrom(event.target.value)} />
              <label htmlFor="cashbook-to">Sampai tanggal</label><input id="cashbook-to" type="date" value={ledgerTo} onChange={(event) => setLedgerTo(event.target.value)} />
              <label htmlFor="cashbook-sort">Urutkan</label><select id="cashbook-sort" value={ledgerSort} onChange={(event) => setLedgerSort(event.target.value)}><option value="newest">Terbaru</option><option value="oldest">Terlama</option><option value="amount_desc">Nominal terbesar</option><option value="amount_asc">Nominal terkecil</option><option value="number_asc">Nomor transaksi</option></select>
              <div><button type="button" onClick={resetLedgerFilters}>Reset filter</button><button type="button" onClick={exportLedgerCSV} disabled={filteredEntries.length === 0 || !ledgerAmountsValid}>Ekspor CSV halaman ini ({filteredEntries.length})</button></div>
            </div>
            <div className="directory-pagination" aria-label="Navigasi halaman transaksi">
              <button type="button" onClick={() => setEntryOffset((current) => Math.max(0, current - CASHBOOK_PAGE_SIZE))} disabled={loadingEntries || entryOffset === 0}>Sebelumnya</button>
              <span>Halaman {Math.floor(entryOffset / CASHBOOK_PAGE_SIZE) + 1}</span>
              <button type="button" onClick={() => setEntryOffset((current) => current + CASHBOOK_PAGE_SIZE)} disabled={loadingEntries || !hasMoreEntries || entryOffset >= CASHBOOK_MAX_OFFSET}>Berikutnya</button>
            </div>
            {hasMoreEntries && entryOffset >= CASHBOOK_MAX_OFFSET && <p role="status">Batas penelusuran halaman tercapai. Gunakan laporan Finance untuk rentang data yang lebih luas.</p>}
            {!ledgerAmountsValid && filteredEntries.length > 0 && <p role="alert">Ekspor dinonaktifkan karena format nominal transaksi tidak valid.</p>}
            {loadingEntries ? <p role="status">Memuat transaksi…</p> : entries.length === 0 && !hasLedgerFilters ? (
              <p className="directory-empty">Belum ada transaksi pada periode ini.</p>
            ) : filteredEntries.length === 0 ? (
              <p className="directory-empty">Tidak ada transaksi yang cocok dengan filter.</p>
            ) : (
              <div style={{ overflowX: "auto" }}>
                <table>
                  <thead><tr><th>No.</th><th>Waktu</th><th>Arah</th><th>Nominal</th><th>Saldo berjalan</th><th>Akun / Kategori</th><th>Keterangan</th><th>Aksi</th></tr></thead>
                  <tbody>
                    {filteredEntries.map((entry) => (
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
                {filteredEntries.filter((entry) => historyOpen[entry.id]).map((entry) => (
                  <section key={entry.id} className="member-detail-section" aria-label={"Riwayat transaksi " + entry.transaction_number}>
                    <h3>Riwayat transaksi #{entry.transaction_number}</h3>
                    {(history[entry.id] ?? []).map((item) => <p key={item.id}><strong>{item.event_type}</strong> · {formatDate(item.created_at)} · {item.actor_user_id}</p>)}
                  </section>
                ))}
                {filteredEntries.filter((entry) => reversalOpen[entry.id] && entry.transaction_type === "income").map((entry) => {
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
