# OWEB — Project Progress

> **Satu-satunya sumber status terkini proyek.** Perbarui dokumen ini ketika status implementasi, CI, keputusan, blocker, atau pekerjaan berikutnya berubah.
> Riwayat keputusan dan implementasi dicatat satu kali di [docs/PROJECT_PROGRESS.md](docs/PROJECT_PROGRESS.md). Jangan menyalin snapshot status ke sana.

## Snapshot terverifikasi

- **Repository:** `OWEBCN/OSISWEB`
- **Main terakhir diverifikasi:** `218073c39d607dcd5ea71b5c42cf4c5a35d12dc8`
- **Tanggal:** 24 Desember 2026
- **Validasi PR #528:** exact-head dan post-merge Web, Go API/database, serta Browser E2E dengan Go API/PostgreSQL lulus 3/3.
- **Dokumentasi:** PR #529 telah merged sebagai `218073c39d607dcd5ea71b5c42cf4c5a35d12dc8`; exact-head CI lulus 3/3 (Web, Go API/database, Browser E2E).

## Status milestone

| Milestone | Status terkini |
|---|---|
| M0–M1.7 — Foundation, identity, authorization, audit | Selesai dan terintegrasi |
| M2.1 — Members & Organization | Selesai |
| M2.2 — Operational Core | Selesai |
| M2.3 — Proposal & Secretariat | Selesai; batas upload/binary dan storage tetap mengikuti gate keamanan tersendiri |
| M2.4 — Finance Core | **Berjalan; belum MVP-complete** |
| M2.5 — Shared Operations | **Berjalan**; proyeksi kalender Proker baca-saja awal sudah merged |
| M2.6 — Division Extensions | Belum selesai |
| M3 — Recruitment, AspiWa, Public Portal | Belum selesai |
| M4 — Tutorials, AI Assistant, PWA | Belum selesai |
| M5 — QA, release, operational readiness | Belum selesai |

## Implementasi utama terbaru

- **PR #523:** disbursement Fund Request terhubung atomik ke Cashbook; merge `23a37a168890283f012492e58c7ab81f091d20a8`.
- **PR #526:** Midtrans Snap adapter dan signature verifier; merge `e2ddfc2244cc317a9c38b36b67d2efd94f29de62`. Belum end-to-end payment.
- **PR #525:** proyeksi kalender Proker baca-saja; merge `4515bdf7ee303f2e98af7ef466f195e341b1899d`.
- **PR #522:** bukti inventaris route/trigger period closure; merge `b47caa37baabb543f6bdce7177b942460f3c7b0e`.
- **PR #527:** rekonsiliasi progres; merge `754b60c3196c4e7708aadd53b900403b73a59fdb`.
- **PR #528:** manual Cashbook income posting; merge `e43e3a904d7080bb6a9af19d4292e949a56dd02b`.

Detail teknis setiap paket berada di dokumen implementasi modul. Bukti historis dan keputusan per tanggal berada di [PROJECT_PROGRESS.md](docs/PROJECT_PROGRESS.md).

## Blocker dan batas kebijakan

- Finance MVP masih memerlukan workflow iuran/dues dengan aturan yang belum ditentukan, Midtrans webhook dan reconciliation, pelaporan, closeout/handover, serta penyelesaian operational readiness.
- Nominal iuran, cadence, jatuh tempo, pengecualian, denda, dan account catalog tidak boleh diasumsikan.
- Finance evidence tetap private; batas 5 MB dan PDF/JPG/JPEG/PNG, validasi konten aktual, penolakan file kosong/rusak/mencurigakan, dan security scanning sebelum status safe tetap berlaku.
- Scanner memakai aktor layanan `finance-evidence-scanner`, bukan akun pengguna palsu; hasil terminal scan harus memiliki audit immutable.
- Hosting produksi, R2 bucket/credential/CORS, deployment ClamAV, dan privilege database produksi belum dipilih/divalidasi. Jangan menambahkan konfigurasi provider-specific sebelum keputusan infrastruktur.
- Periode tertutup bersifat final/permanen dan tidak dapat dibuka kembali. Penutupan tidak otomatis diblokir oleh transaksi atau tugas yang belum selesai. Pencabutan role assignment biasa setelah penutupan tidak diperbolehkan.
- Figma migration tetap dilakukan setelah Finance MVP terintegrasi dan diterima, sebelum implementasi M2.5 penuh; seluruh halaman/fitur masuk cakupan, bukan dashboard saja.

## Pekerjaan berikutnya

1. Lanjutkan Finance Core menuju acceptance MVP tanpa mengarang kebijakan dues atau infrastruktur.
2. Kembangkan M2.5 dari sumber kanonis yang sudah ada; kalender saat ini hanya proyeksi baca-saja awal.
3. Lanjutkan M2.6, M3, M4, dan M5 secara paralel pada area yang independen, dengan kontrak shared migration/authorization/router tetap diserialisasi.
4. Pertahankan exact-head CI, review terhadap base terkini, dan post-merge CI sebagai syarat setiap merge.
5. Verifikasi ulang backlog 600 work-item; angka terakhir yang tercatat adalah 39 PASS dan 561 UNVERIFIED. UNVERIFIED berarti bukti belum lengkap, bukan bug terkonfirmasi.

## Aturan pembaruan

- File ini hanya memuat **status terbaru**, bukan log perubahan.
- Jangan menambahkan checkpoint historis baru di sini. Ganti status lama dengan kondisi terkini.
- Setiap perubahan material dicatat satu kali di `docs/PROJECT_PROGRESS.md`, secara kronologis.
- Dokumen spesifikasi/implementasi modul tetap menjadi sumber detail teknis untuk modul terkait.
