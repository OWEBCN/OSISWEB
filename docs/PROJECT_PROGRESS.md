# OWEB — Project Progress

> Dokumen ini adalah satu-satunya ringkasan progres aktif proyek OWEB. Perbarui dokumen ini setiap kali milestone, keputusan, atau status implementasi berubah.
>
> **Terakhir diperbarui:** 20 Desember 2026

## 1. Ringkasan proyek

OWEB adalah platform web OSIS SMK Citra Negara Depok. Pengembangan dilakukan bertahap berbasis milestone dengan bantuan AI.

- **Repository:** `OWEBCN/OSISWEB`
- **Arsitektur:** monorepo
- **Stack:** Next.js + TypeScript, Go, PostgreSQL
- **Strategi rilis:** internal dan publik direncanakan diluncurkan bersamaan setelah QA dan persetujuan sesuai kewenangan.
- **Status saat ini:** M0, M1.1, dan M1.2 telah selesai; M1.3 sedang diimplementasikan pada branch fitur.

## 2. Status milestone

| Milestone | Cakupan | Status |
|---|---|---|
| M0 — Project Foundation | Struktur monorepo, scaffold web/API, Docker PostgreSQL, konfigurasi dasar, CI | Selesai |
| M1.1 — Database Connectivity | Koneksi PostgreSQL, health/readiness endpoint, migration runner | Selesai |
| M1.2 — Identity & Organization Schema | Tabel akun, sesi, MFA, periode, divisi, jabatan, anggota, keanggotaan, dan penugasan jabatan | Selesai |
| M1.3 — Authorization Database | Role, permission, penugasan role berbasis scope, dan delegasi terbatas | Dalam implementasi; menunggu verifikasi lokal dan review |
| M1.4+ | Audit, modul inti, integrasi, QA, dan persiapan rilis | Belum dimulai |

## 3. Implementasi yang sudah masuk ke `main`

- **PR #1 — M0 Foundation:** merged. Commit merge `4bf28ca54bbab2f03f88653588b298d1fb820a82`.
- **PR #2 — M1 Database Connectivity:** merged. Commit merge `835f4effde364f7019be043141131d89e42dd59f`.
- **PR #3 — M1.2 Identity & Organization Tables:** merged. Commit merge `e48164a2716c2f3b5eeb939b12b4b72e73bdc238`.
- **Dependency housekeeping:** commit `12db2ae` berhasil di-push ke `main` (lockfiles dan panduan Next.js).

M1.3 saat ini berada di branch `feat/m1-3-authorization-database` dan belum digabung ke `main`.

## 4. Verifikasi lokal terakhir

Berdasarkan hasil yang dilaporkan dari lingkungan pengembangan Windows:

- Next.js development server berhasil berjalan.
- Go API berhasil berjalan dan melaporkan `database=connected`.
- Endpoint `/healthz` berhasil diuji.
- Migration Goose versi 1 dan 2 berhasil diterapkan; status migration menunjukkan keduanya sudah applied.
- Query PostgreSQL menemukan 10 tabel pada schema `identity` dan `organization`.
- `go test -v ./apps/api/...` berhasil.
- `go vet ./apps/api/...` berhasil.
- Docker PostgreSQL berjalan dengan port host `5433`.

## 5. Keputusan teknis yang sudah dikunci

- Stack: Next.js + TypeScript, Go, PostgreSQL.
- Repository: satu monorepo.
- Pengembangan: dikerjakan bertahap berdasarkan milestone.
- Authorization: RBAC + ABAC, default deny, dengan scope global/periode/divisi/proyek.
- Wakil Ketua hanya dapat bertindak atas nama Ketua melalui delegasi eksplisit yang dibatasi kewenangan, scope, dan waktu.
- Persetujuan akhir proposal dan dana tetap berada pada Pembina sesuai kewenangannya; Admin teknis bukan approver organisasi.
- MFA wajib untuk Admin dan Pembina; TOTP authenticator dan recovery code.
- Pemulihan akun dilakukan manual oleh Admin berwenang.
- Sebelum rilis: QA, pengujian use case oleh Admin, dan persetujuan Pembina dalam batas kewenangannya.

## 6. Pekerjaan aktif dan catatan

1. Verifikasi migration M1.3 pada database lokal dengan Goose.
2. Review aturan grantor Ketua dan delegate Wakil di service authorization; migration hanya menyimpan delegasi dan membatasi permission yang dapat didelegasikan.
3. Tambahkan FK project setelah tabel proyek tersedia; sampai saat itu aplikasi harus menolak assignment/delegation scope project.
4. Tambahkan seed role/permission setelah matriks final ditinjau.
5. Repository saat ini berstatus **public**. Jangan menambahkan secret, kredensial, data pribadi, atau dokumen internal sensitif sebelum visibilitas repository ditinjau.

## 7. Aturan pembaruan dokumen

- Perbarui file ini setiap kali ada milestone selesai, keputusan berubah/dikunci, hasil pengujian penting, atau pekerjaan aktif berganti.
- Catat fakta yang sudah diverifikasi; tandai hal yang masih rencana sebagai belum dimulai/berikutnya.
- Jangan membuat file progres baru untuk pembaruan rutin.
- Dokumen spesifikasi teknis tetap disimpan pada folder dokumentasi sesuai topiknya; file ini hanya ringkasan status dan titik masuk proyek.
