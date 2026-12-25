"use client";
import { useCallback, useEffect, useState } from "react";

type Period={id:string;period_code:string;name:string;status:string};
type Report={id:string;report_key:string;title:string;latest_version_id?:string;latest_version_number?:number;latest_status?:string};
type Version={id:string;version_number:number;status:string;change_reason:string;report_data:Record<string,unknown>;created_at:string};
type Event={id:string;event_type:string;actor_user_id:string;reason:string;created_at:string};
const API=(process.env.NEXT_PUBLIC_OWEB_API_URL??"").replace(/\/$/,"");
async function request<T>(path:string,method="GET",body?:unknown):Promise<T>{
 const response=await fetch(API+path,{method,credentials:"include",cache:"no-store",headers:{"Accept":"application/json",...(body?{"Content-Type":"application/json"}:{})},...(body?{body:JSON.stringify(body)}:{})});
 if(!response.ok)throw new Error(response.status===401?"Sesi login berakhir.":response.status===403?"Tidak memiliki izin untuk tindakan ini.":response.status===409?"Status laporan berubah atau pemisahan aktor tidak terpenuhi.":"Permintaan gagal (HTTP "+response.status+").");
 return await response.json() as T;
}
const statusLabels:Record<string,string>={draft:"Draft",submitted:"Diajukan",reviewed:"Ditinjau Ketua",revision_required:"Perlu revisi",approved:"Disetujui Pembina",rejected:"Ditolak"};
const statusLabel=(s?:string)=>statusLabels[s??""]??s??"Belum ada versi";
export default function FinanceReportWorkflowPage(){
 const [periods,setPeriods]=useState<Period[]>([]),[periodID,setPeriodID]=useState("");
 const [reports,setReports]=useState<Report[]>([]),[selected,setSelected]=useState("");
 const [reportOffset,setReportOffset]=useState(0),[reportHasMore,setReportHasMore]=useState(false);
 const [versionOffset,setVersionOffset]=useState(0),[versionHasMore,setVersionHasMore]=useState(false);
 const [eventOffset,setEventOffset]=useState(0),[eventHasMore,setEventHasMore]=useState(false);
 const [versions,setVersions]=useState<Version[]>([]),[events,setEvents]=useState<Event[]>([]);
 const [key,setKey]=useState("laporan-keuangan"),[title,setTitle]=useState("Laporan Keuangan Periode"),[reason,setReason]=useState("Penyusunan laporan periode");
 const [decisionReason,setDecisionReason]=useState(""),[busy,setBusy]=useState(false),[error,setError]=useState(""),[notice,setNotice]=useState("");
 const base="/api/v1/operations/periods/"+encodeURIComponent(periodID)+"/finance-reports";
 const refresh=useCallback(async()=>{
  if(!periodID){setReports([]);setReportHasMore(false);setSelected("");return;}
  const result=await request<{items:Report[];has_more?:boolean}>(base+"?limit=100&offset="+reportOffset);
  setReports(result.items);
  setReportHasMore(result.has_more===true);
 },[base,periodID,reportOffset]);
 const refreshDetail=useCallback(async()=>{
  if(!selected){setVersions([]);setVersionHasMore(false);setEvents([]);setEventHasMore(false);return;}
  const [v,e]=await Promise.all([
   request<{items:Version[];has_more?:boolean}>(base+"/"+encodeURIComponent(selected)+"/versions?limit=100&offset="+versionOffset),
   request<{items:Event[];has_more?:boolean}>(base+"/"+encodeURIComponent(selected)+"/history?limit=100&offset="+eventOffset)
  ]);
  setVersions(v.items);setVersionHasMore(v.has_more===true);setEvents(e.items);setEventHasMore(e.has_more===true);
 },[base,selected,versionOffset,eventOffset]);
 useEffect(()=>{void request<{items:Period[]}>("/api/v1/operations/finance/periods?permission=finance.report.read").then(x=>{setPeriods(x.items);setPeriodID(x.items[0]?.id??"");}).catch(e=>setError(e instanceof Error?e.message:"Gagal memuat periode."));},[]);
 useEffect(()=>{if(!periodID)return;setBusy(true);void refresh().catch(e=>setError(e instanceof Error?e.message:"Gagal memuat laporan.")).finally(()=>setBusy(false));},[periodID,refresh]);
 useEffect(()=>{if(!selected)return;void refreshDetail().catch(e=>setError(e instanceof Error?e.message:"Gagal memuat versi laporan."));},[selected,refreshDetail]);
 async function act(fn:()=>Promise<unknown>,message:string){
  setBusy(true);setError("");setNotice("");
  try{await fn();await refresh();if(selected)await refreshDetail();setNotice(message);}
  catch(e){setError(e instanceof Error?e.message:"Tindakan gagal.");}
  finally{setBusy(false);}
 }
 async function prepare(){
  await act(async()=>{const result=await request<{report_id:string}>(base,"POST",{report_key:key,title,change_reason:reason});setSelected(result.report_id);},"Draft laporan berhasil dibuat dari snapshot Cashbook.");
 }
 async function newVersion(){
  await act(()=>request(base+"/"+encodeURIComponent(selected)+"/versions","POST",{change_reason:reason}),"Versi laporan baru berhasil dibuat.");
 }
 const latest=versionOffset===0?versions[0]:undefined;
 async function submit(){if(!latest)return;await act(()=>request(base+"/versions/"+encodeURIComponent(latest.id)+"/submit","POST",{reason:decisionReason}),"Laporan diajukan ke Ketua.");}
 async function review(action:"reviewed"|"revision_required"){if(!latest)return;await act(()=>request(base+"/versions/"+encodeURIComponent(latest.id)+"/review","POST",{action,reason:decisionReason}),action==="reviewed"?"Review Ketua tersimpan.":"Laporan diminta untuk direvisi.");}
 async function decide(decision:"approve"|"reject"|"revision_required"){if(!latest)return;await act(()=>request(base+"/versions/"+encodeURIComponent(latest.id)+"/decision","POST",{decision,reason:decisionReason}),decision==="approve"?"Laporan disetujui Pembina.":decision==="reject"?"Laporan ditolak.":"Pembina meminta revisi.");}

 async function exportCsvVersion(version:Version){
  setError("");setNotice("");
  try{
   const response=await fetch(API+base+"/"+encodeURIComponent(selected)+"/versions/"+encodeURIComponent(version.id)+"/export.csv",{credentials:"include",cache:"no-store"});
   if(!response.ok)throw new Error(response.status===403?"Tidak memiliki izin ekspor laporan.":"Ekspor CSV gagal (HTTP "+response.status+").");
   const blob=await response.blob();const url=window.URL.createObjectURL(blob);const link=document.createElement("a");
   link.href=url;link.download="laporan-keuangan-versi-"+version.version_number+".csv";document.body.appendChild(link);link.click();link.remove();window.URL.revokeObjectURL(url);
   setNotice("Snapshot versi "+version.version_number+" berhasil diekspor ke CSV.");
  }catch(e){setError(e instanceof Error?e.message:"Ekspor CSV laporan gagal.");}
 }
 async function exportVersion(version:Version){
  setError("");setNotice("");
  try{
   const response=await fetch(API+base+"/"+encodeURIComponent(selected)+"/versions/"+encodeURIComponent(version.id)+"/export.xlsx",{credentials:"include",cache:"no-store"});
   if(!response.ok)throw new Error(response.status===403?"Tidak memiliki izin ekspor laporan.":"Ekspor gagal (HTTP "+response.status+").");
   const blob=await response.blob();const url=window.URL.createObjectURL(blob);const link=document.createElement("a");
   link.href=url;link.download="laporan-keuangan-versi-"+version.version_number+".xlsx";document.body.appendChild(link);link.click();link.remove();window.URL.revokeObjectURL(url);
   setNotice("Snapshot versi "+version.version_number+" berhasil diekspor.");
  }catch(e){setError(e instanceof Error?e.message:"Ekspor laporan gagal.");}
 }
 return <main className="auth-page directory-page"><style jsx global>{`@media print{nav,button,select,input,textarea,.auth-footer,.directory-back-link{display:none!important}.auth-page{padding:0!important;background:#fff!important}.auth-card{max-width:none!important;box-shadow:none!important;border:0!important}.member-detail-section{break-inside:avoid}body{background:#fff!important}}`}</style><section className="auth-card directory-card" style={{maxWidth:"1180px"}}>
  <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/finance">← Ruang Kerja Finance</a>
  <nav aria-label="Modul Finance"><a href="/operations/finance/reports">Laporan Buku Kas</a> · <a href="/operations/finance/budget-vs-actual">Budget vs Actual</a> · <a href="/operations/cashbook">Buku Kas</a></nav>
  <p className="auth-eyebrow">Finance · Tata kelola laporan</p><h1>Workflow Laporan Keuangan</h1>
  <p className="auth-description">Bendahara menyiapkan snapshot → Ketua meninjau → Pembina menyetujui. Setiap koreksi menjadi versi baru; keputusan dan riwayat tidak ditimpa. Snapshot menggabungkan Buku Kas dan Budget vs Actual yang disetujui.</p>
  <section className="member-detail-section" aria-label="Pilih periode"><label htmlFor="finance-report-period">Periode</label><select id="finance-report-period" value={periodID} onChange={e=>{setPeriodID(e.target.value);setSelected("");}}><option value="">Pilih periode…</option>{periods.map(p=><option key={p.id} value={p.id}>{p.period_code} · {p.name} ({p.status})</option>)}</select><button type="button" onClick={()=>void act(refresh,"Daftar laporan diperbarui.")} disabled={busy||!periodID}>Muat ulang</button></section>
  <section className="member-detail-section" aria-label="Siapkan laporan"><h2>Siapkan laporan baru</h2><label htmlFor="finance-report-key">Kode laporan</label><input id="finance-report-key" value={key} onChange={e=>setKey(e.target.value)} maxLength={64}/><label htmlFor="finance-report-title">Judul</label><input id="finance-report-title" value={title} onChange={e=>setTitle(e.target.value)} maxLength={180}/><label htmlFor="finance-report-reason">Catatan versi</label><input id="finance-report-reason" value={reason} onChange={e=>setReason(e.target.value)} maxLength={1900}/><button type="button" onClick={()=>void prepare()} disabled={busy||!periodID||!key.trim()||!title.trim()}>Buat draft snapshot</button></section>
  {error&&<p className="auth-error" role="alert">{error}</p>}{notice&&<p role="status">{notice}</p>}{busy&&<p role="status">Memproses…</p>}
  <section className="member-detail-section" aria-label="Daftar laporan"><div className="directory-pagination"><h2>Daftar laporan · Halaman {Math.floor(reportOffset/100)+1} ({reports.length} dimuat)</h2><div><button type="button" onClick={()=>setReportOffset(value=>Math.max(0,value-100))} disabled={reportOffset===0||busy}>Sebelumnya</button><button type="button" onClick={()=>setReportOffset(value=>value+100)} disabled={!reportHasMore||busy||reportOffset>=10000}>Berikutnya</button></div></div><p>Pencarian, bila ditambahkan, dan daftar ini menggunakan halaman yang sedang dimuat.</p>{reports.length===0?<p className="directory-empty">Belum ada laporan pada periode ini.</p>:<div style={{overflowX:"auto"}}><table><thead><tr><th>Laporan</th><th>Versi</th><th>Status</th><th></th></tr></thead><tbody>{reports.map(x=><tr key={x.id}><td>{x.title}<small style={{display:"block"}}>{x.report_key}</small></td><td>{x.latest_version_number??"—"}</td><td>{statusLabel(x.latest_status)}</td><td><button type="button" onClick={()=>{setSelected(x.id);setVersionOffset(0);setEventOffset(0);}}>Buka</button></td></tr>)}</tbody></table></div>}</section>
  {selected&&<><section className="member-detail-section" aria-label="Versi dan tindakan"><h2>Versi laporan</h2><button type="button" onClick={()=>window.print()} disabled={versions.length===0}>Cetak / Simpan PDF</button>{latest&&<><p>Versi terbaru: <strong>#{latest.version_number} · {statusLabel(latest.status)}</strong></p><label htmlFor="finance-report-action-reason">Alasan review/keputusan</label><textarea id="finance-report-action-reason" value={decisionReason} onChange={e=>setDecisionReason(e.target.value)} rows={3} maxLength={1900}/><div style={{display:"flex",flexWrap:"wrap",gap:".5rem"}}>
  {latest.status==="draft"&&<button type="button" disabled={busy} onClick={()=>void submit()}>Ajukan ke Ketua</button>}
  {latest.status==="submitted"&&<><button type="button" disabled={busy} onClick={()=>void review("reviewed")}>Simpan review Ketua</button><button type="button" disabled={busy||!decisionReason.trim()} onClick={()=>void review("revision_required")}>Minta revisi</button></>}
  {latest.status==="reviewed"&&<><button type="button" disabled={busy} onClick={()=>void decide("approve")}>Setujui sebagai Pembina</button><button type="button" disabled={busy||!decisionReason.trim()} onClick={()=>void decide("reject")}>Tolak</button><button type="button" disabled={busy||!decisionReason.trim()} onClick={()=>void decide("revision_required")}>Minta revisi</button></>}
  {(latest.status==="revision_required"||latest.status==="approved"||latest.status==="rejected")&&<button type="button" disabled={busy||!reason.trim()} onClick={()=>void newVersion()}>Buat versi koreksi</button>}
  </div></>}
  <div style={{display:"flex",gap:".5rem",alignItems:"center",flexWrap:"wrap"}}><span>Versi · {versionOffset+1}–{versionOffset+versions.length}</span><button type="button" onClick={()=>setVersionOffset(value=>Math.max(0,value-100))} disabled={versionOffset===0||busy}>Versi sebelumnya</button><button type="button" onClick={()=>setVersionOffset(value=>value+100)} disabled={!versionHasMore||busy||versionOffset>=10000}>Versi berikutnya</button></div>
  {versions.map(v=><article key={v.id} className="member-detail-section"><h3>Versi {v.version_number} · {statusLabel(v.status)}</h3><p>{v.change_reason}</p><button type="button" onClick={()=>void exportCsvVersion(v)}>Ekspor CSV (.csv)</button><button type="button" onClick={()=>void exportVersion(v)}>Ekspor Excel (.xlsx)</button><details><summary>Lihat snapshot laporan</summary><pre style={{whiteSpace:"pre-wrap",overflowWrap:"anywhere"}}>{JSON.stringify(v.report_data,null,2)}</pre></details></article>)}</section>
  <section className="member-detail-section" aria-label="Riwayat keputusan"><h2>Riwayat keputusan</h2><div style={{display:"flex",gap:".5rem",alignItems:"center",flexWrap:"wrap"}}><span>Riwayat · {eventOffset+1}–{eventOffset+events.length}</span><button type="button" onClick={()=>setEventOffset(value=>Math.max(0,value-100))} disabled={eventOffset===0||busy}>Riwayat sebelumnya</button><button type="button" onClick={()=>setEventOffset(value=>value+100)} disabled={!eventHasMore||busy||eventOffset>=10000}>Riwayat berikutnya</button></div>{events.map(e=><p key={e.id}><strong>{e.event_type}</strong> · {e.actor_user_id} · {new Date(e.created_at).toLocaleString("id-ID")} {e.reason&&"· "+e.reason}</p>)}</section></>}
  <p className="placement-footnote">Snapshot mencakup agregasi Cashbook, saldo per mata uang, dan Budget vs Actual dari revisi anggaran yang disetujui. Data iuran/status pembayaran anggota dan rekonsiliasi bank belum dimasukkan karena workflow dan kebijakannya belum tersedia. Akses tiap tindakan tetap ditentukan API; halaman ini tidak memberikan izin.</p>
 </section><footer className="auth-footer">OWEB · Versi pengembangan</footer></main>;
}
