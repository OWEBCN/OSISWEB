# OWEB — Project Progress

> Dokumen ini adalah satu-satunya ringkasan progres aktif proyek OWEB. Perbarui dokumen ini setiap kali milestone, keputusan, atau status implementasi berubah.
>
> **Terakhir diperbarui:** 21 Desember 2026

## 1. Ringkasan proyek

OWEB adalah platform web OSIS SMK Citra Negara Depok. Pengembangan dilakukan bertahap berbasis milestone dengan bantuan AI.

- **Repository:** `OWEBCN/OSISWEB`
- **Arsitektur:** monorepo
- **Stack:** Next.js + TypeScript, Go, PostgreSQL
- **Strategi rilis:** internal dan publik direncanakan diluncurkan bersamaan setelah QA dan persetujuan sesuai kewenangan.
- **Status saat ini:** M0, M1.1, M1.2, dan M1.3 telah selesai dan digabung ke `main`. M1.4.2 Audit Log Writer dan M1.4.3 Audit Context & HTTP Integration telah digabung ke `main`. seluruh backend Authentication M1.5.1–M1.5.5 telah digabung ke `main`, termasuk Argon2id, sesi, MFA, login/logout, CSRF, dan account recovery. Authorization M1.6.1–M1.6.7 juga telah digabung, termasuk role assignment lifecycle, HTTP API create/revoke, kebijakan kewenangan, dan grant `access.role_assignment.manage` khusus Ketua OSIS. UI frontend dan konfigurasi production masih belum selesai.

## 2. Status milestone

| Milestone | Cakupan | Status |
|---|---|---|
| M0 — Project Foundation | Struktur monorepo, scaffold web/API, Docker PostgreSQL, konfigurasi dasar, CI | Selesai |
| M1.1 — Database Connectivity | Koneksi PostgreSQL, health/readiness endpoint, migration runner | Selesai |
| M1.2 — Identity & Organization Schema | Tabel akun, sesi, MFA, periode, divisi, jabatan, anggota, keanggotaan, dan penugasan jabatan | Selesai |
| M1.3 — Authorization Database | Role, permission, penugasan role berbasis scope, dan delegasi terbatas | Selesai |
| M1.6.1 — Authorization Service | Evaluasi role-permission, pewarisan scope global/periode/divisi, default-deny, audit denial, HTTP middleware | Selesai — PR #18 merged, CI lulus |
| M1.6.2 — Delegation Enforcement | Verifikasi Ketua/Wakil, permission delegable, batas waktu/scope, audit delegated actor | Selesai — PR #19 merged, CI lulus |
| M1.6.3 — Role/Permission Catalog | Seed role/permission kanonis; belum membuat grant role-permission | Selesai — PR #20 merged, CI lulus |
| M1.6.4 — Confirmed Role-Permission Baseline | Grant minimum untuk hak yang sudah diputuskan; tanpa hak Sekretaris/Anggota yang belum dirinci | Selesai — PR #21 merged, CI lulus |
| M1.6.5 — Role Assignment Lifecycle | Service pemberian/pencabutan role terikat scope, validasi membership/appointment, histori revocation, audit transaksional | Selesai — PR #22 merged, CI lulus |
| M1.6.6 — Role Assignment HTTP API | Endpoint create/revoke role assignment dengan session, origin guard, validasi JSON, password-change gate, dan audit melalui service | Selesai — PR #24 merged, CI PR lulus |\n| M1.6.7 — Role Assignment Authority & Ketua Grant | Kebijakan kewenangan Ketua vs Admin teknis dan grant scoped `access.role_assignment.manage` hanya kepada Ketua OSIS | Selesai — PR #26 dan #27 merged, CI lulus |
| M1.4 — Audit Log Database | Spesifikasi dan migration tabel audit append-only | Selesai — CI lulus |
| M1.4.2 — Audit Log Writer | Writer terpusat, validasi event, unit dan integration tests | Selesai — PR #9 merged, CI lulus |
| M1.4.3 — Audit Context & HTTP Integration | Request ID, actor context, request metadata, HTTP middleware | Selesai — PR #10 merged, CI lulus |
| Dokumen Authentication Service Specification | Spesifikasi password, sesi, MFA, CSRF, audit, dan recovery | Selesai — PR #11 merged, CI lulus |
| M1.5.1 — Password Hashing & Verification | Argon2id hashing, verifikasi constant-time, validasi hash dan batas resource | Selesai — PR #12 merged, CI lulus |
| M1.5.2 — Session Lifecycle | Token acak, hash token di DB, idle/absolute expiry, revocation, dan Secure HttpOnly cookie | Selesai — PR #13 merged, CI lulus |
| M1.5.3 — MFA & Challenge | TOTP, secret encryption, replay prevention, recovery codes, short-lived challenges | Selesai — PR #14 merged, CI lulus |
| M1.5.4 — Authentication HTTP | Login/logout, rate limit, CSRF, explicit CORS, dan audit integration | Selesai — PR #15 merged, CI lulus |
| M1.5.5 — Account Recovery | Password change, manual password recovery, MFA reset dua pihak, dan revocation sesi/challenge | Selesai — PR #16 merged, CI lulus |
| M1.5+ | Modul inti, integrasi, QA, dan persiapan rilis | Belum dimulai |

## 3. Implementasi yang sudah masuk ke `main`

- **PR #1 — M0 Foundation:** merged. Commit merge `4bf28ca54bbab2f03f88653588b298d1fb820a82`.
- **PR #2 — M1 Database Connectivity:** merged. Commit merge `835f4effde364f7019be043141131d89e42dd59f`.
- **PR #3 — M1.2 Identity & Organization Tables:** merged. Commit merge `e48164a2716c2f3b5eeb939b12b4b72e73bdc238`.
- **Dependency housekeeping:** commit `12db2ae` berhasil di-push ke `main` (lockfiles dan panduan Next.js).
- **PR #5 — M1.3 Authorization Database:** merged. Commit squash `04853b0a0c8815199038c0b61135457f206284e5`.
- **PR #6 — M1.4 Audit Log Specification:** merged. Commit squash `968410d76ded4f526c464aee1f571db10cdb0bcc`.
- **PR #7 — M1.4 Audit Log Database:** merged. Commit squash `77e262a78d1cfcad3992d69755879e3f15ca1c7a`.
- **PR #9 — M1.4.2 Audit Log Writer:** merged. Commit squash `840dbbb5944759c5a69862046857be52c37fce31`; Go tests, vet, PostgreSQL migration/integration tests, web type check, dan production build lulus di CI.
- **PR #10 — M1.4.3 Audit Context & HTTP Integration:** merged. Commit squash `19abe7629d1022ce5d5730329bf63221f81c0260`; seluruh job CI lulus.
- **PR #11 — M1.5.1 Authentication Service Specification:** merged. Commit squash `cc6eebbbd7715e54bccbd2a019627cb1b00bcf86`; seluruh CI lulus.
- **PR #12 — M1.5.1 Password Hashing & Verification:** merged. Commit squash `88bbbd7f240c389eb01c053f256ce6d4742b231e`; seluruh CI lulus. Argon2id memakai baseline 19 MiB, 2 iterasi, 1 lane; salt acak dan verifikasi constant-time.
- **PR #13 — M1.5.2 Session Lifecycle:** merged. Commit squash `95fdccc96937aa506dd45d01ab488ee2180c5ecb`; seluruh CI lulus. Mencakup token 256-bit, penyimpanan SHA-256 token hash, idle 24 jam, absolute 30 hari, revocation, cookie `__Host-oweb_session`, dan audit transaksional.
- **PR #14 — M1.5.3 MFA & Challenge:** merged. Commit squash `bf0ed954d2be9b36f720b9d737218afe586b156b`; seluruh CI lulus. TOTP, enkripsi AES-256-GCM, pencegahan replay, recovery codes sekali pakai, dan challenge lima menit.
- **PR #15 — M1.5.4 Authentication HTTP:** merged. Commit squash `b9bb080e6341b12d40eedb2ac97754c116d727e3`; seluruh CI lulus. Login/logout, rate limiting, CSRF origin validation, explicit credentialed CORS, MFA enrollment/verification, dan recovery-code rotation.
- **PR #16 — M1.5.5 Account Recovery:** merged. Commit squash `7ede9528c340dd80a3063a6e8f63292937771675`; seluruh CI PR lulus. Mencakup perubahan password mandiri, reset password manual oleh Admin dengan verifikasi out-of-band yang dicatat, reset MFA dua pihak dengan persetujuan Pembina, penghapusan faktor/recovery code lama, serta audit dan revocation sesi/challenge secara transaksional.
- **PR #18 — M1.6.1 Authorization Service:** merged. Commit squash `22b58cc7dc57acb6ebeb465697b01d6173261e36`; seluruh CI PR lulus. Mencakup evaluasi active role-permission, scope inheritance global/periode/divisi, default-deny, middleware HTTP, dan audit penolakan.
- **PR #19 — M1.6.2 Delegation Enforcement:** merged. Commit squash `5280526d5059466da7399de5454e3ed0875e82df`; seluruh CI PR dan CI push `main` lulus. Delegasi Ketua–Wakil memeriksa permission delegable, created-by-grantor, scope/time bounds, posisi aktif pada periode aktif yang sama, dan mempertahankan identitas Wakil serta Ketua yang diwakili di audit context.
- **PR #20 — M1.6.3 Role/Permission Catalog:** merged. Commit squash `52b3760773473a4b3451a9d7867c58499fb54058`; seluruh CI PR dan CI push `main` lulus. Migration #7 menyemai 8 role sistem dan katalog permission; tidak membuat role-permission grants otomatis. Hanya `proposal.approve.stage` yang ditandai delegable, sementara persetujuan final proposal/dana non-delegable.
- **PR #22 — M1.6.5 Role Assignment Lifecycle:** merged. Commit squash `dc1597c9721cc956a1ad0a9f3e1c586a1dee1cc4`; seluruh CI PR lulus. Service membuat/mencabut assignment role berbasis scope, memvalidasi membership periode dan appointment divisi, menjaga histori revocation, melarang self-assignment/self-revocation, memisahkan provisioning Admin/Pembina, serta mencatat audit transaksional.
- **PR #24 — M1.6.6 Role Assignment HTTP API:** merged. Commit squash `0300a7db0425cf3e7500f0b415a41ad8c3867d70`; seluruh CI PR lulus. Endpoint create/revoke memakai session server-side, exact-origin guard, strict JSON parser, mandatory password-change gate, dan service authorization dengan audit transaksional. Belum ada endpoint read/list.\n- **PR #25 — Progress update:** merged. Commit squash `2a10eb99c13b6cbc85bbac16da5061645784911c`.\n- **PR #26 — M1.6.7 Role Assignment Authority Policy:** merged. Commit squash `bd62780a65cdf3efc38ee9bc9e4408b9829a8c81`. Menetapkan kewenangan pengelolaan role organisasi oleh Ketua OSIS, memisahkan provisioning Admin teknis, dan menjaga role eksekutif/Pembina tetap terlindungi.\n- **PR #27 — M1.6.7 Ketua Role Assignment Permission:** merged. Commit squash `4d475cf56711944259f67f5f9325183fcf498d3f`. Migration `00010` memberi `access.role_assignment.manage` hanya kepada `ketua_osis`; integration tests membuktikan akses dalam scope aktif dan penolakan di luar scope serta untuk Admin/Wakil. Seluruh CI lulus.

Skema authorization M1.3 telah digabung ke `main` melalui PR #5.

## 4. Verifikasi dan pengujian

**CI GitHub Actions PR #27 lulus seluruhnya**: PostgreSQL migrations, Go integration tests, `go vet`, web type check, dan production build. CI push `main` setelah merge PR #27 sedang berjalan pada saat pembaruan ini. PR #18–#22 dan #24 masing-masing telah lulus seluruh job CI PR:

- Goose migration #6 account recovery berhasil diterapkan dan status migration diverifikasi.
- `go test ./apps/api/...` lulus, termasuk integration tests PostgreSQL untuk perubahan password, pemulihan password Admin, larangan self-recovery/self-approval, reset MFA dua pihak, penghapusan recovery codes, dan pencabutan sesi.
- `go vet ./apps/api/...` lulus.
- Web type check dan production build lulus.
- M1.6.2 integration tests mencakup delegasi scope/time, verifikasi Ketua/Wakil, non-delegable permission, revocation, dan audit actor label.
- M1.6.3 PostgreSQL integration test memverifikasi role/permission catalog, flags delegability, serta tidak adanya role-permission grants yang dibuat otomatis.

Riwayat pengujian lokal Windows yang dilaporkan sebelumnya (sebelum rangkaian Authentication M1.5) mencakup Go API, Next.js, PostgreSQL lokal pada port 5433, dan migrations 00001–00004. Verifikasi lokal perlu dijalankan ulang setelah perubahan M1.5; hasil CI tidak berarti file `.env` atau konfigurasi lokal otomatis sudah siap.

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
- Audit log wajib mencatat perubahan penting, aktivitas autentikasi/MFA, perubahan otorisasi/delegasi, keputusan proposal/keuangan, kegagalan keamanan/otorisasi, serta akses dan ekspor audit log.
- Identitas audit mendukung actor user/system/anonymous, actor label opsional, request ID, IP, dan user-agent.
- Perubahan penting menyimpan before/after hanya dari field allowlist; rahasia autentikasi dan data sensitif yang tidak diperlukan dilarang dicatat.
- Audit log bersifat append-only untuk aplikasi: tidak dapat diedit/dihapus melalui aplikasi; database menolak UPDATE/DELETE dan role aplikasi tidak diberi hak TRUNCATE.
- Retensi audit log minimal lima tahun; penghapusan setelah masa tersebut memerlukan prosedur terdokumentasi, persetujuan Pembina, dan backup terverifikasi.
- Akses audit log dibatasi menurut peran dan scope; aktivitas melihat/mengekspor audit log juga dicatat.

## 6. Pekerjaan aktif dan catatan

1. Rencanakan UI pengelolaan role assignment untuk Ketua OSIS. Endpoint create/revoke dan grant scoped Ketua sudah tersedia; UI harus menampilkan hanya scope yang dapat dikelola dan tetap menangani penolakan authorization dengan aman. Hak Sekretaris/Anggota yang belum dirinci juga tetap default-deny.
2. Tinjau dan lengkapi hak operasional Sekretaris dan Anggota sebelum menambah mapping role-permission lain. Jangan memberikan kewenangan administratif teknis melalui permission organisasi. Persetujuan akhir proposal/dana harus tetap non-delegable.
3. Hubungkan middleware authorization ke setiap business endpoint setelah modul proposal, keuangan, anggota, dan divisi dibuat. Scope harus diturunkan dari data resource di database, bukan input scope mentah dari klien.
4. Bangun UI frontend untuk login, MFA enrollment/challenge, logout, ganti password, recovery codes, dan pengalaman `must_change_password`.
5. Sebelum production:
   - Siapkan shared/distributed rate limiter jika API dijalankan lebih dari satu replica; limiter saat ini hanya in-memory per proses.
   - Buat `MFA_ENCRYPTION_KEY` unik per environment, simpan di secret manager, dan siapkan backup key yang aman.
   - Tetapkan `TRUSTED_ORIGINS` yang tepat dan HTTPS; konfigurasi cookie `SameSite` harus sesuai topologi domain web/API.
   - Gunakan runtime PostgreSQL role least-privilege yang terpisah dari migration owner.
   - Seed dan verifikasi akun Admin/Pembina awal dengan prosedur provisioning yang disetujui.
   - Lakukan QA end-to-end oleh Admin serta persetujuan Pembina sesuai kewenangan sebelum rilis.
4. Repository saat ini berstatus **public**. Jangan menambahkan secret, kredensial, data pribadi, atau dokumen internal sensitif sebelum visibilitas repository ditinjau.

## 7. Aturan pembaruan dokumen

- Perbarui file ini setiap kali ada milestone selesai, keputusan berubah/dikunci, hasil pengujian penting, atau pekerjaan aktif berganti.
- Catat fakta yang sudah diverifikasi; tandai hal yang masih rencana sebagai belum dimulai/berikutnya.
- Jangan membuat file progres baru untuk pembaruan rutin.
- Dokumen spesifikasi teknis tetap disimpan pada folder dokumentasi sesuai topiknya; file ini hanya ringkasan status dan titik masuk proyek.
