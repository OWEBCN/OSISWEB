"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

type Period={id:string;period_code:string;name:string;status:string};
type Item={currency_code:string;category_code:string;planned_amount:string;actual_amount:string;variance_amount:string;budget_line_count:number;transaction_count:number;has_budget:boolean;has_actual:boolean};
type Report={period_id:string;matching:string;budget_basis:string;actual_basis:string;items:Item[]};
const API=(process.env.NEXT_PUBLIC_OWEB_API_URL??"").replace(/\/$/,"");
async function get<T>(path:string):Promise<T>{
 const response=await fetch(API+path,{credentials:"include",cache:"no-store",headers:{Accept:"application/json"}});
 if(!response.ok)throw new Error(response.status===401?"Sesi login berakhir.":response.status===403?"Perlu izin finance.budget.read dan finance.cashbook.read pada periode yang sama.":"Laporan gagal dimuat (HTTP "+response.status+").");
 return await response.json() as T;
}
function money(value:string,currency:string){return new Intl.NumberFormat("id-ID",{maximumFractionDigits:0}).format(BigInt(value))+" "+currency;}
function csvCell(value:unknown){let text=String(value??"");if(/^[\s]*[=+@-]/.test(text)||/^[\t\r]/.test(text))text="'"+text;return '"'+text.replace(/"/g,'""')+'"';}

export default function BudgetActualPage(){
 const [periods,setPeriods]=useState<Period[]>([]),[periodID,setPeriodID]=useState("");
 const [report,setReport]=useState<Report|null>(null),[loading,setLoading]=useState(true),[error,setError]=useState("");
 const [currency,setCurrency]=useState("all"),[category,setCategory]=useState(""),[coverage,setCoverage]=useState("all");
 const load=useCallback(async()=>{
  if(!periodID){setReport(null);return;}
  setLoading(true);setError("");
  try{setReport(await get<Report>("/api/v1/operations/periods/"+encodeURIComponent(periodID)+"/budgets/actuals"));}
  catch(e){setReport(null);setError(e instanceof Error?e.message:"Gagal memuat laporan.");}
  finally{setLoading(false);}
 },[periodID]);
 useEffect(()=>{void get<{items:Period[]}>("/api/v1/operations/finance/periods?permission=finance.budget.read").then(x=>{setPeriods(x.items);setPeriodID(x.items[0]?.id??"");}).catch(e=>setError(e instanceof Error?e.message:"Gagal memuat periode.")).finally(()=>setLoading(false));},[]);
 useEffect(()=>{if(periodID)void load();},[periodID,load]);
 const currencies=useMemo(()=>Array.from(new Set((report?.items??[]).map(x=>x.currency_code))).sort(),[report]);
 const visible=(report?.items??[]).filter(x=>(currency==="all"||x.currency_code===currency)&&(!category.trim()||x.category_code.toLowerCase().includes(category.trim().toLowerCase()))&&(coverage==="all"||(coverage==="budget"&&x.has_budget)||(coverage==="actual"&&x.has_actual)||(coverage==="both"&&x.has_budget&&x.has_actual)));
 const totals=useMemo(()=>{const result=new Map<string,{planned:bigint;actual:bigint;variance:bigint;categories:number}>();for(const x of visible){const current=result.get(x.currency_code)??{planned:BigInt(0),actual:BigInt(0),variance:BigInt(0),categories:0};current.planned+=BigInt(x.planned_amount);current.actual+=BigInt(x.actual_amount);current.variance+=BigInt(x.variance_amount);current.categories++;result.set(x.currency_code,current);}return Array.from(result.entries()).sort((a,b)=>a[0].localeCompare(b[0]));},[visible]);
 function exportCSV(){const rows:unknown[][]=[["Budget vs Actual OWEB"],["Periode",periods.find(x=>x.id===periodID)?.name??periodID],["Basis budget","Revisi approved terbaru per rencana"],["Basis aktual","Seluruh arus kas keluar pada periode"],["Pencocokan","Kode kategori dan mata uang harus sama"],[],["Mata uang","Kategori","Anggaran","Realisasi","Selisih","Jumlah baris anggaran","Jumlah transaksi","Ada anggaran","Ada realisasi"],...visible.map(x=>[x.currency_code,x.category_code,x.planned_amount,x.actual_amount,x.variance_amount,x.budget_line_count,x.transaction_count,x.has_budget?"Ya":"Tidak",x.has_actual?"Ya":"Tidak"])];const csv="\uFEFF"+rows.map(row=>row.map(csvCell).join(",")).join("\r\n");const url=URL.createObjectURL(new Blob([csv],{type:"text/csv;charset=utf-8"}));const a=document.createElement("a");a.href=url;a.download="laporan-budget-vs-actual.csv";document.body.appendChild(a);a.click();a.remove();URL.revokeObjectURL(url);}
 async function exportXLSX(){
  if(!periodID||!report)return;
  setError("");
  try{
   const params=new URLSearchParams({currency,category:category.trim(),coverage});
   const response=await fetch(API+"/api/v1/operations/periods/"+encodeURIComponent(periodID)+"/budgets/actuals/export.xlsx?"+params.toString(),{credentials:"include",cache:"no-store"});
   if(!response.ok)throw new Error(response.status===403?"Perlu izin laporan pada periode ini.":"Ekspor gagal (HTTP "+response.status+").");
   const blob=await response.blob();const url=window.URL.createObjectURL(blob);const link=document.createElement("a");
   link.href=url;link.download="laporan-budget-vs-actual.xlsx";document.body.appendChild(link);link.click();link.remove();window.URL.revokeObjectURL(url);
  }catch(e){setError(e instanceof Error?e.message:"Ekspor XLSX gagal.");}
 }
 return <main className="auth-page directory-page"><style jsx global>{`@media print{nav,button,select,input,.auth-footer,.directory-back-link{display:none!important}.auth-page{padding:0!important;background:#fff!important}.auth-card{max-width:none!important;box-shadow:none!important;border:0!important}.member-detail-section{break-inside:avoid}body{background:#fff!important}}`}</style><section className="auth-card directory-card" style={{maxWidth:"1180px"}}>
  <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/finance">← Ruang Kerja Finance</a>
  <nav aria-label="Modul Finance"><a href="/operations/budgets">Anggaran</a> · <a href="/operations/finance/reports">Laporan Buku Kas</a> · <a href="/operations/fund-requests">Permintaan dana</a></nav>
  <p className="auth-eyebrow">Finance · Pengendalian anggaran</p><h1>Budget vs Actual</h1>
  <p className="auth-description">Perbandingan baca-saja antara revisi anggaran yang disetujui dan arus kas keluar. Nominal tidak pernah dijumlahkan lintas mata uang.</p>
  <section className="member-detail-section" aria-label="Filter laporan">
   <label htmlFor="budget-actual-period">Periode</label><select id="budget-actual-period" value={periodID} onChange={e=>setPeriodID(e.target.value)}><option value="">Pilih periode…</option>{periods.map(x=><option key={x.id} value={x.id}>{x.period_code} · {x.name} ({x.status})</option>)}</select>
   <label htmlFor="budget-actual-currency">Mata uang</label><select id="budget-actual-currency" value={currency} onChange={e=>setCurrency(e.target.value)}><option value="all">Semua</option>{currencies.map(x=><option key={x}>{x}</option>)}</select>
   <label htmlFor="budget-actual-category">Cari kategori</label><input id="budget-actual-category" value={category} onChange={e=>setCategory(e.target.value)} placeholder="Kode kategori"/>
   <label htmlFor="budget-actual-coverage">Cakupan data</label><select id="budget-actual-coverage" value={coverage} onChange={e=>setCoverage(e.target.value)}><option value="all">Semua kategori</option><option value="budget">Memiliki anggaran</option><option value="actual">Memiliki realisasi</option><option value="both">Anggaran dan realisasi</option></select>
   <button type="button" onClick={()=>void load()} disabled={loading||!periodID}>Muat ulang</button><button type="button" onClick={()=>{setCurrency("all");setCategory("");setCoverage("all");}}>Reset filter</button><button type="button" onClick={exportCSV} disabled={!report}>Ekspor CSV</button><button type="button" onClick={()=>void exportXLSX()} disabled={!report||visible.length===0}>Ekspor Excel (.xlsx)</button><button type="button" onClick={()=>window.print()} disabled={!report}>Cetak / Simpan PDF</button>
  </section>
  {error&&<p className="auth-error" role="alert">{error}</p>}{loading&&<p role="status">Memuat perbandingan…</p>}
  {!loading&&report&&<><section className="member-detail-section" aria-label="Ringkasan budget actual"><h2>Ringkasan per mata uang</h2>{totals.length===0?<p className="directory-empty">Tidak ada kategori untuk filter ini.</p>:<div style={{display:"grid",gridTemplateColumns:"repeat(auto-fit,minmax(220px,1fr))",gap:"1rem"}}>{totals.map(([code,x])=><article className="member-detail-section" key={code}><h3>{code}</h3><p>Anggaran: {money(x.planned.toString(),code)}</p><p>Realisasi: {money(x.actual.toString(),code)}</p><p>Selisih: {money(x.variance.toString(),code)}</p><p>{x.categories} kategori</p></article>)}</div>}</section>
  <section className="member-detail-section" aria-label="Rincian budget actual"><h2>Rincian kategori</h2>{visible.length===0?<p className="directory-empty">Tidak ada kategori untuk filter ini.</p>:<div style={{overflowX:"auto"}}><table><thead><tr><th>Kategori</th><th>Mata uang</th><th>Anggaran</th><th>Realisasi</th><th>Selisih</th><th>Baris anggaran</th><th>Transaksi</th></tr></thead><tbody>{visible.map(x=><tr key={x.currency_code+":"+x.category_code}><td>{x.category_code}</td><td>{x.currency_code}</td><td>{money(x.planned_amount,x.currency_code)}</td><td>{money(x.actual_amount,x.currency_code)}</td><td>{money(x.variance_amount,x.currency_code)}</td><td>{x.budget_line_count}</td><td>{x.transaction_count}</td></tr>)}</tbody></table></div>}</section>
  <p className="placement-footnote">Basis anggaran: revisi approved terbaru untuk setiap rencana. Basis realisasi: seluruh transaksi Cashbook dengan arah keluar. Pencocokan dilakukan hanya jika kode kategori dan mata uang sama; ini bukan alokasi transaksi ke baris anggaran atau rekonsiliasi bank.</p></>}
  {!loading&&periods.length===0&&!error&&<p className="directory-empty">Tidak ada periode dengan izin finance.budget.read.</p>}
 </section><footer className="auth-footer">OWEB · Versi pengembangan</footer></main>;
}
