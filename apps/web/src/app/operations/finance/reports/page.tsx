"use client";
import { useCallback, useEffect, useMemo, useState } from "react";

type Period={id:string;period_code:string;name:string;status:string};
type Total={currency_code:string;direction:"in"|"out";transaction_count:number;amount:string};
type Breakdown=Total&{account_code:string;category_code:string};
type Monthly=Total&{month:string};
type Report={period_id:string;from:string|null;to:string|null;totals:Total[];by_account_category:Breakdown[];by_month:Monthly[]};
const API=(process.env.NEXT_PUBLIC_OWEB_API_URL??"").replace(/\/$/,"");
async function get<T>(path:string):Promise<T>{
 const response=await fetch(API+path,{credentials:"include",cache:"no-store",headers:{Accept:"application/json"}});
 if(!response.ok) throw new Error(response.status===401?"Sesi login berakhir.":response.status===403?"Tidak memiliki izin membaca laporan buku kas.":"Laporan gagal dimuat (HTTP "+response.status+").");
 return await response.json() as T;
}
function money(n:string,c:string){return new Intl.NumberFormat("id-ID",{maximumFractionDigits:0}).format(BigInt(n))+" "+c;}
function cell(value:unknown){let s=String(value??"");if(/^[\s]*[=+@-]/.test(s)||/^[\t\r]/.test(s))s="'"+s;return '"'+s.replace(/"/g,'""')+'"';}
function startISO(s:string){return new Date(s+"T00:00:00").toISOString();}
function endISO(s:string){const d=new Date(s+"T00:00:00");d.setDate(d.getDate()+1);return d.toISOString();}

export default function CashbookReportsPage(){
 const [periods,setPeriods]=useState<Period[]>([]),[periodID,setPeriodID]=useState("");
 const [from,setFrom]=useState(""),[to,setTo]=useState(""),[direction,setDirection]=useState("all"),[currency,setCurrency]=useState("all"),[account,setAccount]=useState("");
 const [report,setReport]=useState<Report|null>(null),[loading,setLoading]=useState(true),[error,setError]=useState("");
 const load=useCallback(async()=>{
  if(!periodID){setReport(null);return;}
  if(from&&to&&from>to){setError("Tanggal awal tidak boleh melewati tanggal akhir.");return;}
  setLoading(true);setError("");
  try{const q=new URLSearchParams();if(from)q.set("from",startISO(from));if(to)q.set("to",endISO(to));setReport(await get<Report>("/api/v1/operations/periods/"+encodeURIComponent(periodID)+"/cashbook/report"+(q.toString()?"?"+q.toString():"")));}
  catch(e){setReport(null);setError(e instanceof Error?e.message:"Gagal memuat laporan.");}finally{setLoading(false);}
 },[periodID,from,to]);
 useEffect(()=>{void get<{items:Period[]}>("/api/v1/operations/finance/periods?permission=finance.cashbook.read").then(x=>{setPeriods(x.items);setPeriodID(x.items[0]?.id??"");}).catch(e=>setError(e instanceof Error?e.message:"Gagal memuat periode.")).finally(()=>setLoading(false));},[]);
 useEffect(()=>{if(periodID)void load();},[periodID,load]);
 const currencies=useMemo(()=>Array.from(new Set((report?.totals??[]).map(x=>x.currency_code))).sort(),[report]);
 const totals=(report?.totals??[]).filter(x=>(direction==="all"||x.direction===direction)&&(currency==="all"||x.currency_code===currency));
 const details=(report?.by_account_category??[]).filter(x=>(direction==="all"||x.direction===direction)&&(currency==="all"||x.currency_code===currency)&&(!account.trim()||(x.account_code+" "+x.category_code).toLowerCase().includes(account.trim().toLowerCase())));
 const months=(report?.by_month??[]).filter(x=>(direction==="all"||x.direction===direction)&&(currency==="all"||x.currency_code===currency));
 function exportCSV(){if(!report)return;const rows:unknown[][]=[["Laporan Buku Kas OWEB"],["Periode",periods.find(x=>x.id===periodID)?.name??periodID],["Dari",from||"Semua tanggal"],["Sampai",to||"Semua tanggal"],[],["Mata uang","Arah","Transaksi","Nominal"],...totals.map(x=>[x.currency_code,x.direction==="in"?"Masuk":"Keluar",x.transaction_count,x.amount]),[],["Akun","Kategori","Mata uang","Arah","Transaksi","Nominal"],...details.map(x=>[x.account_code,x.category_code,x.currency_code,x.direction==="in"?"Masuk":"Keluar",x.transaction_count,x.amount]),[],["Bulan (UTC)","Mata uang","Arah","Transaksi","Nominal"],...months.map(x=>[x.month,x.currency_code,x.direction==="in"?"Masuk":"Keluar",x.transaction_count,x.amount])];const blob=new Blob(["\uFEFF"+rows.map(r=>r.map(cell).join(",")).join("\r\n")],{type:"text/csv;charset=utf-8"});const href=URL.createObjectURL(blob);const a=document.createElement("a");a.href=href;a.download="laporan-buku-kas.csv";document.body.appendChild(a);a.click();a.remove();URL.revokeObjectURL(href);}
 return <main className="auth-page directory-page"><section className="auth-card directory-card" style={{maxWidth:"1180px"}}>
 <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/finance">← Ruang Kerja Finance</a><nav aria-label="Modul Finance"><a href="/operations/cashbook">Buku Kas</a> · <a href="/operations/budgets">Anggaran</a> · <a href="/operations/finance/budget-vs-actual">Budget vs Actual</a> · <a href="/operations/fund-requests">Permintaan dana</a></nav>
 <p className="auth-eyebrow">Finance · Laporan</p><h1>Laporan Buku Kas</h1><p className="auth-description">Agregasi seluruh transaksi ledger; mata uang tidak pernah dijumlahkan satu sama lain.</p>
 <section className="member-detail-section" aria-label="Filter laporan">
 <label htmlFor="report-period">Periode</label><select id="report-period" value={periodID} onChange={e=>setPeriodID(e.target.value)}><option value="">Pilih periode…</option>{periods.map(x=><option key={x.id} value={x.id}>{x.period_code} · {x.name} ({x.status})</option>)}</select>
 <label htmlFor="report-from">Dari tanggal</label><input id="report-from" type="date" value={from} onChange={e=>setFrom(e.target.value)}/>
 <label htmlFor="report-to">Sampai tanggal</label><input id="report-to" type="date" value={to} onChange={e=>setTo(e.target.value)}/>
 <button type="button" onClick={()=>void load()} disabled={loading||!periodID}>Terapkan filter</button><button type="button" onClick={()=>{setFrom("");setTo("");setDirection("all");setCurrency("all");setAccount("");}}>Reset filter</button><button type="button" onClick={exportCSV} disabled={!report}>Ekspor CSV</button></section>
 {error&&<p className="auth-error" role="alert">{error}</p>}{loading&&<p role="status">Memuat laporan…</p>}{!loading&&periods.length===0&&!error&&<p className="directory-empty">Tidak ada periode dengan izin finance.cashbook.read.</p>}
 {!loading&&report&&<><section className="member-detail-section" aria-label="Filter tampilan"><label htmlFor="report-direction">Arah</label><select id="report-direction" value={direction} onChange={e=>setDirection(e.target.value)}><option value="all">Semua</option><option value="in">Masuk</option><option value="out">Keluar</option></select><label htmlFor="report-currency">Mata uang</label><select id="report-currency" value={currency} onChange={e=>setCurrency(e.target.value)}><option value="all">Semua</option>{currencies.map(x=><option key={x}>{x}</option>)}</select><label htmlFor="report-account">Cari akun/kategori</label><input id="report-account" value={account} onChange={e=>setAccount(e.target.value)} placeholder="Kode akun atau kategori"/></section>
 <section className="member-detail-section" aria-label="Ringkasan"><h2>Ringkasan</h2>{totals.length===0?<p className="directory-empty">Tidak ada transaksi untuk filter ini.</p>:<div style={{display:"grid",gridTemplateColumns:"repeat(auto-fit,minmax(220px,1fr))",gap:"1rem"}}>{totals.map(x=><article key={x.currency_code+x.direction} className="member-detail-section"><h3>{x.direction==="in"?"Total masuk":"Total keluar"} · {x.currency_code}</h3><p>{money(x.amount,x.currency_code)}</p><p>{x.transaction_count} transaksi</p></article>)}</div>}</section>
 <section className="member-detail-section" aria-label="Rincian akun kategori"><h2>Rincian akun dan kategori</h2>{details.length===0?<p className="directory-empty">Tidak ada rincian.</p>:<div style={{overflowX:"auto"}}><table><thead><tr><th>Akun</th><th>Kategori</th><th>Mata uang</th><th>Arah</th><th>Transaksi</th><th>Nominal</th></tr></thead><tbody>{details.map(x=><tr key={[x.currency_code,x.direction,x.account_code,x.category_code].join(":")}><td>{x.account_code}</td><td>{x.category_code}</td><td>{x.currency_code}</td><td>{x.direction==="in"?"Masuk":"Keluar"}</td><td>{x.transaction_count}</td><td>{money(x.amount,x.currency_code)}</td></tr>)}</tbody></table></div>}</section>
 <section className="member-detail-section" aria-label="Tren bulanan"><h2>Tren bulanan (UTC)</h2>{months.length===0?<p className="directory-empty">Belum ada transaksi.</p>:<div style={{overflowX:"auto"}}><table><thead><tr><th>Bulan</th><th>Mata uang</th><th>Arah</th><th>Transaksi</th><th>Nominal</th></tr></thead><tbody>{months.map(x=><tr key={[x.month,x.currency_code,x.direction].join(":")}><td>{x.month}</td><td>{x.currency_code}</td><td>{x.direction==="in"?"Masuk":"Keluar"}</td><td>{x.transaction_count}</td><td>{money(x.amount,x.currency_code)}</td></tr>)}</tbody></table></div>}</section></>}
 <p className="placement-footnote">Laporan ini hanya agregasi Cashbook, bukan laporan iuran, rekonsiliasi bank, atau budget-vs-actual. Tidak ada kebijakan nominal iuran, cadence, jatuh tempo, pengecualian, denda, maupun katalog akun yang diasumsikan.</p>
 </section><footer className="auth-footer">OWEB · Versi pengembangan</footer></main>;
}
