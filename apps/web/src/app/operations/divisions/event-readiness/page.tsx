"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

type Division={id:string;code:string;name:string};
type Proker={id:string;division_id:string|null;code:string;title:string;status:string;workflow_status:string;progress_percent:number;starts_on:string|null;ends_on:string|null};
type Activity={id:string;proker_id:string;title:string;concept:string;starts_at:string|null;ends_at:string|null;venue:string;status:string;readiness_percent:number;updated_at:string};
type Need={id:string;item_name:string;description:string;quantity:number|null;unit:string|null;status:string;responsible_membership_id:string|null;updated_at?:string};
type Rundown={id:string;title:string;description:string;starts_at:string|null;ends_at:string|null;location:string;sort_order:number;updated_at:string};
type List<T>={items:T[]};
const API=(process.env.NEXT_PUBLIC_OWEB_API_URL??"").replace(/\/$/,"");
async function get<T>(path:string):Promise<T>{
 const response=await fetch(API+path,{credentials:"include",cache:"no-store",headers:{Accept:"application/json"}});
 if(!response.ok)throw new Error(response.status===401?"Sesi login berakhir.":response.status===403?"Tidak memiliki izin membaca sumber kegiatan pada Proker yang dipilih.":"Permintaan gagal (HTTP "+response.status+").");
 return await response.json() as T;
}
function csvCell(value:unknown){let text=String(value??"");if(/^[\s]*[=+@-]/.test(text)||/^[\t\r]/.test(text))text="'"+text;return '"'+text.replace(/"/g,'""')+'"';}
function dateLabel(value:string|null){return value?new Date(value).toLocaleString("id-ID"):"Belum dijadwalkan";}
function statusLabel(value:string){const labels:Record<string,string>={planned:"Direncanakan",preparing:"Persiapan",ready:"Siap",running:"Berjalan",completed:"Selesai",cancelled:"Dibatalkan"};return labels[value]??value;}

export default function DivisionEventReadinessPage(){
 const [divisions,setDivisions]=useState<Division[]>([]),[prokers,setProkers]=useState<Proker[]>([]);
 const [divisionID,setDivisionID]=useState(""),[prokerID,setProkerID]=useState("");
 const [activities,setActivities]=useState<Activity[]>([]),[activityID,setActivityID]=useState("");
 const [needs,setNeeds]=useState<Need[]>([]),[rundown,setRundown]=useState<Rundown[]>([]);
 const [search,setSearch]=useState(""),[status,setStatus]=useState("all"),[sort,setSort]=useState("date");
 const [loading,setLoading]=useState(true),[activityLoading,setActivityLoading]=useState(false),[detailLoading,setDetailLoading]=useState(false);
 const [error,setError]=useState(""),[detailError,setDetailError]=useState("");
 useEffect(()=>{void Promise.all([get<List<Division>>("/api/v1/operations/divisions"),get<List<Proker>>("/api/v1/operations/prokers")]).then(([d,p])=>{setDivisions(d.items);setProkers(p.items);setDivisionID(d.items[0]?.id??"");}).catch(e=>setError(e instanceof Error?e.message:"Gagal memuat data divisi.")).finally(()=>setLoading(false));},[]);
 const divisionProkers=useMemo(()=>prokers.filter(x=>x.division_id===divisionID),[prokers,divisionID]);
 useEffect(()=>{setProkerID(divisionProkers[0]?.id??"");},[divisionID,divisionProkers]);
 const loadActivities=useCallback(async()=>{
  if(!prokerID){setActivities([]);setActivityID("");return;}
  setActivityLoading(true);setError("");setActivities([]);setActivityID("");
  try{const result=await get<List<Activity>>("/api/v1/operations/prokers/"+encodeURIComponent(prokerID)+"/activities");setActivities(result.items);setActivityID(result.items[0]?.id??"");}
  catch(e){setActivities([]);setError(e instanceof Error?e.message:"Gagal memuat kegiatan.");}
  finally{setActivityLoading(false);}
 },[prokerID]);
 useEffect(()=>{void loadActivities();},[loadActivities]);
 useEffect(()=>{
  if(!prokerID||!activityID){setNeeds([]);setRundown([]);return;}
  let active=true;setDetailLoading(true);setDetailError("");
  Promise.all([
   get<List<Need>>("/api/v1/operations/prokers/"+encodeURIComponent(prokerID)+"/activities/"+encodeURIComponent(activityID)+"/needs").then(x=>({ok:true as const,data:x})).catch(error=>({ok:false as const,error})),
   get<List<Rundown>>("/api/v1/operations/prokers/"+encodeURIComponent(prokerID)+"/activities/"+encodeURIComponent(activityID)+"/rundown").then(x=>({ok:true as const,data:x})).catch(error=>({ok:false as const,error}))
  ]).then(([n,r])=>{if(!active)return;if(n.ok)setNeeds(n.data.items);else{setNeeds([]);setDetailError(n.error instanceof Error?n.error.message:"Daftar kebutuhan tidak tersedia.");}if(r.ok)setRundown(r.data.items);else{setRundown([]);setDetailError(r.error instanceof Error?r.error.message:"Rundown tidak tersedia.");}}).finally(()=>{if(active)setDetailLoading(false);});
  return()=>{active=false;};
 },[prokerID,activityID]);
 const visible=useMemo(()=>activities.filter(x=>(status==="all"||x.status===status)&&(!search.trim()||(x.title+" "+x.venue+" "+x.concept).toLowerCase().includes(search.trim().toLowerCase()))).sort((a,b)=>sort==="readiness"?b.readiness_percent-a.readiness_percent:sort==="title"?a.title.localeCompare(b.title):(a.starts_at??"9999").localeCompare(b.starts_at??"9999")),[activities,status,search,sort]);
 const selected=activities.find(x=>x.id===activityID);
 const average=activities.length?Math.round(activities.reduce((sum,x)=>sum+x.readiness_percent,0)/activities.length):0;
 const readyCount=activities.filter(x=>x.status==="ready"||x.status==="completed").length;
 function exportCSV(){const rows:unknown[][]=[["Ringkasan Kesiapan Kegiatan OWEB"],["Divisi",divisions.find(x=>x.id===divisionID)?.name??""],["Proker",divisionProkers.find(x=>x.id===prokerID)?.title??""],[],["Kegiatan","Status","Kesiapan (%)","Mulai","Selesai","Lokasi"],...visible.map(x=>[x.title,statusLabel(x.status),x.readiness_percent,x.starts_at??"",x.ends_at??"",x.venue])];const csv="\uFEFF"+rows.map(row=>row.map(csvCell).join(",")).join("\r\n");const url=URL.createObjectURL(new Blob([csv],{type:"text/csv;charset=utf-8"}));const a=document.createElement("a");a.href=url;a.download="kesiapan-kegiatan-divisi.csv";document.body.appendChild(a);a.click();a.remove();URL.revokeObjectURL(url);}
 return <main className="auth-page directory-page"><section className="auth-card directory-card" style={{maxWidth:"1180px"}}>
  <a className="auth-brand" href="/">OWEB</a><a className="directory-back-link" href="/operations/divisions">← Ruang kerja divisi</a>
  <p className="auth-eyebrow">M2.6 · Operasional divisi</p><h1>Kesiapan Kegiatan</h1>
  <p className="auth-description">Proyeksi baca-saja kegiatan, kebutuhan, dan rundown dari Proker kanonis. Semua detail tetap diperiksa oleh izin project-scope masing-masing.</p>
  {loading&&<p role="status">Memuat divisi dan Proker…</p>}
  {error&&<p className="auth-error" role="alert">{error}</p>}
  <section className="member-detail-section" aria-label="Filter Proker">
   <label htmlFor="event-division">Divisi</label><select id="event-division" value={divisionID} onChange={e=>setDivisionID(e.target.value)}><option value="">Pilih divisi…</option>{divisions.map(x=><option key={x.id} value={x.id}>{x.code} · {x.name}</option>)}</select>
   <label htmlFor="event-proker">Program kerja</label><select id="event-proker" value={prokerID} onChange={e=>setProkerID(e.target.value)}><option value="">Pilih Proker…</option>{divisionProkers.map(x=><option key={x.id} value={x.id}>{x.code} · {x.title}</option>)}</select>
   <label htmlFor="event-search">Cari kegiatan</label><input id="event-search" value={search} onChange={e=>setSearch(e.target.value)} placeholder="Judul, konsep, atau lokasi"/>
   <label htmlFor="event-status">Status kegiatan</label><select id="event-status" value={status} onChange={e=>setStatus(e.target.value)}><option value="all">Semua status</option><option value="planned">Direncanakan</option><option value="preparing">Persiapan</option><option value="ready">Siap</option><option value="running">Berjalan</option><option value="completed">Selesai</option><option value="cancelled">Dibatalkan</option></select>
   <label htmlFor="event-sort">Urutkan</label><select id="event-sort" value={sort} onChange={e=>setSort(e.target.value)}><option value="date">Tanggal</option><option value="readiness">Kesiapan tertinggi</option><option value="title">Judul</option></select>
   <button type="button" onClick={()=>void loadActivities()} disabled={activityLoading||!prokerID}>Muat ulang</button><button type="button" onClick={()=>{setSearch("");setStatus("all");setSort("date");}}>Reset filter</button><button type="button" onClick={exportCSV} disabled={!activities.length}>Ekspor CSV</button>
  </section>
  {prokerID&&<><section className="member-detail-section" aria-label="Ringkasan kegiatan"><h2>Ringkasan kegiatan</h2><div style={{display:"grid",gridTemplateColumns:"repeat(auto-fit,minmax(170px,1fr))",gap:"1rem"}}><article className="member-detail-section"><h3>Total kegiatan</h3><p>{activities.length}</p></article><article className="member-detail-section"><h3>Siap / selesai</h3><p>{readyCount}</p></article><article className="member-detail-section"><h3>Rata-rata kesiapan</h3><p>{average}%</p></article></div></section>
  <section className="member-detail-section" aria-label="Daftar kegiatan"><h2>Daftar kegiatan</h2>{activityLoading&&<p role="status">Memuat kegiatan…</p>}{!activityLoading&&visible.length===0&&<p className="directory-empty">Belum ada kegiatan untuk filter ini atau tidak ada kegiatan pada Proker terpilih.</p>}
   {visible.length>0&&<div style={{overflowX:"auto"}}><table><thead><tr><th>Kegiatan</th><th>Status</th><th>Kesiapan</th><th>Jadwal</th><th>Lokasi</th><th>Detail</th></tr></thead><tbody>{visible.map(x=><tr key={x.id}><td>{x.title}<br/><small>{x.concept}</small></td><td>{statusLabel(x.status)}</td><td><progress max={100} value={x.readiness_percent}/><br/>{x.readiness_percent}%</td><td>{dateLabel(x.starts_at)}</td><td>{x.venue||"—"}</td><td><button type="button" onClick={()=>setActivityID(x.id)}>Lihat kesiapan</button></td></tr>)}</tbody></table></div>}
  </section></>}
  {selected&&<section className="member-detail-section" aria-label="Detail kesiapan kegiatan"><h2>Detail: {selected.title}</h2><p>Status: {statusLabel(selected.status)} · Kesiapan: {selected.readiness_percent}%</p><p>{dateLabel(selected.starts_at)} · {selected.venue||"Lokasi belum ditentukan"}</p>
   {detailLoading&&<p role="status">Memuat kebutuhan dan rundown…</p>}{detailError&&<p className="auth-note" role="status">{detailError}</p>}
   <div style={{display:"grid",gridTemplateColumns:"repeat(auto-fit,minmax(260px,1fr))",gap:"1rem"}}>
    <section className="member-detail-section"><h3>Kebutuhan kegiatan ({needs.length})</h3>{needs.length===0?<p className="directory-empty">Belum ada kebutuhan atau sumber tidak tersedia.</p>:<ul>{needs.map(x=><li key={x.id}><strong>{x.item_name}</strong> · {x.status}{x.quantity!==null?" · "+x.quantity+" "+(x.unit??""):""}{x.description&&<p>{x.description}</p>}</li>)}</ul>}</section>
    <section className="member-detail-section"><h3>Rundown ({rundown.length})</h3>{rundown.length===0?<p className="directory-empty">Belum ada rundown atau sumber tidak tersedia.</p>:<ol>{[...rundown].sort((a,b)=>a.sort_order-b.sort_order).map(x=><li key={x.id}><strong>{x.title}</strong>{x.starts_at&&<p>{dateLabel(x.starts_at)}</p>}{x.location&&<p>{x.location}</p>}{x.description&&<p>{x.description}</p>}</li>)}</ol>}</section>
   </div>
  </section>}
  {!loading&&divisions.length===0&&!error&&<p className="directory-empty">Tidak ada divisi yang dapat diakses.</p>}
  {!loading&&divisionID&&!prokerID&&<p className="directory-empty">Belum ada Proker untuk divisi ini pada periode aktif.</p>}
  <p className="placement-footnote">Halaman ini tidak membuat kebutuhan, mengubah readiness, menyetujui pengadaan, atau memposting transaksi Finance. Data detail hanya muncul jika project-scope mengizinkan.</p>
 </section><footer className="auth-footer">OWEB · Versi pengembangan</footer></main>;
}
