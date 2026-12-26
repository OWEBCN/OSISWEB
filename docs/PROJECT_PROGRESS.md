# OWEB — Project Progress (Single Source of Truth)

## Snapshot terbaru — 26 Desember 2026 (main `9f5916ca`)

### Batch Finance period-close race coverage — PR #752–#755

- **PR #752 merged**: mengoreksi panduan evidence agar R2 dan ClamAV diperlakukan sebagai adapter source, bukan provider/deployment produksi yang dipilih. API-gateway upload flow tidak mensyaratkan browser-to-storage CORS. Documentation-only.
- **PR #753 merged** sebagai base PR #755 (`29e5efc5c6e955895eb74a212208959f99b6e467`): menambah PostgreSQL-backed real-HTTP close-wins tests untuk Budget Line create/update/delete dan Budget Revision submit.
- **PR #754 ditutup tanpa merge** sebagai superseded branch. Perubahan Fund Request lifecycle dipindahkan/rebased ke PR #755; jangan hitung #754 sebagai deliverable.
- **PR #755 merged** sebagai `9f5916cad50d8fb591d7471e40c58472bc901a50`. Exact-head CI run `51973228463` lulus 3/3: Web checks (typecheck/build/browser E2E), Go API/database (migrations, Go tests, vet), dan Browser E2E dengan Go API + PostgreSQL.
- PR #755 menambah enam PostgreSQL-backed real-HTTP race cases untuk Fund Request update, submit, cancel, review, final decision, dan verification. Tiap writer dibuktikan menunggu authoritative period-row lock; archival menang; request mendapat HTTP 409; state/actor metadata tetap; tidak ada target workflow event atau success audit. Perubahan test-only, tanpa runtime/schema/production grants/accounting policy/infrastructure changes.
- Test fixtures menggunakan akun aktor terpisah untuk owner, reviewer, decision-maker, dan verifier serta permission codes disposable test-only. Ini membuktikan actor attribution dan lock behavior pada enam route yang diuji; bukan acceptance atas role-permission matrix produksi atau bukti semua writer.
- Tidak ada issue terbuka dan tidak ada PR terbuka setelah merge PR #755 pada saat snapshot ini diperbarui.
- Backlog tetap **99 PASS / 501 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE** dari 600 work items. Ini acceptance-evidence coverage, bukan persentase penyelesaian produk/MVP; OWB-243 tetap UNVERIFIED.
- Finance Core masih belum selesai: balanced adjustment journals, formal bank/cash reconciliation, signed closeout certificate, custody handover/outstanding-work history, configurable dues workflow, evidence retention/legal hold/destruction, dan production operational gates. Midtrans tetap paused/tidak digunakan; dues parameters dan account-code/currency/rounding policy tidak boleh diberi default tebakan. Hosting/storage/scanner production provider belum dipilih.
- Milestone terakhir yang tercatat tetap 4/10 selesai penuh, 2/10 berjalan (M2.4, M2.5), dan 4/10 belum dimulai (M2.6, M3, M4, M5). Belum ada reweight/reassessment. MVP belum siap rilis bersama public + internal; full QA, admin use-case testing, Pembina approval, dan release gates tetap wajib.
- `docs/PROJECT_PROGRESS.md` tetap satu-satunya sumber progres; root `progress.md` tidak dibuat ulang.

---

## Snapshot terbaru — 26 Desember 2026 (main `371d0aab`)

### Repository audit and PR #751 reconciliation

- **PR #751 merged** sebagai `371d0aab25591a3250ae5a4921ef3a82d2875e5a`; exact-head CI run `51970881617` lulus 3/3 (Web, Go API/database, Browser E2E). Perubahan hanya merekonsiliasi progres PR #731–#749.
- Audit struktur `main`: 545 tracked files, 73 file dokumentasi, dan 60 SQL migrations. Hanya satu PR terbuka sebelum #751 merge (#751); tidak ada issue terbuka. Setelah merge, tidak ada PR/issue terbuka.
- Tidak ditemukan file PRD khusus atau folder `docs/01-requirements` pada tree saat audit. `docs/README.md` mengindeks sejumlah kategori yang belum ada di tree. Dokumen implementasi yang berstatus plan/proposal tidak boleh diperlakukan sebagai PRD/approval. Keputusan yang tersedia tersebar di ADR, security specs, implementation contracts, dan progress history; scope baru tetap memerlukan persetujuan eksplisit.
- Recount langsung terhadap 600 baris `OWB-*` pada backlog: **99 PASS / 501 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. Hitungan baris tepat 600; ini acceptance-evidence coverage, bukan persentase penyelesaian produk.
- Audit menemukan koreksi provider yang perlu konsisten: R2 dan ClamAV adalah adapter yang ada di source, bukan keputusan provider/deployment produksi. PR ini memperbarui tiga dokumen M2.4 agar tidak menyatakan R2 sebagai provider terpilih, tidak mengasumsikan ClamAV deployment, dan tidak meminta browser-to-storage CORS untuk alur API gateway.



### Batch Finance audit atomicity dan progres PR #731–#749

- **PR #731 merged** sebagai `f8fa80176612c1ea2fd40f97959584e7a3965379`; exact-head CI `51967297811` lulus 3/3.
- **PR #732 merged** sebagai `a278d589892422ddae4075688972a76030795d88`; exact-head `51968247879` dan post-merge `51968806913` lulus 3/3. Menambah PostgreSQL HTTP test rollback Cashbook adjustment saat audit gagal.
- **PR #737 merged** sebagai `733553177d90d575fccc4b5a5b40163dc1c9a90f`; exact-head `51968690295` dan post-merge `51969299757` lulus 3/3. Menambah uji audit atomicity Budget Line creation.
- **PR #739 merged** sebagai `52a4c60e282b79d236ce876173dc39d9d895fc8a`; exact-head `51968864309` dan post-merge `51969446265` lulus 3/3. Menambah uji audit atomicity Budget Revision creation, termasuk rollback revision, cloned lines, domain event, dan audit row.
- **PR #747 merged** sebagai `311c1d5b76d72a36559bc834c0bf3e8bf608ba5a`; exact-head `51969535546` lulus 3/3. Mengelompokkan tujuh PostgreSQL audit-failure tests: Budget Plan create dan Fund Request create, submit, review, final decision, verification, serta cancellation. Flow multi-aktor mempertahankan histori tahap sebelumnya yang sudah committed.
- **PR #749 merged** sebagai `d46291df26c5f582546c9197ded331e8ad05dfc4`; exact-head CI `51970164267` lulus 3/3. Menguji Budget Revision submit/review/decision audit-failure rollback dengan tiga aktor, retry setelah trigger audit dipulihkan, serta Budget Line update/delete rollback.
- PR #733–#736, #738, #740–#746, #748, dan #750 ditutup sebagai stale/superseded atau digabung ke PR pengganti/kelompok; bukan deliverable. PR #732/#737/#739/#747/#749 adalah hasil kanonis.
- PR #730 post-merge CI `51967136155` kini terkonfirmasi lulus 3/3.

### Batas cakupan dan status Finance

- Perubahan #732/#737/#739/#747/#749 adalah test-only; tidak mengubah runtime, schema/migration, production grants, atau accounting policy. Tes ini memverifikasi rollback transaksi bisnis + domain event + audit event pada rute yang diuji, bukan seluruh writer/worker/direct-SQL/external effects atau effective production DB grants.
- OWB-243 tetap **UNVERIFIED**. Tidak ada acceptance row yang dinaikkan oleh batch ini.
- Finance Core masih belum selesai: balanced adjustment journals, formal bank/cash reconciliation, signed closeout certificate, custody handover/outstanding-work history, configurable dues workflow, evidence retention/legal hold/destruction, dan production operational gates.
- Midtrans tetap paused. Dues amount/cadence/due date/exemptions/late fees/account-code policy serta currency/rounding policy tidak boleh diberi default hasil tebakan. Hosting/storage/scanner production provider belum dipilih.
- Backlog tetap **99 PASS / 501 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE** dari 600 work items. Ini 16,5% acceptance-evidence coverage, **bukan** persentase penyelesaian produk/MVP.
- Milestone terakhir tetap 4/10 selesai penuh, 2/10 berjalan (M2.4, M2.5), 4/10 belum dimulai (M2.6, M3, M4, M5). Belum ada reweight/reassessment. MVP belum siap rilis bersama public + internal; full QA, admin use-case testing, Pembina approval, dan release gates tetap wajib.
- `docs/PROJECT_PROGRESS.md` tetap satu-satunya sumber progres; root `progress.md` tidak boleh dibuat ulang.

---

## Snapshot historis — 26 Desember 2026 (main `abc8ee93`, sebelum PR #731–#747)

### Batch PR #720–#730

- **PR #720 (docs) merged** sebagai `e3dbbcd859398a89419f61741e1bde5a60c1bd86`; exact-head CI `51961812315` dan post-merge CI `51961271608` lulus 3/3. Menyatukan catatan strict-pagination rollout dan status M2.4.
- **PR #721 merged** sebagai `40326e42fb97e56e99eb12bcf268303d219e3332`; exact-head `51963556903` dan post-merge `51964051935` lulus 3/3. Menambah authenticated HTTP tests untuk duplicate `limit`/`offset` pada Budget dan Cashbook.
- **PR #725 merged** sebagai `ff6c5379e35ebc72b8883965d447eef8875f4b4a`; exact-head `51964196640` dan post-merge `51964807359` lulus 3/3. Browser E2E menguji alur laporan Finance melalui tiga sesi terpisah: preparer/Bendahara → reviewer/Ketua → approver/Pembina. Permission tambahan hanya berada di disposable E2E seed, bukan production grants.
- **PR #727 merged** sebagai `7f158dbc76ed1bdd1f8342511e3935ad4f08f5b9`; exact-head `51964870661` dan post-merge `51965404031` lulus 3/3. Menambah HTTP tests duplicate pagination untuk Fund Request list/history dan evidence metadata list.
- **PR #728 merged** sebagai `dec97f5e38f98d7cc57fd7c4aec205224b8a559f`; exact-head `51965434154` dan post-merge `51966406290` lulus 3/3. PostgreSQL-backed real-HTTP close-wins tests mencakup Budget Plan create, Fund Request create, Finance report prepare, Cashbook adjustment, dan Fund Request disbursement. Ketika close memenangkan row lock, tiap writer harus mengembalikan 409 dan tidak meninggalkan row/event/audit sukses; disbursement mempertahankan status `verified` tanpa Cashbook posting.
- **PR #730 merged** sebagai `abc8ee93eb835b6c4ae84820137209aae826d9a5`; exact-head CI `51966571067` lulus 3/3. Finance report snapshots kini memuat `ledger_manifest` yang menyimpan cutoff timestamp, jumlah Cashbook entries, dan ordered entry IDs dalam snapshot database yang sama. Integration test membuktikan append dari transaksi lain setelah snapshot dimulai tidak masuk ke manifest yang sudah terbentuk. Post-merge CI `51967136155` kemudian terkonfirmasi lulus 3/3.
- PR lama yang stale/superseded ditutup tanpa merge: #702, #716, #717, #718, #719, #722, #723, #724, #726, dan #729. PR tertutup tersebut bukan deliverable; perubahan canonical hanya dihitung dari PR merged di atas.

### Batas bukti dan status Finance

- PR #728 memperluas bukti OWB-243 untuk lima keluarga writer, tetapi **OWB-243 tetap UNVERIFIED**: seluruh writer/worker/direct-SQL/external side effects, DB ownership/effective grants produksi, dan lifecycle evidence belum tercakup penuh.
- `ledger_manifest` adalah inclusion set yang dapat diaudit untuk report version. Ini **bukan** signed closeout certificate, bank/cash reconciliation, unresolved-exception register, custody handover, atau bukti saldo eksternal. Closeout acceptance row tetap terbuka.
- Finance Core masih belum selesai: balanced adjustment journals, formal reconciliation, close certificate, custody handover/outstanding-work history, configurable dues workflow, evidence retention/legal hold/destruction, dan production operational gates masih memerlukan implementasi/bukti tersendiri.
- Midtrans tetap paused/tidak digunakan. Nominal, cadence, due date, exemptions, late fees, dan account-code policy tidak boleh diberi default hasil tebakan. Keputusan currency/rounding/accounting policy tetap approval gate. Hosting/storage/scanner production provider belum dipilih.
- Tidak ada perubahan role production, production permission grants, schema/migration, accounting policy, atau provider decision pada batch ini; report manifest bersifat additive.

### Recount backlog dan milestone

- Recount langsung dari `docs/07-implementation/oweb-600-work-item-backlog.md`: **99 PASS / 501 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE** dari 600 work items. Ini 16,5% acceptance-evidence coverage, **bukan** persentase penyelesaian produk/MVP. PR test di atas tidak mempromosikan row broad OWB-243.
- Milestone terakhir yang tercatat: 4/10 selesai penuh, 2/10 berjalan (M2.4, M2.5), 4/10 belum dimulai (M2.6, M3, M4, M5). Belum ada reweight/reassessment baru.
- MVP belum siap rilis bersama public + internal. QA penuh, Pembina approval, release gates, dan milestone yang belum selesai tetap wajib.
- `docs/PROJECT_PROGRESS.md` tetap satu-satunya sumber progres; root `progress.md` tidak boleh dibuat ulang.

---

> **Satu-satunya sumber progres OWEB.** Dokumen ini (`docs/PROJECT_PROGRESS.md`) adalah sumber utama untuk snapshot, keputusan, status PR/CI, backlog, blocker, dan riwayat implementasi. Semua pembaruan wajib dilakukan di sini; jangan membuat atau memelihara salinan progres di lokasi lain.

## Snapshot historis — 26 Desember 2026 (sebelum PR #720–#730)

### Batch close-wins Operations/Secretariat #665–#670

- PR #665 merged: dokumentasi direkonsiliasi terhadap batch #657–#664. PR #666 merged: tiga PostgreSQL-backed real-HTTP tests untuk update milestone, add dependency, dan reorder; ketika close menang, masing-masing route mengembalikan HTTP 409 tanpa perubahan/event/audit sukses.
- PR #667 merged: Task update close-wins test. PR #668 merged sebagai `1d9660caad11bae8e88adc46c69d460e69ccdbbe`: Task creation close-wins test; exact-head workflow `51933478171` lulus 3/3.
- PR #669 merged sebagai `b45b0c843bd3b55f2ba40f2fa17c4d4a0df9b3ac`: Activity update close-wins test; exact-head workflow `51933618094` lulus 3/3.
- PR #670 merged sebagai `73b2213a2d46e7f9b7ac49c3b0b0b82ed3ca82f2`: Committee section creation close-wins test; exact-head workflow `51933702982` lulus 3/3.
- Test scope is specific: the close transaction wins the authoritative period-row lock; the losing HTTP writer returns 409 and leaves no corresponding record/event/success-audit side effect. These tests do not prove every writer route, all indirect DB effects, external storage reconciliation, background processes outside the API, or effective production database grants.
- The earlier #664 OPEN/queued note is superseded: #664 was merged after its exact-head CI `51932104514` passed 3/3. PRs #665–#670 are also merged.
- Backlog remains 600 items: **91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. This is acceptance-evidence coverage, not product/MVP completion percentage. Do not promote OWB-243 or unrelated rows based only on these selected route tests.

### Status produk dan release gates

- Finance Core book closeout/handover, balanced adjustment journals, reconciliation, configurable dues workflow, evidence retention/hold/destruction, M2.5, M2.6, M3, M4, M5, full QA and release gates remain unfinished or not fully verified.
- Midtrans remains paused. Dues amount/cadence/due date/exemptions/late fees/account-code policy remain configurable and must not receive invented defaults. Currency minor-unit/rounding and accounting policy decisions remain separate approval gates.
- Hosting/storage/scanner production provider and deployment are not selected. Existing source adapters do not constitute approval or proof of production configuration.
- **Sumber progres tunggal:** `docs/PROJECT_PROGRESS.md`. Do not recreate or maintain root `progress.md`.

- **Riwayat sebelum batch terbaru:** PR #639 merekonsiliasi snapshot PR #636–#638; PR #640 memperbarui kontrak historical-read/period-close; PR #641 menambah uji BIGINT maksimum pada disbursement Fund Request → Cashbook; PR #642 memperbaiki pemetaan serialization failure pada Cashbook. PR #643 memperbarui snapshot tunggal. Semua PR tersebut sudah merged; detail merge dan CI historis dipertahankan pada catatan berikut. Backlog tetap 600 item: 91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE; hitungan ini adalah evidence coverage, bukan persentase penyelesaian MVP.
- **PR dokumentasi:** PR #646 sudah merged; dokumentasi utama dan inventory periode telah direkonsiliasi dengan PR #642–#647.
- **Historical member reads:** endpoint arsip eksplisit untuk appointment/membership-change (PR #586, pagination PR #591) dan riwayat change-request milik pengirim sendiri (PR #588) sudah merged. Tidak ada general archive browser; active directory, reviewer queue, dan mutation routes tetap pada batas aktif/permission yang ada.
- **Infrastructure/provider decision:** hosting produksi belum dipilih. R2 dan ClamAV adapter yang ada di source adalah implementasi teknis yang sudah tersedia, bukan keputusan untuk memakai R2/ClamAV pada deployment. Jangan menganggap bucket, endpoint, worker, signature updater, credential, network route, atau provider produksi sudah disetujui/dikonfigurasi. Tetap provider-neutral sampai target infrastruktur dan scanner disetujui secara eksplisit.
- **Backlog recount:** 600 unique work items; **91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE** (15.17% evidence rows accepted). OWB-241 now includes migration 00060 DELETE/TRUNCATE guards and PostgreSQL tests; OWB-242 remains supported by audit-rollback tests. OWB-225–230 remain scoped to the evidence pipeline and upload lifecycle tests. PR #600–#624 changes are not automatically accepted; only individually reviewed rows are promoted. This is evidence coverage, not MVP completion or release readiness. Milestone status remains 4/10 from the last recorded milestone review and has not been reweighted/reassessed.

- **PR #614 (MERGED):** audited append-only Cashbook adjustment posting, UI, PostgreSQL integration test, dan real-API Browser E2E. Merge commit `4dcdff676113fdd592ff96cdba4bae1c1dc9c7c7`. Exact-head run `51834427832` lulus 3/3 (Web, Go API/database, Browser E2E + PostgreSQL). Post-merge run `51835170482` selesai SUCCESS 3/3 (Web, Go API/database, Browser E2E + PostgreSQL).
- **Fokus produk berikutnya:** menuntaskan period closeout/handover sebagai alur organisasi dan Finance, bukan menambah pagination atau audit test terpisah tanpa menyelesaikan alur pengguna.
- **PR #616 (MERGED):** audited permanent period closeout pada merge commit `cea19d73ccb6e7d8adae0d5bb52b9d1dc3364691` (26 Desember 2026). Exact-head CI run `51838821840` lulus 3/3. Implementasi mencakup metadata `closed_at`/`closed_by` immutable, permission `organization.period.close` hanya Ketua OSIS/Pembina, period-first lock, audit atomik, endpoint, UI `/organization/periods`, serta tes PostgreSQL dan Browser E2E. Penutupan final; tidak ada reopen atau penghapusan pending work.
- **PR #617 (MERGED):** rekonsiliasi dokumentasi setelah #616; mengoreksi status historical-read route PR #588 dan menegaskan R2/ClamAV hanya adapter source, bukan keputusan provider produksi. Hosting, storage, dan scanner produksi tetap belum dipilih.
- **PR #618 (MERGED):** migration `00058_require_active_period_for_archival.sql` memperketat database guard agar hanya periode `active` yang boleh berpindah ke `archived`, bahkan ketika SQL langsung menyertakan metadata close. Fixture lintas authz/database/evidenceupload/member/operations diperbarui mengikuti state machine dan menjaga active fixture. Exact-head CI run `51841492502` lulus 3/3; merge commit `76c14eac5c824d90c64fd0b67e4d9d8624d9f5c5`. Ini menutup satu celah transisi DB, bukan bukti bahwa seluruh direct-DML actor privilege atau writer inventory sudah selesai.
- **PR #621 (MERGED):** migration `00059_reject_archived_period_insert.sql` menambahkan BEFORE INSERT guard sehingga periode baru wajib dibuat tanpa status `archived` maupun closure metadata; penutupan harus melalui transisi active-to-archived yang diaudit. Tes PostgreSQL menguji INSERT archived tanpa metadata dan dengan metadata forged, serta memastikan row tidak tersimpan. Fixture evidenceupload/member/operations diubah agar archived fixture melalui lifecycle helper. Exact-head CI run `51843848076` lulus 3/3; merge commit `9bc7a6d9d34220919a8d7e3f93cad7a68fdd66f1`. Tidak ada post-merge push run yang terpicu/terlihat untuk commit ini; exact-head checks seluruhnya lulus.
- **PR #624 (MERGED):** migration `00060_reject_archived_period_delete.sql` menolak DELETE periode archived dan TRUNCATE ketika ada periode archived. Exact-head CI `51845673180` lulus 3/3; merge `d2e8a9e5655304b6bdd9eb886cf2c3872c3a0d1d`. Post-merge workflow run belum muncul pada lookup.
- **Batas scope:** closeout state transition bukan keseluruhan Finance closeout. Book closing, balanced adjustment journals, handover record, outstanding-work history, evidence retention/hold/destruction, dan operational production proof tetap terbuka.
- **Progress milestone (berdasarkan 10 baris milestone, bobot setara hanya untuk hitungan status):** 4/10 selesai penuh (40% milestone tertutup); 2/10 berjalan (M2.4, M2.5); 4/10 belum dimulai (M2.6, M3, M4, M5). Angka 40% bukan klaim bahwa keseluruhan MVP sudah 40% siap karena kompleksitas milestone tidak sama.
- **Backlog evidence (current recount):** 91/600 PASS (15,17%); 509/600 UNVERIFIED; 0 FIX REQUIRED, 0 BLOCKED, 0 NOT APPLICABLE. Ini cakupan bukti acceptance, bukan persentase penyelesaian MVP.
- **Penilaian MVP:** belum siap rilis bersama public + internal. M3 (Public Portal, Recruitment, AspiWa), M2.6 (ekstensi divisi), M2.4 (Finance closeout), M2.5, dan M5 masih memiliki scope belum selesai. M4 tutorial/AI/PWA juga belum lengkap, dengan AI Assistant dan PWA mengikuti gate provider/keamanan.

## 26 Desember 2026 — PR #646–#647 merged; role-assignment close-wins concurrency

- PR #646 (dokumentasi) merged sebagai `d08af5d7fcfd893e8fa6e25135143366501ba813`; exact-head CI `51854917360` lulus 3/3. Snapshot progres dan inventory period-close diperbarui setelah #643–#645.
- PR #647 (test-only) merged sebagai `0351f1ac1862b4c117083fb339b2536a5bffd8eb`; exact-head CI `51855005482` lulus 3/3. Dua tes PostgreSQL service-level mengunci row periode pada transaksi penutup, menunggu `AssignRole`/`RevokeRoleAssignment`, mengarsipkan periode lebih dahulu, lalu memastikan service menolak perubahan tanpa row assignment/revocation atau audit event.
- Post-merge push runs `51855751454` (#646) dan `51855762441` (#647) terdeteksi `in_progress` pada saat pembaruan ini; jangan menganggap post-merge CI lulus sebelum hasil final dicek.
- Tidak ada perubahan runtime, schema, permission, role grant, atau kebijakan organisasi. Tes #647 bukan HTTP-level test. Evidence-upload lifecycle close-vs-write per-route dan matrix route Operations/Finance tetap terbuka.
- Main saat snapshot ini: `0351f1ac1862b4c117083fb339b2536a5bffd8eb`. Tidak ada PR terbuka pada pemeriksaan setelah merge #647.

- PR #626 (docs) merged as `5bc1ee0d04bd441cfac93da26f851ce26cd76feb`; exact-head CI run `51846701480` passed 3/3. Its post-merge push run `51848290225` was still running at this snapshot.
- PR #627 (test-only) merged as `8d3e7b52712ce3f48d2dbc745bc8a9661ff70fe2`; exact-head CI run `51846667480` passed 3/3. PostgreSQL integration coverage accepts the exact positive signed BIGINT maximum, rejects zero/negative/overflow values and malformed currency, and races eight requests with one period-scoped idempotency key, asserting exactly one ledger row, generated event, and audit record. Its post-merge push run `51848323506` was still running at this snapshot.
- These changes do not alter runtime behavior, finance approval policy, chart of accounts, or production permissions. They do not implement double-entry journals, book closeout, inter-period handover, bank reconciliation, dues, or retention/hold/destruction policy.
- Backlog remains **91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. No acceptance row was promoted: the existing 600-row catalogue has no distinct Finance Cashbook adjustment-boundary row matching the complete scope of this test.
- Current `main` merge commit at this snapshot: `8d3e7b52712ce3f48d2dbc745bc8a9661ff70fe2`. Keep `docs/PROJECT_PROGRESS.md` as the only progress source; do not recreate root `progress.md`.

## 26 Desember 2026 — PR #636–#638 merged; concurrency, evidence reconciliation, and archived member-read inventory

- PR #636 (Cashbook income concurrency) merged as `397ca39993a7399ccb30d933b5f90dfcd49d18a5`; exact-head CI run `51850413461` passed all 3 jobs (Web, Go API/database, Browser E2E with PostgreSQL). The test races eight authenticated requests using one period-scoped idempotency key, asserts exactly one ledger row, Cashbook event, and audit event, then verifies a later retry returns 409 Conflict.
- PR #637 (Finance/progress documentation) merged as `5ba84db894488d1d751e087d07b9dc5ad4bb42a0`; exact-head CI run `51850220903` passed all 3 jobs. It reconciles disbursement concurrency and injected Cashbook-event/audit failure rollback claims with PR #565/#567 integration and CI evidence. It does not approve account-code policy, production grants, or bank reconciliation.
- PR #638 (period-closure historical-read inventory) merged as `a6455b34e0fbb2a9ab86353f8561fdd400a9e862`; exact-head CI run `51850606185` passed all 3 jobs. It documents explicit archived appointment, membership-change, and submitter-only change-request reads, while preserving active-only directory/detail, organization structure, division-placement lookup, and review queue.
- PR #635 closed without merge because its older progress snapshot was superseded by PR #637. PR #633 and #634 remain closed without merge; no unmerged change from them is counted as delivered.
- Main baseline after this batch: `a6455b34e0fbb2a9ab86353f8561fdd400a9e862`. Backlog recount: 600 rows, 91 PASS / 509 UNVERIFIED / 0 FIX / 0 BLOCKED / 0 NOT APPLICABLE. The new Cashbook income concurrency test is not promoted to PASS because no distinct backlog acceptance row has yet been mapped to its full scope.
- No runtime behavior, authorization grants, accounting policy, external bank transfer, or production infrastructure/provider decision changed in this documentation/test batch.

## 26 Desember 2026 — PR #628–#632 merged; Cashbook validation and balance test expansion

- PR #628 (progress documentation) merged as `c07630249f20cf59290093a570d2f7d9910ebe2a`; exact-head CI run `51848440532` passed 3/3.
- PR #629 (Cashbook adjustment test matrix) merged as `5b4ffff777856adbedff1e7ae36911d36024ad61`; exact-head CI run `51848699040` passed 3/3. Adds 22 invalid and 8 valid boundary cases, plus an assertion that invalid requests do not add ledger rows, generated events, or audit records.
- PR #630 (Cashbook income validation) merged as `9f94b97c0805233ed879487bf00a2576eddba4ed`; exact-head CI run `51849233775` passed 3/3. Adds malformed amount/currency/account/category/description/timestamp/idempotency cases and verifies no ledger/event/audit side effects.
- PR #631 (Cashbook reversal validation) merged as `4ae99e051b52b42499977c2496f8f5e26f553ba5`; exact-head CI run `51849326412` passed 3/3. Adds malformed reason/timestamp/idempotency cases and verifies no reversal row is created.
- PR #632 (Cashbook balance currency isolation) merged as `206b8428cd9f073279f9e7bea3d2e2f754355bbc`; exact-head CI run `51849408138` passed 3/3. Adds same-account EUR and IDR fixtures and verifies running balances are partitioned by both account and currency while pagination remains stable.
- Post-merge push runs #626 `51848290225`, #627 `51848323506`, #628 `51849129021`, and #629 `51849262446` passed 3/3. Post-merge push runs #630 `51849816642`, #631 `51849861588`, and #632 `51850005303` were still in progress at this snapshot; do not claim them passed.
- PR #633 was closed as stale-base after #632 merged. Its unchanged concurrency test was recreated on current main as PR #636; exact-head run `51850049264` was queued/in progress at this snapshot. PR #634's documentation changes also need a current-main replacement before merge.
- No runtime behavior, permission grants, accounting policy, or production configuration changed in #628–#632. Backlog remains 91 PASS / 509 UNVERIFIED / 0 FIX / 0 BLOCKED / 0 NOT APPLICABLE; do not promote unrelated broad acceptance rows from these focused tests.

## Gelombang pagination operasional — PR #600–#611 (26 Desember 2026)

- **PR #600 (MERGED):** pagination server-side Cashbook ledger, stable ordering, bounded pages, running balance dihitung atas ledger lengkap sebelum page slicing; exact-head run `51824169532` lulus 3/3. Merge `1776e2da07728c6e81b69b972b1db6d8353228e4`.
- **PR #601 (MERGED):** pagination server-side katalog budget plans; exact-head dan post-merge run `51826296585` lulus 3/3. Merge `536fbc2029b9e8252848535754dada8a750b349c`.
- **PR #602 (MERGED):** pagination server-side inbox Fund Request; exact-head run `51827126911` lulus 3/3 dan post-merge push run `51827677625` lulus 3/3. Merge `4458cfe8bdad48e5d8574a0171506fe82e9fdc3a`.
- **PR #603 (MERGED):** correspondence dan document register pagination; exact-head run `51828016931` lulus 3/3. Merge `7fd48d869e1a7bbce7f533727934e9efac2dff2a`; post-merge push run `51828661975` lulus 3/3. Run lama `51827262330` gagal pada Browser E2E karena benturan nilai `reference_number` fixture yang unik; head terbaru memperbaiki tes dan lulus.
- **PR #604 (MERGED):** pagination katalog workflow laporan keuangan; exact-head run `51827360462` lulus 3/3. Merge `ab2e6c75fa679c9471655d03f80ce6469e170210`; post-merge run `51828021878` lulus 3/3.
- **PR #605 (MERGED):** pagination riwayat event Fund Request (endpoint history, bukan inbox); exact-head run `51828105825` lulus 3/3. Merge `a293cb00aa40ad4dd6e3b4576ead836483dc1cbc`; post-merge push run `51828696952` lulus 3/3.
- **PR #606 (MERGED):** pagination budget revisions dan lines; exact-head run `51828355985` dan post-merge run `51829031345` SUCCESS 3/3. Merge `fbc7aecbacf3a6d9394de07bfef3f9acbdb5bb48`.
- **PR #607 (MERGED):** rekonsiliasi dokumentasi gelombang pagination #600–#606; exact-head `51829614937` dan post-merge `51830264516` SUCCESS 3/3. Merge `d8f2ce51ec8ec443f22ad22dd0fd1ea4d9f21c59`.
- **PR #608 (MERGED):** pagination budget revision event history serta report versions/events, termasuk no-store; exact-head `51829625307` dan post-merge `51830285779` SUCCESS 3/3. Merge `eb9b4812e7d6f3f866659ea9f17f9753a60e5ce1`.
- **PR #609 (MERGED):** pagination evidence list dengan kumpulan versions utuh per evidence; exact-head `51830063418` dan post-merge `51830562145` SUCCESS 3/3. Merge `6ec28cec734180b06f0086aa73f6f51140ecb2ac`.
- **PR #610 (MERGED):** pagination riwayat correspondence dan versi dokumen; exact-head run `51830823644` SUCCESS 3/3; post-merge run `51832207443` SUCCESS 3/3 (Web, Go API/database, Browser E2E). Merge `91710699570baf4c0905eeac5a059b5b190a8b16`.
- **PR #611 (MERGED):** pagination kandidat anggota eligible untuk picker Proker roles/committee/issues/tasks/activities; exact-head run `51830982423` SUCCESS 3/3; post-merge run `51832233324` SUCCESS 3/3 (Web, Go API/database, Browser E2E). Merge `662fc81c97b1610abc65fce6773e8788fe743f15`.
- Semua residual pagination yang sebelumnya teridentifikasi dalam wave ini sudah memiliki implementasi PR (#608–#611): budget revision events, report versions/events, evidence list dengan kumpulan versions utuh, correspondence history/document versions, dan eligible membership pickers. Lanjutkan audit bounded-list berdasarkan backlog, bukan dengan menaikkan atau menghapus LIMIT secara membabi buta.
- Post-merge CI harus diverifikasi terpisah dari exact-head CI. Status yang masih berjalan tidak boleh ditandai selesai.

## Snapshot terverifikasi

- **Repository:** `OWEBCN/OSISWEB`
- **Main terakhir diverifikasi:** PR #618 merged sebagai `76c14eac5c824d90c64fd0b67e4d9d8624d9f5c5` (26 Desember 2026); exact-head run `51841492502` lulus 3/3. PR #617 dan #616 juga merged; PR #616 exact-head `51838821840` lulus 3/3. Post-merge push run #616 `51839613524` pernah tertinggal saat snapshot sebelumnya dibuat, tetapi tidak dipakai sebagai bukti kelulusan PR #618. PR #613 sebelumnya mengonsolidasikan dokumentasi dan lulus post-merge push run `51833110290` 3/3. Snapshot implementasi sebelumnya tetap PR #611 (`662fc81c97b1610abc65fce6773e8788fe743f15`); exact-head dan post-merge CI PR #611 (`51830982423`, `51832233324`) serta PR #610 (`51830823644`, `51832207443`) seluruhnya SUCCESS 3/3. PR #609 exact-head/post-merge `51830063418`/`51830562145`, PR #608 `51829625307`/`51830285779`, dan PR #607 `51829614937`/`51830264516` juga SUCCESS 3/3.
- **Tanggal:** 26 Desember 2026
- **Keputusan prioritas terbaru:** Midtrans ditunda atas instruksi pengguna; jangan mengerjakan checkout, webhook, order lifecycle, atau payment reconciliation sampai diaktifkan kembali. Adapter/redirect hardening yang sudah merged tetap dipertahankan.
- **Validasi PR #528:** exact-head dan post-merge Web, Go API/database, serta Browser E2E dengan Go API/PostgreSQL lulus 3/3.
- **PR #547:** Division Operational Portfolio merged; status detail dan CI tercatat pada riwayat di bawah.
- **PR #552:** Secretariat Register dan Calendar Controls merged; exact-head run `51657335169` dan post-merge run `51657944229` lulus 3/3.
- **PR #555:** evidence image dimension overflow guard merged; exact-head run `51658098822` lulus 3/3.
- **PR #557:** Fund Request Workspace controls merged; exact-head run `51660276795` dan post-merge run `51661018348` lulus 3/3.
- **PR #559:** Cashbook Ledger Workspace merged; exact-head run `51661994469` dan post-merge run `51666319902` lulus 3/3.
- **PR #562:** Budget Plan Workspace controls merged as `e87c33e25012beb06b8e2ad49be2d278cddc2579`; exact-head run `51734774102` and post-merge run `51735469530` passed all 3 jobs (Web, Go API/database, real-API Browser E2E).
- **PR #565:** Concurrent Fund Request disbursement guard merged as `f6f6eee63c447e4bcdc3382cec069b540e16c6bd`; exact-head run `51736197981` and post-merge run `51736777361` passed all 3 jobs.
- **PR #566:** Documentation and 600-item backlog reconciliation merged as `bc64bd3f1118369de1a562e2795b751ac88b26da`; exact-head run `51737128073` and post-merge run `51737744909` passed all 3 jobs. Follow-up progress push run `51737867586` also passed all 3 jobs.
- **Historical backlog recount (baseline after PR #598):** 600 unique work items; **83 PASS / 517 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. This historical count is superseded by the current 91/509 recount at the top of this document. It remains here to preserve the prior baseline. The later PR #600–#618 changes are not automatically accepted; only individually reviewed rows are promoted. UNVERIFIED means evidence is incomplete, not that a defect is confirmed.
- **PR #567:** Audit-write failure rollback regression merged as `811bc7f0f4dca2311b5f73611cc4a86b62a4e50b` from exact head `c52f0f0498ee158f33e2b2e534b747febc2ee4fe`. Exact-head run `51738712051` and post-merge run `51739840988` passed all 3 jobs; OWB-183 is PASS.
- **PR #568:** Cashbook event failure rollback regression merged as `76164615282c15fadf2a5da02ab99987e9e5617e` from exact head `cd5f1dcdd45478dae60912ac5cdb9a8a9326fb8b`. Exact-head CI run `51740660534` passed all 3 jobs (Web, Go API/database, real-API Browser E2E); post-merge push run `51741292230` passed all 3 jobs.
- **PR #569:** Cashbook amount/currency/schema constraint integration coverage merged as `e422ac8009cacdc05d216d7d35b0c5aaf9fd4c74` from exact head `b7df6c23f4498620f4c5e0219dfdb2ea1946830d`. Exact-head run `51741881227` and post-merge run `51742553662` passed all 3 jobs.
- **PR #579:** protected-role and self-operation denial evidence merged as `aad2444f0d64233a1228867e659c1758d6635c4b` from exact head `e78ff93c30038c4ceb7215d26a48da8a992c99a6`. Exact-head CI run `51764747696` passed all 3 jobs, including real API/PostgreSQL Browser E2E. OWB-070 is PASS; the PR changed documentation/backlog only and introduced no runtime grants or bypasses.
- **PR #580:** closed without merge after its exact-head Browser E2E exposed an ambiguous `Periode` locator (24 browser tests passed; one failed). The fix was committed to the same feature branch and the work was reopened as PR #581; no runtime defect was attributed to the failed locator.
- **PR #581 (MERGED):** versioned Finance report workflow merged as `fe64846e0581329889e182ef515608d3f100ed1a` from exact head `fb65415577574c10de65d6855bed70f3e024f440`. Latest exact-head CI run `51770095131` passed 3/3. Adds immutable period-scoped report snapshots/versions/events, Treasurer → Chair → Pembina transitions, default-deny permission catalog entries (no production role grants), API/UI, and PostgreSQL integration. Main backlog is 69 PASS / 531 UNVERIFIED. Snapshot covers Cashbook and approved Budget vs Actual but omits dues/member payment status and bank reconciliation. Subsequent PR #583–#585 delivered Cashbook CSV/XLSX/PDF exports, immutable report-snapshot CSV/XLSX exports, and Budget vs Actual XLSX/PDF exports; broader Finance acceptance remains open.
- **Dokumentasi:** PR #530 menggabungkan snapshot dan seluruh riwayat ke satu dokumen progres; hasil konsolidasi kini dipelihara hanya di `docs/PROJECT_PROGRESS.md` (file root `progress.md` sudah dihapus). Merge historis `9613eb6198004685f3ad458626e5d9d169f08427`.
- **Cashbook reversal:** PR #531 merged sebagai `b2f97b90f35a55f3670f2b0b9f68e5ad66fe4df6`; exact-head dan post-merge CI lulus 3/3.
- **Strict budget JSON:** PR #532 merged sebagai `c75f57758c184c7131fbe8eaa7868db90fb52558`; exact-head CI run `51591990100` lulus 3/3.
- **Cashbook UI:** PR #533 merged sebagai `0e83746b4e3ced147560e5ac3d9e17889018e872`; exact-head CI run `51624146258` dan post-merge run `51624799941` lulus 3/3.
- **Finance Budget/Fund Request:** PR #534 merged sebagai `2237d3f02536116d8d99b6539d87424354d7eed7`; exact-head CI run `51626301530` lulus 3/3 (Web, Go API/database, Browser E2E).
- **Calendar filters & iCalendar export:** PR #535 merged sebagai `953a4ae11d941b54846a241e37cfc2b4ee490b75`; exact-head CI run `51629672978` lulus 3/3 (Web, Go API/database, Browser E2E).
- **M2.6 division matrix:** PR #536 merged sebagai `8deb44a8397198fdbea768b859870da1f913c123`; menetapkan 30 work item lintas lima divisi.
- **Midtrans Snap redirect hardening:** PR #538 merged sebagai `aec21859381e48d4b6e5db0360233ce714f1a842`; exact-head CI run `51635524696` lulus 3/3.
- **Cashbook budget currency integrity:** PR #541 merged sebagai `141f882fc3b3dcfdb1c6b2965ca7e29e78ae9ac5`; exact-head run `51640250073` lulus 3/3.
- **Finance Budget vs Actual:** PR #542 merged sebagai `47946ed41e50dcb32f2480b6a9b3111f7785c310`; exact-head CI run `51643467162` lulus 3/3 (Web, Go API/database, Browser E2E).
- **Fund Request approved-budget selector:** PR #543 merged sebagai `7546a5d3b17dbd610aa5ad5a8854e071a01e2da9`; exact-head CI run `51645261699` lulus 3/3.
- **M2.6 Division Event Readiness:** PR #544 merged sebagai `e3fb4899a6ced76776b8a25dbabde9bbf15bffd1`; exact-head CI run `51646528681` lulus 3/3. Post-merge run `51647201870` selesai SUCCESS 3/3.
- **Cashbook income reversal UI:** PR #545 merged sebagai `076eeb7d12be5e76b4de07f8eb439fa942cdfd65`; exact-head CI run `51648934995` lulus 3/3 (Web, Go API/database, Browser E2E).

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
- **PR #533:** Cashbook workspace UI, authorized Finance period catalog, running-balance ledger, transaction history, and manual-income form; merge `0e83746b4e3ced147560e5ac3d9e17889018e872`.

Detail teknis setiap paket berada di dokumen implementasi modul. Riwayat historis dan keputusan per tanggal berada pada bagian bawah dokumen ini. Dokumen ini adalah satu-satunya pusat progres.

## Blocker dan batas kebijakan

- Finance MVP masih memerlukan workflow iuran/dues dengan aturan yang belum ditentukan, bank/cash reconciliation (metode dan otoritas belum disetujui), closeout/handover, adjustment journals berpasangan bila kebijakan akuntansi disetujui, archive/retention/hold/destruction, dan penyelesaian operational readiness. Midtrans checkout/webhook/payment reconciliation ditunda atas keputusan pengguna dan bukan blocker aktif.
- Nominal iuran, cadence, jatuh tempo, pengecualian, denda, dan account catalog tidak boleh diasumsikan.
- Finance evidence tetap private; batas 5 MB dan PDF/JPG/JPEG/PNG, validasi konten aktual, penolakan file kosong/rusak/mencurigakan, dan security scanning sebelum status safe tetap berlaku.
- Scanner memakai aktor layanan `finance-evidence-scanner`, bukan akun pengguna palsu; hasil terminal scan harus memiliki audit immutable.
- Hosting produksi, R2 bucket/credential/CORS, deployment ClamAV, dan privilege database produksi belum dipilih/divalidasi. Jangan menambahkan konfigurasi provider-specific sebelum keputusan infrastruktur.
- Periode tertutup bersifat final/permanen dan tidak dapat dibuka kembali. Penutupan tidak otomatis diblokir oleh transaksi atau tugas yang belum selesai. Pencabutan role assignment biasa setelah penutupan tidak diperbolehkan.
- Figma migration tetap dilakukan setelah Finance MVP terintegrasi dan diterima, sebelum implementasi M2.5 penuh; seluruh halaman/fitur masuk cakupan, bukan dashboard saja.

## Pekerjaan berikutnya

1. Lanjutkan Finance Core menuju acceptance MVP tanpa Midtrans untuk saat ini; report workflow/versioning dan ekspor CSV/XLSX pada snapshot laporan, serta CSV/XLSX/print-to-PDF pada laporan Cashbook sudah tersedia di source. Fokus berikutnya: dues hanya setelah policy disetujui (semua parameter tetap configurable), closeout/handover, adjustment journals, archive/retention/hold/destruction, dan production evidence operational readiness.
2. Kembangkan M2.5 dari sumber kanonis yang sudah ada; kalender saat ini hanya proyeksi baca-saja awal.
3. Lanjutkan M2.6, M3, M4, dan M5 secara paralel pada area yang independen, dengan kontrak shared migration/authorization/router tetap diserialisasi.
4. Pertahankan exact-head CI, review terhadap base terkini, dan post-merge CI sebagai syarat setiap merge.
5. Verifikasi ulang backlog 600 work-item; angka terakhir yang tercatat adalah 83 PASS dan 517 UNVERIFIED (snapshot setelah PR #598; pagination PR #600–#611 belum mempromosikan row tanpa review acceptance terpisah). UNVERIFIED berarti bukti belum lengkap, bukan bug terkonfirmasi.


---

## Gelombang eksekusi paralel — 32 jalur kerja (24 Desember 2026)

Discovery awal dilakukan pada 30 domain produk/teknis, dilanjutkan 10 pencarian kode tambahan dan pemeriksaan compare terhadap 30 branch kandidat. Tabel ini memuat 30 jalur produk/teknis, 1 jalur rekonsiliasi branch, dan 1 jalur end-to-end Cashbook UI. Ini adalah hasil discovery dan antrean kerja, **bukan klaim bahwa 30 fitur sudah selesai**. Status di bawah menjaga pemisahan antara implementasi yang ada, pekerjaan yang belum ada, dan gate kebijakan/infrastruktur.

| # | Area | Jalur kerja | Temuan terverifikasi awal | Eksekusi berikutnya |
|---:|---|---|---|---|
| 1 | Finance | Cashbook reversal | PR #531 merged; exact-head dan post-merge CI lulus 3/3 | Selesai untuk reversal income; bukan refund bank. Kebijakan reversal disbursement tetap terpisah. |
| 2 | Finance | Dues/iuran | Belum ada workflow yang ditemukan | Implementasi setelah aturan nominal, cadence, due date, exemption, dan late fee ditentukan; nilai tetap configurable. |
| 3 | Finance | Midtrans notification webhook | Ditunda atas keputusan pengguna 25 Desember 2026; adapter/verifier tetap dipertahankan | Tidak dikerjakan sampai pengguna mengaktifkan kembali Midtrans. |
| 4 | Finance | Payment reconciliation | Ditunda bersama Midtrans atas keputusan pengguna 25 Desember 2026 | Tidak dikerjakan sampai pengguna mengaktifkan kembali Midtrans. |
| 5 | Finance | Finance reporting/export | Masih menjadi gap backlog | Bangun laporan dari ledger dan workflow kanonis dengan permission + audit. |
| 6 | Finance | Period closeout/handover | Belum MVP-complete | Lengkapi setelah policy handover/closeout dan audit trail disahkan; periode tetap final. |
| 7 | Finance | Budget amount/JSON boundaries | PR #532 merged; duplicate JSON keys ditolak pada semua tingkat objek, case-insensitive; exact-head CI 3/3 | Lanjut audit batas nominal, overflow, dan transisi revision/closeout. |
| 8 | Finance security | Scanner worker operations | Code-level scanner ada; worker produksi/provider belum dipilih | Selesaikan runbook provider-neutral; deployment tetap menunggu pilihan infrastruktur. |
| 9 | Finance security | Private evidence download | Route dan lifecycle ada | Audit IDOR, fresh authorization, cache/no-store, and audit event regression. |
| 10 | Finance security | Cashbook history scope | PostgreSQL integration membuktikan history hanya mengembalikan event transaksi dalam periode terotorisasi; substitusi ID transaksi periode lain menghasilkan 404; response `no-store`. | PASS untuk boundary list/history yang diuji: [finance_cashbook_read_http_integration_test.go](../apps/api/internal/operations/finance_cashbook_read_http_integration_test.go). Lanjutkan audit route lain hanya jika ditemukan endpoint history baru. |
| 11 | M2.5 | Notification center | Belum ada service/kanal yang disetujui | Definisikan ownership, privacy, retention, delivery, dedupe sebelum implementasi. |
| 12 | M2.5 | Global search | Belum ada endpoint/index yang disetujui | Rancang scoped search dari API kanonis; tidak membuat indeks lintas izin. |
| 13 | M2.5 | Activity feed | Belum ada API generik | Bangun allowlisted projection dari immutable events setelah visibility policy jelas. |
| 14 | M2.5 | Meetings/minutes | Belum ditemukan implementasi domain | Implementasikan lifecycle rapat/notulen setelah owner, participant visibility, and retention rules. |
| 15 | M2.5 | Calendar | Read-only Proker projection sudah merged | Perluas hanya dari sumber kanonis dengan visibility filter; jangan agregasi payload privat. |
| 16 | M2.6 | HUMAS | Belum ditemukan module runtime | Bangun di atas Proker/activities kanonis; campaign/content model dan approval boundary. |
| 17 | M2.6 | PSDM | Belum ditemukan module runtime | Bangun member development/attendance view dengan privacy and scope rules. |
| 18 | M2.6 | MENFOKOM | Belum ditemukan module runtime | Bangun publication/content workflow; publikasi hanya field yang diizinkan. |
| 19 | M2.6 | KESBUD | Belum ditemukan module runtime | Bangun event planning/readiness dari Proker kanonis; bukan ledger terpisah. |
| 20 | M2.6 | BUMF | Batas modul ditetapkan; runtime belum ditemukan | Bangun business proposal/inventory/activity, pisahkan pencatatan dari posting Cashbook. |
| 21 | M3 | Public portal | Privacy boundary doc tersedia; publication approval belum ada | Implementasi allowlist public content only after explicit field approval. |
| 22 | M3 | Recruitment | Permission catalog ada; handler/page/application table tidak ditemukan pada pencarian awal | Bangun applicant workflow dan status transitions dengan private applicant data. |
| 23 | M3 | AspiWa | Belum ditemukan table/handler | Definisikan anonymous vs authenticated submission, moderation, retention, and abuse controls. |
| 24 | M3 | Public membership data | Boundary doc tersedia | Bangun read model publik yang allowlisted; tidak expose personal/member-private fields. |
| 25 | M4 | Tutorial/onboarding | Belum ditemukan runtime feature | Bangun tutorial progress state dan content management tanpa menambah akses sensitif. |
| 26 | M4 | AI assistant | Authorization boundary doc tersedia; provider/action belum dipilih | Implementasi hanya authorized API calls, human approval for mutations, no service-role bypass. |
| 27 | M4 | PWA/offline | Service worker/offline workflow tidak ditemukan | Rancang cache allowlist; jangan cache finance/member private data. |
| 28 | M5 | Backup/restore | Provider-neutral readiness checklist tersedia | Lengkapi restore drill, integrity checks, RPO/RTO approval without assuming hosting. |
| 29 | M5 | Health/observability | Belum ditemukan health/readiness coverage yang memadai | Audit probes, metrics, logs, alerts, and privacy-safe retention. |
| 30 | M5 | Accessibility | Belum ada hasil audit lengkap dari discovery search | Tambah automated accessibility checks dan keyboard/screen-reader E2E. |
| 31 | Cross-cutting | Stale branch reconciliation | 30 branch diffs diperiksa; mayoritas diverged/behind dan duplicate test variants | Jangan merge branch lama secara massal; port only unique, still-missing evidence after file-level comparison. |
| 32 | Finance | Cashbook UI & authorized period picker | PR #533 berisi halaman ledger, saldo berjalan, riwayat event, dan manual income; sedang direbase ke main setelah #532 | Validasi exact-head CI baru, review UX/authorization, lalu merge; reversal UI hanya memakai capability `finance.cashbook.adjust`. |
| 33 | Finance | Budget workspace UI | API workflow budget/revision sudah ada; UI terpadu belum diverifikasi | Bangun daftar budget, status/revision, dan detail per periode dengan permission read/submit/review yang sudah ada. |
| 34 | Finance | Fund Request workspace UI | API review/verify/disbursement dan Cashbook atomic link tersedia | Bangun lifecycle request, approval/verification, bukti, dan status; jangan membuat role grant baru. |
| 35 | Finance security | Evidence review & download UX | Upload session/scanner/private download sudah ada di API | Lengkapi antrean review, state scan, retry aman, dan private download UI tanpa public URL/cache. |
| 36 | Finance | Midtrans order lifecycle | Ditunda atas keputusan pengguna 25 Desember 2026 | Tidak dikerjakan sampai pengguna mengaktifkan kembali Midtrans. |
| 37 | Finance security | Midtrans webhook inbox | Ditunda atas keputusan pengguna 25 Desember 2026 | Tidak dikerjakan sampai pengguna mengaktifkan kembali Midtrans. |
| 38 | Finance | Finance reporting/export | Ledger/fund request/budget sources tersedia; reporting belum lengkap | Bangun laporan per periode dan CSV export dengan filter permission, agregasi mata uang terpisah, dan audit. |
| 39 | M2.5 | Meeting & minutes workspace | Belum ada lifecycle rapat/notulen runtime yang terverifikasi | Implementasikan agenda, peserta, keputusan, action items, dan visibilitas scoped dari satu sumber. |
| 40 | M2.5 | Scoped notification inbox | Belum ada service/kanal notifikasi yang disetujui | Implementasikan inbox in-app berbasis event allowlist, dedupe, read state, dan privacy-scoped recipient. |
| 41 | M2.5 | Calendar filters & iCalendar export | PR #535 merged as `953a4ae11d941b54846a241e37cfc2b4ee490b75`; exact-head run `51629672978` passed 3/3 | Future timezone/date-only edge cases remain regression coverage. |
| 42 | M2.6 | Division parallel delivery matrix | PR #536 merged as `8deb44a8397198fdbea768b859870da1f913c123`; 30 work items split across five divisions | Execute source-mapped read-only slices first; gate writes on approved process, data classification, permission, and audit contracts. |
| 43 | M2.6 | Read-only division workspace hub | PR #537 merged as `9382f99d5b05149e9985274e64e070b20f51a8e3`; exact-head run `51634200836` passed 3/3 | Future division-specific slices must reuse canonical sources and explicit policy/permission gates. |
| 44 | Finance | Midtrans Snap redirect validation | PR #538 merged as `aec21859381e48d4b6e5db0360233ce714f1a842`; exact-head run `51635524696` passed 3/3; official HTTPS Sandbox/Production Snap v2/v3 hosted-checkout allowlist | Keep provider redirects untrusted until server-side validation; payment success still requires signed notification and authoritative status. |
| 45 | Finance | Cashbook aggregate reports and safe CSV export | PR #539 merged as `a76054366e24a956a72bedd34bbc47952293e00c`; exact-head run `51637555933` passed 3/3 | Follow-up: extend only with separately approved finance reporting policies and preserve exact decimal precision. |
| 46 | M2.6 | Division Proker workboard | PR #540 merged as `267cb546585d3e8de81e09173fc9a797dc040497`; exact-head run `51638324383` passed 3/3 | Future work can add per-project detail only under each existing source permission. |
| 47 | Finance | Preserve budget revision currency at disbursement | PR #541 merged as `141f882fc3b3dcfdb1c6b2965ca7e29e78ae9ac5`; exact-head run `51640250073` passed 3/3 | Preserve the same currency source in any future settlement/refund/reporting workflow. |
| 48 | Finance | Budget vs Actual reporting | PR #542 merged as `47946ed41e50dcb32f2480b6a9b3111f7785c310`; exact-head run `51643467162` passed 3/3 | Follow up only with separately approved finance policy; keep category-code matching clearly aggregate-only. |
| 49 | Finance | Fund Request approved-budget selector | PR #543 merged as `7546a5d3b17dbd610aa5ad5a8854e071a01e2da9`; exact-head run `51645261699` passed 3/3 | No draft revision selectable; requested amount remains explicit and manual-ID fallback remains available. |
| 50 | M2.6 | Division event readiness workspace | PR #544 merged sebagai `e3fb4899a6ced76776b8a25dbabde9bbf15bffd1`; exact-head run `51646528681` dan post-merge run `51647201870` lulus 3/3 | Read-only, project-scope, no new mutation or permission. |
| 51 | Finance | Cashbook income reversal UI | PR #545 merged as `076eeb7d12be5e76b4de07f8eb439fa942cdfd65`; income rows expose reason/time/confirmation form and call existing append-only reversal API with idempotency | Exact-head CI run `51648934995` passed 3/3 (Web, Go API/database, real-API Browser E2E). |
| 52 | Finance | Exact Cashbook BIGINT amount serialization | PR #574 merged as `4f94956f79f2c24864ef0da6cdbd303e1e059200`; ledger `amount` is returned as a base-10 string; UI uses BigInt for exact display, sorting, summaries, and CSV; PostgreSQL integration fixtures cover `9007199254740993` and report aggregate `18446744073709551614` | Exact-head CI run `51746766197` passed 3/3; post-merge push CI lookup pending. No schema, currency policy, or arbitrary amount cap changed. |

- Pemeriksaan 30 branch menemukan mayoritas branch lama telah tertinggal jauh dari `main`, beberapa branch duplikat/varian test, dan tidak aman di-merge langsung. Perubahan unik hanya akan dipindahkan setelah perbandingan file dan validasi ulang.
- PR #531 telah merged untuk Cashbook income reversal. PR #532 menambahkan strict duplicate-key rejection untuk payload budget (head `1b4b2cbe`, CI berjalan). PR #533 menambahkan Cashbook UI (head `6ff45cb7`, CI berjalan). PR #530 telah menggabungkan snapshot dan seluruh riwayat ke satu `progress.md`.
- Gate yang membutuhkan keputusan pengguna atau pilihan infrastruktur tidak akan dilewati dengan asumsi buatan. Jalur yang independen tetap dikerjakan paralel.

## Riwayat lengkap implementasi dan keputusan

## 24 Desember 2026 — Pemisahan status dan riwayat dokumentasi (PR #529)

- PR #529 merged sebagai `218073c39d607dcd5ea71b5c42cf4c5a35d12dc8`.
- Root `progress.md` diringkas menjadi satu snapshot status terkini lintas milestone; riwayat implementasi/keputusan tetap di dokumen ini.
- Snapshot status aktif yang tersalin berulang di bagian awal arsip dihapus; detail teknis tetap berada di spesifikasi modul.
- Exact-head CI lulus 3/3: Web, Go API/database, dan Browser E2E dengan Go API/PostgreSQL.


> Dokumen ini hanya mencatat peristiwa implementasi, keputusan, dan bukti validasi secara kronologis.
> Status terbaru, blocker aktif, dan pekerjaan berikutnya hanya dicatat di dokumen ini (`docs/PROJECT_PROGRESS.md`). Tidak ada file `progress.md` terpisah yang menjadi sumber otoritatif.
> Jangan menyalin snapshot status ke dokumen ini. Catatan lama di bagian arsip dipertahankan sebagai jejak historis.

## 24 Desember 2026 — Konsolidasi seluruh progres ke satu dokumen (PR #530)

- PR #530 merged sebagai `9613eb6198004685f3ad458626e5d9d169f08427`.
- Seluruh snapshot status dan riwayat implementasi/keputusan digabung ke root `progress.md`; `docs/PROJECT_PROGRESS.md` menjadi pointer agar tidak ada dua sumber progres.
- Gelombang kerja paralel dicatat sebagai 31 jalur awal; exact-head CI run `51589519164` dan post-merge run `51590597674` lulus 3/3.

## 24 Desember 2026 — Cashbook workspace UI dan authorized Finance period catalog (PR #533)

- PR #533 merged sebagai `0e83746b4e3ced147560e5ac3d9e17889018e872`.
- Menambahkan `GET /api/v1/operations/finance/periods` dengan allowlist permission read khusus Finance (`finance.cashbook.read`, `finance.budget.read`, `finance.fund_request.read`); periode hanya ditampilkan jika evaluator authorization mengizinkan capability yang diminta.
- Menambahkan `/operations/cashbook` dengan ledger period-scoped, running balance terpisah per account/currency, event history, dan manual income form. Account/category tetap eksplisit.
- Exact-head CI run `51624146258` lulus 3/3: Web, Go API/database, dan Browser E2E dengan Go API/PostgreSQL. Post-merge run `51624799941` sedang berjalan pada saat snapshot ini.

## 24 Desember 2026 — Strict duplicate-key validation for Finance budget JSON (PR #532)

- PR #532 merged sebagai `c75f57758c184c7131fbe8eaa7868db90fb52558`.
- Decoder budget menolak duplicate object keys secara case-insensitive pada level top-level maupun nested, payload malformed/trailing JSON, dan body di atas 24 KiB.
- Exact-head CI run `51591990100` lulus 3/3: Web, Go API/database, dan Browser E2E dengan Go API/PostgreSQL.

## 24 Desember 2026 — Exact Cashbook income reversal (PR #531)

- PR #531 merged sebagai `b2f97b90f35a55f3670f2b0b9f68e5ad66fe4df6`.
- Menambahkan reversal offset tepat untuk transaksi income dalam periode yang sama; ledger/event/audit tetap atomik dan append-only.
- Pengujian PostgreSQL HTTP mencakup duplikasi, reversal-of-reversal, aktor tanpa izin, periode archived, dan substitusi ID lintas periode.
- Exact-head CI run `51590793488` lulus 3/3; post-merge run `51591459454` sedang berjalan pada saat snapshot ini.

## 24 Desember 2026 — Atomic disbursement ke Cashbook (PR #523)

- PR #523 merged sebagai `23a37a168890283f012492e58c7ab81f091d20a8`.
- Disbursement Fund Request menghasilkan tepat satu outflow Cashbook dalam transaksi atomik, berikut event Cashbook, event Fund Request, dan audit event.
- Integration test PostgreSQL memanggil HTTP handler aktual, menggunakan aktor terpisah untuk tiap tahap, lalu mengulang request untuk membuktikan tidak ada side effect duplikat.
- Exact-head checks lulus 3/3. Tidak ada account catalog atau role grant produksi baru; `account_code` harus eksplisit.

## 24 Desember 2026 — Midtrans Snap adapter foundation (PR #526)

- PR #526 merged sebagai `e2ddfc2244cc317a9c38b36b67d2efd94f29de62`; exact-head dan post-merge checks lulus 3/3.
- Menambahkan Go Snap client server-side dan notification signature verifier. Server Key untuk API request dipisahkan dari Signature Secret Key untuk verifikasi notifikasi.
- Tidak menambahkan credential, route pembayaran/webhook, invoice/dues workflow, reconciliation, atau posting pemasukan otomatis. Ini fondasi adapter, bukan integrasi pembayaran end-to-end.

## 24 Desember 2026 — Read-only Proker calendar projection (PR #525)

- PR #525 merged sebagai `4515bdf7ee303f2e98af7ef466f195e341b1899d`; exact-head dan post-merge checks lulus 3/3.
- Menambahkan tampilan kalender baca-saja dari data Proker, dengan sumber yang tetap permission-gated dan allowlist field yang dibatasi.
- Tidak menambah API mutasi, permission, role, agregasi lintas periode, notifikasi, atau akses payload privat. Ini irisan awal M2.5, bukan penyelesaian M2.5.

## 24 Desember 2026 — Period closure route/trigger evidence (PR #522)

- PR #522 merged sebagai `b47caa37baabb543f6bdce7177b942460f3c7b0e`.
- Dokumentasi menginventarisasi route dan trigger yang melindungi penutupan periode serta bukti serialisasi writer.
- Exact-head dan post-merge checks lulus 3/3 (post-merge run `51582220699`). Kebijakan periode tertutup tetap final/permanen.

## 24 Desember 2026 — Rekonsiliasi status proyek (PR #527)

- PR #527 merged sebagai `754b60c3196c4e7708aadd53b900403b73a59fdb`.
- Memperbaiki catatan progres yang tertinggal setelah rangkaian merge. Exact-head dan post-merge checks lulus 3/3 (post-merge run `51583759352`).

## 24 Desember 2026 — Manual Cashbook income posting (PR #528)

- PR #528 merged sebagai `e43e3a904d7080bb6a9af19d4292e949a56dd02b`, dari exact head `809ef94def94b82d5f57e66760897a42f409c6db`.
- Menambahkan endpoint pemasukan period-scoped dengan permission katalog `finance.cashbook.post`, tanpa role grant produksi.
- Wajib menyertakan amount positif, currency, account code, category code, description, waktu RFC3339, dan idempotency key. Insert ledger, event immutable, dan audit event atomik di bawah writable-period lock.
- Exact-head CI dan post-merge run `51585128414` lulus 3/3. Tidak termasuk iuran anggota, Midtrans webhook, reconciliation, atau integrasi bank.

---

## Arsip riwayat implementasi sebelumnya

## Pembaruan M2.3 — 22 Desember 2026

- PR #58: Web checks, Go API/database checks, dan Browser E2E PostgreSQL berhasil pada run CI terakhir untuk kode checklist awal. PR tetap draft dan belum di-merge.
- Fondasi template checklist ditambahkan pada branch M2.3: versi template per periode, item template terurut, proteksi immutable setelah publish/retire, snapshot sumber template pada item Proker, primitive instansiasi transaksional, dan endpoint apply-template dengan permission + audit.
- Belum dinyatakan selesai: API/UI authoring dan publishing template, pemilihan template di UI, tes PostgreSQL khusus template, serta CI untuk commit template terbaru.
- Jangan memberikan role grants produksi baru; endpoint tetap memakai permission checklist yang sudah ada dan default-deny.
- Pekerjaan lanjutan M2.3 tetap correspondence register dan document metadata setelah alur template checklist lengkap. Penomoran surat dan binary storage tetap menunggu keputusan kebijakan/provider.


## Pembaruan M2.3 — checklist template end-to-end

- Template checklist per periode kini memiliki alur draft, authoring item, edit item, publish, rollover versi, dan penerapan ke Proker.
- Template yang sudah dipublish/retired dan itemnya immutable; satu-satunya perubahan metadata yang diizinkan pada versi published adalah retirement saat versi terbaru diterbitkan.
- Instansiasi mensyaratkan periode template sama dengan periode Proker. Setiap checklist Proker menjadi snapshot mandiri dengan referensi template, versi, dan item asal.
- Endpoint memakai permission checklist yang sudah ada dengan scope periode/Proker; tidak ada role grant produksi baru. E2E memakai role sintetis hanya di database disposable.
- CI: migration 00030, migration status, Go tests, Go vet, dan Web checks telah lulus pada validasi kode terbaru yang diuji. Browser E2E real API + PostgreSQL masih berjalan; jangan tandai seluruh M2.3 selesai sebelum lulus.
- Dashboard Sekretariat dan antrean period-wide sudah diimplementasikan; status validasi CI terbaru tetap harus lulus sebelum dinyatakan selesai. Berikutnya: finalisasi kebijakan pembagian kewenangan penugasan checklist, kemudian register surat/dokumen setelah kebijakan penomoran dan retensi disepakati.


## Pembaruan M2.3 — Dashboard Sekretariat

- Dashboard baca-saja tersedia pada `/operations/secretariat`, dengan tautan dari daftar Proker.
- API ringkasan dikunci ke permission `proker.checklist.read` pada periode aktif. Tidak ada grant role baru dan tidak ada endpoint mutasi pada dashboard.
- Ringkasan menampilkan antrean pemeriksaan administrasi, keputusan, perbaikan, checklist wajib belum lengkap, checklist wajib belum disiapkan, dan item checklist wajib yang terlambat.
- Filter antrean dan pagination dibatasi di server (maksimal 100 baris per permintaan), mengembalikan jumlah hasil dan total halaman yang akurat; respons menggunakan no-store. Tenggat berikutnya hanya dihitung dari item checklist wajib yang belum diterima.
- Kelengkapan checklist dihitung dari data yang sudah ada dan tidak mengubah workflow Proker.
- E2E ditambahkan untuk akses dashboard, filter incomplete, validasi pagination, dan default-deny akun biasa. Status CI untuk commit dashboard masih menunggu hasil.


## Pembaruan M2.3 — Register surat dan metadata dokumen

- Migration `00031` menambahkan register surat masuk/keluar period-scoped dan metadata register dokumen beserta versi immutable.
- API baca/buat register surat tersedia dengan permission katalog baru; nomor surat tidak digenerate dan nomor referensi duplikat per arah/periode ditolak.
- API metadata dokumen tersedia untuk membuat record logis dan mencatat versi metadata immutable dengan penomoran versi transaksional. Belum ada binary upload/download.
- Belum ada upload/download file atau penyimpanan binary. Storage ditahan sampai kebijakan provider, scanning, batas file, retensi, dan penghapusan diputuskan.
- Tidak ada grant role produksi; E2E memakai grant sintetis hanya pada database disposable.
- Real-API E2E mencakup surat masuk/keluar, konflik nomor duplikat, dan default-deny. CI commit terbaru masih berjalan.


- M2.3 follow-up: correspondence history read endpoint added (`GET .../correspondence/{correspondenceID}/history`, bounded to 200 immutable events); E2E verifies the created event and its snapshot.
- Default-deny E2E also covers correspondence history and document-version reads. CI on latest code commits is queued/running; no green claim until all jobs complete.

- M2.3 follow-up: halaman `/operations/secretariat/registers` tersedia dan ditautkan dari dashboard; mencakup form/list surat, riwayat surat, metadata dokumen, serta daftar/pencatatan metadata versi. Tidak melakukan binary upload/download.
- Browser E2E ditambah untuk memeriksa halaman register ter-render. Hasil CI head terbaru masih menunggu.

- Register Sekretariat ditingkatkan dengan pencarian surat/dokumen dan filter arah surat; Browser E2E memverifikasi hasil pencarian serta jumlah hasil terfilter.


## Pembaruan M2.3 — status integrasi dan dokumentasi (22 Desember 2026)

- Deskripsi PR #58 dirapikan agar daftar implementasi, batas keamanan, dependensi PR #57, dan status validasi sesuai head aktual.
- Head PR #58 saat pembaruan ini: `e23bbcd7c472d9a0c4d9a768c26941c6aac9ef82`; CI run `51025048699`: Web checks dan Go API/database checks lulus; Browser E2E real API + PostgreSQL masih berjalan.
- PR #58 tetap draft dan belum digabung. PR #57 adalah dependensi M2.2, sudah siap ditinjau tetapi belum digabung.
- Checklist owner assignment tidak diberi pembagian kewenangan baru sebelum disetujui. Permission baru tetap catalog-only/default-deny tanpa production role grants.
- Register surat memakai nomor referensi manual; tidak ada generator nomor yang diasumsikan. Dokumen hanya menyimpan metadata dan metadata versi; binary upload/download tetap ditahan sampai kebijakan storage, scanning, batas file, retensi, dan penghapusan disetujui.


## Pembaruan M2.3 — validasi penuh dan sinkronisasi base (22 Desember 2026)

- CI run `51026094916` pada head `c8b7b9d956054575d8a97c714db65086df8799a4` lulus seluruh tiga job: Web checks, Go API/database, dan Browser E2E real API + PostgreSQL.
- Dua assertion E2E yang sebelumnya bermasalah telah diperbaiki. Pemeriksaan default-deny diperluas untuk mencakup riwayat surat (`correspondence/{id}/history`), sehingga total endpoint yang diuji menjadi 19 pada branch M2.3.
- PR #57 sempat konflik add/add dengan commit terbaru `main` pada file default-deny E2E. Konflik diselesaikan dengan merge-resolution commit `2ad9b41525d375138076ac3cba975cb85fff5742`; compare PR #57 kini `ahead` dan `behind_by=0`.
- PR #58 disinkronkan dengan base M2.2 melalui merge commit `65a824b7e0154d80b93a4b877ba6a7e4306e6609`. Validasi sebelumnya tidak otomatis membuktikan head baru; CI sinkronisasi M2.2 pada run `51027187023` lulus 3/3, termasuk Browser E2E real API (6 tes); validasi ulang M2.3 pada run `51027625276` telah lulus Web dan Go/database, sedangkan Browser E2E masih berjalan.
- Kedua PR tetap terbuka dan belum di-merge. Tidak ada merge yang dilakukan.
- Batas kebijakan tetap: tidak ada production role grants baru; kewenangan owner checklist belum disetujui; surat memakai nomor referensi manual; binary upload/download menunggu keputusan storage, scanning, batas file, retensi, dan penghapusan.


## Pembaruan M2.3 dan pembukaan M2.4 — 22 Desember 2026

- CI run `51029732095` pada head PR #58 `435fc797d812085b8723709b9b9bd47c2e30bafb` selesai dengan seluruh 3 job sukses: Web checks, Go API/database checks, dan Browser E2E real API + PostgreSQL. Head dokumentasi berikutnya `02a555c6cdbbac214865056f00e15982ebe955cc` sedang divalidasi di run `51030909551`.
- PR #57 tetap open, non-draft, mergeable, dan belum merged. PR #58 tetap open, draft, mergeable secara teknis, dan belum merged. Tidak ada merge yang dilakukan.
- M2.4 dimulai pada branch `feat/m2.4-finance-core`, ditumpuk di atas head M2.3. Dokumen `docs/07-implementation/m2.4-finance-core.md` merangkum keputusan anggaran, pemisahan tugas, persetujuan akhir Pembina, pencairan Bendahara, buku kas, bukti privat/berversi, laporan, penutupan buku, retensi lima tahun, legal hold, dual approval pemusnahan, dashboard, dan notifikasi.
- M2.4: migration `00032_finance_budget_foundation.sql` membuat fondasi budget plan/revision/line per periode dan scope (organisasi, divisi, PSDM, Proker), status workflow dengan pemisahan review Ketua dan keputusan final Pembina, guard immutable setelah pengajuan, dan event history append-only. API awal tersedia untuk membuat/membaca rencana anggaran, revisi, rincian anggaran, submit, review/request changes, dan keputusan final. Alur memakai permission `finance.budget.read/manage/review/decide` tanpa production role grants; tetap default-deny. Integration test PostgreSQL mencakup edit draft, penguncian setelah submit, request changes dan resubmission, review terpisah, final approval, serta append-only history. CI run `51032570581` pada head terbaru sedang memvalidasi seluruh 3 job, termasuk Browser E2E dan default-deny 22 endpoint.


## M2.4 — Budget API slice (22 Desember 2026)

- Menambahkan endpoint period-scoped untuk daftar/buat budget plan, daftar/buat revision, daftar/tambah/edit/hapus budget line pada draft, riwayat event revision, submit revision, review/request changes, serta keputusan final.
- Keputusan final mensyaratkan review tercatat dan aktor berbeda dari submitter maupun reviewer.
- Request changes mengembalikan revision ke status editable; resubmission membersihkan metadata review sebelumnya dan mencatat submitter/timestamp baru.
- Perubahan workflow ditulis ke budget event dan audit log dalam transaksi yang sama. Budget events append-only.
- Permission read/manage/review/decide dikatalogkan tanpa production role grants; seluruh akses tetap default-deny.- Browser E2E default-deny diperluas untuk endpoint baca finance termasuk riwayat revision (23 endpoint total). CI run `51032819709` sedang berjalan untuk validasi API dan E2E pada implementasi terbaru.

- Koreksi migrasi: rollback migration 00032 kini membersihkan seluruh empat permission katalog finance budget (read/manage/review/decide), tetap hanya jika permission tidak dipakai role/delegation. Validasi CI untuk commit koreksi sedang berjalan pada run `51033656340`.


## Status validasi M2.4 terkini — 22 Desember 2026

- PR #59 — [M2.4 Finance Core: Budget Foundation](https://github.com/OWEBCN/OSISWEB/pull/59) telah merged ke `main`.
- Merge commit: `ed13f22f795fdd8c00c6b964c9fe9a64dbc70089`.
- CI run `51033768892` pada kode aplikasi head `acdb9e7aacb013a76265af4a5fbea9b161ae2d83` lulus seluruh 3 job: Web checks, Go API/database, dan Browser E2E real API + PostgreSQL. Commit dokumentasi setelahnya tidak mengubah kode aplikasi atau migration.
- Rollback migration 00032 membersihkan permission budget read/manage/review/decide dengan tetap melindungi permission yang masih direferensikan.
- Tidak ada production role grants finance baru; seluruh permission finance tetap default-deny sampai matriks kewenangan disetujui.
- Cakupan PR #59 adalah fondasi budget plan/revision, API, review Ketua, keputusan final Pembina dengan pemisahan aktor, dan audit/event append-only. Pengajuan dana, pencairan, ledger, realisasi, laporan, dan closeout belum selesai.


## M2.4 — Fund request workflow (22 Desember 2026)

- Branch kerja: `feat/m2.4-fund-request-workflow`, berbasis `main` setelah PR #59 dan koreksi dokumentasi PR #60 merged.
- Migration `00033_finance_fund_requests.sql` menambahkan fund request period-scoped yang hanya dapat merujuk ke budget revision berstatus approved dan budget line yang sesuai.
- Pengajuan yang disubmit mereservasi alokasi budget line; PostgreSQL mengunci baris anggaran dan menolak total request aktif yang melampaui pagu.
- Workflow membedakan requester, reviewer, final decision-maker, verifier, dan disburser. Pembina tetap final approver; verifikasi dan pencatatan pencairan dilakukan pada langkah terpisah. Database menolak pencairan selama evidence masih `waiting_for_evidence`; jalur upload/metadata evidence belum dibangun.
- API awal mencakup create/list/update/submit/cancel/review/decision/verify/disburse/history. Disbursement hanya dicatat; belum ada transfer bank otomatis atau ledger posting.
- Evidence status default adalah `waiting_for_evidence`; binary upload belum dibuka. Tidak ada production role grants; permission tetap default-deny.
- PostgreSQL integration test dan Browser E2E default-deny coverage telah ditambahkan. CI belum dijalankan untuk branch ini.


## M2.4 — Fund request workflow merged (22 Desember 2026)

- PR #61 — [M2.4 Finance Core: Fund Request Workflow](https://github.com/OWEBCN/OSISWEB/pull/61) telah merged ke `main` setelah seluruh CI pada head `89433f4721f19df8b93b6f0135c97b026c21f337` lulus.
- CI run `51037058649` lulus 3/3: Browser E2E real API + PostgreSQL, Go API/database (migration, integration tests, vet), dan Web checks (type check, production build, browser E2E).
- Merge commit: `c34348a8712b50ae9e9ea1a06c944a1cd5f284ae`.
- Fund request workflow membatasi pengajuan pada approved budget line, mereservasi pagu secara transaksional, mempertahankan event/audit append-only, dan memisahkan requester, reviewer, Pembina final decision-maker, verifier, serta disburser.
- Pencairan tetap terkunci sampai evidence berstatus provided. Binary upload/download belum tersedia; tidak ada production role grants finance baru.
- Tahap berikutnya: ledger/cashbook foundation dengan posting idempotent dan audit atomik. Income/dues yang bergantung pada nominal, jadwal, kewajiban, pengecualian, atau kanal pembayaran tetap tidak diasumsikan; kebijakan tersebut belum disetujui. Evidence metadata/versioning dan private storage controls tetap menjadi prasyarat operasional sebelum pencairan dapat dibuka.


## M2.4 — Cashbook foundation (22 Desember 2026)

- PR #61 fund request workflow telah digabung ke `main` pada merge commit `c34348a8712b50ae9e9ea1a06c944a1cd5f284ae`; CI run `51037058649` lulus 3/3.
- Branch berikutnya: `feat/m2.4-cashbook-ledger`.
- Migration `00034_finance_cashbook.sql` menambahkan cashbook transaksi per periode, idempotency key unik per periode, referensi unik ke fund request untuk mencegah double posting, reversal penuh yang terhubung ke transaksi asal, serta guard append-only termasuk penolakan TRUNCATE.
- Posting pencairan hanya dapat merujuk ke fund request yang sudah `disbursed` dan nominal harus sama; reversal wajib membalik arah dengan nominal dan mata uang yang sama. Income dan adjustment memiliki tipe eksplisit.
- Permission cashbook read/post/adjust hanya masuk katalog; tidak ada production role grants. Belum ada API, UI, saldo read model, atau audit writer integration pada slice fondasi ini. Jangan anggap cashbook operasional sebelum API menulis ledger + audit dalam satu transaksi dan E2E memvalidasinya.
- CI dan pemeriksaan migration pada branch cashbook masih harus dijalankan sebelum PR dianggap siap.


## M2.4 — Cashbook read API (22 Desember 2026)

- PR #62 — Cashbook database foundation — telah merged ke `main` setelah seluruh CI lulus (Web checks, Go API/database, dan Browser E2E real API + PostgreSQL). Merge commit: `f184ea6ac5327df120fc8969df4f7e0883c48e4b`.
- Branch lanjutan: `feat/m2.4-cashbook-read-api`.
- Endpoint `GET /api/v1/operations/periods/{periodID}/cashbook` menampilkan maksimal 300 transaksi dalam periode yang diminta, dengan respons no-store.
- Running balance dihitung kronologis dan dipisahkan per account serta currency; saldo tidak mencampur rekening atau mata uang. Nilai saldo dikirim sebagai string numerik agar presisi tidak hilang.
- Endpoint hanya memakai permission `finance.cashbook.read`; tidak ada production role grants. Pengujian browser default-deny diperluas untuk memastikan akun biasa tetap menerima 403.
- PostgreSQL integration test mencakup saldo setelah pencairan dan reversal. Endpoint posting, pencatatan income/adjustment, integrasi posting otomatis ke alur pencairan, UI, dan rekonsiliasi belum dibuka. Kode akun dan kebijakan rekening belum diasumsikan.
- PR ini belum dinyatakan selesai sebelum seluruh CI pada head terbaru lulus.


## M2.4 — Cashbook read API merged & immutable transaction history (22 Desember 2026)

- PR #63 — [Cashbook Read API](https://github.com/OWEBCN/OSISWEB/pull/63) telah merged ke `main` pada merge commit `b6fd88b72fbf260165a9c72f72dd6a9585983155`.
- CI run `51040261822` lulus 3/3: Web checks, Go API/database, dan Browser E2E real API + PostgreSQL.
- Endpoint cashbook read menyediakan transaksi dan running balance terpisah per account/currency; permission tetap default-deny tanpa production role grants.
- Branch lanjutan `feat/m2.4-cashbook-history` menambahkan migration `00035_finance_cashbook_events.sql`: setiap insert ledger otomatis menghasilkan event `posted` atau `reversed` dalam transaksi database yang sama. Snapshot event dibatasi pada field transaksi yang diizinkan; event tidak dapat diubah, dihapus, atau di-truncate.
- Endpoint `GET /api/v1/operations/periods/{periodID}/cashbook/{transactionID}/history` membaca riwayat per transaksi dengan permission `finance.cashbook.read`. Browser E2E default-deny mencakup endpoint ini.
- PostgreSQL integration test memverifikasi event otomatis untuk transaksi dan reversal serta penolakan mutasi event.
- Batasan tetap: posting melalui API dan integrasi ke disbursement belum diaktifkan; kode rekening belum ditetapkan; evidence upload/private storage belum tersedia. Jangan membuka pencairan atau memberi production role grants sampai prasyarat tersebut diselesaikan dan disetujui.


## M2.4 — Immutable cashbook history merged; evidence metadata foundation in progress (22 Desember 2026)

- PR #64 — [Immutable Cashbook Transaction History](https://github.com/OWEBCN/OSISWEB/pull/64) telah merged setelah seluruh 3 job CI lulus, termasuk Browser E2E real API + PostgreSQL. Merge commit: `0b0a2b994eeffaa4fa5f97af6f4074628306df02`.
- Migration `00035_finance_cashbook_events.sql` membuat snapshot event `posted` / `reversed` otomatis dan immutable untuk setiap transaksi cashbook. Endpoint riwayat transaksi menggunakan permission baca cashbook dan `Cache-Control: no-store`.
- Pekerjaan berikutnya berada pada branch `feat/m2.4-private-finance-evidence`. Migration `00036_finance_evidence_metadata.sql` menambahkan metadata evidence per fund request, versi append-only, opaque storage object UUID, checksum SHA-256, serta satu hasil pemindaian terminal (`clean` / `rejected`) setelah status awal `pending`.
- Database kini menolak perubahan fund request menjadi `evidence_status='provided'` bila belum ada evidence atau versi terbaru salah satu item evidence belum berstatus `clean`.
- Integration test diperluas untuk membuktikan penolakan tanpa evidence, penolakan ketika scan masih pending, keberhasilan setelah scan clean, dan perlindungan metadata/versi dari perubahan atau penghapusan.
- Dokumen batas keamanan: `docs/07-implementation/m2.4-finance-evidence.md`. Slice ini **belum** menyediakan binary upload/download, storage adapter, malware scanner, API evidence, atau production grants. Tidak ada URL/storage key publik yang diterima.
- Cloudflare R2 telah dipilih sebelumnya sebagai provider object storage OWEB; dokumentasi implementasi diperbarui untuk mencerminkan keputusan tersebut. Pilihan provider tidak berarti bucket/akun/credentials sudah diprovisikan. Kebijakan bucket privat, batas ukuran, allowlist MIME, scanner, backup/restore, dan prosedur penghapusan/retensi operasional masih harus dikonfigurasi/disetujui. Pencairan tetap terkunci sampai private storage dan verifikasi benar-benar berjalan.
- Validasi CI untuk branch evidence belum dijalankan; status implementasi masih menunggu migration/integration test, vet, web checks, dan Browser E2E.


## M2.4 — Evidence metadata foundation merged (22 Desember 2026)

- PR #65 — [Private Finance Evidence Metadata Foundation](https://github.com/OWEBCN/OSISWEB/pull/65) telah merged ke `main` setelah seluruh 3 job CI lulus: Go API/database, Web checks, dan Browser E2E real API + PostgreSQL.
- Head yang divalidasi: `89bc930d51be1a179f89363110ffa9f2b1cafd30`; merge commit: `3294f0b9db9965d1a97c77cf3b6d8543eff27f85`.
- Migration `00036_finance_evidence_metadata.sql` menyediakan evidence per fund request, versi append-only, opaque storage object UUID, checksum SHA-256, metadata file, dan scan state pending/clean/rejected. Database menolak status evidence provided jika evidence belum ada atau versi terbaru item belum clean.
- Integration tests mencakup gate evidence, terminal scan result satu kali, dan immutability metadata/version.
- Slice ini tetap hanya fondasi metadata. Belum ada binary upload/download, storage adapter, API evidence, malware scanner, backup/restore, atau production role grants. Pencairan tetap terkunci.
- Cloudflare R2 adalah provider object storage yang telah dipilih pada keputusan arsitektur sebelumnya. Bucket privat, konfigurasi akses, batas ukuran, MIME allowlist, scanner, backup/restore, serta kontrol retensi/penghapusan tetap menjadi gerbang operasional yang harus diselesaikan; jangan mengasumsikan nilai atau konfigurasi yang belum ditetapkan.
- Tahap berikutnya: implementasikan private storage adapter Cloudflare R2, authenticated upload/download dengan presigned URL berumur pendek, verifikasi upload sisi server, content sniffing, checksum sisi server, malware scanning, dan audit akses. Selesaikan konfigurasi bucket privat, kebijakan ukuran/MIME, backup/restore, retensi, serta dual approval penghapusan sebelum produksi. Pencairan tetap terkunci sampai seluruh alur aman dan teruji.


## M2.4 — Evidence security foundation sampai PR #81 (22 Desember 2026)

- PR #66–#78 membangun dan memvalidasi fondasi object storage R2, presigned PUT/GET/HEAD, UUID object identity, bounded GET, byte-derived content inspection, fail-closed scanner contract, pipeline verifikasi, dan persistence hasil scan dengan audit immutable.
- PR #79 mengunci presigned PUT dengan header wajib `If-None-Match: *`. URL PUT hanya dapat menulis ketika object key belum ada; key baru harus dibuat untuk setiap versi. Jangan menghapus atau memakai ulang key selama URL lama mungkin masih berlaku.
- PR #80 menambahkan migration `00038_finance_evidence_insert_lifecycle.sql`. PostgreSQL hanya menerima item/versi evidence saat fund request berstatus `draft` atau `revision_required` dan `evidence_status='waiting_for_evidence'`; row lock menyerialisasi insert dengan transisi status request.
- PR #81 mendokumentasikan lifecycle guard tersebut dan batas keamanannya.
- PR #79, #80, dan #81 telah merged setelah seluruh checks pada SHA head masing-masing lulus. Main saat sinkronisasi ini: `1e69776482cc1d4ca47cea351b3ceff175983779`.
- Scanner dicatat sebagai actor sistem `finance-evidence-scanner`, bukan akun pengguna palsu. Terminal scan result dan audit event ditulis dalam transaksi yang sama. Ini tidak menambah permission organisasi.
- **Batas yang belum selesai:** belum ada route/API upload session atau download; belum ada otorisasi actor/period untuk issuance URL yang terintegrasi ke endpoint; belum ada bucket privat dan credential provisioning, scanner provider produksi, CORS origins, max size, MIME allowlist, backup/restore, maupun konfigurasi retensi/penghapusan operasional. Helper internal bukan alur upload produksi.
- Tidak ada production role grants baru. Jangan membuka disbursement sampai upload completion diverifikasi dari bytes, scanner produksi memberi verdict, download selalu melakukan fresh authorization, dan end-to-end security tests lulus.

## Gerbang kerja M2.4 berikutnya

1. Selesaikan desain dan implementasi authorization boundary untuk evidence per request/periode menggunakan permission catalog yang sudah ada; jangan menambahkan role grants.
2. Rancang upload-session dan finalization sebagai state machine, dengan object key baru per versi, signed conditional PUT, server-side bounded GET, content sniffing, SHA-256, dan scan bytes yang sama.
3. Tambahkan private download issuance dengan pemeriksaan otorisasi ulang dan URL GET singkat.
4. Implementasikan dan uji integrasi audit, kegagalan storage/scanner, replay/expiry, cross-period access, guessed IDs, oversized files, MIME spoofing, dan checksum mismatch.
5. Jangan hardcode batas ukuran, MIME allowlist, CORS origins, provider scanner, atau detail deployment yang belum disetujui. Jangan membuka disbursement atau memberi production role grants sebelum semua prasyarat lolos.


## Baseline rencana kerja OWEB A–J — disetujui 22 Desember 2026

Rencana berikut menjadi urutan kerja resmi proyek. Rencana ini mengatur urutan implementasi, bukan mengubah kewenangan, permission, atau keputusan produk yang telah disetujui sebelumnya. Setiap gerbang tetap tunduk pada prinsip default-deny, least privilege, audit immutable, dan persetujuan kebijakan sebelum konfigurasi produksi yang belum ditentukan.

| Tahap | Fokus | Kriteria keluar |
|---|---|---|
| A | Baseline dokumentasi dan audit fondasi | Status dokumen konsisten dengan `main`; migrasi evidence/audit dan hak akses runtime ditinjau; temuan dan keputusan terbuka dicatat. |
| B | Authorization boundary dan upload session evidence | Otorisasi per fund request/periode diuji; sesi upload memiliki lifecycle eksplisit; object key UUID baru per versi; tidak ada role grant baru. |
| C | Upload finalization dan scanner | Server memverifikasi objek melalui bounded GET, menurunkan MIME/size/SHA-256 dari bytes, memindai bytes yang sama, dan menyimpan terminal verdict bersama audit secara transaksional. |
| D | Private download dan security tests | Setiap download melakukan otorisasi ulang dan menerbitkan URL singkat; pengujian replay, expiry, cross-period, guessed ID, oversize, MIME spoofing, checksum mismatch, dan outage lulus. |
| E | Penyelesaian Finance Core | Posting cashbook, integrasi realisasi/pencairan, UI, rekonsiliasi, laporan, penutupan periode, serah-terima, arsip, dan retensi diselesaikan sesuai kebijakan yang disetujui. |
| F | M2.5 Shared Organization Operations | Operasi lintas divisi/periode dibangun dengan scope, authority, histori, dan audit yang eksplisit. |
| G | M2.6 Division Extensions | HUMAS, PSDM, MENFOKOM, KESBUD, lalu BUMF setelah core stabil dan kebutuhan tiap divisi tervalidasi. |
| H | M3 Recruitment & Member Services | Rekrutmen, AspiWa, portal publik, dan layanan mandiri anggota dibangun setelah fondasi organisasi stabil. |
| I | M4 Help, AI Assistant & PWA | Tutorial penggunaan langkah demi langkah, maskot OWEB, AI Assistant, dan PWA; nama maskot tetap configurable sampai diputuskan. |
| J | M5 Production Readiness & Release | QA, security review, backup/restore, monitoring, recovery/load checks, Admin use-case testing, persetujuan Pembina dalam kewenangannya, lalu rilis internal dan publik bersamaan. |

### Aturan pelaksanaan

1. Kerjakan berurutan A → J; pekerjaan paralel hanya bila tidak melewati dependency atau gerbang keamanan tahap sebelumnya.
2. Setiap tahap menghasilkan perubahan kode/dokumen melalui branch dan Pull Request. Merge implementasi hanya setelah pemeriksaan yang diwajibkan lulus pada head SHA yang tepat.
3. Perbarui dokumen ini setiap milestone, keputusan, dan perubahan status; bedakan dengan tegas `merged`, `tested`, `configured`, dan `production-ready`.
4. Jangan membuat role-permission grants organisasi untuk membuka finance, jangan memperluas akses Admin teknis, dan jangan membuka pencairan sebelum seluruh gate evidence aman terpenuhi.
5. Jangan mengarang keputusan operasional yang belum disetujui: batas ukuran file, MIME allowlist, CORS origins, provider scanner, bucket/credential, endpoint jurisdiction, serta detail kewajiban pemasukan tetap memerlukan keputusan/konfigurasi eksplisit.
6. Pekerjaan BUMF tetap setelah sistem inti stabil. Peluncuran internal dan publik dilakukan bersamaan setelah QA dan persetujuan sesuai kewenangan.

### Status awal baseline

- Tahap A dimulai dari sinkronisasi dokumentasi dan pemeriksaan keamanan fondasi.
- PR #82 telah merged sebagai perubahan dokumentasi. Merge commit PR #82: `197ca3362e0f842831eeed13079e3c261e87415f`. PR tersebut tidak mengubah kode, skema, permission, maupun runtime.
- Migration `00038` telah ditinjau pada baseline: trigger mengunci baris fund request dan membatasi insert evidence/item versi pada status `draft` atau `revision_required` dengan `evidence_status='waiting_for_evidence'`. Trigger ini adalah lifecycle guard, bukan pengganti otorisasi actor/period di API.
- Migration `00039_finance_evidence_terminal_scan_audit.sql` menambahkan trigger AFTER UPDATE yang menulis audit terminal scan secara atomik dalam transaksi yang sama. Integration test membuktikan direct SQL transition menghasilkan actor `system/finance-evidence-scanner` dan action `finance.evidence.scan.<status>`. Effective privilege dan ownership role runtime produksi tetap belum diverifikasi.
- Upload session, API upload gateway, finalisasi, dan private download kini tersedia di kode `main`. Gate produksi yang belum selesai: provisioning R2 private bucket/credentials/jurisdiction, konfigurasi provider scanner, verifikasi effective DB privileges/ownership, backup/restore, retensi/penghapusan, serta pengujian deployment ingress/body/timeouts/concurrency. Finance production role grants tidak ditambahkan dan pencairan tetap terkunci.


### Temuan audit Tahap A — terminal scan dan privilege database (22 Desember 2026)

- Migration `00037_finance_evidence_system_scan_actor.sql` membatasi transisi terminal dan memvalidasi provenance `system/finance-evidence-scanner`.
- Koreksi penting: migration `00039_finance_evidence_terminal_scan_audit.sql` telah menambahkan trigger AFTER UPDATE yang menulis `audit.events` untuk transisi `pending` ke `clean`/`rejected` dalam transaksi database yang sama. Jika insert audit gagal, transisi scan ikut gagal. Integration test `finance_evidence_lifecycle_integration_test.go` menguji direct SQL terminal transition dan memverifikasi actor `system/finance-evidence-scanner` serta action `finance.evidence.scan.rejected`.
- Dengan demikian, catatan lama bahwa migration 00037 tidak menghasilkan audit kini superseded oleh migration 00039; jaminan audit atomik telah ditegakkan di database, bukan hanya oleh writer aplikasi.
- Migration `00004_create_audit_log_table.sql` mencabut UPDATE/DELETE/TRUNCATE dari `PUBLIC` dan mensyaratkan runtime role diberi hak secara eksplisit. Repository tidak membuktikan effective privileges atau ownership role pada deployment produksi. Status privilege aktual **belum terverifikasi**; verifikasi harus dilakukan terhadap database deployment tanpa membagikan credential.
- Pertahankan actor sistem `finance-evidence-scanner`; jangan membuat akun pengguna palsu atau menambahkan role/permission organisasi. Tidak ada production role grants finance baru.

## M2.4 — Bounded evidence upload gateway implementation (23 Desember 2026)

- PR #97 — [Bounded API upload gateway](https://github.com/OWEBCN/OSISWEB/pull/97) dibuat di atas rangkaian PR upload session/finalization/private download. Browser tidak lagi menerima presigned R2 PUT URL; session creation mengembalikan path API OWEB.
- Gateway membatasi request body sampai maksimum 5.000.000 byte saat dibaca, termasuk request tanpa Content-Length; body kosong dan 5.000.001 byte ditolak. Ditambahkan batas empat upload simultan per proses API dan timeout penulisan R2.
- Sebelum menyimpan, API memeriksa pemilik sesi, expiry, scope periode dari middleware, status fund request, dan status evidence; row sesi dan fund request dikunci selama penulisan R2 serta commit state/audit.- R2 PUT dilakukan server-to-server dengan kredensial server dan object UUID yang dibuat database. URL bertanda tangan tidak dikirim ke browser. Konten belum dianggap aman oleh gateway; finalisasi tetap harus melakukan bounded GET, byte-derived inspection/SHA-256, serta malware scan atas bytes yang sama.
- Tes unit mencakup batas tepat 5.000.000 byte, 5.000.001 byte dengan panjang tidak diketahui, body kosong, dan perilaku helper R2 PUT. Integrasi end-to-end dengan R2-compatible storage dan PostgreSQL masih harus diverifikasi.
- PR #98 — [Enable CI for stacked M2.4 branches](https://github.com/OWEBCN/OSISWEB/pull/98) telah merged ke `main` setelah ketiga job CI lulus.
- PR #92 — [Period-scoped evidence upload sessions](https://github.com/OWEBCN/OSISWEB/pull/92) telah merged ke `main` setelah ketiga job CI lulus. Merge commit: `a9b594bc00883e253f83371addaca2f79a18a55d`.
- PR #93–#97 merupakan PR bertumpuk yang telah diuji secara bertahap; agar tidak membawa konflik sejarah squash-merge, implementasi tersisa dikonsolidasikan menjadi PR #99 — [Complete private evidence upload and download flow](https://github.com/OWEBCN/OSISWEB/pull/99), berbasis langsung pada `main`.
- PR #99 telah merged ke `main` pada commit `c9f78789bed61ca4d8314f5d9bea71d82dd29c5f` setelah CI 3/3 lulus. R2 PUT internal menggunakan `If-None-Match: *`; retry setelah kegagalan commit hanya diterima jika bounded GET membuktikan bytes tersimpan identik, sehingga object key tidak dapat ditimpa.
- Scanner provider, R2 private bucket/credentials/jurisdiction, runtime DB privileges, backup/restore, retensi/penghapusan tetap menjadi gate operasional. Tidak ada permission/role organisasi baru dan pencairan tetap terkunci.


## M2.4 — Private evidence flow dan PDF validation merged (23 Desember 2026)

- PR #99 — `feat(finance): complete private evidence upload and download flow` telah merged ke `main` pada commit `c9f78789bed61ca4d8314f5d9bea71d82dd29c5f`. CI run `51126231523` lulus 3/3.
- PR #100 — `fix(finance): harden PDF evidence structure validation` telah merged ke `main` pada commit `1560f0426d1ea59d6bbf1e6aa5c07dd2f124f4af`. Head yang divalidasi `c819bde7c9d632f9906465536a1b1b6c24b7c17d`; CI run `51129449427` lulus 3/3 termasuk Browser E2E real API + PostgreSQL.
- Validasi PDF memeriksa header, EOF, `startxref`, dan referensi xref/trailer atau xref stream. Ini pemeriksaan struktur konservatif, bukan parser PDF lengkap, semantic validator, polyglot detector, atau malware scanner.
- Kebijakan bukti tetap maksimum 5.000.000 byte, hanya PDF/JPEG/PNG, validasi berdasarkan bytes, dan wajib malware scan sebelum status clean. Scanner provider belum dikonfigurasi sehingga finalisasi tetap fail-closed.
- Gate operasional yang masih terbuka: R2 private bucket/credentials/jurisdiction, CORS yang disetujui, scanner provider, effective DB privileges/ownership produksi, backup/restore, retensi/penghapusan, serta verifikasi batas ingress/timeouts/concurrency di deployment. Tidak ada permission/role organisasi baru; pencairan tetap terkunci.


## 4. Pembaruan 23 Desember 2026 — ClamAV scanner adapter

- Keputusan provider: ClamAV disetujui sebagai pilihan scanner malware untuk bukti keuangan OWEB, dengan deployment worker terisolasi.
- PR #102 — [ClamAV evidence scanner adapter](https://github.com/OWEBCN/OSISWEB/pull/102) telah merged pada commit `f6adf9457c856f4c5a4d50ad448e346c4dec884c`. CI run `51134449507` lulus 3/3 pada head `ca8d0c04d99e8329ebe3ccf5b2717b29019b7c8b`, termasuk Browser E2E real API + PostgreSQL.
- Adapter memakai clamd INSTREAM dengan framing NUL, batas 5.000.000 byte, deadline dua menit, dan hanya menerima respons terminal `OK` sebagai clean; `FOUND` menjadi rejected. Error jaringan, timeout, respons malformed/tidak lengkap, dan scanner yang tidak dikonfigurasi tetap fail-closed. TCP DNS di-resolve satu kali, seluruh hasil wajib private, dan koneksi dipin ke IP hasil resolusi.
- `CLAMAV_ADDRESS` opsional. Default kosong berarti scanner tidak tersedia dan finalisasi bukti tidak dapat menjadi clean. Endpoint TCP hanya boleh private-only; Unix socket direkomendasikan bila satu host. Test protokol memakai Unix socket lokal; kebijakan produksi tidak dilonggarkan.
- Identitas audit terminal tetap `finance-evidence-scanner`; tidak ada akun pengguna palsu maupun permission organisasi baru.
- Dokumen deployment gate: `docs/07-implementation/m2.4-clamav-scanner.md`.
- **Belum selesai:** deploy ClamAV + freshclam sebagai worker terisolasi, mengunci izin socket/network, smoke test target, serta memverifikasi audit/timeout pada environment deployment. ClamAV belum aktif untuk produksi.

## Delegation history/export — PDF security hardening (23 Desember 2026)

- PR #152–#153 menambahkan font Noto Sans yang dipin dari distribusi resmi dan renderer PDF default dengan dukungan teks Unicode Indonesia serta pagination.
- PR #155 dan #157 memperkuat independent parsing, penolakan PDF terpotong, ekstraksi teks, kelengkapan record/event, serta pengujian karakter Indonesia dan seluruh halaman.
- PR #160, #162, #168, #171, #173, dan #174 menambah regression coverage untuk active content, JavaScript, malformed font, pembatalan render, nama/alasan panjang, sanitasi karakter format tak terlihat, batas 100/101 record, additional PDF actions, dan batas output 8 MiB. Batas event 5.000 dan source text 256 KiB juga diuji.- PR #179 — `security(authz): enforce independent PDF validation at runtime` telah merged pada commit `7fa9e96692360926cb919147c3a3a3d860c1eac3`; seluruh 3 job CI lulus. Setiap output renderer diproses oleh parser PDF independen; parser error atau validation notice menyebabkan render gagal tertutup.
- PR #180 — `docs(authz): reconcile merged PDF export security gates` telah merged pada commit `caff17e48f14bfab3e3027b63f0586ea2cb1ef1c`; seluruh 3 job CI lulus.
- PR #183 — `fix(authz): keep delegation records together in PDF pagination` telah merged pada commit `4e1e688e8612fc3cf3410ae21c0c72596c0a34c4`; seluruh 3 job CI lulus. Setiap record diperlakukan sebagai blok pagination agar tidak terbelah antarhalaman kecuali record yang luar biasa tinggi.
- PR #184 — `test(authz): generate delegation PDF visual-review artifact on main` telah merged pada commit `0dce7103f3a4b8df738cc89f863194d4dd767a4b`; CI run `51199393040` lulus 3/3 pada head `228d24f3b09d9beacae8f23d11eda4d7ecbb1e37`.
- Artifact sintetis 35 record dari PR #184 diperiksa sebagai PDF aktual: 9 halaman A4, tidak terenkripsi, font Unicode tertanam, teks dapat diekstrak, dan seluruh halaman berhasil dirender melalui Poppler serta Ghostscript. Pemeriksaan visual seluruh halaman dan halaman detail tidak menunjukkan clipping, teks keluar batas, glyph rusak, atau record terbelah. Gate visual untuk fixture ini **lulus**.
- Tidak ada production data/credential dalam fixture; tidak ada route registration, UI activation, permission grant, atau asumsi hosting yang ditambahkan.
- **Gate yang masih terbuka:** verifikasi read-only effective privilege/ownership pada database deployment yang benar-benar dipilih serta trust-boundary/security review operasional sebelum route/UI/fitur export diaktifkan. Target hosting produksi belum ditetapkan; jangan mengasumsikan provider atau konfigurasi deployment. Export HTTP routes/UI tetap tidak terdaftar, delegation management permission tetap tidak diberikan, dan fitur tetap default-deny.



## Delegation history/export — reconciliation PR #193–#200 (23 Desember 2026)

- PR #193, #195–#200 telah merged dan menambah PostgreSQL-backed regression coverage untuk participant lifecycle/status, archived period, outsider isolation, scheduled/expired/revoked states, date boundaries, and rejection of caller-controlled authorization query dimensions.
- PR #194 ditutup dan tidak di-merge; cakupan lifecycle test diperbaiki dan digabung melalui PR #195.
- PR #197 menguji 11 authorization query dimensions untuk kedua peserta pada history dan export (44 rejection cases).
- PR #200 menambah 12 subcases untuk pending/locked account, alumni/removed member, completed membership, dan cancelled appointment.
- Perubahan ini memperkuat bukti service/HTTP handler, tetapi tidak mendaftarkan route, mengaktifkan UI, memberikan permission, atau mengubah konfigurasi produksi.
- Checklist produksi direkonsiliasi untuk menandai hanya cakupan yang sudah memiliki bukti. Pekerjaan tersisa: policy mapping Ketua/Wakil, legacy NULL original grant period, positive filter allowlist, failure/concurrency/cancellation matrix, production DB trust boundary, dan security review.


## Pembaruan 23 Desember 2026 — period closure hardening dan ID organisasi

### Perubahan yang sudah masuk ke `main`

- PR #207 — `feat(db): make archived periods non-reopenable` merged pada commit `8a60ed441c5a50a1fb440d1704e2e3dd0f7463bc`. Database menolak transisi status `archived` kembali ke `active` atau `draft`; invariant diuji dengan PostgreSQL integration test.
- PR #208 — `fix(operations): serialize checklist writes with period archival` merged pada commit `eed28fbcc275a47cadfc96460be9ab403482563e`. Checklist/template writes memakai period-first lock, transaksi audit, dan penolakan mutasi pada periode archived.
- PR #209 — `fix(operations): serialize Proker and task writes with period archival` merged pada commit `c07d5bdc78d8867bd9baffbc9d6a9b839259467c`. Proker dan task memakai urutan lock periode sebelum resource/child.
- PR #210 — `fix(operations): serialize resource writes with period archival` merged pada commit `83c754ba7af409d23bde46a5eed5abd86bdf1b8d`. Mencakup issue, milestone/dependency, committee, dan Proker role assignment; tidak mengubah permission atau kewenangan.
- PR #211 — `fix(operations): serialize activity writes with period archival` merged pada commit `e114809e6c077fb59b823fbf6168ec16f1c1d520`. Activity, need, dan rundown writes memakai period-first lock.
- PR #212 — `fix(secretariat): serialize correspondence and document writes with archival` merged pada 23 Desember 2026 pada commit `44942dd7dc2b25ed8f81f3a42567c7432069c253`. Ketiga required CI jobs lulus: Browser E2E + PostgreSQL, Web checks, dan Go API/database checks. Correspondence create, document create, dan document version append dikunci terhadap period archival.
- Semua PR di atas mempertahankan aturan: draft period tetap writable sesuai policy yang berlaku; archived period final/permanen; tidak ada perubahan role/permission/authority. Setiap PR hanya mengklaim cakupan writer yang disebutkan, bukan perlindungan repository-wide.

### Keputusan dan implementasi ID organisasi — PR #219 dan #220 merged

- ID individu permanen: format `OID.000001`; tidak berubah ketika orang berganti jabatan/periode dan tidak boleh digunakan ulang. UUID tetap menjadi primary key database.
- Nomor keanggotaan periode: format konseptual `267.01`; urutan diberikan per individu dalam satu periode. Orang yang sama memakai nomor yang sama untuk seluruh appointment pada periode itu, termasuk jika keluar lalu bergabung kembali. Nomor tidak boleh dipakai ulang untuk individu lain.
- ID appointment struktural: format `O{roleCode}.{periodCode}.{periodPersonNumber}`, contoh `OKO.267.01`. Pembina juga menggunakan kode periode.
- Seluruh kode jabatan yang telah disepakati dipertahankan, termasuk `AB` untuk Anggota BUMF. Penugasan sementara/proker tetap menggunakan sistem assignment yang sudah ada.
- ID tidak memberikan hak akses. Identitas individu, membership periode, definisi posisi, appointment, dan akun login tetap dipisahkan. Riwayat appointment/ID harus dipertahankan dan koreksi harus auditable.
- Implementasi database/API/UI belum dimulai; perlu spesifikasi constraint, concurrency-safe number allocation, migration/backfill strategy, dan regression tests sebelum coding.

### Pekerjaan tersisa setelah PR #212

1. **Membership dan appointment/division placement:** audit dan migrasikan seluruh mutasi anggota, perubahan membership, change request decision/application, serta perpindahan divisi ke protokol transaksi period-first. Status predicate tanpa lock parent period tidak cukup.
2. **Organization-wide role assignment:** pastikan create dan revoke assignment periode mengunci periode otoritatif terlebih dahulu. Pencabutan assignment pada periode archived tetap ditolak melalui mekanisme biasa; tidak ada emergency override implisit.
3. **Finance dan cashbook:** audit budget/revision/line, fund request transitions, dan cashbook insertion terhadap close-vs-write; pertahankan append-only correction/reversal.
4. **Evidence lifecycle:** audit evidence metadata creation, upload-session creation, finalization, serta race antara penulisan object eksternal dan closure. Scanner terminal verdict untuk versi yang sudah ada tetap boleh menyelesaikan pemindaian setelah closure sebagai system security operation dengan actor `finance-evidence-scanner` dan immutable audit; pengecualian ini tidak mengizinkan upload atau edit bisnis baru.
5. **Evidence retention/destruction dan background workers:** tetap gate sampai policy, dual approval, legal hold, object/database reconciliation, serta target deployment terpilih dan diuji.
6. **M2.4 production gates:** ClamAV/freshclam isolated worker dan smoke test; R2 private bucket/credentials/jurisdiction/CORS; effective DB privileges/ownership pada target deployment; backup/restore; retention/deletion; ingress/timeouts/concurrency. Provider/hosting belum dipilih sehingga jangan membuat konfigurasi produksi berbasis asumsi.
7. **M2.5–M2.6 dan milestone berikutnya:** tetap mengikuti baseline roadmap A–J yang disetujui; jangan menganggap milestone selesai hanya karena sebagian fondasi atau writer lock telah masuk.

### Pull request terbuka yang perlu ditriase

- PR #182 — artifact visual-review PDF delegasi. Ditutup tanpa merge pada 23 Desember 2026 karena fixture, workflow upload, dan dokumentasinya sudah ada di `main` melalui PR #184. Artifact CI run #1044 diperiksa dengan Poppler dan Ghostscript; clipping, wrapping, page breaks, font embedding, dan text extraction lulus. Hasil review dicatat di PR #182.
- PR #56 — draft konsolidasi master roadmap/traceability. Masih open/draft dan belum menjadi baseline `main`; isinya masih mencerminkan snapshot PR #55 dan belum direkonsiliasi dengan pekerjaan M2.4, period-first locking PR #207–#218, serta ID anggota PR #219–#220. Jangan menganggapnya sebagai roadmap terkini atau merge sebelum direvisi menyeluruh.

### Validasi status

- PR #212 terverifikasi merged; merge commit `44942dd7dc2b25ed8f81f3a42567c7432069c253`.
- Tidak ada production deployment, production DB privilege verification, R2 provisioning, atau ClamAV worker deployment yang dilakukan oleh pembaruan ini.

## Update — 23 December 2026: member period-first locking (PR #214)

- PR #213 was merged after all three CI jobs passed; merge commit `84667555657fc522cc8904527bda95b852799c03`.
- PR #214 implements period-first locking for member mutations in `apps/api/internal/member/mutations.go`.
- Covered flows: direct profile and member-number changes, membership-status request submission, division placement and its appointment transition, Pembina decision/application, submitter revision, cancellation, and resubmission.
- The transaction resolves the authoritative period, locks `organization.periods` first with `FOR UPDATE`, rejects archived periods, then locks/revalidates the related membership/member/appointment/change-request rows. Existing permissions, role authority, approval separation, audit actor identity, immutable event history, and transaction semantics are preserved.
- Integration tests cover archived-period rejection for member and change-request locks and PostgreSQL serialization on the parent period row.
- PR #214 is not merged until all required CI jobs pass and the exact PR head is reverified.
- Next after this scope: period-first locking for organization-wide role-assignment create/revoke. Then Finance/cashbook and evidence lifecycle writers. Production infrastructure gates remain unselected/unverified as recorded above.
## Update — 23 December 2026: organization-wide role assignment period-first locking (PR #215)

- PR #214 merged successfully as `7d2dfacc57b1653307937a3f7368c04e95f4865f`; all three CI jobs passed, including browser E2E.
- PR #215 implements parent-period `FOR UPDATE` serialization for ordinary role assignment create and revoke in `apps/api/internal/authz/assignments.go`.
- Creation locks the requested non-archived period before permission evaluation, target scope checks, duplicate detection, insertion, and audit.
- Revocation resolves the persisted scope without a child lock, locks the parent period first, then locks/revalidates the assignment row in that same period. Archived-period revocation is rejected and historical assignment state is preserved; draft-period behavior remains writable.
- Integration coverage added for archived create/revoke denial and PostgreSQL lock serialization.
- Existing permission grants, protected admin/Pembina provisioning, self-operation denials, appointment requirements, audit actor, and historical rows are preserved.
- PR #215 must not merge until Go API/database checks, Web checks, browser E2E, and exact head SHA verification all pass.
- Next: period-first locking for Finance/cashbook and evidence lifecycle writers; production infrastructure gates remain unselected/unverified.

## Update — 23 December 2026: Finance budget and fund-request period locks (PR #216)

- PR #215 role-assignment work is awaiting final Browser E2E; Go API/database and Web checks passed on the latest run after correcting a stale test helper reference.
- PR #216 adds `lockWritablePeriod` to all 8 budget mutation handlers and all 8 fund-request mutation handlers, before any finance child-row lock or mutation.
- Draft/active periods remain writable; archived/missing periods are rejected. Existing authorization, separation-of-duties, state machines, append-only event history, audit actors, and transaction boundaries remain unchanged.
- Added PostgreSQL integration coverage for draft/active allowance, archived rejection, and archival-vs-writer serialization.
- Cashbook HTTP endpoints are read-only. `disburseFundRequest` changes the fund-request lifecycle and records its domain event/audit in the locked transaction; it does not create a cashbook ledger transaction. Cashbook posting remains gated pending an approved source-to-ledger contract, authorization matrix, and operational readiness.
- PR #216 must not merge until Go API/database checks, Web checks, browser E2E, and exact head SHA verification all pass.
- Evidence upload/finalization remains next, with explicit preservation of terminal scanner audit after closure.

## Update — 23 December 2026: Evidence period-first locking (PR #218)

- Evidence item and upload-session creation now lock the authoritative period before child writes.
- Content upload, confirmation, and pre-scan terminal session updates acquire the parent period lock before child-row locks/updates.
- Finalization lease acquisition is serialized with archival. Migration 00049 binds each new lease to `finalization_started_at` and prevents timestamp rewrites during that lease.
- After archival, only a terminal scanner result for the exact previously issued token-bound lease may commit; it persists immutable evidence version metadata, `finance-evidence-scanner` terminal audit, and session completion/rejection in one transaction.
- New finalization, ordinary upload changes, pre-scan rejection/expiry, and nonterminal lease release remain blocked after archival.
- PostgreSQL integration tests cover archived-period rejection, period-lock serialization against archival, timestamp requirement/immutability, and in-flight terminal scan audit after archival.
- PR #218 requires Go API/database, Web checks, and Browser E2E to pass on the exact final head before merge.
- PR #217 merged as `1384247c475ce247f0ffd0b05d12ed8a5b89d10e`.

## Update — 23 Desember 2026: finalisasi ID anggota dan penguatan period-first locking

- PR #214 merged pada commit `7d2dfacc57b1653307937a3f7368c04e95f4865f`: seluruh mutasi member/membership, perubahan status, keputusan Pembina, revisi/cancel/resubmit, dan division placement mengunci parent period lebih dahulu.
- PR #215 merged pada commit `a47a563d10089c3a7f22f7730677c994cde0a57f`: create/revoke organization-wide role assignment memakai parent-period lock sebelum child row lock atau mutasi.
- PR #217 merged pada commit `1384247c475ce247f0ffd0b05d12ed8a5b89d10e`: budget dan fund-request mutation memakai period-first locking.
- PR #218 merged pada commit `afbfaa4a8970fec280d0df7ed57869aec7c14705`: evidence item, upload session, content upload/confirmation, finalization lease, dan terminal scanner result memakai urutan lock yang menjaga close-vs-write; terminal result untuk lease sah yang dimulai sebelum closure tetap dapat menyelesaikan audit scan setelah closure.
- PR #219 merged pada commit `951082a466ae2919e199a4f1b44dcb622dbf3082`. Migration `00050_member_public_identifiers.sql` menambahkan ID permanen `OID.000001`, nomor individu per periode yang dialokasikan secara concurrency-safe, kode periode dan role eksplisit, serta identifier appointment `O{roleCode}.{periodCode}.{periodPersonNumber}`. Identitas membership/identifier bersifat immutable dan riwayat tidak dihapus. Kode appointment tetap `null` sampai mapping eksplisit tersedia; tidak ada inferensi dari label atau kode bebas.
- PR #220 merged pada commit `b89719cdb0339d03905075355c6d911ad6ae6bce`. Member list/detail API mengekspos `public_id` dan `period_person_number`, appointment summaries/history mengekspos nullable `public_code`, dan UI detail menampilkan ID publik. UUID internal dan `member_number` lama tetap dipertahankan; ID publik tidak dipakai untuk authorization.
- CI PR #220 run #1155 lulus 3/3 pada head `40e60eb8dae86e4531bd9c013326d74b0031cbcd`, termasuk Go/database, Web checks, dan Browser E2E dengan Go API + PostgreSQL nyata.
- PR #182 ditutup tanpa merge karena seluruh perubahan fixture telah lebih dahulu masuk ke `main` melalui PR #184; visual review independen terhadap artifact CI lulus di Poppler dan Ghostscript.
- Mapping administration untuk `public_period_code` dan `public_role_code` belum memiliki kewenangan organisasi yang disetujui. Jangan membuat route, UI, atau grant untuk mengubah mapping sampai kebijakan aktor dan batas kewenangannya diputuskan. Admin teknis tidak otomatis memperoleh kewenangan organisasi.
- Production deployment tetap belum dipilih. Jangan mengaktifkan ClamAV worker, R2, production DB grants, CORS, atau provider-specific configuration berdasarkan asumsi.

## Pembaruan 23 Desember 2026 — delivery wave #2 dan backlog 600 butir

### Integrasi PR yang telah diverifikasi

- PR #260 — private Secretariat read no-store E2E — merged pada ce7be855a0b363e0408daef93dcf16265df6099a; CI run 51333501524 lulus 3/3: Go API/database, Browser E2E dengan Go API + PostgreSQL, dan Web checks. Head tervalidasi: a8435c4959f7fb201f2bbce4a132fab14b5fe0e2.
- PR #261 — Operations private response cache headers — merged pada 18ffdf19bec7257fec7fdd9c5c157fbc5338790b; CI run 51333676757 lulus 3/3. Head: 3678f0f9231f43d19b8a2acd36389d833505797e.
- PR #262 — authorization scope validation matrix — merged pada 187608362853c9e31f1ed3f6bd104600b9b56407; CI run 51333917784 lulus 3/3. Head: bae863df6ad5a95e9970a323488f64cfe44239ba.
- PR #263 — private member response cache headers — merged pada ff6a41a42bed196d566c292b300804dff42baf94; CI run 51334013266 lulus 3/3. Head: 3a0fcdbc7e059011bf5d5d3717a8738e2429a18e.
- PR #264 — private evidence response cache headers — merged pada b6d0ed0ceb1fe767223991bca3baa6ac5c9ef276; CI run 51334174956 lulus 3/3. Head: 11eb8ccd76a6dcae1c004cc0f1a034a37ade5d7e.
- PR #265 — private role-assignment response cache headers — merged pada 26778f8dca6db354b600ba2437f2e45630df5c25; CI run 51334242558 lulus 3/3. Head: 835f17fd52953bc3d030e793b6d2c569f6c96558.
- Keenam PR telah diverifikasi melalui status PR dan tiga job wajib sebelum merge. Tidak ada PR terbuka tersisa pada saat pembaruan ini.

### Rekonsiliasi dan langkah delivery berikutnya

- Main berada pada 26778f8dca6db354b600ba2437f2e45630df5c25 per 23 Desember 2026.
- Dokumen ini sebelumnya tertinggal pada PR #220. Pembaruan ini merekonsiliasi enam PR berikutnya (#260–#265); riwayat #234–#259 sudah masuk ke main sebagaimana tercermin dalam commit history dan catatan delivery.
- Ditambahkan docs/07-implementation/oweb-600-work-item-backlog.md: 600 butir audit/verifikasi dalam 11 lane. Ini backlog pemeriksaan, bukan klaim 600 defect atau 600 implementasi selesai. Status awal seluruh butir UNVERIFIED sampai bukti diperiksa.
- Target paralel: 40–80 unit audit/verifikasi independen dapat berjalan bersamaan; implementasi dibatasi dependency dan kapasitas CI, dengan kisaran awal 20–30 PR aktif hanya bila queue/review/konflik stabil. Jangan membuat PR placeholder.
- Prioritas gelombang berikutnya: (1) audit dan tutup writer/trigger/close-vs-write yang belum tercakup; (2) Finance Core dan evidence lifecycle operational gates; (3) authorization provenance Ketua/Pembina dan role mapping yang masih memerlukan desain/kewenangan; (4) historical reads, retention, dan production trust-boundary evidence; (5) M2.5–M5 sesuai baseline A–J.
- Tetap terblokir: konfigurasi provider/hosting produksi, R2 credentials/bucket/CORS, deploy ClamAV worker, production DB grants/ownership, backup/restore production, serta fitur/permission yang memerlukan keputusan otoritas. Tidak ada asumsi provider atau pemberian kewenangan baru.
- Baseline rencana A–J dan kebijakan final periode tertutup tetap berlaku; tidak ada reopen, emergency revoke otomatis, penghapusan riwayat, atau pembukaan data privat sebagai jalan pintas.

## Pembaruan 23 Desember 2026 — delivery wave #3, PR #266–#268

- PR #266 — 600-item backlog, project progress reconciliation, delivery plan, and docs index — merged pada `d023c0ee34f61bfd192e0030e0030904729c643a`; CI run `51337039386` lulus 3/3 pada head `8d0c9af87fc7f69c1e3115d1291de28617f60682a`.
- PR #267 — authorization middleware error no-store regression tests — merged pada `0d5bb3e654203417b9d4eef9f34fc1339b3bc15b`; CI run `51336554508` lulus 3/3 pada head `5474c1a5ecc143ef45f906c40f3242d012a4a881`.
- PR #268 — private cashbook transaction/event read no-store regression tests — merged pada `b3defae9708065d1341038be59a39fdfa28abda6`; CI run `51337190955` lulus 3/3 pada head `ac0e41e62423210c9e3a5b155708eaa77dc96fad`.
- Dengan PR #260–#268, sembilan PR berturut-turut telah merged setelah tiga job wajib masing-masing lulus pada head SHA yang diverifikasi. Tidak ada PR terbuka pada saat pembaruan ini.
- Main berada pada `b3defae9708065d1341038be59a39fdfa28abda6`. Push CI run `51338101597` sedang berjalan saat catatan ini disusun; statusnya tidak dianggap lulus sampai seluruh job selesai.
- Backlog `docs/07-implementation/oweb-600-work-item-backlog.md` berisi tepat 600 ID unik (`OWB-001` sampai `OWB-600`) dalam 11 lane. Semua dimulai sebagai UNVERIFIED; status harus ditentukan melalui bukti, bukan asumsi.
- PR #267 dan #268 memperkuat regression coverage pada error response privat. Tidak ada perubahan permission, kewenangan, kebijakan periode, atau finance workflow.
- Next delivery remains dependency-aware: finish remaining source/DB writer audit; continue Finance Core/evidence operational gates; resolve trusted Ketua/Pembina provenance through a separate approved design; then proceed with M2.5/M2.6 discovery and later milestones.


## Snapshot verifikasi sebelum delivery wave #4

- Snapshot ini merekam main `b3defae9708065d1341038be59a39fdfa28abda6` setelah PR #268; status PR #269 pada saat itu masih menunggu CI.
- Snapshot tersebut telah disupersede oleh pembaruan delivery wave #4 di bawah: PR #269, #271, dan #273 sudah merged dan masing-masing memiliki tiga job wajib yang lulus pada head SHA yang tercatat.
- Baseline backlog tetap historis pada `b3defae9708065d1341038be59a39fdfa28abda6`; backlog bukan klaim 600 defect dan status setiap unit tetap memerlukan bukti.


## Pembaruan delivery wave #4 — 23 Desember 2026

- PR #269 — rekonsiliasi progress/backlog 600 item, delivery plan, dan docs index — merged pada `ddabcef3e8024c05ea7b3bb7e8c90c196135c65f`; CI run `51339110973` lulus 3/3 pada head `908394fe53aaad8bb20439281dec7f3beadd70f4`.
- PR #271 — rekonsiliasi dokumentasi M2.4 evidence lifecycle dan cashbook — merged pada `8368cfa0cc5cd25d1d8642738ff1a7f8e333ee2f`; CI run `51339747875` lulus 3/3 pada head `1c7641aa123ef3ae6ad63d4efadaa53e0037255c`.
- PR #273 — inventaris source read M2.5 dan indeks dokumentasi — merged pada `b0c3cb63b59170242e5e7dc482290f4131da307d`; CI run `51340447738` lulus 3/3 pada head `6c7ca7ca65017ee935de78fc5235ec7a117baf99`, termasuk Browser E2E dengan Go API dan PostgreSQL.
- PR #270 ditutup sebagai superseded; konten inventaris penggantinya masuk melalui PR #273. PR #272 ditutup sebagai superseded agar pembaruan progress dapat dibuat ulang dari main terbaru tanpa base branch yang tertinggal.
- Main saat PR #273 digabung adalah `b0c3cb63b59170242e5e7dc482290f4131da307d`. Push CI pasca-merge run `51341289917` masih berjalan saat pembaruan ini ditulis; tidak dinyatakan lulus sebelum status terminal.
- Backlog `oweb-600-work-item-backlog.md`: 600 ID unik, 11 lane; baseline historis saat dibuat tetap `b3defae9708065d1341038be59a39fdfa28abda6`. Baseline tidak ditulis ulang; status/evidence diperbarui terpisah.
- M2.5 tetap discovery-only: shared calendar/feed/search/notifications dan archive aggregation belum disetujui untuk implementasi atau pemberian permission. PR #273 hanya inventaris dokumentasi, tanpa route, schema, grant, atau cross-period access baru.
- M2.4: upload/session/finalization/scanning/private-download source tersedia, tetapi kesiapan produksi belum terbukti. Cashbook schema dan read/history tersedia; belum ada cashbook posting/write API. Handler disbursement yang ada mengubah status fund request menjadi `disbursed` tanpa membuat ledger row secara atomik. Jangan anggap disbursement sebagai posting cashbook yang lengkap; kontrak akun, waktu transaksi, dan idempotency harus ditetapkan sebelum implementasi writer.
- Finance disbursement permission tetap default-deny karena tidak ada production role grant yang disetujui. Jangan menambahkan grant sebelum source-to-ledger posting atomik dan role/action matrix diselesaikan.
- Production provider/hosting belum dipilih. R2, kredensial/CORS, ClamAV worker, production DB grants/ownership, backup/restore, retention/hold, monitoring, dan runbooks tetap gate terbuka.

## Pembaruan delivery wave #5 — 23 Desember 2026

- PR #274 — rekonsiliasi progress setelah PR #269/#271/#273 — merged pada `1ece3f9c0265271664c996bc2a88c5472ac9e4d0`; CI PR run `51342361170` lulus 3/3 dan post-merge run `51343272376` lulus 3/3.
- PR #277 — regression test Finance Core default-deny — merged pada `32aa064d9cbf5087c197e21e8365434bde49ed7b`; CI PR run `51343517852` lulus 3/3 dan post-merge run `51344536996` lulus 3/3. Permission fund-request dan cashbook write tetap tanpa seeded role grants; legacy `finance.disburse` tidak ditafsirkan sebagai grant untuk `finance.fund_request.disburse`.
- PR #279 — project scope regression untuk proyek tanpa divisi dan lintas periode — merged pada `f6e33b7a4cc9bb00a089019d0671d8de9236f69b`; CI PR run `51344728515` lulus 3/3 dan post-merge run `51345959123` lulus 3/3.
- PR #280 — migration `00051_member_public_role_code_period_lock.sql` dan PostgreSQL race test — merged pada `5a3c8f5ab2ff836aecfaa36d4272fd1f07aa0fa2`; CI PR run `51346532054` lulus 3/3 dan post-merge run `51347590197` lulus 3/3. Guard mapping kode jabatan publik sekarang mengunci parent period sebelum memeriksa status; tidak ada route/admin permission untuk mapping karena kewenangan pengelolaannya belum disetujui.
- PR #283 — regression test PostgreSQL untuk `lockWritableProject` dan `lockWritableActivity` — merged pada `5f8a13166b5c114d8716ad85b746bbb4013afa63`; CI PR run `51347669669` lulus 3/3. Post-merge push run `51348651905` masih berjalan saat catatan ini dibuat dan belum dinyatakan lulus.
- PR #275/#276/#278 ditutup sebagai superseded saat rebase; PR #281/#282 ditutup dan digabungkan ulang secara konsolidasi melalui PR #283. Tidak ada perubahan produk yang hilang dari penggantian branch tersebut.
- Main terbaru pada saat pembaruan ini adalah `5f8a13166b5c114d8716ad85b746bbb4013afa63`. Status post-merge CI wajib tetap diverifikasi secara terpisah.
- Backlog tetap 600 unit terukur dalam 11 lane; 600 adalah katalog verifikasi, bukan klaim jumlah defect. Tidak menambah item artifisial hanya untuk mengejar angka 1.000. Pekerjaan diparalelkan pada lane independen, sementara merge tetap dibatasi oleh hasil CI dan dependensi.
- Audit source Operations menunjukkan handler mutasi memakai period/project/activity lock atau fungsi checklist database yang period-first. PR #283 menambah concurrency coverage untuk dua helper nested scope. Ini belum membuktikan audit seluruh repository, SQL scripts, background workers, maupun privilege produksi selesai.
- Tetap menjadi blocker: provenance Pembina yang tepercaya dan terikat periode untuk otorisasi penutupan; implementasi metadata/command penutupan final setelah proof otorisasi lengkap; kontrak atomic fund-request-to-cashbook posting dan role/action matrix; serta pemilihan provider produksi. M2.5 shared calendar/feed/search/notifications tetap discovery-only.
- Tidak ada perubahan kebijakan periode final, pembukaan kembali periode, emergency revoke otomatis, grant Finance, akses data historis lintas scope, atau konfigurasi produksi/provider.


## Pembaruan delivery wave #6 — 23 Desember 2026

- PR #284 — rekonsiliasi dokumentasi delivery wave kelima dan audit period-lock — merged pada `ca38c9810ccbda360e16a6afa000757f74afafe9`. PR ini memperbarui inventaris audit serta mencatat blocker yang belum boleh dilompati.
- PR #285 — `test(database): cover period-code trigger backfill` — merged pada `2bc21f39a795d4d5411fbdb5b07476bfa8467056`. Integration test sekarang mengubah `organization.periods.public_period_code` dan membuktikan trigger `AFTER UPDATE` memanggil `refresh_member_appointment_public_codes` otomatis; pemanggilan helper secara eksplisit dihapus dari jalur test tersebut.
- CI PR #285 run `51353152135` lulus 3/3 pada head `eaf2ab0db9f808141edea0f1ef7b0f5a970ce6e5`: Browser E2E dengan Go API + PostgreSQL, Web checks, dan Go API/database checks semuanya sukses.
- `main` saat pembaruan ini berada pada `2bc21f39a795d4d5411fbdb5b07476bfa8467056`. Tidak ada PR terbuka yang terdeteksi setelah PR #285 merged.
- PR #285 hanya mengubah integration test; tidak mengubah runtime code, schema, authorization, role mapping, atau konfigurasi produksi.
- Pekerjaan berikutnya tetap dependency-aware dan dibagi ke empat gelombang kerja paralel. Angka target PR bukan kuota yang boleh dipenuhi dengan perubahan artifisial: setiap PR harus mewakili perubahan teruji yang independen, sementara keputusan otorisasi Pembina, kontrak cashbook, dan provider produksi tetap menjadi gate.

## Update — 23 Desember 2026: rekonsiliasi progres setelah PR #301–#304

- Baseline `main` yang terverifikasi saat catatan ini dibuat: `ff12b16ea49598ac44d717589dbb84e85e73fcc7` (setelah merge PR #303). Ringkasan status di bagian awal dokumen yang menyebut baseline lebih lama harus dibaca bersama pembaruan ini.
- PR #301 — `fix(db): enforce published checklist item immutability` — merged. Migration `00052_checklist_template_items_immutable.sql` menolak penambahan/perubahan/penghapusan item pada template published/retired, mencegah reassignment template, dan menyerialisasi mutasi item dengan perubahan status parent melalui row lock. Pre-merge CI pada head tepat lulus 3/3; post-merge CI juga lulus 3/3.
- PR #302 — dokumentasi audit checklist template immutability — merged setelah verifikasi head dan CI pre-merge 3/3.
- PR #303 — koreksi klaim bahwa fund-request disbursement membuat cashbook ledger transaction — merged. Implementasi `disburseFundRequest` mengubah lifecycle request dan menulis event/audit, tetapi tidak membuat ledger transaction. Cashbook posting tetap gated. Pre-merge CI pada head tepat lulus 3/3.
- PR #304 — koreksi inventaris cashbook disbursement — merged pada `9ea971f7c7c95a37dc3b49a42e9a0890c0ee4715`. Catatan status terbuka di snapshot wave sebelumnya telah superseded; post-merge CI run `51365347888` selesai sukses.
- PR #303 post-merge CI run `51365228154` selesai sukses 3/3: Browser E2E real API/PostgreSQL, Web checks, dan Go API/database checks.
- Batasan tetap: lifecycle penutupan periode belum diimplementasikan; otorisasi Pembina tepercaya yang terikat periode belum terbukti; historical read tidak boleh diperluas; tidak ada cashbook writer tanpa kontrak sumber-ke-ledger dan matriks otorisasi; tidak ada konfigurasi produksi sebelum provider hosting/storage/scanner dipilih.


## Update — 23 Desember 2026: delivery wave #7 dan baseline terbaru

- Baseline `main` setelah merge PR #309: `ab7652d0d3cbf39bf6774d3198b93268c5037f7c`. Ringkasan status di bagian awal dan catatan wave sebelumnya adalah snapshot historis; baseline dan status terbaru pada bagian ini yang menjadi acuan.
- PR #305 — rekonsiliasi dokumentasi progres — merged. Pre-merge CI run `51366264728` lulus 3/3; post-merge run `51367861796` lulus 3/3, termasuk Browser E2E real API/PostgreSQL.
- PR #306 — audit rekonsiliasi trigger database — merged. Pre-merge CI run `51366456462` lulus 3/3; post-merge run `51367926128` lulus 3/3.
- PR #307 — inventaris period-writer dan batas cashbook — merged. Pre-merge CI run `51366583146` lulus 3/3; post-merge run `51367975760` lulus 3/3.
- PR #308 ditutup tanpa merge karena konflik basis setelah perubahan PR #307; substansinya diganti dengan PR #309 pada basis `main` terbaru. Tidak ada perubahan produk yang hilang.
- PR #309 — rekonsiliasi implementasi Delegation service/lifecycle — merged pada `ab7652d0d3cbf39bf6774d3198b93268c5037f7c`. CI run `51368123760` lulus 3/3 pada head tepat `ead4d9e082a83a69cc3c4b729ed5a1ed71c3548c`. Dokumentasi kini membedakan service dan handler factory internal dari route/UI/permission produksi yang tetap nonaktif; migrasi `00043` dan `00044` dicatat sesuai invariant creation-event dan canonical revision snapshot.
- Enam puluh pencarian terarah tambahan dilakukan lintas Operations, Finance, Evidence, Secretariat, Delegation, authorization, database, dan security. Ini adalah 60 probe pencarian terarah, bukan klaim 60 audit end-to-end atau 60 defect. Temuan actionable pada wave ini adalah rekonsiliasi dokumentasi Delegation yang dituntaskan melalui PR #309.
- Status gate yang belum boleh dilompati: penutupan periode belum diimplementasikan; trusted persisted Pembina provenance yang terikat periode belum terbukti; route/UI/permission Delegation tetap nonaktif sampai trust-boundary DB produksi diverifikasi; cashbook posting tetap default-deny sampai kontrak source-to-ledger dan matriks otorisasi disetujui; infrastruktur produksi tetap menunggu pemilihan provider dan bukti operasional.
- Tidak ada permission organisasi, role grant, route produksi, konfigurasi hosting/storage/scanner, atau perubahan kebijakan periode yang ditambahkan oleh PR #305–#309. Jangan menganggap merge dokumentasi sebagai penyelesaian gate implementasi.
- Paralelisasi tetap diperbesar pada audit dan validasi independen. Jumlah PR tidak dipaksakan sebagai kuota; setiap PR harus berupa perubahan nyata yang terpisah, dengan seluruh CI wajib selesai sukses pada SHA final sebelum merge.


## Update — 23 Desember 2026: delivery wave #8 dan verifikasi pasca-merge

- PR #310 — rekonsiliasi delivery wave #7 dan koreksi status PR #304 yang telah superseded — merged; `main` terverifikasi pada `087a610f7d5ff739bde7b0ba756462596009c22b`.
- Post-merge CI run `51371053828` selesai sukses 3/3: Browser E2E dengan Go API dan PostgreSQL, Go API/database checks, dan Web checks. Browser E2E telah menjalankan test pada backend/database nyata; seluruh job terminal sukses.
- Audit lanjutan menemukan ringkasan aktif dan tabel milestone di bagian awal dokumen masih menunjuk baseline `2bc21f39...` serta status M2.4/M2.5 yang sudah tertinggal. Pembaruan ini menyelaraskan ringkasan aktif dan tabel milestone dengan implementasi serta gate terbaru; snapshot historis di bagian bawah tetap dipertahankan sebagai catatan kronologis.
- Tidak ada perubahan kode produk, permission, role grant, route, keputusan kebijakan, atau konfigurasi produksi pada rekonsiliasi dokumentasi ini. Cashbook posting, trusted Pembina provenance/period closure, dan operational production gates tetap tidak boleh dilewati.


## Update — 23 Desember 2026: delivery wave #9 dan verifikasi pasca-merge

- PR #311 — rekonsiliasi ringkasan progres aktif setelah PR #310 — merged. Pre-merge CI pada head `4e00599157cb49a9dd1ca9f8fba97f6cb5fe2e0c` lulus 3/3.
- PR #312 — rekonsiliasi audit period-first locking role assignment — merged pada `df0d17e3a1809aad49f126e327b8dbab4d884bdd`. Pre-merge CI pada head `ae8177485e19ad0094099cfcefb5af4a13ce5a45` lulus 3/3.
- Post-merge CI run `51373621658` pada commit hasil merge PR #311 selesai sukses 3/3. Post-merge CI run `51373689058` pada `main` setelah PR #312 juga selesai sukses 3/3. Keduanya mencakup Web checks, Go API/database checks, dan Browser E2E dengan Go API serta PostgreSQL nyata.
- `main` terakhir terverifikasi: `df0d17e3a1809aad49f126e327b8dbab4d884bdd`. Tidak ada PR terbuka yang terdeteksi pada pemeriksaan setelah merge.
- PR #312 menyelaraskan inventaris period-closure dengan implementasi saat ini: role assignment create/revoke memakai authoritative period-first lock, parent-before-child lock order, dan integration coverage untuk archived-period rejection serta close-vs-writer serialization. Ini adalah rekonsiliasi terbatas, bukan bukti bahwa lifecycle penutupan periode sudah tersedia atau audit semua writer/production DB privilege telah selesai.
- Gate tetap terbuka: trusted persisted Pembina provenance yang terikat periode; desain/implementasi lifecycle penutupan periode setelah otorisasi terbukti; audit writer lintas repository dan privilege DB produksi; kontrak serta matriks otorisasi atomic fund-request-to-cashbook posting; serta pemilihan provider dan kesiapan operasional produksi. M2.5–M2.6 tetap discovery-only.
- Tidak ada perubahan runtime, schema, permission, role grant, route/UI, keputusan kebijakan, atau konfigurasi produksi pada PR #311–#312. Tidak ada branch yang dihapus.


## Update — 23 Desember 2026: delivery wave #10

- PR #313 refreshed this progress baseline and merged at `a526b6bf49be2130863cd88ffcae5b356496c1dc`; PR #314 refreshed the 600-item backlog baseline and merged at `d4fc65b536aee03456b995751d2d8e6d5899a32d`.
- PR #315 verified seven backlog units from current source and PostgreSQL tests; merged at `8482aff88cc76da809021e7e7ba53ecd784171bf`. Its pre-merge CI and post-merge run `51376724381` passed 3/3.
- PR #316 documented two additional evidence units (OWB-202, OWB-206); merged at `07d659896985f3e7b6c95c5903df5e441ec5eec5`. Pre-merge CI and post-merge run `51378011616` passed 3/3.
- PR #317 added positive valid JPEG/PNG byte-inspection tests; merged at `6266f1077a9607e1242258b977e05cbbbd82aa06`. Pre-merge CI and post-merge run `51378149474` passed 3/3.
- PR #318 added fail-closed ClamAV unavailable-socket and timeout tests; merged at `21a0639a87c64dd84ad75a4909eb9cad4ddd7849`. Pre-merge CI run `51377369045` passed 3/3. Post-merge CI run `51378383553` (#318) also completed successfully 3/3.
- Across PR #315–#316 and this backlog update, eleven work items are explicitly marked PASS with source/test links. This does not complete the full 600-item verification plan.
- No runtime, schema, permission, role grant, route/UI, or production-provider configuration was changed in PR #313–#316 or this documentation reconciliation. The ClamAV tests do not deploy or provision a production scanner.


## Update — 24 Desember 2026: delivery wave #12 dan rekonsiliasi terkini

- **Baseline terverifikasi:** `main` = `bfc2d6197b17de1ce75ff3fe4431d16f93c7d301` setelah PR #358.
- **Pekerjaan otorisasi yang telah merged dan lulus tiga CI job pada exact head:** PR #349–#353, #355–#356, dan #358. Cakupan mencakup konkurensi create/revoke, default-deny anggota biasa, batas waktu assignment, UTF-8 byte boundary, regrant dengan histori, invalid time-window, dan penolakan bentuk scope yang tidak didukung. Browser E2E memakai Go API dan PostgreSQL nyata.
- **Pekerjaan gelombang sebelumnya:** PR #331–#344 dan #346–#348 meliputi scope denial, audit atomicity, filter/list/pagination, audit provenance, denial behavior, scope isolation, dan perbaikan division-to-period scope.
- **PR yang digantikan:** #354 dibawa ke #358; perubahan bukti OWB-058/063 dari #357 dibawa ke PR pengganti. Tidak ada perubahan yang sengaja dibuang.
- **Backlog:** sebelum pembaruan bukti OWB-058/063, 27/600 PASS (4,5%) dan 573 UNVERIFIED. Angka ini adalah unit verifikasi, bukan jumlah bug atau persentase penyelesaian produk.
- **Milestone:** M0–M1.7 dan M2.1–M2.3 tercatat selesai dengan binary storage M2.3 masih ditunda. M2.4 memiliki fondasi Finance/evidence tetapi belum production-ready; private object storage, worker ClamAV/freshclam terisolasi, privilege DB produksi, backup/restore, retention/legal hold/destruction, dan smoke test masih terbuka. Cashbook posting belum diimplementasikan; disbursement tidak otomatis membuat ledger row.
- **Penutupan periode:** endpoint/UI belum tersedia. Trusted persisted Pembina provenance yang terikat periode dan kontrak otorisasi final tetap prasyarat. Periode tertutup final dan tidak dapat dibuka kembali.
- **M2.5–M2.6:** masih discovery/inventory; shared calendar, activity feed, notifications, global search, cross-period aggregation, atau permission divisi baru belum disetujui. M3–M5 tetap pekerjaan mendatang.
- **Keamanan dan produksi:** CI sukses dan integration tests bukan sertifikasi keamanan atau bukti siap produksi. Provider hosting belum dipilih; tidak ada asumsi konfigurasi deployment, R2 credentials/bucket/CORS, worker produksi, atau DB grants produksi.
- **Arah produk:** OWEB tetap platform informasi dan manajemen organisasi OSIS SMK Citra Negara Depok. Help/tutorial dan AI assistant di masa depan harus mengikuti autentikasi dan izin server-side; tindakan berdampak wajib konfirmasi manusia. Dokumen requirements/design/QA/training yang hilang harus dipulihkan atau ditulis dari keputusan yang disetujui, bukan mengarang requirement.


## Update — 24 Desember 2026: delivery wave #13

- **Baseline `main` terverifikasi:** `d16f2222c10d8bef862f16b66c0701a16bc92647` setelah PR #361 dan #362 merged.
- **PR #361 merged:** OWB-058 dan OWB-063 sekarang memiliki bukti terverifikasi dan ditandai PASS. Hitungan backlog saat ini **29/600 PASS (4,83%)** dan **571/600 UNVERIFIED**. Ini adalah cakupan verifikasi, bukan persentase penyelesaian produk atau jumlah bug.
- **PR #362 merged:** rekonsiliasi progres wave #12 masuk ke dokumen proyek. Pembaruan ini menjadi snapshot yang lebih baru untuk baseline sesudah #361–#362.
- **PR #363 masih dalam validasi:** menambahkan PostgreSQL integration test bahwa kegagalan penulisan audit wajib membatalkan create/amend/revoke delegation, tanpa meninggalkan perubahan pada effective state, permission set, event history, atau audit record. Jangan hitung sebagai selesai sebelum ketiga CI job sukses dan PR merged.
- **Delegation management tetap disabled:** service lifecycle dan handler factory sudah ada, tetapi route/UI/permission grant tidak diaktifkan. Runtime database identity, ownership, inherited grants, direct-DML denial, dan authenticated actor trust boundary pada database produksi belum dapat diverifikasi karena target hosting/database produksi belum dipilih. Ini release gate, bukan pekerjaan yang boleh dilewati.
- **Historical read compatibility masih merupakan gap nyata:** beberapa endpoint member/appointment/membership-change masih membatasi query ke periode dan membership aktif. Kontrak historis mengharuskan permintaan menyebut satu `period_id` eksplisit, memakai permission yang sudah ada, mengikat member ke membership periode tersebut, mempertahankan privasi submitter, dan tetap read-only. Jangan melonggarkan directory aktif atau mutation gates untuk mengatasi gap ini.
- **Status produksi tidak berubah:** M2.4 belum production-ready; private object storage, ClamAV/freshclam worker dan operasi, effective DB privilege review, backup/restore, retention/legal-hold/destruction, serta production smoke tests tetap terbuka. Cashbook posting belum tersedia dan tidak boleh disimpulkan dari disbursement fund request.
- **Kebijakan yang tetap dijaga:** periode tertutup final/tidak dapat dibuka kembali; tidak ada pencabutan delegation biasa setelah periode tutup; Pembina harus memiliki trusted persisted provenance yang terikat periode sebelum otorisasi terkait dapat diaktifkan. Hosting/provider belum dipilih, sehingga tidak ada konfigurasi provider-specific atau kredensial produksi yang dibuat.


## Correction — 24 Desember 2026: hasil final wave #13

- **PR #363 MERGED** pada commit `01bfe113b2575be85b706c5d57495ed2b54d48d8`. Ketiga required checks lulus pada head `8f07d73f7ae8975e23e2aa19e30dabbb7951153b`: Web checks, Go API/database, dan Browser E2E dengan Go API + PostgreSQL. Pengujian membuktikan kegagalan audit wajib membatalkan create/amend/revoke delegation.
- **PR #364 MERGED** pada commit `5efa1a77affc4534dc339d275a7302a526cb7fcf`. Inilah baseline `main` terbaru yang terverifikasi.
- **Koreksi snapshot backlog:** 29/600 PASS (4,83%); 571/600 UNVERIFIED. Angka ini hanya unit verifikasi yang telah memiliki bukti di main.
- **Temuan otorisasi historis yang perlu dijaga:** middleware `RequirePermission` tidak menolak archived period secara global. Namun `authz.Service.evaluate` secara khusus mensyaratkan authority period berstatus active dan appointment aktif untuk role `ketua_osis`/`wakil_ketua_osis`. Karena itu, route historis yang memakai `member.read` pada periode lama belum boleh dianggap dapat diakses oleh pimpinan tersebut. Perlu keputusan/kontrak otorisasi eksplisit dan integration tests per role sebelum membuka route period-addressed; jangan menghapus predicate active atau menambah grant secara implisit. Pembina tetap belum memiliki trusted period-bound provenance.
- **Status implementasi historis:** belum ada route archive baru. Current directory, active member detail, dan mutation guards tetap tidak berubah. Appointment dan membership-change history tetap current-period-only sampai exact authorization semantics, data ownership, dan tests selesai.

## Update — 24 Desember 2026: delivery wave #14 — verifikasi repository sampai PR #394

- **Dokumen progres aktif:** docs/PROJECT_PROGRESS.md. docs/README.md menunjuk file ini sebagai referensi status implementasi merged, bukti CI, dan gate yang masih terbuka. Tidak ditemukan file root progress.md; agar tidak membuat dua sumber kebenaran, pembaruan dilakukan pada dokumen kanonis ini.
- **Baseline main terverifikasi langsung dari GitHub:** 6119881fd70f9976745960372665dc5b0f446df1. Commit terbaru: perf(member): make duplicate JSON key checks linear (#394), 23 Desember 2026 20:41:59 UTC.
- **PR #394 MERGED** — optimasi deteksi duplicate JSON key Membership menjadi linear, termasuk test Unicode JSON key folding.
- **PR #393 MERGED** — menolak duplicate JSON keys pada mutation Membership.
- **PR #391 MERGED** — optimasi deteksi duplicate JSON key Authentication.
- **PR #390 MERGED** — optimasi deteksi duplicate JSON key Authorization.
- **PR #389 MERGED** — menolak duplicate JSON keys pada Evidence.
- **PR #386 MERGED** — trusted-origin enforcement pada Membership mutations.
- **PR #385 MERGED** — menolak duplicate JSON keys pada authentication requests.
- **PR #384 MERGED** — test filter effective-date untuk division placement.
- **PR #383 MERGED** — test batas tanggal membership pada Role Assignment.
- **PR #382 MERGED** — menolak duplicate JSON keys pada Role Assignment requests.
- **PR #381 MERGED** — rekonsiliasi dokumentasi period lock Member dan Secretariat.
- **PR #380 MERGED** — test batas tanggal effective membership.
- **PR #376–#379 MERGED** — penyesuaian eligibility member picker Operations, real-API E2E untuk picker, penolakan trailing JSON values, dan test in-flight evidence scan yang ditolak setelah period close.
- **PR #387 masih OPEN** — shared Operations JSON request-body validator untuk duplicate object keys pada seluruh nesting, termasuk case-insensitive dan Unicode simple-fold equivalents; meliputi Operations, Secretariat, dan Finance JSON routes. PR mempunyai 32 commits dan 16 changed files.
- **CI PR #387:** workflow run 51433590923 pada head 1c95012d705fb21ca68e0c129fe4a5a44f81f281 selesai sukses 3/3: Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL nyata. Namun PR masih terbuka dan base SHA-nya 13f96a067f1ec97b5c7ba3c6c950f23486110e21, lebih lama dari main saat ini. Sebelum merge, update/rebase ke main terbaru, jalankan ulang seluruh required checks pada exact final head, lalu verifikasi SHA dan hasil CI sekali lagi. Jangan merge hanya berdasarkan run lama.
- **PR tertutup tanpa merge yang teridentifikasi pada rangkaian ini:** #388 dan #392. Jangan hitung sebagai implementasi yang masuk ke main; substansi/perbaikannya harus dinilai dari PR pengganti atau perubahan yang benar-benar merged.
- **Catatan cakupan:** daftar PR di atas adalah rangkaian yang terverifikasi dari snapshot GitHub saat pembaruan ini, bukan klaim bahwa setiap PR #365–#394 telah dirinci satu per satu di sini. Baseline main di atas adalah sumber status merged yang otoritatif.
- **Gate proyek yang tetap terbuka dan tidak berubah:** lifecycle penutupan periode belum boleh diaktifkan sebelum trusted persisted Pembina provenance yang terikat periode dan kontrak otorisasi final terbukti; periode tertutup final/tidak dapat dibuka kembali; cashbook posting atomik tetap belum tersedia dan disbursement tidak membuat ledger row; Finance disbursement tetap default-deny; M2.5–M2.6 masih discovery/inventory; production storage privat, isolated ClamAV/freshclam worker, effective production DB privilege review, backup/restore, retention/legal-hold/destruction, operational smoke tests, dan pemilihan provider hosting tetap menjadi release gates. Tidak ada provider, R2 credential/bucket/CORS, production worker, atau production DB grant yang boleh diasumsikan.
- **Disiplin progres ke depan:** setiap perubahan implementasi, PR/commit, status merge, CI/test, keputusan, blocker, atau perubahan milestone wajib direkonsiliasi ke dokumen ini berdasarkan repository dan bukti terbaru. Jangan memperbarui status menjadi selesai tanpa verifikasi exact commit/head dan hasil pemeriksaan yang relevan.


## Correction — 24 Desember 2026: PR #387 merged dan target delivery 60 PR

- PR #387 **MERGED** pada commit `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9` (squash). Head yang diverifikasi sebelum merge: `1c95012d705fb21ca68e0c129fe4a5a44f81f281`.
- CI PR #387 run `51433590923` lulus 3/3 pada exact head: Go API/database, Web checks, dan Browser E2E dengan Go API + PostgreSQL nyata. Merge dilakukan dengan expected head SHA yang sama.
- CI post-merge pada main commit `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9`, run `51441285228`, masih berjalan saat catatan ini ditulis; status akhir wajib diperiksa sebelum menyatakan post-merge green.
- PR dokumentasi scale-up pertama (#395) dibuat dari baseline sebelum merge #387 dan menjadi diverged setelah merge. Penggantinya dibuat ulang dari main terbaru; jangan merge PR #395 yang stale.
- Sasaran sampai 60 PR aktif hanya berlaku bagi pekerjaan independen yang punya outcome/test/evidence jelas. Skala bertahap 20 → 30 → 40 → 60 bergantung pada kapasitas CI, review, konflik, dan post-merge health. Tidak boleh membuat PR kosong/artifisial.
- Dua kerusakan format Markdown di dokumen progres diperbaiki pada PR pengganti dokumentasi. Tidak ada perubahan runtime, schema, permission, role grant, business rule, atau konfigurasi produksi.
- Gate yang tetap berlaku: trusted persisted Pembina provenance yang terikat periode sebelum lifecycle penutupan diaktifkan; periode tertutup final/tidak dapat dibuka kembali; cashbook posting atomik belum tersedia; Finance disbursement tetap default-deny; M2.5–M2.6 tetap discovery/inventory; provider/hosting dan seluruh konfigurasi produksi yang bergantung padanya belum boleh diasumsikan.


## Update — 24 Desember 2026: PR dokumentasi scale-up #396

- PR #395 ditutup tanpa merge karena branch-nya tertinggal/diverged setelah PR #387 masuk ke main. Tidak ada perubahan produk yang hilang; seluruh pembaruan dokumentasi dibawa ulang dari baseline main terbaru ke PR #396.
- PR #396 dibuat dari main `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9`, head awal `029a60fcb4a7ee0fd334926d877fea42d9651be8`; mencakup perbaikan Markdown dan rencana concurrency bertahap sampai 60 PR. PR #396 masih menunggu CI.
- CI post-merge PR #387 pada main commit `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9`, run `51441285228`, masih berjalan saat update ini. Jangan klaim post-merge sukses sebelum ketiga job selesai.
- PR #396 adalah perubahan dokumentasi saja; tidak menutup gate teknis M2.4/Finance/period lifecycle dan tidak mengubah izin atau konfigurasi produksi.


## Update — 24 Desember 2026: wave 15, 60-file test-surface inventory

- Menyelesaikan source inventory paralel terhadap **60 file test Go**: 20 Authentication/Authorization, 15 Evidence Upload/Scanner/Object Storage, 10 Membership, dan 15 Operations/Finance. Daftar path serta batas temuan ada di `docs/07-implementation/wave-15-backend-test-surface-inventory.md`.
- Ini adalah 60 review surfaces/file inventory, bukan klaim 60 PR, 60 test executions, atau 60 fitur selesai. Kehadiran test function tidak otomatis berarti semua skenario telah diuji. Status test ditentukan oleh CI exact SHA.
- CI post-merge PR #387 pada commit `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9`, run `51441285228`, **SUCCESS 3/3**: Go API/database, Web, Browser E2E real Go API + PostgreSQL.
- PR #396 head `6157ac1608640d2c1c7f9e5a0cee60310872b3ad`: Go API/database **SUCCESS**, Web **SUCCESS**, Browser E2E masih **IN_PROGRESS** pada pemeriksaan terakhir. Jangan merge sebelum E2E terminal sukses dan exact head diverifikasi ulang.
- CI PR #396 run `51441469922` saat update: `in_progress` (conclusion: `pending`), head `6157ac1608640d2c1c7f9e5a0cee60310872b3ad`.
- Source review mengonfirmasi `finance_cashbook.go` hanya menyediakan read/history; fund-request disbursement handler belum membuat cashbook ledger row. Catalog integration test memverifikasi permission Finance Core baru tidak memiliki direct grants untuk semua seeded roles, dan Operations default-deny E2E menguji disbursement route untuk ordinary account. Tidak ada role grant atau perubahan runtime dilakukan.
- Source-to-ledger atomic posting, ledger/audit atomicity, idempotency, budget realization/reconciliation, serta approved role/action matrix tetap pekerjaan implementasi yang belum selesai. Jangan membuka production disbursement sebagai jalan pintas.
- Perluasan ke 60 active PR tetap bertahap dan kondisional pada kapasitas CI/reviewer/conflict/post-merge. Jalankan discovery/test-design/evidence reconciliation paralel; buka PR implementasi hanya untuk perubahan independen dengan outcome dan test yang nyata.


## CI reconciliation — PR #396 (24 Desember 2026)

- CI run `51441469922` completed **SUCCESS 3/3** on the prior exact head `6157ac1608640d2c1c7f9e5a0cee60310872b3ad` (Go API/database, Web, Browser E2E).
- PR #396 was then expanded with the 60-file source inventory and progress reconciliation. Those changes created a new head; the prior green run is not transferable. The latest PR head must pass its own full CI before merge. PR remains open until that exact-head validation is complete.


## Documentation reconciliation — delivery-plan baseline (24 Desember 2026)

- Baseline header in `docs/07-implementation/parallel-delivery-wave-plan.md` was stale (`e158b01e...`) and is corrected to current main `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9` after PR #387 merge.
- The 60-file source inventory and conditional 60-active-PR target are documentation/review throughput work only; no claim of 60 implementation PRs opened or merged is made.
- Any edit to PR #396 changes its head and invalidates prior green checks. Merge only after all three CI jobs pass on the final exact head.


## Correction — 24 Desember 2026: PR #396 merged dan CI final 3/3

- PR #396 **MERGED** dengan squash pada commit `7f97fca484e6638f75d4cae98a53d8535d309fe3`. Final head yang diverifikasi sebelum merge: `316f56533bf3627c02cd4690a4631db1be684aa3`; base: `98252eea759fd2fd6ed8e08a5ffaacffb1a103a9`.
- Required CI run `51442572185` pada exact final head selesai **SUCCESS 3/3**: Go API/database, Browser E2E dengan Go API + PostgreSQL nyata, dan Web checks. Merge menggunakan expected head SHA yang sama.
- PR #396 memperbarui dokumen delivery plan, inventaris source 60 file test Go, dan rekonsiliasi progres. Perubahan ini dokumentasi saja; bukan 60 PR implementasi dan bukan klaim 60 test execution.
- Baseline main setelah merge PR #396: `7f97fca484e6638f75d4cae98a53d8535d309fe3`. Post-merge CI pada commit ini harus tetap diverifikasi sebelum menyatakan kondisi main sepenuhnya hijau.
- Gate teknis tetap terbuka: Finance source-to-ledger atomic posting, audit coupling/idempotency dan reconciliation; approved role/action matrix; trusted persisted Pembina provenance sebelum period-close lifecycle diaktifkan; M2.5–M2.6 discovery/inventory; serta production storage/scanner/DB privilege/backup/retention/operational readiness dan provider hosting. Tidak ada grant Finance, production config, atau asumsi provider baru yang dibuat.
- Skala 60 PR tetap target throughput bersyarat. PR baru hanya dibuat untuk pekerjaan independen yang punya implementasi, hasil yang dapat diverifikasi, dan test yang sesuai; jangan membuat PR artifisial atau menganggap inventory 60 file sebagai 60 PR.


## Documentation follow-through — 24 Desember 2026

- Setelah PR #396 merged, dokumen delivery plan diperbarui untuk merekonsiliasi baseline/target concurrency (commit `e15054d5b909554021783bf6bbf17c6274f68587`). Inventaris wave 15 juga diperbarui: exact head PR #396 dan CI final 3/3 dicatat (commit `3252d35f01fb1279a42dca733d51f91ccf70d3c0`).
- `main` terakhir diverifikasi pada `3252d35f01fb1279a42dca733d51f91ccf70d3c0`. Push CI untuk commit `7f97fca...`, `11c12f0...`, `e15054d...`, dan `3252d35...` sedang antre/berjalan saat pemeriksaan; PR #396 pre-merge exact-head CI tetap SUCCESS 3/3. Jangan menyamakan pre-merge CI dengan post-merge CI.
- Tidak ada PR terbuka atau issue terbuka yang ditemukan pada repository saat rekonsiliasi ini. Kandidat berikutnya harus berasal dari audit source/backlog 600 item, dipisah menurut ownership file/dependency, bukan dibuat untuk mengejar angka.


## CI reconciliation — post-merge documentation follow-through (24 Desember 2026)

- Baseline sebelum pencatatan ini: `main` = `b601250a75fe6fbe89479146bb189c6e1df68f22`.
- Lima push workflow run pasca-merge/dokumentasi yang sebelumnya masih menunggu Browser E2E kini seluruhnya **SUCCESS 3/3**: `51443430674`, `51443480259`, `51443550699`, `51443567649`, dan `51443610876`.
- Pada kelima run, Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL nyata masing-masing selesai dengan conclusion `success`. Tidak ada kegagalan pada kelima run ini.
- Catatan ini hanya merekonsiliasi bukti CI; tidak mengubah status implementasi, permission, role grants, milestone, atau release gates. Finance source-to-ledger atomic posting dan kebijakan akun/rekonsiliasi tetap belum selesai; Finance disbursement tetap default-deny.
- Commit pencatatan progres ini memicu CI push baru. Status CI untuk commit pencatatan harus diverifikasi terpisah; hasil kelima run di atas tidak otomatis menjadi bukti CI bagi commit baru.


## Update — 24 Desember 2026: regression hardening untuk riwayat membership efektif

- Branch implementasi: `fix/member-active-membership-history-scope`, dibuat dari baseline `eea8feb303a7ea9c35fd6ccf639ff43cdf1fac7b`.
- Audit source menemukan resolver `memberPeriodScope` dan dua query riwayat masih mengandalkan `membership.status='active'` tanpa memeriksa `starts_on/ends_on`. Ini berbeda dari direktori aktif yang sudah membatasi tanggal efektif dan berpotensi membuka endpoint riwayat untuk membership yang tanggal akhirnya lewat.
- Perbaikan membatasi scope resolver serta query appointment-history dan membership-change-history pada membership yang efektif hari ini. Regression integration test menyiapkan request privat pada membership kedaluwarsa dan memastikan kedua endpoint menolak akses serta tidak mengembalikan identitas/alasan request.
- Perubahan ini tidak mengaktifkan historical archive access, tidak mengubah permission/grants, dan tidak mengubah aturan penutupan periode. Validasi CI exact-head masih menunggu setelah PR dibuat.


## CI correction — PR #397 (24 Desember 2026)

- Exact-head PR CI run `51444932168` gagal pada Go API/database dan Browser E2E; Web checks lulus. Log menunjukkan akar masalah yang sama: query SQL di `memberPeriodScope` ditulis sebagai interpreted Go string yang terpotong newline, sehingga package `internal/member` gagal dikompilasi (`newline in string`). Browser E2E ikut gagal karena API tidak dapat dibangun/start.
- Ini kegagalan implementasi nyata, bukan flaky test. Perbaikan: ubah query multi-line menjadi raw string literal Go (backtick), tanpa mengubah predicate tanggal efektif atau kebijakan akses.
- Regression integration test belum sempat dieksekusi sampai selesai pada run gagal tersebut. Wajib menunggu ulang ketiga CI job pada exact head baru sebelum merge.


## CI correction — PR #397 follow-up (24 Desember 2026)

- Setelah koreksi literal SQL, run exact-head `51445570683` dan `51445662042` menunjukkan Go API/database masih gagal pada tiga regresi kontrak: endpoint division-placement dan dua pengajuan mutasi untuk membership future/expired mengembalikan 403, sedangkan kontrak yang sudah diuji sebelumnya mengharuskan 404. Web checks lulus; Browser E2E tertahan karena API gagal start.
- Akar masalah: predicate tanggal efektif ditempatkan pada resolver bersama `memberPeriodScope`, sehingga cakupannya melampaui dua endpoint riwayat yang menjadi tujuan hardening.
- Koreksi lanjutan: kembalikan `memberPeriodScope` ke perilaku semula dan gunakan resolver `memberHistoryPeriodScope` khusus untuk appointment-history serta membership-change-history. Predicate tanggal efektif tetap diterapkan langsung pada kedua query riwayat sebagai defense in depth.
- Tujuan koreksi ini mempertahankan kontrak 404 untuk detail/penempatan/mutasi sambil tetap menolak akses riwayat membership yang belum efektif atau sudah kedaluwarsa. CI exact-head setelah koreksi ini wajib lulus seluruh tiga job sebelum merge.


## Regression coverage added — private evidence download authorization (24 Desember 2026)

- PR #401 menambahkan PostgreSQL-backed HTTP integration test untuk route download bukti keuangan: permission `finance.fund_request.read` diberikan hanya pada periode fixture, scope diturunkan dari fund request persisted, versi `clean` menghasilkan signed GET URL berdurasi pendek, response memakai `no-store`/security headers, dan issuance dicatat sebagai audit actor user.
- Test juga membuktikan versi yang tidak ditemukan/tidak clean tidak menghasilkan URL dan pencabutan assignment membuat request berikutnya ditolak oleh authorization middleware (fresh authorization), tanpa menambah audit issuance sukses.
- Test menggunakan presigner dengan credential fixture, bukan koneksi ke bucket produksi. Private bucket policy, R2 provisioning, object-existence/reconciliation di deployment, proxy/log redaction, dan production credentials tetap gate operasional; tidak ada provider atau konfigurasi produksi baru yang diasumsikan.
- OWB-208 tetap **UNVERIFIED** sampai CI exact-head lulus dan cakupan object reconciliation/production private bucket dibuktikan terpisah.


## PR #401 merged — private evidence download regression tests (24 Desember 2026)

- PR #401 (`test(evidence): verify private download authorization and audit`) merged by squash as commit `8bc8249933e99a2248f1affdb80ede213f99fbd4` from exact head `4c9b0d7d306ec6cef88f15902e71d9bc6fded0d7`.
- Exact-head CI run `51448294693` completed SUCCESS 3/3: Web checks, Go API/database checks, and Browser E2E with real Go API + PostgreSQL.
- The integration test verifies a clean evidence version can issue a private signed GET URL only after period-scoped read authorization; it checks security response headers, metadata exposure, immutable issuance audit, pending-version denial, and fresh authorization after assignment revocation.
- The test uses fixture credentials and does not prove production bucket privacy, object existence/reconciliation, R2 provisioning, CORS, or production credential safety. Those remain separate operational gates; no provider-specific deployment configuration was introduced.


## Post-merge CI — PR #401 main verification (24 Desember 2026)

- Push workflow run `51449284550` pada main setelah merge PR #401 dan pembaruan progress selesai **SUCCESS 3/3**: Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL.
- Run `51449207079` pada merge commit #401 juga **SUCCESS 3/3**. Keduanya memverifikasi code path setelah integrasi; run `51449284550` adalah validasi main setelah catatan progress merge ditambahkan.


## Backlog evidence reconciliation — public identifier period locking (24 Desember 2026)

- OWB-113 diverifikasi **PASS** berdasarkan migration `00050_member_public_identifiers.sql`: trigger `organization.allocate_period_person_number()` mengambil `organization.periods FOR UPDATE` berdasarkan `NEW.period_id` sebelum counter dialokasikan, menolak periode hilang/archived, dan mengunci parent period sebagai serialisasi terhadap archival.
- Bukti PostgreSQL berada di `apps/api/internal/database/public_organization_identifiers_integration_test.go`: pembuatan membership, alokasi nomor paralel yang menghasilkan nomor unik berurutan, penolakan penghapusan history, dan nomor berikutnya tidak menggunakan ulang nomor yang pernah dialokasikan.
- OWB-114 tetap **UNVERIFIED** sampai test positif active-period yang baru ditambahkan lulus CI exact-head; fixture migration 00050 yang ada membuktikan draft-period acceptance dan archived-period rejection.
- OWB-115 tetap **UNVERIFIED** karena bukti database tidak menetapkan pemisahan aktor requester, decision-maker, dan executor pada jalur aplikasi.

## Regression coverage added — active-period public identifiers (24 Desember 2026)

- Menambahkan PostgreSQL integration test yang menggunakan periode aktif yang sudah ada (atau membuat satu hanya jika database test belum memilikinya) untuk membuktikan pembuatan membership, alokasi nomor periode, dan appointment tetap diterima.
- Test memakai transaksi dan rollback sehingga tidak mengubah periode aktif yang sudah ada. Status backlog OWB-114 tidak dinaikkan sebelum exact-head CI membuktikan test ini lulus.

## Merge dan validasi — PR #397 (24 Desember 2026)

- PR #397 `fix(member): enforce effective membership dates on history reads` merged setelah exact-head `dfd297df0d529cdaafef1463f309d1bfcdde53d5` diverifikasi.
- CI run `51446184670` pada exact head tersebut **SUCCESS 3/3**: Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL.
- Merge commit: `4249abfbc54fe5d7db69241aed2f8d519a6b329b`. Perubahan membatasi effective-date checks khusus pada dua endpoint history aktif; resolver bersama untuk detail, division placement, dan mutasi tetap mempertahankan kontrak sebelumnya.
- Jalur arsip eksplisit per periode tetap pekerjaan terpisah sesuai `period-scoped-historical-read-contract.md`; merge ini tidak mengklaim mengimplementasikan archive reader.


## CI correction — PR #400 active-period identifier test (24 Desember 2026)

- Exact-head run `51447300568` gagal pada Go API/database karena karakter backslash literal sebelum delimiter raw SQL Go di test baru (`illegal character U+005C`); Web checks lulus dan Browser E2E masih berjalan saat kegagalan ditemukan.
- Akar masalah berada pada penulisan test, bukan migration atau runtime code. Delimiter SQL sudah dinormalisasi menjadi raw-string backtick Go yang valid; seluruh predicate/test intent tetap sama.
- CI harus dijalankan ulang pada exact head yang telah dikoreksi. Jangan merge berdasarkan run gagal atau hasil job lain yang masih berjalan.


## Post-merge CI — PR #397 main verification (24 Desember 2026)

- Push workflow run `51447134264` pada merge commit `4249abfbc54fe5d7db69241aed2f8d519a6b329b` selesai **SUCCESS 3/3**: Browser E2E dengan Go API + PostgreSQL, Web checks, dan Go API/database checks.
- Ini memverifikasi kondisi main setelah merge PR #397; bukti tersebut terpisah dari exact-head PR CI run `51446184670`.


- Pemeriksaan schema tambahan: kode periode dan kode posisi test fixture dipendekkan agar selalu berada di bawah batas kolom `VARCHAR(32)`, termasuk jalur fallback ketika database test belum memiliki periode aktif. Ini hanya fixture test dan tidak mengubah format identifier produksi.


## PR #400 merged — public identifier active-period coverage (24 Desember 2026)

- PR #400 `test(db): verify public identifier period write boundaries` merged as `6fb6ebae97de72680c620057f84662aefccec02d` from exact head `bf33e913963dcb56f40677fab515e07cfa059b51`.
- Exact-head CI run `51450349560` completed **SUCCESS 3/3**: Web checks, Go API/database checks, and Browser E2E with real Go API + PostgreSQL.
- OWB-114 is now **PASS**: active-period membership, period-person number allocation, and appointment writes are covered by the new PostgreSQL test; draft and archived boundaries are covered by the existing migration/integration suite. OWB-115 remains UNVERIFIED because actor separation for role-code configuration is a distinct application authorization question.


## Delegation negative-path regression coverage (24 Desember 2026)

- Added PostgreSQL-backed evaluator coverage for anonymous subjects, grantors attempting to consume delegate-only grants, ordinary accounts without assignments, and malformed/cross-shaped scope objects.
- The test asserts explicit default-deny reason codes for each case. It does not create a delegation-management endpoint, grant roles/permissions, or change delegation policy.
- OWB-066 and OWB-067 are marked PASS only for the tested evaluator paths; remaining delegation lifecycle, race, and production administration gaps retain their existing status.
- Validation is pending exact-head CI for PR #402; do not treat the test addition as proof until Go API/database and Browser E2E complete successfully.

- Test fixture correction before CI: the cross-shaped period-scope case now uses a real division ID from the same period, so `Scope.Validate` is actually exercised against an extra identifier rather than an empty optional value. Exact-head CI must validate this corrected branch head.

- Backlog source links now point to the actual regression test range (lines 785–834); no PASS claim relies on lines outside the test.

- Status correction: OWB-066/067 remain UNVERIFIED until exact-head CI passes; test existence alone is not sufficient evidence to mark backlog items PASS.

## CI failure diagnosis — delegation malformed-scope fixture (24 Desember 2026)

- Run `51449136835` failed only in Go API/database: `TestDelegationDefaultDeniesAnonymousGrantorAndOrdinaryActorsAndMalformedScopes/period_scope_with_extra_division_ID` expected `invalid_scope` but got the normal no-matching-assignment denial.
- Root cause: the first fixture version supplied an empty division ID because the period-scoped executive fixture does not create a division. The test therefore did not actually construct a cross-shaped scope.
- Corrected by creating/resolving a real division in the same period and supplying its persisted ID. The corrected test is on the current branch; backlog remains UNVERIFIED until the latest exact-head CI passes.


## PR #402 merged — delegation default-deny and scope validation (24 Desember 2026)

- PR #402 merged as `0e442fd4a314420a9ed83624cf52772de335f0b0` from exact head `7b42e4fe26478b85829fb1c31ee929ca8f020770`.
- Exact-head CI run `51451550497` completed **SUCCESS 3/3**: Go API/database, Web checks, and Browser E2E with Go API + PostgreSQL.
- The earlier failed run `51449136835` exposed an invalid fixture (empty division ID); the test now uses a persisted division in the same period. OWB-066 and OWB-067 are marked PASS for the tested evaluator/default-deny and scope-validation cases only. Other delegation lifecycle, grantor-provenance, race, and administration requirements remain separate.


## Role-assignment concurrent duplicate regression coverage (24 Desember 2026)

- Added a PostgreSQL-backed concurrent integration test that submits the same period-scoped role assignment from two goroutines at once.
- The test requires exactly one successful creation, exactly one rejected/conflicting attempt, exactly one active assignment row, and exactly one successful immutable creation audit event. This covers the race boundary without weakening serializable transactions or adding uniqueness shortcuts that could alter assignment history.
- OWB-064 remains UNVERIFIED until the corrected exact-head CI passes; this test does not claim to cover every stale-assignment or revocation race.


## Delegation self-operation and protected permission guard test (24 Desember 2026)
- Added an isolated PostgreSQL integration test proving the database rejects self-delegation and the seeded `access.role_assignment.manage` permission remains non-delegable and cannot be attached to a delegation.
- The test does not add delegation-management APIs, roles, permission grants, or change delegation policy. OWB-070 remains UNVERIFIED until exact-head CI and the full protected-role invariant review are complete.


## Upload-session confirmation replay regression test (24 Desember 2026)

- Added a PostgreSQL-backed HTTP integration test for the existing creator-bound upload-session confirmation route. Repeated confirmation of an already-uploaded session must return the same uploaded state, remain no-store, preserve the database state, and create no duplicate audit event.
- The fixture uses a period-scoped `finance.fund_request.create` assignment and a test presigner; the uploaded-state replay path must return before any external object HEAD is attempted.
- OWB-204 remains UNVERIFIED until exact-head CI passes and the remaining finalization replay/lease-expiry paths are verified separately.


## Expired upload confirmation audit correction (24 Desember 2026)

- Audit review found `confirmUploaded` finalized an expired session but retained the default success action `finance.evidence.uploaded`, unlike the byte-upload path which correctly records `finance.evidence.upload.expired` with failure outcome/reason.
- Corrected the expired reconciliation branch to write the explicit expiry action, failure outcome, and `upload_session_expired` reason before the terminal transition.
- Extended the PostgreSQL-backed HTTP test to verify idempotent uploaded confirmation, 410 for expired sessions, persisted terminal expiry state, exactly one expiry audit, and no false uploaded-success audit. OWB-204 remains UNVERIFIED until exact-head CI succeeds.


## CI failure diagnosis — expired upload confirmation (24 Desember 2026)

- Exact-head Go API/database run `51450967168` failed the new expired-session HTTP case: expected 410, received 503. Web checks passed; Browser E2E was still running.
- The 503 is emitted when `finishUploadSession` returns an error. A diagnostic assertion has been added to surface the underlying transaction/audit error on the next exact-head run; no production behavior is being relaxed. The backlog remains UNVERIFIED until the root cause is fixed and all three checks pass.


## Root cause and fix — expired upload terminal transition (24 Desember 2026)

- Diagnostic exact-head run `51451887866` exposed the database error: `inconsistent types deduced for parameter $3 (SQLSTATE 42P08)` in `finishUploadSession`.
- The same SQL parameter was inferred once from `state=$3` and again in `CASE WHEN $3 IN (...)`, producing a PostgreSQL type-inference conflict. This affected the shared terminal helper used for both expiry and pre-scan rejection.
- Fixed by setting `uploaded_at=NULL` directly in this helper. Its callers only record terminal `expired`/`rejected` outcomes, for which NULL is the required invariant. The integration test retains HTTP-level expiry, audit, and replay assertions; diagnostic-only code was removed. Exact-head CI must rerun before merge.

 
## Membership requester/decision-maker separation regression test (24 Desember 2026)

- Added a PostgreSQL-backed HTTP test that gives the requester a test-only combination of submit and approval permissions, then proves the requester still cannot approve their own membership-status request.
- The test verifies HTTP 409, unchanged active membership, request remains awaiting approval with no decision actor, and no success-approval audit event. The extra permission is confined to the integration fixture and does not change production role grants.
- OWB-083 remains UNVERIFIED until exact-head CI passes and the full executor/decision separation matrix is reconciled.

## CI failure diagnosis — requester self-approval fixture isolation (24 Desember 2026)

- Exact-head run `51452986081` failed an existing test (`TestMemberChangeRequestReadViewsSeparateSubmitterAndPembinaScope`): a non-Pembina review queue unexpectedly returned 200 instead of 403.
- Root cause: the new self-approval test added `member.change.approve` to the shared seeded `ketua_osis` role and did not remove that test-only grant, leaking authorization state into later integration tests.
- Corrected the fixture to inspect `RowsAffected` and register cleanup only when this test inserted the permission row. No production role grant or runtime code is changed. Rerun the exact-head suite before merge.

## Correction — OWB-204 evidence upload confirmation replay/expiry verified (24 Desember 2026)

- PR #405 merged as `137e09637da8eb792fbb91a10671f02cb4f9722c` after exact-head run `51454721140` passed all three required CI jobs: Web, Go API/database, and Browser E2E with Go API + PostgreSQL.
- The PostgreSQL-backed HTTP test verifies uploaded-session confirmation replay is idempotent and no-store, expired-session reconciliation returns 410 and persists `expired`/`upload_session_expired`, exactly one failure audit is written, and no false uploaded-success audit is emitted.
- OWB-204 is now **PASS for the tested confirmation replay/expiry scope only**. Remaining finalization replay, lease-expiry, scanner lease, and external-object reconciliation paths remain separately unverified/blocked as applicable; this does not prove production R2 or scanner readiness.

## PR scale-up audit — 24 Desember 2026

- Repository state diverifikasi pada `main` HEAD `20113de61fc056c324053367b0f7e133a3668f84` (commit #476); progress ini disiapkan pada branch dokumentasi terpisah agar tidak mengubah `main` saat CI PR aktif.
- Audit GitHub menemukan empat PR terbuka: #475 (task optimistic concurrency), #479 (rundown optimistic concurrency), #480 (activity/issue read scope), dan #481 (activity need/rundown read scope). Tidak ditemukan PR terbuka lain pada hasil pencarian repository saat audit.
- CI exact-head yang terdeteksi:
  - #475, head `65c45ffe2a19be76bae438512587f96498fefa10`, run `51510936580`: Web checks **SUCCESS**, Go API/database **SUCCESS**, Browser E2E **IN_PROGRESS**.
  - #479, head `28cbba26dbb45044bfac28d1a070ee0ff81f90c8`, run `51511205016`: Web checks **SUCCESS**, Go API/database **IN_PROGRESS**, Browser E2E **IN_PROGRESS**.
  - #480, head `c82adafcd1606d1b816d0a53a87e4fe8a1e58750`, run `51511222976`: Web checks **SUCCESS**, Go API/database **IN_PROGRESS**, Browser E2E **IN_PROGRESS**.
  - #481, head `7b90bc4aa44fa16a4494b7f9c24dc36278b5f0fc`, run `51511242428`: Web checks **SUCCESS**, Go API/database **IN_PROGRESS**, Browser E2E **IN_PROGRESS**.
- Ketiga PR #479–#481 memiliki satu commit perubahan masing-masing dan diverged dari main terbaru karena main bergerak satu commit sejak base mereka; #475 memiliki dua commit perubahan dan diverged dua commit. Perbandingan tidak menunjukkan konflik file pada tiga PR test-only; #475 juga mengubah `apps/api/internal/operations/tasks.go` sehingga memerlukan pemeriksaan/rebase lebih teliti sebelum merge.
- Belum ada review submission atau inline review thread pada keempat PR saat audit. Tidak ada PR yang di-merge karena seluruh required CI exact-head belum selesai.
- Strategi paralelisasi: jalankan audit dan validasi independen secara bersamaan, tetapi batasi merge pada PR yang exact-head CI-nya hijau, head SHA tetap, basis main terkini, dan tidak mengubah kebijakan/otorisasi tanpa keputusan. Target 60 adalah batas kapasitas kerja paralel, bukan kuota PR buatan; hanya pekerjaan independen, bernilai, dan dapat diuji yang boleh menjadi PR.
- Status seluruh empat PR dan hasil CI harus diperbarui kembali setelah workflow selesai; tidak ada klaim bahwa implementasi siap produksi hanya berdasarkan test-only PR ini.

## Workstream expansion audit — 24 Desember 2026

- The repository's 600-item backlog and parallel-delivery plan were re-read before selecting more work. The plan explicitly calls for 50+ independently reviewable work packages, staged implementation concurrency (20 → 30 → 40 → 60 only after stable CI/review/merge waves), and 40–80 parallel discovery/test-design/evidence-reconciliation units where files and assumptions are independent. The 600 rows are not a target of 600 PRs.
- Priority candidate lanes identified:
  1. **Operations regression lane:** finish PR #475, #479, #480, and #481; their tests are isolated by file, while the PRs still require exact-head Browser E2E and a current-main integration check.
  2. **Evidence authorization lane:** reconcile OWB-203/208/211/216 against existing creator-bound upload-session, cross-period download, and fresh-authorization tests. Do not mark the backlog rows PASS until every required actor/request/period/object binding and reconciliation path has direct evidence.
  3. **Evidence finalization lane:** separately inspect lease replay, expired lease, concurrent finalization, exact-byte verification, and orphan-object reconciliation. Do not widen the scanner's post-close exception.
  4. **Period closure lane:** OWB-241–247 remain gated by trusted persisted Ketua/Pembina authority, complete writer/trigger lock-order proof, explicit historical-read boundaries, and actual production DB privilege evidence. Do not add a close endpoint, role grant, or inferred Pembina authority before those gates pass.
  5. **Finance completion lane:** cashbook posting remains blocked until the source-to-ledger contract (account code, transaction timestamp, source identity, amount, reversal/idempotency semantics), authority matrix, and operational readiness are explicitly settled. Disbursement must not be described as ledger posting.
  6. **Member identifier configuration lane:** OWB-115 and mapping administration remain blocked; no mapping-maintenance route/UI or authority grant is approved. The public PB display code is not trusted Pembina provenance.
  7. **Release/operations lane:** prepare provider-neutral backup/restore, monitoring, recovery, and reconciliation test plans. R2/ClamAV/hosting/production DB configuration remains blocked until the infrastructure target is explicitly selected.
- Static source review confirmed that the evidence upload API already resolves permission scope from persisted fund-request/session relationships, binds upload sessions to their creator, and issues private download URLs only after fresh authorization. Existing tests cover several of these boundaries, but the backlog rows remain UNVERIFIED until the remaining object-identity and reconciliation requirements are mapped to precise tests.
- The repository has no open issues returned by the repository-scoped open-issue search during this audit. Work selection therefore follows the checked-in 600-item backlog and implementation plans, not newly invented issue titles.
- Do not open additional implementation PRs solely to increase the count. Add the next wave only after each work package has a unique outcome, non-overlapping files/dependencies, direct tests, and a defined policy/operational gate. Keep shared authz, migration ordering, router, and common UI changes serialized.

## PR execution update — 24 Desember 2026

- PR #475 merged at `b087b498f789b3bfb70383297ed46e494bf324a0` from exact head `65c45ffe2a19be76bae438512587f96498fefa10`. Exact-head CI run `51510936580` completed **SUCCESS 3/3**: Web checks, Go API/database, and Browser E2E with real Go API + PostgreSQL.
- PR #480 merged at `7b34dbe0eb02c954bc4210b28f88f7a2c057e905` from exact head `c82adafcd1606d1b816d0a53a87e4fe8a1e58750`. At the latest check, exact-head CI run `51511222976` had Web and Go API/database **SUCCESS**, while Browser E2E remained **IN_PROGRESS**; post-merge push CI run `51511563048` was also **IN_PROGRESS**. Do not claim this validation complete until both required E2E and post-merge checks finish.
- PR #479 was closed **without merge** as a duplicate. Its only test file was already present on main after PR #476 at commit `20113de61fc056c324053367b0f7e133a3668f84`; both files had identical blob SHA `989b5ba2ef33947563a8f9c32ccbccecf46e08f6`. No distinct change was discarded.
- PR #481 remains open at exact head `7b90bc4aa44fa16a4494b7f9c24dc36278b5f0fc`. Exact-head run `51511242428`: Web checks and Go API/database **SUCCESS**; Browser E2E **IN_PROGRESS**. Do not merge until Browser E2E succeeds and the exact head is reverified.
- The progress audit PR #482 is documentation-only. Its changed file is `docs/PROJECT_PROGRESS.md`; no CI workflow run was produced for its head under the current path filters. The PR is kept separate from application code and must be merged only after its latest head and base are rechecked.

## Authoritative progress snapshot — 24 December 2026 (after Operations delivery wave)

- Root `progress.md` is now established as the rolling authoritative snapshot; this file remains the chronological implementation/decision/CI record.
- Current main at the start of this documentation change: `ac206b51643e3ebdacf666bd465b4a8649bab39b`.
- Latest merged Operations wave: #463, #464, #474, #475, #476, #480, and #481. Exact-head and post-merge evidence are reconciled in the root snapshot. PR #482's documentation reconciliation is merged as `0694cad476099bf435b462a285c2af4740f08253`; its post-merge run `51511809767` completed 3/3.
- PR #475's first exact-head run failed with PostgreSQL `inconsistent types deduced for parameter $7`. The code was corrected by explicitly casting both status parameter references to `varchar`; corrected exact-head run `51510936580` and post-merge run `51511557207` both completed SUCCESS 3/3.
- PR #480 post-merge run `51511563048` completed SUCCESS 3/3.
- PR #481 exact-head run `51510357295` passed 3/3. Its post-merge run `51511897810` had Web and Go API/database complete successfully while Browser E2E was still running at the time of this update; recheck the terminal result before marking post-merge validation complete.
- Current active implementation PR at snapshot time: #483, write-once private evidence object reconciliation. Exact head `deae231ae57aeedba89030ff029ce5b003f9620d`; run `51512159764` has Web and Go API/database PASS while Browser E2E is still running.
- No role grant, schema change, production bucket/provider configuration, cashbook posting workflow, archive-read expansion, or period-closure policy was introduced by the documentation snapshot.


## 24 Desember 2026 — Finance Budget, Fund Request, dan private evidence workspace (PR #534)

- PR #534 merged sebagai `2237d3f02536116d8d99b6539d87424354d7eed7` dari exact head `90e4ca7680511f3366f26f2b092fd076badef554`.
- Exact-head CI run `51626301530` lulus 3/3: Web checks, Go API/database, dan Browser E2E dengan Go API + PostgreSQL.
- Menambahkan Budget workspace (plan, revision, line, submit/review/decision, history), Fund Request lifecycle (create/submit/review/decision/verify/disburse), serta private evidence upload/list/download dengan scanning, no-store, metadata minimization, dan otorisasi period/request-scoped.
- Nilai mata uang, kategori, scope, budget IDs, account code, dan reference tetap eksplisit; tidak ada kebijakan iuran, account catalog, role grant, atau konfigurasi infrastruktur produksi yang diasumsikan.


## 24 Desember 2026 — M2.6 division parallel delivery matrix (30 work items)

- Added `docs/07-implementation/m2.6-division-parallel-delivery-matrix.md` with 30 independently reviewable work items: six each for HUMAS, PSDM, MENFOKOM, KESBUD, and BUMF.
- The matrix separates safe source inventory/read-only/test work from policy-gated mutations. It explicitly prohibits inferred permissions, duplicate member/Proker/Finance registries, automatic public publishing, sensitive PSDM coaching fields without classification/retention approval, independent BUMF ledger posting, and invented inventory valuation.
- These 30 items are registered as work packages, not marked complete. Each must earn completion through an actual deliverable and exact-head CI evidence.


## 24 Desember 2026 — Calendar date filters dan iCalendar export (PR #535)

- Rebased the calendar filter/export slice onto current main after Finance PR #534 and M2.6 matrix PR #536, preserving their progress history and 42-track register.
- Adds start-date range filters and exports only the visible allowlisted Proker schedule entries as `.ics`; date-only events use exclusive all-day end dates, timestamped entries normalize to UTC, text is escaped, and lines fold at 75 UTF-8 octets.
- Exact-head CI run `51629672978` completed SUCCESS 3/3 (Web, Go API/database, Browser E2E) on head `fe9e2c750838265fb72bdb477df75002eb6b231a`; PR #535 merged as `953a4ae11d941b54846a241e37cfc2b4ee490b75`.


## 24 Desember 2026 — M2.6 30-item source-mapping audit

- Completed a repository-backed source finding for all 30 M2.6 work items across HUMAS, PSDM, MENFOKOM, KESBUD, and BUMF.
- Confirmed reusable canonical read sources: divisions, Proker, activities, milestones, tasks, activity needs/rundown, Proker checklist, member/division-placement reads, and Finance Core routes.
- Confirmed missing dedicated sources for partner/contact management, public content/publishing, coaching notes, training attendance/outcomes, inventory/stock, equipment reservation, and BUMF-specific reconciliation. These remain explicit gaps, not assumed features.
- No role grants, new permission, schema, public publishing, sensitive coaching data, inventory valuation, or division-originated Cashbook posting was added. The 30 source audits are complete; implementation tasks are not marked complete.


## 24 Desember 2026 — M2.6 read-only division workspace hub

- Added `/operations/divisions`, a read-only division overview that reads only the existing authorized divisions and Proker list endpoints for the active period.
- The view shows division name/code, count of visible Proker, and aggregate recorded progress; it does not load member/contact/coaching, inventory, finance, or private division data and adds no write action or permission.
- Added navigation from the Proker workspace and a real-API Browser E2E assertion in the existing authenticated no-store test. The test verifies canonical division/Proker reads, page rendering, navigation, and absence of private member/Finance fields while reusing the same authenticated session. The first exact-head E2E run exposed an ambiguous heading selector (the section heading contains the page heading text); the selector now requires an exact match and is being rerun. The rerun exposed an overbroad privacy assertion that rejected the page's own explanatory sentence; it now checks for private coaching-record labels instead of the generic word 'coaching'. The rerun then exposed that this assertion belongs in the dedicated division-workspace test rather than the existing Secretariat no-store test; it has been moved to the correct test boundary.
- Exact-head CI is pending on the rebased commit; this is a first shared M2.6 foundation, not completion of all division-specific workflows.


## 25 Desember 2026 — M2.6 read-only division workspace hub (PR #537)

- PR #537 merged sebagai `9382f99d5b05149e9985274e64e070b20f51a8e3`; exact-head CI run `51634200836` lulus 3/3.
- Menambahkan `/operations/divisions` dari endpoint canonical divisi dan Proker, dengan ringkasan baca-saja, pencarian, refresh, dan empty/error state. Tidak menambah izin, mutation, coaching/contact/inventory/finance data.


## 25 Desember 2026 — Midtrans Snap redirect validation (PR #538)

- PR #538 merged sebagai `aec21859381e48d4b6e5db0360233ce714f1a842`; exact-head CI run `51635524696` lulus 3/3.
- Adapter hanya menerima HTTPS hosted-checkout redirect pada host resmi Sandbox/Production Midtrans dan path Snap v2/v3 yang didokumentasikan; menolak arbitrary host, HTTP, userinfo, port non-standar, fragment, dan path tak didukung.
- Menambah positive/negative URL tests; tidak menambah credentials, payment lifecycle, atau webhook route.


## 25 Desember 2026 — Cashbook aggregate reporting and CSV export (PR #539)

- Menambahkan `GET /api/v1/operations/periods/{periodID}/cashbook/report`, menggunakan `finance.cashbook.read`, period scope, dan `Cache-Control: no-store`.
- Agregasi mencakup seluruh ledger tanpa batas tampilan 300 transaksi: total per mata uang/arah, rincian akun/kategori, dan tren bulanan UTC. Nilai agregat dikirim sebagai decimal string untuk menjaga presisi dan menghindari overflow.
- Workspace `/operations/finance/reports` menyediakan filter periode, rentang tanggal, arah, mata uang, akun/kategori, reset/refresh, empty/error state, serta ekspor CSV dengan quoting dan mitigasi formula injection.
- PostgreSQL integration test mencakup validasi rentang, akurasi agregasi, pemisahan mata uang, filter waktu, no-store, dan penolakan lintas periode. Browser E2E memakai grant baca khusus di database disposable, memverifikasi tampilan laporan, unduhan CSV, dan netralisasi formula-like account/category codes.
- Tidak mengasumsikan kebijakan iuran, katalog akun, budget-vs-actual, atau rekonsiliasi bank. First exact-head run `51636614369` exposed that the account/category and monthly group queries still scanned SUM as int64 and the new real-API Browser E2E needed exclusion from the API-less Web checks job; both are corrected, with the test now run only in the Go API/PostgreSQL-backed E2E job. Exact-head rerun pending.


## 25 Desember 2026 — M2.6 division Proker workboard (PR #540)

- PR #540 merged sebagai `267cb546585d3e8de81e09173fc9a797dc040497`; exact-head CI run `51638324383` lulus 3/3.
- `/operations/divisions` kini memuat tabel Proker canonical dengan pencarian, filter divisi/status/tanggal mulai, sorting tanggal/progres/judul, result count, reset, dan ringkasan/progress bar per divisi.
- Tidak menambah API, permission, mutation, atau data privat. Browser E2E memverifikasi pencarian, filter, reset, dan batas privasi.


## 25 Desember 2026 — Finance disbursement currency integrity (PR #541 in preparation)

- Disbursement sebelumnya menulis literal `IDR` ke Cashbook meskipun request menunjuk budget revision dengan `currency_code` lain.
- Handler kini mengambil currency dari budget revision yang terhubung ke fund request dan menulisnya ke ledger dalam transaksi serializable yang sama; tidak mengubah nilai request, referensi, account code, actor separation, atau idempotency.
- Integration fixture diubah untuk memakai budget revision USD dan memverifikasi Cashbook outflow USD; read-only fixtures tetap IDR. PR #541 opened; exact-head CI run `51639591925` is in progress.


## 25 Desember 2026 — Finance disbursement currency integrity (PR #541)

- PR #541 merged sebagai `141f882fc3b3dcfdb1c6b2965ca7e29e78ae9ac5`; exact-head run `51640250073` lulus 3/3.
- Disbursement sekarang membaca currency dari budget revision yang direferensikan Fund Request; tidak lagi memaksakan `IDR`. Atomicity, serializable transaction, dan idempotency tetap dipertahankan.
- Integration test memakai budget revision USD dan memverifikasi Cashbook mencatat USD; fixture IDR lain tetap tidak berubah.


## 25 Desember 2026 — Finance Budget vs Actual reporting (PR #542 in progress)

- Menambahkan endpoint baca-saja yang membandingkan revisi approved terbaru tiap budget plan dengan arus kas keluar Cashbook pada periode yang sama. Join agregat menggunakan pasangan currency/category yang persis; kategori tanpa pasangan tetap terlihat.
- Reversal atas transaksi pengeluaran dinetokan dari actual; reversal transaksi pemasukan tidak dihitung sebagai expense. Nilai agregat dan variance dikirim sebagai string decimal, tidak melalui floating point.
- UI menyediakan filter periode/mata uang/kategori/cakupan, ringkasan per currency, tabel, dan CSV formula-safe. Endpoint mewajibkan `finance.budget.read` dan `finance.cashbook.read` pada scope periode yang sama.
- Integration coverage memverifikasi IDR/USD tidak tercampur, kategori actual tanpa budget, reversal expense, dan isolasi lintas periode. Web dan Go API/database pada run `51642902323` lulus; Browser E2E mengungkap test approver belum memiliki `finance.budget.read`, sehingga fixture E2E diperbarui. Exact-head rerun pending.


## 25 Desember 2026 — Finance Budget vs Actual reporting (PR #542)

- PR #542 merged sebagai `47946ed41e50dcb32f2480b6a9b3111f7785c310`; exact-head CI run `51643467162` lulus 3/3.
- Implementasi menyelesaikan 30 deliverable backend dan workspace: approved revision terbaru, pencocokan currency/category yang eksak, kategori unmatched, expense reversal netting, nilai decimal string, dual permission, no-store, filter, summary, tabel, dan formula-safe CSV.
- Integration test membuktikan IDR/USD tidak tercampur, actual-only category tetap terlihat, reversal expense dinetokan, dan akses lintas periode ditolak.


## 25 Desember 2026 — Fund Request approved-budget selector (PR #543 in progress)

- Fund Request UI kini memuat budget plans, hanya approved revisions, dan budget lines melalui permission `finance.budget.read` jika tersedia.
- Pemilihan baris mengisi revision/line IDs dan category code; requested amount tetap kosong sampai requester memasukkan nilai eksplisit.
- Manual ID fallback tetap tersedia untuk akun tanpa budget read atau ketika belum ada approved revision/line. Server tetap menjadi otoritas untuk semua validasi.


## 25 Desember 2026 — Fund Request approved-budget selector (PR #543)

- PR #543 merged sebagai `7546a5d3b17dbd610aa5ad5a8854e071a01e2da9`; exact-head CI run `51645261699` lulus 3/3.
- Form Fund Request kini memuat rencana anggaran, hanya revisi approved, dan baris anggaran melalui `finance.budget.read`; pemilihan baris mengisi ID dan kode kategori.
- Nominal permintaan tidak diisi otomatis dari planned amount. Manual ID fallback tetap tersedia jika akses lookup tidak ada atau belum ada revisi/baris approved.


## 25 Desember 2026 — M2.6 division event readiness workspace (PR #544 in progress)

- Menambahkan workspace baca-saja lintas Proker yang menggunakan katalog divisi/Proker kanonis dan endpoint kegiatan dengan `activity.read` project-scope.
- Detail kebutuhan dan rundown dipanggil melalui endpoint project-scope yang sudah ada. Penolakan 403 tidak dialihkan ke query unscoped.
- Mendukung filter divisi/Proker, pencarian kegiatan, status, pengurutan, ringkasan kesiapan, detail kebutuhan/rundown, dan ekspor CSV formula-safe.
- Tidak membuat inventory, procurement, attendance, reservation, permission baru, atau mutasi Finance.


## 25 Desember 2026 — M2.6 Division Event Readiness workspace (PR #544)

- PR #544 merged sebagai `e3fb4899a6ced76776b8a25dbabde9bbf15bffd1` dari exact head `1380616e56029573e9f7c020d9c37613cabee306`.
- Exact-head CI run `51646528681` lulus 3/3: Web checks, Go API/database, dan Browser E2E dengan Go API + PostgreSQL.
- Workspace `/operations/divisions/event-readiness` menyediakan pemilihan divisi/Proker, pencarian/filter/urutan kegiatan, ringkasan kesiapan, detail kebutuhan/rundown, dan CSV formula-safe.
- Semua sumber detail tetap project-scoped; penolakan izin tidak dialihkan ke query unscoped. Tidak ada mutasi, permission baru, inventory/procurement, attendance, reservation, atau Finance posting.
- Post-merge push CI run `51647201870`: Web dan Go API/database lulus; Browser E2E masih `in_progress` pada pemeriksaan terakhir. Wajib cek hasil terminal sebelum menandai post-merge validation lengkap.


## 25 Desember 2026 — Keputusan prioritas dan gelombang audit 30 jalur

- Pengguna memutuskan Midtrans belum digunakan. Checkout, order lifecycle, webhook, dan payment reconciliation dipindahkan ke backlog deferred; adapter dan redirect hardening yang sudah merged tidak dihapus.
- Post-merge CI PR #544 run `51647201870` selesai SUCCESS 3/3. Reconciliation commit dokumentasi `b344e20832ff0abe57b6476b52ad01afb4a825ad` juga memiliki push CI run `51647541253` SUCCESS 3/3.
- Discovery/audit source 30 jalur dilaksanakan melalui pencarian repository: Finance budget/revision/fund-request/Cashbook/report/evidence; scanner dan upload-session; period closure; division scope/readiness; calendar; member privacy; public portal; recruitment; AspiWa; tutorial; AI authorization; PWA cache; accessibility; notification/activity; dan meetings/minutes.
- Audit mengonfirmasi beberapa kontrol sudah tersedia dan tidak boleh diduplikasi: evidence no-store dan fail-closed scanner contract; evidence scan actor/audit; cross-division default-deny; division event readiness; kalender Proker dan CSV; member directory privacy checks.
- Jalur yang tetap BLOCKED oleh kebijakan/sumber kanonis: dues policy, Midtrans (deferred), public publication approval, AspiWa anonymity/moderation/retention, recruitment data model, coaching/attendance, inventory/reservation, notification recipient/retention, global search index/scope, AI provider/action contract, PWA private-data cache policy, dan meeting participant/retention lifecycle.
- 30 audit discovery bukan 30 fitur selesai. Eksekusi implementasi berikutnya hanya pada gap terkonfirmasi dan read-only projection dari sumber kanonis dengan permission yang sudah tersedia.
- PR #545 Cashbook income reversal UI: branch direkonsiliasi ke main terbaru; pre-rebase exact-head run `51648069546` lulus 3/3, exact-head rerun wajib lulus sebelum merge.


## 25 Desember 2026 — Cashbook income reversal UI merged; Division Operational Portfolio expanded

- PR #545 berhasil di-merge setelah head diverifikasi tetap `2ffe0e7f2d6c65e84b73cc1fce5b4a6042b6557c`, base tidak tertinggal, mergeable=true, dan exact-head CI run `51648934995` lulus 3/3. Merge commit: `076eeb7d12be5e76b4de07f8eb439fa942cdfd65`.
- PR #546 generasi pertama menemukan dua isu validasi: E2E portofolio sebelumnya ikut dieksekusi pada Web job tanpa API (sudah dipindahkan ke real-API job), dan Go integration test Cashbook report mempunyai false positive karena mencari substring `999` pada seluruh JSON yang juga memuat UUID acak. Exact aggregate dimensions/amounts sudah membuktikan isolasi periode; assertion substring dihapus tanpa melemahkan pemeriksaan agregat.
- Untuk menghindari branch lama yang tertinggal dari merge PR #545 dan mencegah overwrite progress, implementasi dipindahkan ke branch baru `feat/m2-6-division-operational-portfolio-v2`, berbasis merge commit PR #545.
- Batch ini menambahkan workspace baca-saja lintas lima divisi (HUMAS, PSDM, MENFOKOM, KESBUD, BUMF) untuk tiga sumber kanonis per Proker: kegiatan, tugas, dan milestone. Setiap sumber menggunakan endpoint project-scoped dan permission masing-masing (`activity.read`, `task.read`, `milestone.read`); 403 hanya menghilangkan sumber yang ditolak, tanpa fallback unscoped.
- UI menyediakan pemilih jenis sumber, filter divisi/status/pencarian/tanggal, pengurutan tanggal/progres/judul, ringkasan, reset/refresh, dan ekspor CSV formula-safe. Tidak menambah schema, permission, role grant, write route, assignment privat, coaching, attendance, inventory, reservation, publikasi, atau mutasi Finance.
- Browser E2E mencakup seluruh lima divisi dan ketiga sumber, filter, privasi, serta unduhan CSV saat ada data. 30 unit acceptance di matriks adalah cakupan verifikasi (6 × 5 divisi), bukan klaim 30 fitur telah lulus.
- Exact-head CI untuk branch v2 belum dijalankan pada saat catatan ini ditulis. Wajib lulus Web checks, Go API/database, dan Browser E2E dengan Go API/PostgreSQL sebelum merge.
- Midtrans tetap deferred dan tidak termasuk scope pekerjaan aktif.


## 25 Desember 2026 — Finance budget scope selector merged

- PR #549 merged sebagai `35544c0cfae241348e4dbc451a0e51366d471897` dari exact head `b73ca42e14883241b0cf50df66b5e7c34569b6e5`.
- Exact-head CI run `51652826746` lulus 3/3: Web checks, Browser E2E dengan Go API/PostgreSQL, dan Go API/database.
- Push CI pasca-merge run `51653553857` masih berjalan pada saat catatan ini disusun; belum dianggap lulus.
- Fitur menyediakan katalog read-only divisi/Proker per periode untuk budget workspace, menggunakan permission existing `finance.budget.read`, exact period scope, no-store, manual-ID fallback, dan reset opsi saat periode berubah.
- Tidak menambah permission, role grant, schema, workflow Finance, atau asumsi nominal/currency. Midtrans tetap deferred.


## 25 Desember 2026 — Secretariat Register workspace (consolidated PR #552)

- PR #550 dan #551 ditutup sebagai superseded; seluruh perubahan dibawa ke PR #552 berbasis main terbaru. Fitur register mencakup pencarian, filter arah/tanggal, sorting, ringkasan, reset, CSV formula-safe untuk surat dan dokumen, serta tampilan metadata versi; matriks memuat 45 acceptance units.
- PR #550 exact-head run `51653235505`: Web checks dan Go API/database SUCCESS; Browser E2E FAILED pada assertion `getByText` ambigu. Pada PR #552, run `51654221115` menemukan selector Register/Calendar ambigu (18 tes lulus), lalu `51655058367` menemukan satu selector kategori dokumen ambigu (19 tes lulus).
- Selector diperbaiki menjadi `getByRole("cell", { name: ... })`; fitur, API, dan boundary tidak diubah untuk mengakali tes. PR #552 berbasis main setelah Finance #549. Selector kategori dokumen diarahkan ke `#register-document-category` pada commit `28de4a1d4c1aeff03f5989f2cac3391d0037c011`; exact-head CI baru wajib lulus 3/3 sebelum merge.
- Tidak ada upload file fisik, download, storage provider, schema, permission, atau role grant baru.

## 25 Desember 2026 — M2.5 Calendar Controls (consolidated PR #552)

- Read-only calendar sekarang memiliki filter Proker/status dari entri authorized, empat mode sort deterministik, visible/total counts, ringkasan per jenis, reset terpadu, invalid-date exclusion, dan date range berbasis tanggal kalender lokal.
- E2E real-API memeriksa kontrol, empat mode sort, date constraints, dan reset. Workflow mengecualikan tes tersebut dari Web job API-less dan menjalankannya dalam Browser E2E Go API/PostgreSQL.
- Matriks `docs/07-implementation/m2.5-calendar-controls-delivery-matrix.md` berisi 48 acceptance units. Ini adalah cakupan perilaku, bukan klaim semua tes lulus.
- Tidak ada shared calendar API, permission, role grant, schema, cross-period aggregation, atau field privat baru. PR #552 exact-head CI wajib lulus 3/3 sebelum merge.


## 25 Desember 2026 — PR #552 exact-head E2E follow-up

- Exact-head run `51655766646` pada head `021a7c579f52f6bc49ccd59f5dfe363f97ae3ec5`: Web checks dan Go API/database SUCCESS; Browser E2E FAILED pada assertion metadata ukuran dokumen, sementara 19 tes lain lulus.
- Penyebab terisolasi: UI memformat byte memakai locale Indonesia (`1.234 byte`), sedangkan assertion mengharapkan format tanpa pemisah (`1234 byte`). Ini mismatch assertion, bukan kegagalan API atau kehilangan metadata.
- Assertion diperbaiki agar mengikuti format locale aktual pada commit `a0c9145e31aee3c45cfc2657fcaadf76f07d8d82`. Exact-head CI baru wajib lulus 3/3 sebelum merge. PR #552 belum merged.


## 25 Desember 2026 — PR #552 exact-head E2E selector follow-up

- Exact-head run `51656537673` pada head `5f1f9b8fad72ddf7dfe2dcb688779efb576f1f43`: Web checks dan Go API/database SUCCESS; Browser E2E FAILED pada assertion reset filter kategori dokumen. 19 tes lain lulus.
- Penyebab: label `Kategori` juga dipakai input metadata dan select lain, sehingga locator label ambigu. Assertion reset diarahkan ke elemen filter dokumen yang stabil, `#register-document-category`, pada commit `fd19021a620eb0e25199119e7767fd9b84f1aa3a`. Tidak ada perubahan produk/API.
- Exact-head CI baru wajib lulus 3/3 sebelum merge. PR #552 tetap open dan belum merged.


## 25 Desember 2026 — Evidence image dimension overflow guard (rebased PR replacement)

- PR #553 original exact-head `3180877a80a830fa3b28b18b64a6d54d7ab30c59` passed all 3 checks in run `51655485994` (Web, Go API/database, Browser E2E). Its base became stale after PR #552 merged, so this replacement branch ports the same reviewed implementation onto current `main` without dropping PR #552's progress history.
- Root cause: multiplying attacker-controlled image width and height as signed int64 could overflow and bypass the 40 MP guard. The replacement retains division-based overflow-safe validation before full decode and 34 boundary/regression cases.
- Ported files: `content_inspection.go`, `content_inspection_test.go`, `m2.4-finance-core.md`, and the 34-case evidence dimension matrix. No upload size, file allowlist, scanner, storage provider, role, permission, or database policy changes.
- This is a fresh exact-head validation after rebase/port; the previous PR #553 3/3 result is evidence for the identical code before base reconciliation, not a substitute for this branch's CI. PR #553 remains open pending replacement PR validation and supersession.


## 25 Desember 2026 — Reconciliation after PR #552 and evidence guard merge

- PR #552 was merged to `main` as merge base `579b3874794ee73995788fd870ae9281e84b774a`; exact-head run `51657335169` passed Web, Go API/database, and Browser E2E (3/3). Post-merge push run `51657944229` passed 3/3. This supersedes earlier historical notes above that still say #552 is open or pending.
- PR #555 (replacement for superseded #553) passed exact-head CI run `51658098822` 3/3 on unchanged head `7125c909e00759213379083ffc11ee399a04b8ed` and was merged. Merge commit: `a20b3577c4cbb439a32b7cbed9b8fa1cff713d0e`. It adds overflow-safe evidence image dimension checks and 34 boundary cases without changing upload policy or scanner/provider assumptions.
- PR #553 is superseded by #555; original PR #554 is superseded by Fund Request replacement work. Keep one authoritative progress file.

## 25 Desember 2026 — Fund Request Workspace controls (replacement v3)

- The #556 Browser E2E run `51658362283` failed one new test while 20 other tests passed. Exact cause: the workspace rendered the generic empty-period state before considering active filters when the API returned an empty list; the test expected the filtered-empty state after entering a no-match query.
- Replacement branch `feat/fund-request-workspace-controls-v3` is based on current `main`, carries the 36-unit Fund Request workspace controls, preserves #552's merged E2E/CI work, and fixes the empty-list/active-filter state distinction. Real-API E2E test is added to the API/PostgreSQL job exclusion list for the API-less Web job.
- Controls: search by purpose/category/status; lifecycle and evidence filters; four deterministic sorts; total/visible counts; visible nominal total; full-list status summary; reset; formula-safe filtered CSV; and stale-response protection on period changes.
- Exact-head CI 3/3 remains required before merge. No API/schema/permission/role/account-code/dues-policy/payment-provider changes. Midtrans remains deferred.


## 25 Desember 2026 — Fund Request Workspace merged; Cashbook Ledger v2 rebased

- PR #557 Fund Request Workspace controls merged as `87b870a5cbf9fbe87b78fa3bca80f97a4dbe0b49` after exact-head run `51660276795` passed 3/3 on head `88d51ee827b537e111f120fe13e38f5870a84787`. This supersedes the earlier progress checkpoint that showed Browser E2E in progress.
- PR #555 post-merge push run `51660019562` passed 3/3. Evidence dimension guard remains merged with 34 boundary/regression cases.
- Original Cashbook batch PR #558 was based on the pre-#557 main and is superseded by branch `feat/cashbook-ledger-workspace-controls-v2`, created from current main after #557 merged. Only the Cashbook page, its isolated real-API E2E test, workflow exclusion, 41-unit matrix, and progress record are ported; merged Fund Request work remains on main.
- Cashbook ledger controls include search, direction/type/currency/account/category filters, inclusive local-date bounds, five deterministic sorts, loaded/visible counts, currency-separated incoming/outgoing summaries, reset, and formula-safe filtered CSV. Browser-unsafe nominal values suppress totals and disable export rather than presenting rounded financial data.
- Exact-head Web, Go API/database, and Browser E2E 3/3 required before merge. No API/schema/permission/role, account/currency defaults, dues/late-fee policy, bank reconciliation, or payment provider changes; Midtrans remains deferred.

- PR #559 opened from current main at exact base `87b870a5cbf9fbe87b78fa3bca80f97a4dbe0b49`; head at opening `e2200eeb215fc46b87533b5c09c22d93f9b9ebc3`. It contains only the Cashbook batch (5 files, 41 acceptance units). PR #558 is closed as superseded because its base predated merged PR #557.
- Exact-head CI for PR #559 is required; workflow registration was not yet visible at the time of this progress update. Do not merge until Web, Go API/database, and Browser E2E all pass on the unchanged exact head.
- Cashbook E2E selector audit found that the form's account/category/description labels overlap the new filter labels. Both the new ledger-control test and the existing income/reversal test now use stable form element IDs, avoiding ambiguous label locators. This creates a fresh exact-head validation requirement for PR #559.
- PR #557 post-merge push validation run `51661018348` completed SUCCESS 3/3 on merge commit `87b870a5cbf9fbe87b78fa3bca80f97a4dbe0b49`. This confirms the merged Fund Request Workspace batch on main; earlier progress references to post-merge validation pending are superseded.
- Exact-head CI run `51661156235` on earlier Cashbook head `e2200eeb215fc46b87533b5c09c22d93f9b9ebc3` failed two Browser E2E tests because the new filter select duplicated the existing form label `Kode akun`. The form fields in both the new ledger-controls test and existing income/reversal test now use stable IDs; this addresses the actual strict-locator failure. The corrected branch has fresh CI runs pending, and no product/API behavior changed for this test fix.

- PR #559 exact-head run `51661902620` on head `d9164c06aaf3df4bff52208ae1d83fceb9b4a7dc` is now registered and all three jobs (Web, Go API/database, Browser E2E) are in progress. Earlier runs on prior heads are superseded.


## 25 Desember 2026 — Cashbook Ledger Workspace merged (PR #559)

- PR #559 merged to `main` as `084570a23c3fc933e4c3e7d4e9bb89244514a671` from exact head `85097b19cd643d2458f25e1043b7d96e3dfa7b30`; exact-head CI run `51661994469` passed all three jobs (Web, Go API/database, Browser E2E with Go API/PostgreSQL).
- The Cashbook ledger workspace adds search, direction/type/currency/account/category filters, inclusive local-calendar date bounds, five deterministic sorts, loaded/visible counts, currency-separated incoming/outgoing summaries, reset, and formula-safe filtered CSV. It does not claim a full-ledger aggregation beyond the canonical endpoint response and disables financial summaries/export when browser integer precision is unsafe.
- Post-merge push CI run `51666319902` is queued; post-merge validation is not yet complete.
- PR #560 Budget Plan Workspace controls had an exact-head Browser E2E failure on the prior head because the test's non-exact `Cakupan` locator matched both the create-form selector and the `Cakupan anggaran` filter. The test was corrected to exact label matching and `progress.md` updated on its branch. The updated head requires fresh 3/3 CI and must be rebased/ported onto the new main after PR #559; do not merge the stale-base branch.


- PR #560 was closed as superseded after the Cashbook merge; its implementation was ported onto current main without dropping the Cashbook E2E/workflow changes. Replacement PR #561 is open from `feat/budget-plan-workspace-controls-v2`, base `dce1192010dda51cae3ae80effec60955a98c98c`, head `94d658825faa636826a7ff4062dee025a6265f19`.
- PR #561 carries the 45-unit Budget Plan controls, exact-label E2E correction, and current-main integration. Exact-head CI run `51666467303` is queued; no merge until all three jobs pass on this exact head.


---

## 25 Desember 2026 — Rekonsiliasi sumber progres tunggal dan status PR terkini

- Atas instruksi pengguna, `docs/PROJECT_PROGRESS.md` ditetapkan sebagai satu-satunya sumber progres resmi. Seluruh snapshot, status milestone, keputusan, blocker, antrean kerja, dan riwayat historis dipusatkan di file ini.
- File root `progress.md` dihapus setelah seluruh isinya dipindahkan ke dokumen ini. Tidak ada salinan kedua yang perlu dipelihara.
- PR #547 Division Operational Portfolio, #552 Secretariat Register/Calendar Controls, #555 evidence image dimension overflow guard, #557 Fund Request Workspace controls, dan #559 Cashbook Ledger Workspace telah merged. Status lama yang menyebut paket-paket tersebut masih pending/in progress pada catatan historis adalah catatan saat itu dan disupersede oleh rekonsiliasi ini.
- PR #559 post-merge CI run `51666319902` telah selesai SUCCESS 3/3: Web checks, Go API/database, dan Browser E2E dengan Go API/PostgreSQL.
- PR #562 Budget Plan Workspace controls tetap OPEN dan mergeable, head `602e1f42fe735741b4a01f2d1935ae428a3feaae`, base `5f54d07fa52d53d3270c096837650b3336e457c8`. Exact-head CI run `51666749948` selesai SUCCESS 3/3: Web checks, Browser E2E dengan Go API/PostgreSQL, dan Go API/database. Belum ada review tercatat; jangan menandainya merged atau menganggap review telah dilakukan.
- Backlog `docs/07-implementation/oweb-600-work-item-backlog.md` berisi 600 ID unik (OWB-001–OWB-600). Baseline audit baris work-item terakhir: 39 PASS, 561 UNVERIFIED, 0 BLOCKED. UNVERIFIED berarti bukti belum direkonsiliasi, bukan otomatis bug atau fitur belum ada. Angka ini harus diperbarui setelah verifikasi bukti per item.
- Catatan historis lama dipertahankan untuk jejak audit, tetapi snapshot dan bagian rekonsiliasi terbaru di atas adalah acuan status saat ini jika ada perbedaan.

## Aturan pemeliharaan progres (wajib)

1. Hanya edit `docs/PROJECT_PROGRESS.md` untuk perubahan status progres proyek; jangan membuat kembali root `progress.md` atau dokumen progres paralel.
2. Setiap perubahan implementasi, PR, commit, CI, keputusan, blocker, atau prioritas harus memperbarui snapshot dan menambahkan catatan historis bertanggal di dokumen ini.
3. Sebelum menulis status, verifikasi repository, branch/base/head, PR state, exact-head CI, dan post-merge CI yang relevan. Status lama tidak boleh dibiarkan terlihat sebagai status terbaru tanpa penanda superseded.
4. Backlog 600 item hanya boleh diubah menjadi PASS setelah bukti kode/test/PR/CI dapat ditautkan; UNVERIFIED bukan sinonim BLOCKED atau FAILED.
5. Jangan membuat jumlah PR sebagai target artifisial. Pecah pekerjaan berdasarkan deliverable produk yang koheren, risiko, dependency, dan jalur validasi.


## 25 Desember 2026 — Penyelarasan branch PR #562 dengan sumber progres tunggal

- Branch PR #562 juga menghapus file root `progress.md`, agar merge fitur Budget Plan tidak menghidupkan kembali duplikat yang telah dihapus dari `main`.
- Head PR #562 berubah menjadi `2b3d25ff01cf934ad39b6e9461f16a667b770317`; PR tetap OPEN dan mergeable setelah penghapusan tersebut.
- Exact-head CI baru untuk head ini adalah run `51734774102`, masih QUEUED saat pencatatan. Run lama `51666749948` tetap bukti untuk head sebelumnya saja dan tidak menggantikan validasi exact-head terbaru.


## 25 Desember 2026 — Audit paralel lintas workstream (source-backed snapshot)

**Baseline repository:** `main` pada `d6035689d318276102e85a40b419709e96a343ea`. Ini merupakan audit sumber kode dan dokumen; bukan klaim bahwa seluruh 600 unit telah selesai.

### Temuan yang sudah ada di runtime

- **M5 basic probes:** `GET /healthz` (liveness) dan `GET /readyz` (PostgreSQL readiness, timeout 2 detik) sudah terdaftar di `apps/api/cmd/api/main.go`; test `apps/api/cmd/api/main_test.go` mencakup sehat, DB tersedia, dan DB tidak tersedia. Ini belum membuktikan metrics, alert routing, log retention, production monitoring, atau operational ownership.
- **Authentication/MFA:** route MFA verification, enrollment start/confirm, recovery-code rotation, serta recovery routes sudah terdaftar di `apps/api/internal/authn/handler.go`. Keberadaan route tidak otomatis membuktikan seluruh UX, expiry/replay, lifecycle password, atau 600 acceptance checks.
- **Finance period locking:** handler Budget Plan dan Fund Request menggunakan `lockWritablePeriod` di dalam transaksi sebelum child-row locks/mutasi. Evidence upload memiliki `lockWritableEvidencePeriod` untuk period-first write path. Ini adalah kontrol aplikasi/test environment; privilege/ownership database produksi tetap belum diverifikasi.
- **M2.5 calendar:** proyeksi kalender Proker baca-saja, filter, sorting, dan iCalendar export telah ada. Source tetap memakai route canonical dan permission yang ada; bukan generic calendar/event aggregator.
- **M2.6:** Division Operational Portfolio dan Division Event Readiness telah merged sebagai fondasi/overview. Itu bukan penyelesaian workflow khusus seluruh HUMAS, PSDM, MENFOKOM, KESBUD, dan BUMF.
- **Finance workspaces:** Cashbook, Fund Request, dan Budget Plan workspace sudah tersedia pada jalur implementasi terbaru. PR #562 telah merged setelah exact-head CI 3/3.

### Temuan yang belum menjadi runtime lengkap atau masih gated

- **M2.5:** domain Meetings/Minutes, generic activity feed, notification delivery, global search, dan shared archive belum memiliki kontrak runtime lengkap. Scope, owner, visibility, channel/recipient, retention, legal hold, dan audit masih perlu keputusan yang relevan sebelum write/delivery/index dibuat.
- **M2.6:** workflow khusus tiap divisi masih membutuhkan proses nyata, role/authority, field visibility, audit, dan dependency map; jangan membuat CRUD duplikat dari canonical Proker/member/Finance.
- **M3:** katalog permission mengenal `recruitment.apply`, tetapi audit source belum menemukan applicant handler/page/table runtime lengkap. AspiWa belum ditemukan sebagai runtime. Public membership/portal tetap menunggu allowlist data dan publication approval.
- **M4:** tutorial/onboarding runtime dan service worker/PWA belum ditemukan dalam pencarian source ini. AI assistant belum memiliki provider/action yang dipilih; tidak boleh bypass authenticated API atau permission server.
- **M5 operations:** backup PostgreSQL + private object, restore drill, approved RPO/RTO, production DB privilege attestation, R2 private bucket/credential, ClamAV worker/signature updater, alerting, dan named incident owner belum dibuktikan pada environment produksi.
- **Accessibility:** belum ada audit otomatis menyeluruh lintas layar; statusnya tetap perlu dibuktikan dengan keyboard, semantic labels, focus, responsive/zoom, dan real-API E2E per modul.

### Backlog reconciliation

- Matrix tetap 600 ID unik, 11 lane; hasil parser baris work-item setelah rekonsiliasi autentikasi: **49 PASS, 551 UNVERIFIED, 0 BLOCKED/FAILED**. Sepuluh tambahan PASS terbukti oleh integration test dan real-API E2E untuk password change, MFA, account recovery, session cookie/logout, invalid-login redaction, dan login audit; bukti dan exact-head CI ditautkan pada OWB-009, 011, 013, 017, 019, 025, 033, 034, 035, dan 040.
- Tidak ada status yang dinaikkan hanya berdasarkan pencarian nama file. UNVERIFIED berarti bukti per acceptance unit belum lengkap, bukan bukti fitur tidak ada.
- Pekerjaan audit berikutnya adalah menautkan setiap unit ke route/handler, schema/migration, permission/scope, integration/browser test, exact-head CI, dan residual gate; setelah itu hanya proven gaps menjadi implementation packages.
- Jalur paralel aktif: (1) backlog evidence reconciliation, (2) Finance/security operational gates, (3) M2.5 discovery dan read-only foundations, (4) M2.6 workflow discovery per divisi, (5) M3 privacy-safe recruitment/public boundary, (6) M4 tutorial/PWA design boundary, (7) M5 recovery/observability/accessibility evidence. Shared migrations/authz/router changes tetap diserialkan.

### PR/CI status saat snapshot

- PR #562 merged pada commit `e87c33e25012beb06b8e2ad49be2d278cddc2579` setelah run `51734774102` lulus 3/3 pada exact head `2b3d25ff01cf934ad39b6e9461f16a667b770317`.
- Branch audit ini hanya mengubah dokumentasi sumber progres dan readiness checklist; tidak mengubah runtime, permission, migration, role grant, atau konfigurasi produksi.


- **PR #563 (reconciliation docs):** branch audit awal berbasis main sebelum PR #562 merge, ditutup sebagai superseded dan dipindahkan ke branch berbasis main terbaru agar CI dan diff tidak memakai base lama.


- Rekonsiliasi autentikasi backlog menambahkan 10 PASS yang ditautkan ke test/API evidence dan exact-head CI run `51734774102`; 551 item tetap UNVERIFIED sampai seluruh acceptance unit punya bukti sendiri.


## 25 Desember 2026 — Koreksi sumber-to-ledger disbursement dan backlog Finance

- Pernyataan historis sebelum PR #523 yang menyebut Fund Request disbursement tidak membuat Cashbook ledger row kini **superseded**. PR #523 (`23a37a168890283f012492e58c7ab81f091d20a8`) sudah menambahkan transaksi serializable dan period-first: status request, satu Cashbook outflow tertaut, Cashbook event, Fund Request event, dan audit event commit bersama.
- Source saat ini: `apps/api/internal/operations/finance_fund_request.go#L618-L695`. Integration test: `apps/api/internal/operations/finance_fund_request_disbursement_integration_test.go#L17-L253`, membuktikan tepat satu outflow, sumber/period/currency/actor, event dan audit, serta duplicate sequential request tidak membuat side effect kedua.
- Exact-head CI run `51734774102` pada PR #562 head `2b3d25ff01cf934ad39b6e9461f16a667b770317` lulus 3/3 dan mencakup Go integration suite serta real-API Browser E2E.
- Backlog menambahkan PASS untuk OWB-174, OWB-177, OWB-178, dan OWB-182. Total terkini menjadi **59 PASS, 541 UNVERIFIED, 0 BLOCKED/FAILED**. OWB-180 tetap UNVERIFIED karena tes saat ini membuktikan duplicate sequential rejection, belum concurrent race; OWB-183 tetap UNVERIFIED karena fault-injection rollback untuk kegagalan audit/Cashbook event belum dibuktikan.
- Ini membuktikan internal ledger posting, bukan transfer bank eksternal. Account-code policy, concurrent duplicate/fault-injection coverage, production role grants, effective DB privileges, backup/restore, private storage/scanner operations, dan release readiness tetap terbuka.


- Rekonsiliasi evidence upload/content inspection menambahkan PASS untuk OWB-209, OWB-210, OWB-213, OWB-214, OWB-215, dan OWB-221 berdasarkan byte-level validation, period-first/finalization lease tests, dan ClamAV fail-closed tests. Total terbaru: **59 PASS / 541 UNVERIFIED / 0 BLOCKED/FAILED**.


- Reconciliation also corrected stale implementation inventories: m2.4-finance-core.md, m2.4-finance-evidence.md, and period-closure-route-inventory.md now distinguish historical pre-PR findings from current merged source. The period-first evidence path is PR #218; atomic Fund Request → Cashbook posting is PR #523. Production role/privilege, storage/scanner, backup/restore, and close-authority gates remain open.


## 25 Desember 2026 — Delivery wave: Finance concurrency and documentation reconciliation

- PR #565 concurrent Fund Request disbursement guard merged as `f6f6eee63c447e4bcdc3382cec069b540e16c6bd`. Exact-head run `51736197981` and post-merge run `51736777361` both passed all 3 jobs: Web, Go API/database, and real-API Browser E2E with PostgreSQL.
- PR #566 documentation/backlog reconciliation merged as `bc64bd3f1118369de1a562e2795b751ac88b26da`. Exact-head run `51737128073` passed all 3 jobs. Post-merge push run `51737744909` status at update: IN PROGRESS; verify before release.
- OWB-180 is PASS based on the concurrent disbursement integration regression plus exact-head and post-merge CI for PR #565. The test verifies one concurrent winner and prevents duplicate Cashbook side effects.
- The backlog contains 600 unique work-item rows: 60 PASS / 540 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. UNVERIFIED means evidence is incomplete, not a confirmed defect.
- Root `progress.md` remains absent; `docs/PROJECT_PROGRESS.md` is the sole progress record.
- No production policy, role grants, provider activation, or infrastructure assumptions were changed.

## 25 Desember 2026 — CI reconciliation and next integrity regression

- Confirmed PR #566 post-merge run `51737744909` and subsequent progress push run `51737867586` are both SUCCESS 3/3: Web, Go API/database, and real-API Browser E2E.
- PR #567 adds a PostgreSQL-backed failure-injection test for mandatory audit write failure during Fund Request disbursement. It asserts rollback of request status, Cashbook row/event, Fund Request event, and audit event. Exact-head run `51738426958` is queued; merge is gated on all checks passing.
- PR #567 merged as `811bc7f0f4dca2311b5f73611cc4a86b62a4e50b` from exact head `c52f0f0498ee158f33e2b2e534b747febc2ee4fe`; exact-head CI `51738712051` passed 3/3. Post-merge push run `51739840988` passed 3/3.
- Failure injection forces the mandatory `finance.fund_request.disbursed` audit insert to fail and verifies HTTP 503 plus rollback of request status, Cashbook row/event, Fund Request event, and audit row. The test is at `apps/api/internal/operations/finance_fund_request_disbursement_integration_test.go#L163-L231`.
- Historical snapshot before PR #567 closure: backlog 60 PASS / 540 UNVERIFIED; superseded by the verified 63 PASS / 537 UNVERIFIED snapshot above.
- Root `progress.md` remains absent; this document remains the sole progress record.

## 25 Desember 2026 — PR #562/#565 merge dan post-merge validation

- PR #562 Budget Plan Workspace merged sebagai `e87c33e25012beb06b8e2ad49be2d278cddc2579`. Exact-head CI `51734774102` dan post-merge CI `51735469530` keduanya SUCCESS 3/3 (Web, Go API/database, Browser E2E).
- PR #565 concurrent Fund Request disbursement regression merged sebagai `f6f6eee63c447e4bcdc3382cec069b540e16c6bd`. Exact-head CI `51736197981` SUCCESS 3/3. Post-merge CI `51736777361` masih berjalan pada saat pencatatan; OWB-180 tetap UNVERIFIED sampai post-merge CI lulus.
- PR #564 audit docs ditutup sebagai superseded karena main maju ketika PR #565 merged. Perubahan dokumentasi yang sama dipindahkan ke branch baru berbasis main terbaru untuk menghindari stale base.
## 25 Desember 2026 — PR #568: Cashbook event failure rollback regression

- PR #568 adds a PostgreSQL trigger-based failure injection on `finance.cashbook_events` during Fund Request disbursement. It expects the endpoint's observed HTTP 409 conflict response and asserts zero persisted Fund Request status transition, Cashbook transaction/event, Fund Request disbursement event, and audit event.
- The test removes its temporary trigger/function before running the existing audit-failure, concurrency, and duplicate-disbursement assertions. It changes tests only; no runtime, schema, permission, production grant, or Finance policy changes.
- Initial run `51740324994` failed because the test expected 503 while the API correctly returned 409. The expectation has been corrected; a fresh exact-head CI is required before merge.
- First exact-head run `51740324994` exposed an incorrect test expectation: the route classifies a failed Cashbook event insert as HTTP 409 (conflict), not 503. The assertion and PR description are corrected to the observed API contract; no runtime code is changed. Fresh exact-head CI is required.
## 25 Desember 2026 — Cashbook report scope evidence reconciliation

- OWB-184 is now PASS based on `finance_cashbook_report_test.go#L112-L155`: the report response is `Cache-Control: no-store`, a user scoped only to another period receives 403, and the authorized period's totals/breakdowns are isolated across currencies and account/category/month dimensions.
- Exact-head CI run `51734774102` on PR #562 passed Web, Go API/database, and real-API Browser E2E (3/3); the integration test is part of the Go API/database suite.
- Historical count at that checkpoint: 61 PASS / 539 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE; superseded by the 63 PASS / 537 UNVERIFIED snapshot above.
## 25 Desember 2026 — PR #567 post-merge validation and OWB-183 closure

- PR #567 is merged as `811bc7f0f4dca2311b5f73611cc4a86b62a4e50b`; exact-head run `51738712051` and post-merge push run `51739840988` both passed all three jobs: Web, Go API/database, and real-API Browser E2E.
- OWB-183 is now PASS. Failure injection on the required audit insert returns HTTP 503 and proves atomic rollback of request state, Cashbook transaction/event, Fund Request event, and audit row.
- Backlog count is 62 PASS / 538 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. UNVERIFIED remains an evidence state, not a confirmed defect.
## 25 Desember 2026 — OWB-200 Budget vs Actual report evidence reconciliation

- OWB-200 is PASS based on `finance_budget_actual_report_integration_test.go#L16-L85` and `finance_budget_actual_report.go#L13-L110`: response is `no-store`; users without the requested period assignment receive 403; report totals isolate currency/category, and reversal-aware actuals are included.
- Exact-head PR #562 CI run `51734774102` passed Web, Go API/database, and real-API Browser E2E (3/3); the PostgreSQL integration test is part of the Go API/database suite.
- Backlog count becomes 63 PASS / 537 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. Only OWB-200 is promoted; related acceptance units remain independent.

## 25 Desember 2026 — PR #568 merged: Cashbook event failure rollback

- PR #568 merged as `76164615282c15fadf2a5da02ab99987e9e5617e` from exact head `cd5f1dcdd45478dae60912ac5cdb9a8a9326fb8b`.
- Exact-head CI run `51740660534` passed all three jobs: Web, Go API/database, and Browser E2E with real Go API/PostgreSQL. Post-merge push CI run `51741292230` passed all 3 jobs.
- The integration test injects a failure on `finance.cashbook_events` and verifies HTTP 409 plus atomic rollback of request status, Cashbook transaction/event, Fund Request event, and audit event.
- OWB-183 and OWB-184 are PASS. Backlog: 62 PASS / 538 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE.
## 25 Desember 2026 — PR #569 merged and Cashbook currency guard follow-up

- PR #569 merged as `e422ac8009cacdc05d216d7d35b0c5aaf9fd4c74`; exact-head run `51741881227` passed Web, Go API/database, and real-API Browser E2E (3/3). Post-merge run `51742553662` is in progress and must be verified.
- PR #569 adds PostgreSQL integration checks for zero/negative amounts, lowercase/non-alphabetic currency codes, invalid direction, and invalid income/outflow shape. These tests exercise existing schema checks only; no currency allowlist or account-code defaults were invented.
- OWB-200 is PASS based on Budget vs Actual report `no-store`, cross-period authorization, currency/category isolation, and reversal-aware actuals. Backlog count: 63 PASS / 537 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE.
- PR #570 was closed as superseded because its base moved while PR #569 merged. The same currency-guard implementation was recreated on current `main` as PR #571 (`fix/finance-cashbook-disbursement-currency-guard-main`) to ensure the exact base and full CI are validated.
- PR #571 contains migration `00055`, a database trigger currency-match guard, its PostgreSQL rollback regression, and the period-closure inventory update. Earlier-head CI run `51742894735` is queued; the latest head adds an explicit post-rollback state/ledger assertion and requires fresh exact-head CI before merge.


## 25 Desember 2026 — PR #571 merged: Cashbook disbursement currency integrity

- PR #571 merged as `14535f4b1a0b5093e306bab8fe9f8067ec887cb3` from exact head `5b19d05c88a29b7e41264471d647567466c41939`; GitHub confirms PR state CLOSED and merged.
- Exact-head workflow run `51742970302` completed SUCCESS 3/3: Web checks, Go API/database, and Browser E2E with real Go API/PostgreSQL. The browser suite completed the real-API test step successfully.
- Migration `00055` now enforces that a Fund Request Cashbook disbursement matches the currency of its linked approved budget revision, in addition to existing source/status/amount/period and append-only/reversal invariants. The PostgreSQL regression verifies mismatched-currency rejection and savepoint rollback.
- Post-merge workflow lookup for merge commit `14535f4b1a0b5093e306bab8fe9f8067ec887cb3` returned no run at the time of this update; do not label post-merge CI passed until a matching run is found and all 3 jobs are confirmed.
- PR #569 post-merge run `51742553662` is confirmed SUCCESS 3/3.
- Backlog remains 63 PASS / 537 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. PR #571 closes an invariant gap, but no additional backlog row is promoted without item-specific evidence mapping.
- Root `progress.md` remains absent; this file remains the sole progress record.


## 25 Desember 2026 — PR candidate: consistent Cashbook report snapshot

- Source audit found that Cashbook report totals, account/category breakdown, and monthly aggregates were read by three independent `*sql.DB` queries. Concurrent append-only ledger inserts could therefore make one response contain dimensions from different PostgreSQL snapshots.
- Candidate branch `fix/finance-cashbook-report-consistent-snapshot` changes the handler to execute all three reads in one read-only `REPEATABLE READ` transaction and commits only after all result sets have been consumed.
- Adds a PostgreSQL integration regression for stable snapshot visibility while a second connection appends a ledger row.
- This is a consistency fix only; it does not alter accounting policy, currency allowlists, account codes, roles, or production grants. Exact-head CI and review are required before merge.

## 25 Desember 2026 — PR #572 merged: Cashbook report snapshot consistency

- PR #572 merged successfully as `06ee8904ee69d8dbc87ee9eca1e8b963eb537a13` from exact head `db6a1bd5ca81c4a54c6860920e198a04f3956ed7`; GitHub confirms PR state CLOSED and merged.
- Exact-head CI run `51743991090` completed SUCCESS 3/3: Web checks, Go API/database, and Browser E2E with real Go API/PostgreSQL. The Browser E2E job completed its real-API browser test step successfully.
- Cashbook report totals, account/category breakdowns, and monthly aggregates now execute in one read-only PostgreSQL REPEATABLE READ transaction. A PostgreSQL integration regression verifies stable snapshot visibility while another connection appends a ledger row.
- No accounting policy, account-code defaults, currency allowlist, role grants, or production settings were changed. Backlog remains 63 PASS / 537 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE; no additional OWB row is promoted without item-specific evidence mapping.
- Post-merge workflow lookup for merge commit `06ee8904ee69d8dbc87ee9eca1e8b963eb537a13` returned no matching push run at verification time; do not label post-merge CI passed until a matching run is found and all three jobs are confirmed.
- PR #571 post-merge run `51743696457` is recorded as successful; verify the job list before relying on it as a 3/3 result.
- Root `progress.md` remains absent; this file remains the sole progress record.


## 25 Desember 2026 — PR #573 merged: Finance Core current-state reconciliation

- PR #573 merged as `eff7d4781855078c4eb2cd7e177db255e40da339` from exact head `50a2546a00c1532f24cd936a5c3b74991ef79893`; GitHub confirms CLOSED and merged.
- Exact-head CI run `51745122484` passed all 3 jobs: Web checks, Go API/database, and Browser E2E with real Go API/PostgreSQL. The real-API browser test step completed successfully.
- `docs/07-implementation/m2.4-finance-core.md` now reconciles current merged capabilities (manual Cashbook income, Fund Request-to-Cashbook disbursement, income reversal, Cashbook reporting, Budget vs Actual) against work that remains incomplete or gated: dues policy, Midtrans (deferred), bank/cash reconciliation (not approved), formal report review/versioning, closeout/handover, role-scoped dashboards, and production operational evidence.
- `docs/PROJECT_PROGRESS.md` records the Cashbook history period-scope regression: cross-period transaction-ID substitution returns 404, valid history is period-scoped, and the response is `no-store`.
- No runtime code, schema, permissions, role grants, account-code defaults, payment configuration, or business policy changed. Backlog remains 63 PASS / 537 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE.
- Post-merge push CI for `eff7d4781855078c4eb2cd7e177db255e40da339` was not yet returned by workflow lookup; verify before recording post-merge success. Root `progress.md` remains absent; this document remains the sole progress record.


## 25 Desember 2026 — Exact Cashbook BIGINT values (PR #574)

- Identified that the Cashbook list API serialized PostgreSQL `BIGINT` transaction amounts as JSON numbers while browser JavaScript consumed them as `number`; values above `Number.MAX_SAFE_INTEGER` could be rounded in the UI.
- PR #574 (`https://github.com/OWEBCN/OSISWEB/pull/574`) changes only the read contract: ledger transaction `amount` is returned as a base-10 decimal string. The web workspace uses `BigInt` for exact formatting, amount ordering, currency summaries, and CSV values.
- PostgreSQL-backed Cashbook read integration adds an isolated `vault` account entry of `9007199254740993` and asserts both `amount` and `running_balance` remain exact strings, while existing period scope and ordinary balances remain covered. Cashbook report integration adds two `BIGINT`-maximum entries and asserts `SUM(bigint)` is returned exactly as `18446744073709551614` rather than overflowing or rounding.
- Manual-income form retains its existing safe-integer input validation; no new business maximum, currency minor-unit rule, schema change, role grant, payment-provider configuration, or financial policy is introduced.
- PR #574 exact-head validation is pending for the final branch head; do not merge until all 3 exact-head jobs pass and PR head/base/state/mergeability are reverified.


## 25 Desember 2026 — PR #574 merged: exact Cashbook BIGINT amounts

- PR #574 merged as `4f94956f79f2c24864ef0da6cdbd303e1e059200` from exact head `8807bfec4643189fb662f674a3d7f883e25dd194`; GitHub confirms CLOSED and merged.
- Exact-head CI run `51746766197` completed SUCCESS 3/3: Web checks, Go API/database checks, and real-API Browser E2E with PostgreSQL. The Browser E2E job completed its real-API browser test step successfully.
- Cashbook transaction amount is serialized as an exact base-10 string. UI uses `BigInt` for formatting, sorting, summaries, and CSV. PostgreSQL integration verifies `9007199254740993` and report aggregate `18446744073709551614` exactly.
- No schema, currency/minor-unit policy, business cap, role grants, payment provider, or finance workflow policy changed. Backlog remains 63 PASS / 537 UNVERIFIED; no additional acceptance row is promoted without item-specific evidence.
- Post-merge push CI lookup for merge commit `4f94956f79f2c24864ef0da6cdbd303e1e059200` returned no run at the time of update; verify later before recording post-merge success. `docs/PROJECT_PROGRESS.md` remains the single progress source.


## 25 Desember 2026 — PR #574 post-merge CI terverifikasi

- Push workflow run `51747265129` untuk merge commit `4f94956f79f2c24864ef0da6cdbd303e1e059200` selesai dengan SUCCESS 3/3: Web checks, Go API/database, dan Browser E2E dengan Go API + PostgreSQL nyata.
- Run `51747302201` untuk commit progress `20086448a396c91585cdb087c0d2fbb670132fdc` dan run `51747478044` untuk snapshot berikutnya masih menjalankan Browser E2E; Go API/database dan Web checks telah selesai SUCCESS pada keduanya ketika diverifikasi.
- Tidak ada perubahan runtime atau promosi backlog pada pembaruan status ini.


## 25 Desember 2026 — Post-merge dan progress CI seluruhnya lulus

- PR #574 post-merge push run `51747265129`: SUCCESS 3/3 (Web, Go API/database, real-API Browser E2E).
- Progress commit `20086448a396c91585cdb087c0d2fbb670132fdc`, run `51747302201`: SUCCESS 3/3.
- Snapshot commit `8f51187cb0e8eea369cb66d09d7a57d8020fb408`, run `51747478044`: SUCCESS 3/3.
- Ketiga Browser E2E job telah menyelesaikan langkah `Run real API browser tests`; tidak ada job yang tersisa berjalan pada pemeriksaan ini.
- Audit evidence read boundary mengonfirmasi creator-bound upload-session status (same-period non-creator 404, unrelated-period actor 403), session status `no-store`, tanpa storage object ID; upload content juga creator-bound dan tidak mengubah session atau menulis success audit saat ditolak. Private download mengharuskan fresh authorization, hanya versi clean, no-store/referrer/nosniff, dan audit issuance. OWB-203/208/211/216 tetap UNVERIFIED karena object-storage reconciliation serta bukti object identity end-to-end belum dipetakan tuntas; tidak ada promosi PASS.


## 25 Desember 2026 — Candidate PR: exact Budget Line and Fund Request amounts

- Source audit found two additional `BIGINT` read paths still returning JSON numbers: `finance.budget_lines.planned_amount` and `finance.fund_requests.requested_amount`. Their browser workspaces used JavaScript `number` for display, sorting, and aggregation, creating the same precision-loss class fixed for Cashbook in PR #574.
- Candidate branch `fix/finance-budget-fund-request-bigint-amounts` changes those list response fields to base-10 strings and uses `BigInt` for exact display, sorting, visible totals, and CSV values. Existing safe-integer form input validation remains unchanged.
- PostgreSQL-backed read integration fixtures use values above `Number.MAX_SAFE_INTEGER` and assert exact decimal-string responses for both resources.
- No schema, amount cap, currency/minor-unit policy, rounding, account-code default, permission, role grant, or payment-provider setting changes. Exact-head CI and review are required before merge.


## 25 Desember 2026 — PR #575 merged: exact Budget Line and Fund Request amounts

- PR #575 (`fix(finance): preserve exact budget and fund request amounts`) merged ke `main` sebagai `23ec1449b0b9671740e0ef3f81b0eb1cfeacb007`; exact head `1359a6e7f7a7f955c98b55141cad5f5ec7d293d5`.
- Exact-head CI run `51749260623` SUCCESS 3/3: Web checks, Go API/database (termasuk PostgreSQL-backed amount read assertions), dan Browser E2E dengan Go API + PostgreSQL nyata.
- API Budget Line `planned_amount` dan Fund Request `requested_amount` kini berupa decimal strings. Workspace Budget/Fund Request memakai `BigInt` untuk rendering, sorting nominal, total terlihat, dan CSV; amount fields pada audit snapshots juga disimpan sebagai decimal strings. Regression tests memakai `9007199254740993` dan memverifikasi string tepat.
- Dua run perantara menemukan dan memperbaiki (a) target TS yang tidak mendukung literal `0n`—diganti `BigInt(0)`—dan (b) fixture besar yang dipakai bersama tes laporan/pencairan; fixture diisolasi agar perilaku laporan dan pencairan tetap menguji nominal normal. Run final di atas lulus.
- Tidak ada perubahan schema, business amount cap, currency/minor-unit atau rounding policy, account-code default, permission, role grant, atau payment-provider configuration. Form input tetap memiliki safe-integer validation yang sudah ada; penerimaan full-int64 via browser belum diubah. OWB-163..168, OWB-171..176, dan OWB-179 tetap UNVERIFIED secara keseluruhan karena acceptance sign/currency/rounding/idempotency/reversal/audit/privacy belum seluruhnya dibuktikan oleh perubahan ini.
- Post-merge push CI run `51749831718` queued pada saat pencatatan; hasilnya harus diverifikasi sebelum menyatakan post-merge pipeline lulus.


## 25 Desember 2026 — Follow-up candidate: exact full-range BIGINT write inputs

- PR #575 closed the read-side precision gap. Follow-up source review identified that Budget Line and Fund Request web forms still converted entered amount text through JavaScript `Number` and rejected values above `Number.MAX_SAFE_INTEGER`, despite the API/database using signed `BIGINT`.
- Candidate branch `fix/finance-bigint-write-inputs` adds a strict JSON integer decoder accepting legacy numeric JSON and exact decimal strings, sends input strings from both web forms, and validates the signed `BIGINT` range using `BigInt` without a business amount cap. PostgreSQL integration coverage checks the maximum signed BIGINT for Budget Line and decimal-string Fund Request input.
- No currency/minor-unit or rounding policy, schema, account code, role grant, or payment provider is changed. Exact-head CI is required before merge.


## 25 Desember 2026 — PR #575 post-merge verification complete; PR #576 open

- PR #575 post-merge push run `51749831718` SUCCESS 3/3 and progress-document commit run `51749885803` SUCCESS 3/3.
- PR #576 (`fix(finance): accept exact full-range BIGINT amount inputs`) is open at exact head `585fd4c7b4bdf7fe1865f2dc1d8062ce6cbdba9e`; exact-head CI run `51750409369` is running. The branch accepts exact decimal strings in the Budget Line and Fund Request write APIs while preserving legacy numeric JSON clients.
- PR #576's PostgreSQL test exercises the maximum signed BIGINT for Budget Line and string input for Fund Request. It also tests decoder rejection of overflow, decimal, exponent, empty, whitespace, null, boolean, and array inputs.


## 25 Desember 2026 — PR #576 merged: exact full-range BIGINT write inputs

- PR #576 (`https://github.com/OWEBCN/OSISWEB/pull/576`) merged ke `main` sebagai `c519a6e6b8c7198471793417a0c0f0c3548097e3` dari exact head `94fbfb3f4a56b34ba27c5c3c38549c6059a2154b`; GitHub mengonfirmasi state CLOSED dan merged.
- Exact-head CI run `51750574776` selesai SUCCESS 3/3: Web checks (termasuk browser E2E), Go API/database, dan Browser E2E dengan Go API + PostgreSQL nyata. Langkah `Run real API browser tests` sukses.
- Budget Line dan Fund Request kini menerima decimal-string yang presisi untuk amount write, dengan kompatibilitas JSON integer untuk klien lama. UI mengirim teks nominal mentah dan memvalidasi signed BIGINT dengan `BigInt`, tanpa melewati JavaScript `Number`. Decoder menguji endpoint signed BIGINT, overflow, decimal, exponent, dan tipe JSON yang tidak valid; PostgreSQL integration menguji Budget Line `9223372036854775807`.
- Tidak ada business cap, schema, currency/minor-unit/rounding policy, account-code default, permission, role grant, atau payment-provider configuration yang ditambahkan.
- Post-merge push workflow untuk merge commit belum ditemukan pada lookup pertama; verifikasi ulang sebelum menyatakan post-merge CI lulus. Backlog tetap 63 PASS / 537 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE; tidak ada OWB acceptance yang dinaikkan hanya berdasarkan perbaikan batas serialisasi/input ini.
- Progress file diperbarui setelah merge. CI commit dokumentasi dan post-merge CI PR #576 harus diverifikasi terpisah.

## 25 Desember 2026 — PR #576 post-merge verified; PR #577 E2E follow-up

- PR #576 merge commit `c519a6e6b8c7198471793417a0c0f0c3548097e3` post-merge push CI run `51751696913` telah selesai SUCCESS 3/3: Go API/database, Web checks, dan Browser E2E dengan Go API + PostgreSQL. Semua job completed-success.
- PR #577 exact head sebelumnya `d6e05f2b04539f364c0d8391c5fe796378f90c6b`, run `51753096163`: Web checks dan Go API/database SUCCESS; real-API Browser E2E FAILURE pada assertion `getByText(description + "-overflow").toHaveCount(0)`. Log memperlihatkan validasi BIGINT tampil benar, tetapi selector teks juga menemukan nilai yang masih berada di form, bukan transaksi ledger. Jadi assertion tersebut tidak menguji keadaan persistence dengan benar.
- Assertion diganti menjadi pemeriksaan baris ledger untuk memastikan transaksi overflow tidak tersimpan. Perbaikan tes commit `c67c06b4f6e35882fc72e7f62763cd5f2248dbba`; progress branch PR #577 juga mencatat diagnosis dan retry pada commit `fd06ef79e235d28b27a6a8f29313623561b521a4`.
- PR #577 tetap OPEN dan belum di-merge. CI exact-head untuk head dokumentasi/tes terbaru belum muncul pada saat pencatatan; wajib menunggu Web checks, Go API/database, dan real-API Browser E2E sukses pada exact head yang sama sebelum merge. Backlog tidak dinaikkan hanya dari perubahan nominal ini.

## 25 Desember 2026 — PR #577 merged: exact Cashbook income BIGINT input

- PR #577 (`fix(finance): preserve exact Cashbook income BIGINT input`) merged ke `main` sebagai `4bab790a5c1596695c4f2e4638d8a48f0da43ff9` dari exact head `b0ce99da00f19dfe0a3ea710a9ebb78676cdfc99` setelah GitHub mengonfirmasi branch mergeable.
- Exact-head CI run `51754412086` SUCCESS 3/3: Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL nyata. Log langkah real-API browser tests mengonfirmasi **24 passed (2.7m)**.
- Form Cashbook income kini mempertahankan input nominal sebagai teks desimal dan memvalidasi signed BIGINT dengan `BigInt`; API menerima decimal-string secara eksak sambil mempertahankan kompatibilitas JSON integer lama. PostgreSQL integration memverifikasi nilai maksimum `9223372036854775807` tersimpan persis dan overflow ditolak. Browser E2E memverifikasi overflow tidak masuk ledger dan nilai maksimum dapat diposting.
- Tidak ada business cap, schema, currency/minor-unit/rounding policy, account-code default, permission, role grant, atau payment-provider configuration yang ditambahkan. Post-merge push CI untuk merge SHA ini masih harus ditemukan/diverifikasi; jangan menganggapnya lulus hanya dari exact-head CI.
- Backlog acceptance tidak dinaikkan hanya dari perbaikan serialisasi/input nominal ini. Status audit Finance/evidence dan fitur MVP lainnya tetap mengikuti bukti per item.

## 25 Desember 2026 — Finance/evidence source sweep after PR #577

- Read-only handler sweep on current `main` rechecked 8 Budget mutation handlers, 8 Fund Request mutation handlers, 2 Cashbook mutation handlers, and 6 user-driven evidence mutation handlers. All 24 of those transaction-owning paths acquire the authoritative writable-period lock before their business-row writes. The sole evidence mutation helper outside that count is `releaseFinalizationLease`, a narrow token-bound system cleanup path for the scanner finalization lease; it is not a general user mutation path.
- Cashbook report and Budget vs Actual report APIs return aggregate BIGINT/numeric totals as decimal text and set `Cache-Control: no-store`; their web views use `BigInt` for exact formatting and aggregation. No additional JavaScript floating-point amount coercion was found in the inspected Finance report views after PR #577.
- Evidence download handler binds version, evidence item, Fund Request, and period in one scoped query; only `scan_status='clean'` versions can receive a short-lived private presigned URL. Response is `no-store`, `no-referrer`, and `nosniff`, and URL issuance is audited. This does not prove object-storage reconciliation or existence/retention of every object, so OWB-208 and related storage reconciliation acceptance remain UNVERIFIED.
- No additional backlog status was raised: sign/currency/rounding policy, bank reconciliation, reversal workflow acceptance, object-storage reconciliation, production DB grants, and production scanner/storage operations still require their own evidence or explicit decisions.


## 25 Desember 2026 — PR #577 post-merge CI terverifikasi

- Push workflow run `51755052098` untuk merge commit PR #577 `4bab790a5c1596695c4f2e4638d8a48f0da43ff9` selesai SUCCESS 3/3.
- Ketiga job terverifikasi completed-success: Web checks (type check, production build, browser E2E), Go API and database checks (migrations, tests, vet), serta Browser E2E dengan Go API dan PostgreSQL nyata (migrations, seeded test account, API readiness, dan real API browser tests).
- Dengan ini, exact-head CI PR #577 (`51754412086`) dan post-merge push CI (`51755052098`) sama-sama terverifikasi lulus. Lookup workflow berikutnya pada merge SHA tidak menunjukkan run tambahan; status yang dapat diklaim adalah dua run sukses tersebut.
- Tidak ada perubahan runtime, backlog acceptance, kebijakan Finance, role grant, atau konfigurasi Midtrans/infrastruktur pada pembaruan verifikasi ini.


## 25 Desember 2026 — Evidence authorization/object binding audit (OWB-203, OWB-211)

- Read-only source and PostgreSQL integration-test audit verified creator binding for upload-session status reads and content uploads. A same-period actor with the same `finance.fund_request.create` capability but not the session creator receives 404; the session remains in `created`, and no success audit is emitted.
- Upload-session status reads return no-store metadata and omit the private storage object UUID. An unrelated-period actor receives 403 and cannot infer the session ID.
- Private-download integration tests verify the exact period → Fund Request → evidence item → evidence version chain, reject cross-period substitutions, deny a caller assigned only to another period, allow only a clean version, return no-store/no-referrer/nosniff, omit storage object identity, and audit the single successful URL issuance. Revoking the caller's permission prevents subsequent URL issuance.
- The test suite does not establish R2 production availability, object/database orphan reconciliation, backup/restore, or retention/destruction operations. Those remain UNVERIFIED and were not conflated with authorization proof.
- Backlog items OWB-203 and OWB-211 are marked PASS with direct code/test evidence. No application runtime, permissions, schema, storage provider configuration, or production role grant changed.


## 25 Desember 2026 — R2 storage documentation reconciled with implemented API lifecycle

- Replaced the stale 'Required next slices' checklist in `m2.4-r2-storage.md`, which still described authenticated upload sessions, API-gateway byte limits, byte-derived validation, scanner integration, and private downloads as future work even though those slices are already implemented.
- The revised section separates implemented code paths from the remaining deployment/operations gates: private R2 provisioning and least-privilege token, ClamAV isolation/freshclam/monitoring, target-environment smoke tests, object/database reconciliation, production DB privilege attestation, backup/restore, and retention/legal-hold/dual-approval destruction.
- Clarified that ClamAV is already the approved scanner choice; deployment and operations—not provider selection—remain gated. No infrastructure values, credentials, worker, role grant, or automatic deletion behavior were introduced.

## 25 Desember 2026 — PR #578 merged: evidence authorization boundaries

- PR #578 (`docs(finance): verify evidence authorization boundaries`) merged to `main` as `af040aee74488bb76fd8d5be8b26c5eda6350415` from exact head `a6bda96811169659c8136ec5121112c3bdb0c451`; GitHub confirms CLOSED and merged.
- Exact-head workflow run `51760717456` completed SUCCESS 3/3: Web checks, Go API/database, and Browser E2E with real Go API + PostgreSQL. All three jobs completed successfully.
- OWB-203 and OWB-211 are PASS on the specific PostgreSQL-backed authorization evidence documented in the preceding audit entry. The 600-item backlog is now 65 PASS / 535 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. UNVERIFIED is not a confirmed defect.
- Production R2 provisioning, object/database reconciliation, production ClamAV operations, DB privilege attestation, backup/restore, retention, legal holds, and dual-approval destruction remain UNVERIFIED. Successful ephemeral CI does not prove production readiness.
- The merge SHA did not return a separate push workflow run in the immediate post-merge lookup; exact-head PR CI is verified, post-merge push CI is not claimed. Recheck the merge SHA before claiming post-merge success.


## 25 Desember 2026 — Authorization proof: protected roles and self-operation denial

- Re-audited `apps/api/internal/authz/assignments_integration_test.go`. PostgreSQL integration tests prove self-role assignment is denied, protected `pembina` assignment is denied, self-revocation is denied, and ordinary revocation of a protected `pembina` assignment is denied. The denial events carry explicit reason codes.
- Marked only OWB-070 PASS with direct test references. This does not create or grant roles, and does not implement a protected-role provisioning bypass.
- CI for the preceding progress snapshot commit `078732f461bbf63af9d40382924fba1caf1150bf` completed SUCCESS 3/3 in run `51763282172`; real API/PostgreSQL Browser E2E reported 24 passed (2.4m). The three jobs were Web checks, Go API/database, and Browser E2E.
- Current backlog after this evidence-only change: 600 items, 66 PASS / 534 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. No runtime code, permissions, schema, or production configuration changed.


## 25 Desember 2026 — Finance report workflow exact-head validation

- Closed stale PR #580 after its Browser E2E found one ambiguous Playwright label locator; retained all feature commits on the source branch, fixed all matching `Periode` locators to use exact label matching, and reopened the work as PR #581.
- PR #581 exact head `64fd3c3c1095785e209ff0db677012097642057a`; CI run `51769378769` completed SUCCESS 3/3: Web checks, Go API/database (including migration and integration tests), and real API/PostgreSQL Browser E2E.
- Reviewed PostgreSQL-backed evidence and marked OWB-193 (separation of duties/state transitions), OWB-194 (period-first lock and archived write rejection), and OWB-199 (audit actor, immutable history, failed-audit rollback) PASS. OWB-200 remains PASS with additional report-workflow no-store/cross-period evidence. Branch backlog is 69 PASS / 531 UNVERIFIED; main remains 66 / 534 until merge.
- Report snapshot explicitly remains limited to Cashbook and approved Budget vs Actual. Dues/member payment status, bank reconciliation, report export/review calendar, production role grants, and production database/storage controls remain outside this verified increment.


## 25 Desember 2026 — PR #581 merged: versioned Finance report workflow

- PR #581 merged ke `main` sebagai `fe64846e0581329889e182ef515608d3f100ed1a` dari exact head `fb65415577574c10de65d6855bed70f3e024f440`; GitHub mengonfirmasi CLOSED dan merged.
- Exact-head CI run `51770095131` lulus 3/3: Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL nyata. Run post-merge push `51804996410` sudah terbuat dan masih berjalan pada saat catatan ini diperbarui; hasilnya belum boleh diklaim.
- Workflow menyediakan snapshot/version/event report per periode, urutan Bendahara → Ketua → Pembina, endpoint prepare/submit/review/decision/history, UI, default-deny permission catalog, serta pengujian PostgreSQL dan real-API browser. Tidak ada production role grant.
- Backlog di `main` sekarang 600 item: 69 PASS / 531 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. OWB-193, OWB-194, OWB-199 kini terhitung pada main setelah merge.
- Batas yang masih terbuka: snapshot belum memasukkan dues/member payment dan bank reconciliation; CSV/Excel/PDF export belum diselesaikan; belum ada bukti snapshot content assertions dengan dataset Cashbook/Budget non-empty; closeout/handover dan production operational readiness belum selesai. Midtrans tetap ditunda.
- PR #580 tetap closed tanpa merge; perbaikan selector digabung lewat PR #581. Tidak ada klaim bahwa seluruh Finance MVP atau seluruh proyek OWEB selesai.


## 25 Desember 2026 — Post-merge CI and documentation CI confirmed

- PR #581 post-merge push CI run `51804996410` completed SUCCESS 3/3 (Go API/database, Web checks, Browser E2E with real Go API + PostgreSQL).
- Main-branch backlog reconciliation commit CI run `51805110973` completed SUCCESS 3/3; progress snapshot commit CI run `51805117369` completed SUCCESS 3/3.
- Corrected the forward-looking backlog count in the work plan from the stale historical 59/541 to the verified current 69/531. Historical dated entries remain unchanged as records of their original baselines.
- PR #582 adds non-empty Cashbook and approved Budget fixture data and asserts exact snapshot totals, currency balance, and Budget vs Actual variance. It merged as `36129ac1502e9b3b9500eb6baffac7e8bcfcabf8` from exact head `bd974208cf136a0bbe028ea225033a05d8c1789d` after exact-head CI run `51805376255` passed 3/3 (Web, Go API/database, real-API Browser E2E). Post-merge push CI run `51806615287` was queued at the time of this update; do not claim it passed until verified.


## 25 Desember 2026 — PR #582 merged: non-empty Finance snapshot assertions

- PR #582 merged to `main` as `36129ac1502e9b3b9500eb6baffac7e8bcfcabf8` from exact head `bd974208cf136a0bbe028ea225033a05d8c1789d`.
- Exact-head CI run `51805376255` completed SUCCESS 3/3: Web checks, Go API/database, and Browser E2E with real Go API + PostgreSQL.
- The PostgreSQL integration test now seeds one Cashbook income, one Cashbook outflow, and a genuinely approved Budget revision; assertions verify exact income/outflow totals, IDR balance, planned amount, actual amount, and variance in the immutable snapshot.
- No runtime behavior, schema, authorization, business-policy defaults, or production role grants changed; this is stronger content-level integration evidence.
- Post-merge push CI run `51806615287` completed SUCCESS 3/3 (Go API/database, Web, real-API Browser E2E).
- Export gap clarified: the Cashbook aggregate page already has CSV export. Excel/XLSX and PDF export are not implemented on that page. The versioned report workflow currently exposes a snapshot JSON view, not a formal CSV/XLSX/PDF export. Do not mark all report export acceptance complete.


## 25 Desember 2026 — Cashbook export increment opened as PR #583

- PR #582 post-merge push CI run `51806615287` completed SUCCESS 3/3.
- PR #583 opened from exact head `3b226606d35803fb4379c3db607132dbeefe7743`: [Excel and PDF Cashbook report exports](https://github.com/OWEBCN/OSISWEB/pull/583). Exact-head CI run `51807172672` is queued at this snapshot; merge is gated on all three jobs.
- Existing Cashbook CSV export was already present. PR #583 adds a scoped XLSX export endpoint with three worksheets, exact decimal-string amounts, inline-string cells (formula-injection resistance), filter parity, and a 10,000 aggregate-row cap. It adds browser print/save-as-PDF controls with print styles; PDF is produced by the user's browser print flow, not a server-side PDF service.
- Tests added for XLSX package structure, large exact aggregates, inert formula-like strings, period authorization/no-store, and browser download. This increment does not yet add XLSX/PDF for Budget vs Actual or exports for the versioned report workflow.
- Current backlog count remains 600 items / 69 PASS / 531 UNVERIFIED. No work-item status is changed by this export implementation until merged and evidenced.


## 25 Desember 2026 — PR #583 merged: Cashbook Excel and browser PDF export

- PR #583 (https://github.com/OWEBCN/OSISWEB/pull/583) merged to main as `2dcc8ae252fd1b751e69077d747882af71216a32` from exact head `3b226606d35803fb4379c3db607132dbeefe7743`; GitHub confirmed CLOSED and merged.
- Exact-head CI run `51807172672` completed SUCCESS 3/3: Web checks, Go API/database checks, and real API + PostgreSQL Browser E2E. The Browser E2E includes XLSX download verification; all jobs completed successfully.
- The Cashbook report now supports scoped XLSX export with Summary, Account/Category, and Monthly sheets; decimal amounts remain exact text, cells are inert inline strings, visible filters are applied, and exports are bounded to 10,000 aggregate rows. The browser UI also offers print/save-as-PDF; this is native browser print, not a server-side PDF generator.
- No schema, business-policy defaults, permission grants, role grants, or infrastructure configuration changed. Export for Budget vs Actual and the versioned report workflow remains outstanding.
- Post-merge push CI run `51808403154` was queued/in progress at verification time. Do not claim post-merge CI success until all three jobs complete successfully.
- Backlog remains 600 work items / 69 PASS / 531 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. No acceptance status is raised by this export increment alone.


## 25 Desember 2026 — PR #583/#584 export verification; PR #585 opened

- PR #583 post-merge push CI run `51808403154` completed SUCCESS 3/3 (Web checks, Go API/database, and Browser E2E with real Go API + PostgreSQL).
- PR #584 (`feat(finance): export immutable versioned report snapshots`) merged to main as `6facc38e36bf3969229c9135f56c81da2cda88c3` from exact head `e49ee54cbf87709baf7d755264400ec0b6889c93`. Exact-head CI run `51808514453` completed SUCCESS 3/3. It adds period-scoped XLSX export of an exact immutable version, inline-string cells, row bounds, no-store, and browser print/save-as-PDF controls. Post-merge push CI run `51809174095` was still in progress at this update; verify before claiming success.
- PR #585 (`https://github.com/OWEBCN/OSISWEB/pull/585`) opened for Budget vs Actual XLSX export and browser print/save-as-PDF. It reuses the existing dual permission scope (`finance.budget.read` + `finance.cashbook.read`), same report query and filters (currency/category/coverage), exact amount strings, bounded formula-safe workbook, and PostgreSQL integration assertions for no-store, invalid filter, and cross-period denial. Exact-head CI run `51809285306` is in progress; do not merge until all three jobs pass on the exact head.
- The three primary Finance report surfaces now have a path to CSV/XLSX/PDF: Cashbook exports (PR #583), immutable versioned report snapshots (PR #584), and Budget vs Actual (PR #585 pending). PDF is browser-native print/save-as-PDF, not a server-side PDF generator.
- Backlog remains 600 items / 69 PASS / 531 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE. Export implementation does not by itself close bank reconciliation, dues policy/workflow, closeout/handover, or production operational readiness.


## 25 Desember 2026 — CI status refresh (exact current heads)

- PR #584 post-merge push CI run `51809174095`: Web checks and Go API/database checks completed SUCCESS; real API/PostgreSQL Browser E2E was still in progress at the latest poll. Exact-head PR CI remains SUCCESS 3/3.
- PR #585 branch received a real-API browser download assertion and now has exact head `378506a0c992789166803ec67422e8e811a9cf2d`. Exact-head CI run `51809440779`: Web checks SUCCESS and Go API/database SUCCESS; Browser E2E is still running (API readiness step in progress). The earlier run `51809285306` targets the previous head and is not sufficient for merge. Do not merge until run `51809440779` passes all three jobs on the current exact head.
- Main progress-document push CI run `51809347189`: Web checks and Go API/database checks SUCCESS; Browser E2E remained in progress at the latest poll.


## 25 Desember 2026 — verified update after PR #586

- **PR #583:** merged; Cashbook has CSV, XLSX, and browser-native print/save-as-PDF.
- **PR #584:** merged; immutable versioned Finance report snapshots have XLSX and browser-native print/save-as-PDF. **CSV export is still missing on this surface**; earlier wording that all three report surfaces had CSV/XLSX/PDF was inaccurate and is corrected here.
- **PR #585:** merged as `95e1f7b6165c9d96012bcf66605926185c8463aa`; exact-head CI run `51809440779` passed 3/3 and post-merge push CI run `51810609632` passed 3/3. Budget vs Actual has CSV, XLSX, and browser-native print/save-as-PDF.
- **PR #586:** merged as `9cc233e813ed209c12dc8052a54153f53ae9e2c4` from exact head `69713b8b59815ed89315a2d162438067f45c0755`. Exact-head CI run `51811849888` passed 3/3 (Web checks, Go API/database, real API/PostgreSQL Browser E2E). Adds explicit archived-period appointment-history and membership-change-history read routes, scoped to the exact archived period/member and existing `member.read` authorization; no role grants added. It does not implement a general archive browser, archive UI, archived review queue, pagination, or other historical resource families.
- **Post-merge CI for PR #586:** push run `51812611467` was queued and then observed with all three jobs in progress; final result is not yet verified. Do not describe post-merge CI as passed until all three jobs complete successfully.
- **Next Finance export gap:** add CSV for immutable versioned report snapshots, with exact decimal preservation, CSV quoting and spreadsheet-formula-injection mitigation, same period/report/version authorization, no-store headers, integration tests, and UI download action. PDF remains browser-native print/save-as-PDF, not server-generated PDF.
- **Progress boundary:** Finance MVP remains incomplete. Dues policy/workflow, bank reconciliation, closeout/handover, and production operational readiness remain open; Midtrans remains deferred. Backlog last verified at 600 items / 69 PASS / 531 UNVERIFIED; this update does not change that count.


## 25 Desember 2026 — PR #587 and post-merge CI follow-up

- **PR #586 post-merge push CI** run `51812611467`: Web checks SUCCESS; Go API/database SUCCESS; Browser E2E is still running at the latest poll (real API browser tests step). This is not yet 3/3.
- **PR #587 (OPEN):** [versioned Finance report CSV export](https://github.com/OWEBCN/OSISWEB/pull/587), exact head `7c964f4a0072cd23a8cb017d9afb8c269ad49ef7`, exact-head CI run `51812926734`. All three jobs have started; at the latest poll Web dependency install, Go migration, and Browser E2E container initialization were in progress. Do not merge until all three exact-head jobs pass and the PR head is rechecked.
- PR #587 includes a formula-cell sanitizer that preserves signed decimal number strings, RFC 4180 quoting, exact stored snapshot values, cross-period authorization denial, and a CSV download action per immutable version. The sanitizer's escape handling was corrected before the latest CI head.


## 25 Desember 2026 — PR #586/#587 final verification

- **PR #586 post-merge push CI** run `51812611467` completed SUCCESS 3/3. Web checks, Go API/database checks, and real API + PostgreSQL Browser E2E all completed successfully.
- **PR #587 merged** as `70a6503d7adc9fd056d92abd085498ddca6b3f79` from exact head `63bda52483c72fd42e816912f36a0aa5880e2322`. Exact-head CI run `51813122302` completed SUCCESS 3/3 (Web, Go API/database, real API/PostgreSQL Browser E2E).
- PR #587 adds CSV export for an exact immutable Finance report version, same period/report/version scope and existing `finance.report.read` authorization, `no-store`, RFC 4180 quoting, formula-like text neutralization, exact decimal number strings, PostgreSQL-backed cross-period and snapshot-value tests, and per-version UI download.
- **PR #587 post-merge push CI** run `51814025492` is queued/in progress at the latest poll; all three jobs are initializing containers. Post-merge CI is not yet verified 3/3.
- **Finance export status:** Cashbook and Budget vs Actual support CSV, XLSX, and browser-native print/save-as-PDF; immutable versioned report workflow now supports CSV, XLSX, and browser-native print/save-as-PDF. PDF is browser-native print/save-as-PDF, not a server-generated PDF service.
- This closes the previously identified versioned-report CSV gap only. It does not close dues workflow/policy, bank reconciliation, closeout/handover, object-storage reconciliation, or production operational readiness. Midtrans remains deferred. Backlog last verified remains 600 items / 69 PASS / 531 UNVERIFIED; no backlog item is reclassified by this PR without separate acceptance evidence.


## 25 Desember 2026 — Archived personal change-request history slice (PR preparation)

- PR #587 merged as `70a6503d7adc9fd056d92abd085498ddca6b3f79`; exact-head CI run `51813122302` passed 3/3. Post-merge push run `51814025492` is still initializing all three jobs at the latest poll; no post-merge pass is claimed.
- PR #586 post-merge push CI run `51812611467` completed SUCCESS 3/3.
- Current feature branch `feat/member-archived-own-change-request-history` adds `GET /api/v1/organization/periods/{periodID}/member-change-requests/mine`. It is session-authenticated and filters strictly by the real actor's `submitted_by` identity, exact archived period, and existing request/member/period relationships. It does not expose review queue access, other submitters' requests, or archived mutation capabilities.
- PostgreSQL-backed integration coverage is added for own-request inclusion, other-submitter exclusion, pagination metadata/no-store, and denial of active/draft/malformed period identifiers. CI and exact-head verification are pending; this is not yet merged or an acceptance PASS.


## 25 Desember 2026 — PR #588 merged and M4 guide re-opened against current main

- PR #588 merged as `683e5d7b05144bfbf9b78f2f5dd36b8cc3f70c0d`; exact-head CI run `51814887696` SUCCESS 3/3. Adds authenticated submitter-only archived personal change-request history; no reviewer queue, role grant, or archived mutation capability.
- PR #586 post-merge CI `51812611467` and PR #587 post-merge CI `51814025492` completed SUCCESS 3/3.
- M4 usage guide code, docs, and keyboard/browser test were re-ported onto current main in branch `feat/m4-in-app-usage-guide-mainline` to avoid the progress-document merge conflict caused by the earlier PR branch base. The previous PR #589 is superseded; the current-mainline replacement will be opened as PR #590.
- The guide remains a static `/bantuan` practical app-use tutorial with six areas, semantic navigation, keyboard-operable native disclosures, visible focus styling, and explicit privacy/authorization caveats. No formal training, certificate, progress tracking, AI actions, provider choice, mascot naming, new permissions, API, or schema.
- Browser test assertion was fixed after the first run found that the member link was correctly hidden inside a collapsed details section. The test now opens that section before asserting the link.
- Exact-head CI for the replacement branch is pending. Do not merge before all 3 checks pass.


## 25 Desember 2026 — PR #590 merged: M4 in-app usage guide

- PR #590 (`https://github.com/OWEBCN/OSISWEB/pull/590`) merged to `main` as `cfcd2682bd3f2be5fe362563441e02b8eb07629e` from exact head `b8c187e389e627fc2c932e8b9a893fa6783b4b43`.
- Exact-head CI run `51815745567` completed SUCCESS 3/3: Go API/database, real API + PostgreSQL Browser E2E, and Web checks. Merge was performed only after verifying exact head unchanged and all three jobs successful.
- Adds `/bantuan`, an Indonesian static app-use guide with six topics (sign-in/security, Proker, division workspace, Finance, Secretariat, member data), keyboard-operable native disclosures, visible focus styling, and privacy/authorization caveats. Browser tests cover named navigation, keyboard activation, and discoverability.
- No API, schema, permission, role, data-access, AI provider/action, mascot identity, training/certification, or persisted learning-progress changes.
- Post-merge push CI for merge SHA `cfcd2682bd3f2be5fe362563441e02b8eb07629e` was not returned by the immediate lookup; post-merge CI is unverified and must be checked again.
- Milestone M4 remains in progress: this is only the static usage-guide slice, not AI Assistant or PWA. Overall OWEB and Finance MVP remain incomplete. Midtrans stays deferred; dues values and rules remain configurable pending policy decisions. Backlog remains 600 items / 69 PASS / 531 UNVERIFIED until separately reconciled with new acceptance evidence.


## 25 Desember 2026 — CI pascamerge PR #590 dan progress snapshot

- PR #590 merge commit `cfcd2682bd3f2be5fe362563441e02b8eb07629e`: exact-head run `51815745567` SUCCESS 3/3. Post-merge push run `51816499253` masih berjalan pada pemeriksaan terakhir: Web SUCCESS; Go API/database menjalankan test; real API/PostgreSQL Browser E2E menjalankan browser tests. Belum 3/3.
- Pembaruan dokumen progres commit `3edacbdcbf7d55df6661663600a263c3748bfa3c` memicu push run `51816526596`: Web checks telah selesai; Go API/database menjalankan test; Browser E2E sedang menerapkan migrasi. Belum 3/3.
- Tidak ada PR terbuka pada pemeriksaan terakhir. Jangan membuat klaim post-merge CI selesai sebelum dua run ini selesai.
- Audit lanjutan menegaskan archive browser umum tidak boleh dibangun dengan menghapus filter active-period dari endpoint lama. Harus ada period-addressed route, exact membership/resource binding, existing permission scope, pagination stabil, dan UI hanya atas data yang memang diizinkan. Period list API dan review queue arsip belum tersedia/diotorisasi.
- Finance closeout/handover, bank reconciliation, dan period closure tetap tidak aman untuk diaktifkan tanpa policy/authority/trusted Pembina provenance serta bukti writer/worker/database boundary. Midtrans tetap deferred; dues policy tetap configurable dan belum ditetapkan.


## 25 Desember 2026 — bounded member-history pagination (PR preparation)

- Branch `fix/member-history-stable-pagination` extends the existing appointment-history and membership-change-history GET responses with `limit`, `offset`, and filtered `total`; maximum page size is 100 and offset is bounded to 10,000. Invalid values return HTTP 400.
- Both routes preserve the existing active-period or exact archived-period scope, exact member/period binding, `member.read` authorization, read-only behavior, and `no-store`/ `no-cache` headers. No role, permission, data visibility, or schema changes.
- Appointment ordering remains deterministic by start date then appointment ID; membership requests remain ordered by created time then request ID. Count, page rows, and (for membership history) immutable events are read inside one read-only PostgreSQL REPEATABLE READ transaction to prevent count/page/event drift within a response.
- The member detail UI requests 25 rows per history list and adds independent previous/next controls with keyboard focus styling and navigation landmarks.
- PostgreSQL integration coverage checks page metadata, past-end behavior, no duplicate request across adjacent pages, and invalid bounds. Browser E2E checks both pagination controls in the empty-history state.
- **Status:** implementation on branch; exact-head CI and review/merge are pending. This is not yet counted as an acceptance PASS. A general archive browser/catalog remains a separate, policy-scoped capability and is not implied by this pagination work.


## 25 Desember 2026 — PR #591 merged; PR #593 navigation fix in validation

- **PR #591** (`fix(member): add bounded pagination to member history`) merged to `main` as `9a9d3752478f03163c4a554cd8d5f2eef623ce06` from exact head `b3b46808f51fe2dfd9f06d0e31293a30f4fa19db`. Exact-head CI run `51817287212` passed 3/3: Web checks, Go API/database, and real API + PostgreSQL Browser E2E.
- Adds bounded `limit`/`offset` pagination and exact filtered totals to active and explicitly addressed archived appointment-history and membership-change-history reads. Counts, rows, and request events use one read-only PostgreSQL REPEATABLE READ snapshot; deterministic ordering; page size 1–100; offset 0–10,000; invalid parameters return 400.
- Member detail UI requests 25 rows per history list and exposes separate keyboard-accessible pagination controls. Existing `member.read`, exact member/period binding, archived-state requirement, read-only behavior, and no-store headers remain unchanged. No permission, role, schema, or archive-catalog expansion.
- PR #591 post-merge push run `51817921179` is still running at this update; Web, Go API/database, and Browser E2E have not all reached terminal status. Do not claim post-merge CI passed yet.
- A separate review found malformed nested anchor markup in the M2.6 division workspace shortcut row. The original PR #592 was superseded because its base became stale after PR #591 merged; it was closed unmerged. **PR #593** (`fix(web): repair division workspace shortcut navigation`) is the mainline-based replacement, exact head `bf467cf9986e3c7dde0e788c5f71b055f34d6adc`, exact-head CI run `51817972974` queued/in progress. It fixes the two links independently and adds browser assertions for accessible names and exact destinations. No API, data-access, permission, role, or workflow changes.
- Backlog acceptance counts remain last verified at 600 total / 69 PASS / 531 UNVERIFIED; PR #591 and #593 are not used to inflate acceptance counts until backlog reconciliation is completed. Overall OWEB, Finance MVP, archive browser, period closure, M2.5, M2.6, M3, M4, and M5 remain incomplete.


## 25 Desember 2026 — PR #593 merged; calendar export regression in validation

- **PR #591 post-merge CI** run `51817921179` completed SUCCESS 3/3 (Web, Go API/database, real API + PostgreSQL Browser E2E).
- **PR #593** merged to main as `b9f743d2708ccdfdacc858fb8c8da80e968d72ea` from exact head `bf467cf9986e3c7dde0e788c5f71b055f34d6adc`. Exact-head CI run `51817972974` completed SUCCESS 3/3. It repairs the division workspace shortcut links and verifies both accessible link names and destinations in real-API Browser E2E; no API, role, permission, or workflow changes.
- PR #593 post-merge push run `51818579607` is in progress at this update; do not claim post-merge CI passed until all three jobs finish successfully.
- Main progress-document push run `51818021358` completed SUCCESS 3/3.
- **PR #594** was closed unmerged because it was based on the pre-#593 mainline and became non-mergeable. Its intended calendar regression changes were reapplied without omission on current main in **PR #595**.
- **PR #595** (`test(calendar): verify scoped iCalendar export in browser`) is open at exact head `2f42c191854c594c3a481f9b8fa569ee112fe595`; exact-head CI run `51818718881` is queued. It tests empty-result export disablement, actual .ics download, VCALENDAR envelope/version, VEVENT count versus visible rows, and excludes sensitive Finance/payment/coaching descriptions. Test and docs only; no runtime or authorization change. Do not merge until all three exact-head checks pass and head is rechecked.
- Backlog remains last verified at 600 total / 69 PASS / 531 UNVERIFIED; neither PR #593 nor #595 changes acceptance counts without separate backlog reconciliation. OWEB and Finance MVP remain incomplete. Midtrans remains deferred; dues rules remain configurable; period closure, archive visibility, and operational infrastructure gates remain unchanged.


## 26 Desember 2026 — PR #595 merged; scanner/archive boundary correction in review

- **PR #593 post-merge CI** run `51818579607` completed SUCCESS 3/3. The division shortcut fix is on main.
- **PR #595** (`test(calendar): verify scoped iCalendar export in browser`) merged as `3c3ff7ada25f1a9c678727e8d4dfd805312f2030` from exact head `2f42c191854c594c3a481f9b8fa569ee112fe595`. Exact-head CI run `51818718881` completed SUCCESS 3/3. It covers disabled export for empty filters, actual `.ics` download, VCALENDAR envelope/version, VEVENT count, and exclusion of sensitive Finance/payment/coaching text from descriptions. This is test/documentation coverage; no runtime or authorization behavior changed.
- Main push CI after PR #595 merge, run `51819354666`, was still in progress at this update; do not claim post-merge checks passed until all three jobs complete.
- **PR #594** and the first attempt **PR #596** were closed unmerged only because their branches were behind main after intervening merges. Their intended changes were reapplied on current main without omission. No intended implementation or test change was discarded.
- **PR #597** (`fix(evidence): finish in-flight scanner rejection after archive`) is open at exact head `2c6ce2e835b5760b79351b629bb8d54891c4b6c1`; exact-head CI run `51819507934` is queued. It addresses the verified boundary where a terminal scanner rejection from the exact pre-archive lease must still be audited after archival, while lease release/retry remains forbidden. It adds PostgreSQL integration coverage and reconciles period-close and archive-read audits. Do not merge until exact-head Web, Go API/database, and real API + PostgreSQL Browser E2E all pass and head is rechecked.
- Period closure remains gated by trusted persisted Pembina provenance/authority, complete writer/trigger review, and production DB privilege evidence. No closure route, role grant, migration, retention rule, or infrastructure was invented. Finance dues/reconciliation/closeout and wider archive browser remain incomplete. Midtrans remains deferred and dues policy stays configurable.
- Backlog acceptance counts remain last verified at 600 total / 69 PASS / 531 UNVERIFIED; no new PASS is claimed from these PRs.


## 26 Desember 2026 — CI reconciliation update

- PR #595 post-merge push run `51819354666` has now completed SUCCESS 3/3 (Web, Go API/database, real API + PostgreSQL Browser E2E). The calendar regression is therefore verified both on exact PR head and after merge.
- PR #597 exact-head run `51819507934` subsequently completed SUCCESS 3/3 and PR #597 merged as `c4f40c4ac55c3893adcfbc96bb4157deb602f604`. The in-flight scanner rejection regression passed the real API + PostgreSQL Browser E2E; see the following dated merge entry for full details.
- Main push run `51819537510` for the earlier progress/documentation commit completed SUCCESS 3/3. Later push runs `51819964298`, `51820079707`, and `51820115059` were still running their Browser E2E jobs at the last poll; Web and Go jobs had completed successfully for each.
- The duplicate/obsolete PR #596 attempt was closed and the intended implementation plus tests and audit updates were replayed on current main in PR #597. The first PR #597 base also remains closed; the current mainline-based PR is the only active implementation.
- No new backlog acceptance PASS is claimed. Last verified acceptance counts remain 600 total / 69 PASS / 531 UNVERIFIED. Root `progress.md` remains absent; `docs/PROJECT_PROGRESS.md` is the single authoritative progress record.


## 26 Desember 2026 — PR #597 merged; scanner/archive boundary verified

- **PR #597** (`fix(evidence): finish in-flight scanner rejection after archive`) merged to main as `c4f40c4ac55c3893adcfbc96bb4157deb602f604` from exact head `2c6ce2e835b5760b79351b629bb8d54891c4b6c1`.
- Exact-head CI run `51819507934` completed SUCCESS 3/3: Web checks, Go API/database, and real API + PostgreSQL Browser E2E. The new integration case verifies that a terminal scanner rejection from the exact pre-archive lease is recorded with an immutable audit event, while lease release/retry is denied after archival.
- PR #597 also reconciles the period-closure migration/writer audit through migration `00056` and corrects the archived member-history audit to document the explicit, period-addressed, read-only appointment/membership-history routes and their bounded pagination. This does not enable a general archive browser or period closure.
- Main push run `51819537510` completed SUCCESS 3/3. The earlier progress-document push `51819964298` subsequently completed SUCCESS 3/3. PR #597 post-merge main push run `51820079707` completed SUCCESS 3/3. The progress-document push run `51820115059` also completed SUCCESS 3/3.
- The authoritative acceptance matrix `docs/07-implementation/oweb-600-work-item-backlog.md` contains exactly 600 unique work-item rows: 69 PASS, 531 UNVERIFIED, 0 BLOCKED, 0 FIX, 0 NOT-APPLICABLE. Historical update prose contains duplicate status strings, so counts must be calculated from the 600 `OWB-001`–`OWB-600` table rows, not whole-file regex totals. No new PASS is claimed from PR #597 without a specific row-level acceptance review.
- Root `progress.md` remains absent; `docs/PROJECT_PROGRESS.md` remains the sole authoritative progress record. OWEB and Finance MVP are not complete. Period closure still requires trusted persisted Pembina authority/provenance and complete writer/trigger/production-privilege evidence; Midtrans remains deferred and dues policy remains configurable. Hosting, scanner deployment, backup/restore, retention, and production database grants remain unselected/unverified.


## 26 Desember 2026 — backlog row-level evidence update

- After PR #597 exact-head CI passed 3/3 and merged, the specific acceptance unit **OWB-222** (terminal in-flight scanner exception for the exact valid lease in the finalization-lease lane) was reviewed and promoted from UNVERIFIED to PASS with direct PostgreSQL integration evidence and the merged PR link.
- Recounted the 600 unique backlog table rows (not historical prose): **70 PASS / 530 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**. This is one row-level acceptance promotion, not a claim that all evidence upload, ClamAV, private-download, retention, or production-operation requirements are complete.
- The same underlying behavior remains separately tracked in other work items only where their scope includes additional adapter, byte-validation, privacy, or deployment criteria; those rows were not promoted by inference.


## 26 Desember 2026 — evidence validation acceptance review

- A separate row-by-row source/test review promoted **OWB-217** and **OWB-218** to PASS. The evidence verifies the 5,000,000-byte limit including unknown Content-Length, PDF/JPEG/PNG allowlist, exact-byte media detection and SHA-256, empty/oversized rejection, spoofed media rejection, malformed PDF/PNG rejection, image decode/dimension bounds, and that only inspected bytes reach the scanner.
- Evidence is in `apps/api/internal/evidenceupload/handler_test.go`, `apps/api/internal/objectstorage/content_inspection.go`, `apps/api/internal/objectstorage/content_inspection_test.go`, and `apps/api/internal/evidencescan/approved_pipeline.go`; exact-head PR #597 CI run `51819507934` passed all 3 jobs and PR #597 is merged.
- Recounted the 600 unique backlog table rows: **72 PASS / 528 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**. No additional upload authorization, private download, object reconciliation, ClamAV deployment, or production infrastructure rows were promoted by inference.


## 26 Desember 2026 — PR #597 post-merge CI closed

- Post-merge run `51820079707` for merge commit `c4f40c4ac55c3893adcfbc96bb4157deb602f604` completed SUCCESS 3/3: Web, Go API/database, and real API + PostgreSQL Browser E2E. PR #597 is therefore verified both exact-head and after merge.
- Progress-document push run `51820115059` completed SUCCESS 3/3.
- Latest backlog table recount remains 600 unique rows: 72 PASS / 528 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE. Row promotions are OWB-217, OWB-218, and OWB-222, each with direct source/test evidence.
- Several subsequent documentation-only push runs from rapid progress/backlog reconciliation were still running their Browser E2E jobs at the last poll; no failures were observed, but they must reach terminal status before being called 3/3. Avoid further documentation-only commits until these runs settle.


## 26 Desember 2026 — upload-session authorization and lifecycle evidence

- Row-level review promoted **OWB-219** and **OWB-220** to PASS. OWB-219 is supported by PostgreSQL HTTP tests proving creator/evidence/Fund Request/period/object binding, rejection of mismatched evidence/request IDs, no storage-object ID exposure, and same-period non-creator denial for reads/uploads without mutation. OWB-220 is supported by replay/idempotency/expiry HTTP tests, stale/current finalization-lease takeover tests, and database state-transition/terminal immutability tests.
- Exact-head PR #597 CI run `51819507934` passed 3/3; PR #597 is merged and its post-merge run `51820079707` also passed 3/3.
- Recounted 600 unique backlog table rows: **74 PASS / 526 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**. This does not imply production object-storage configuration, private-download deployment, reconciliation operations, or scanner worker operations have been verified.


## 26 Desember 2026 — scanner and private-download acceptance review

- Promoted **OWB-223** and **OWB-231** to PASS after reviewing ClamAV protocol and pipeline tests: clean is accepted only for the exact OK response; FOUND is rejected; malformed/incomplete/error replies, unavailable socket, timeout, and byte-limit violations fail closed. Finalization keeps infrastructure errors retryable and content errors terminal.
- Promoted **OWB-224** and **OWB-240** to PASS after reviewing the private download handler, PostgreSQL HTTP integration tests, cross-period scope tests, and write-once object reconciliation. Evidence confirms clean-only short-lived private download URLs, exact period/request/evidence/version binding, fresh authorization after revocation, no-store and safe headers, issuance audit, denial without capability leakage, and byte-for-byte verification before accepting a write retry.
- Exact-head PR #597 CI run `51819507934` passed 3/3; post-merge run `51820079707` passed 3/3.
- Recounted 600 unique backlog table rows: **78 PASS / 522 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**. These are source/test evidence only; they do not establish production R2 credentials/CORS/bucket policy, scanner deployment, object inventory/cleanup operations, or production DB grants.


## 26 Desember 2026 — private download scope acceptance review

- Promoted **OWB-235** to PASS. The private evidence download handler requires a freshly authenticated exact period scope and joins the selected version to the exact evidence item, Fund Request, and period before generating a signed URL for the server-held object ID. PostgreSQL HTTP tests verify cross-period substitution denial, clean-only access, current actor audit identity, and permission-revocation denial without issuing another URL/audit.
- Recounted 600 unique backlog rows: **79 PASS / 521 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**. This is a narrowly scoped authorization proof, not production object-store or hosting verification.


## 26 Desember 2026 — authentication request-boundary acceptance review

- Promoted **OWB-005** to PASS based on `authn_test.go` and `handler.go`: malformed/empty JSON, missing or unsupported content type, unknown fields, multiple JSON values/trailing garbage, body above 16 KiB, duplicate top-level/nested keys (including case-insensitive and Unicode simple-fold variants) are rejected; JSON charset parameter is accepted.
- Promoted **OWB-010** to PASS based on PostgreSQL-backed anonymous HTTP tests: private profile, password change, MFA enrollment/rotation, Admin recovery/search, and Pembina MFA reset endpoints all deny anonymous requests with 401 and no-store headers, do not reveal target identity, and do not mutate the target password hash.
- These are scoped code/test acceptance results only; they do not prove full password/session lifecycle, recovery approval provenance, or production multi-instance rate limiting.
- Recounted the 600 unique backlog rows: **81 PASS / 519 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**.

- Additional review promoted **OWB-016** to PASS after adding an assertion to the password-change integration test and fixing the successful 204 response cache policy. The test verifies exact authenticated actor/entity, one immutable success audit event, static non-sensitive reason code, matching server request ID, empty response body, and no-store/no-cache headers. Evidence: `apps/api/internal/authn/handler_recovery_integration_test.go`, `apps/api/internal/authn/recovery.go`.
- Updated acceptance count: **82 PASS / 518 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**.

- Additional review promoted **OWB-004** to PASS: PostgreSQL session tests verify pending/locked/disabled accounts cannot receive sessions, expired idle/absolute sessions and sessions belonging to newly inactive accounts are rejected, and explicit revoke/revoke-all invalidate the old tokens. Evidence: `apps/api/internal/session/session_test.go`, `apps/api/internal/authn/handler_integration_test.go`.
- Updated acceptance count: **83 PASS / 517 UNVERIFIED / 0 BLOCKED / 0 FIX / 0 NOT-APPLICABLE**.


## 26 Desember 2026 — PR #598 post-merge CI and progress snapshot reconciled

- PR #598 (`fix(authn): secure successful password change responses`) is merged to `main` as `1776e2da07728c6e81b69b972b1db6d8353228e4` from exact head `829149f16bfd0b7e7f77d62c7e646554df94c8bb`.
- Exact-head CI run `51822017809` and post-merge push run `51822634280` both completed SUCCESS 3/3: Web checks, Go API/database checks, and Browser E2E with Go API + PostgreSQL. The post-merge Browser E2E is now confirmed complete; it is no longer pending.
- PR #598 prevents caching successful password-change responses (`no-store`, `no-cache`) and adds PostgreSQL integration assertions for authenticated audit actor/entity, server request ID, empty 204 response, and target-session revocation.
- Recounted the 600 unique rows in `docs/07-implementation/oweb-600-work-item-backlog.md`: **83 PASS / 517 UNVERIFIED / 0 FIX / 0 BLOCKED / 0 NOT-APPLICABLE**. This count is based on the unique `OWB-001`–`OWB-600` table rows, not historical prose. The top-level snapshot is reconciled to the latest verified mainline state.
- Root `progress.md` remains absent. `docs/PROJECT_PROGRESS.md` remains the single authoritative progress record. Finance MVP, period closure, and OWEB are not complete; Midtrans remains deferred, dues/accounting policy stays configurable, and production hosting/storage/scanner/backup/retention/DB privilege decisions remain unassumed.


## 26 Desember 2026 — PR #610–#611 merged; pagination wave completed

- PR #610 menambahkan pagination server-side untuk correspondence event history dan document versions, dengan ordering stabil, validasi limit/offset, no-store, UI previous/next controls, dan PostgreSQL coverage untuk 206 event serta 205 document versions. Exact-head run `51830823644` SUCCESS 3/3; merge `91710699570baf4c0905eeac5a059b5b190a8b16`. Post-merge run `51832207443` completed SUCCESS 3/3.
- PR #611 menambahkan pagination untuk seluruh eligible-member picker Proker (roles, committee, issues, tasks, activities). API menggunakan batas 100/page dan offset ceiling 10.000; UI mengumpulkan semua halaman sebelum cache, dan menolak menampilkan daftar parsial jika batas aman tercapai. Exact-head run `51830982423` SUCCESS 3/3; merge `662fc81c97b1610abc65fce6773e8788fe743f15`. Post-merge run `51832233324` completed SUCCESS 3/3.
- Seluruh sisa pagination yang teridentifikasi pada gelombang #600–#611 sudah diimplementasikan. Status backlog acceptance tetap 83 PASS / 517 UNVERIFIED; tidak ada promosi otomatis karena pagination CI saja.
- Main pada saat PR #611 merge berada pada `662fc81c97b1610abc65fce6773e8788fe743f15`; post-merge CI untuk #610 dan #611 kini telah ditutup SUCCESS 3/3.

## 26 Desember 2026 — PR #610/#611 post-merge CI closed; Finance export status reconciled

- Post-merge run PR #610 `51832207443` selesai SUCCESS 3/3: Web, Go API/database, dan real-API Browser E2E. Post-merge run PR #611 `51832233324` juga SUCCESS 3/3.
- Review PR #583–#585 memastikan ekspor sudah tersedia: PR #583 Cashbook Excel/PDF (exact-head `51807172672`, post-merge `51808403154`); PR #584 immutable versioned report snapshot CSV/XLSX (exact-head `51808800883`, post-merge `51809174095`); PR #585 Budget vs Actual XLSX/PDF (exact-head `51809440779`, post-merge `51810609632`). Seluruh enam run SUCCESS 3/3.
- PR #581 report integration test juga menanam dataset Cashbook dan Budget vs Actual non-empty, lalu memeriksa nilai snapshot yang persis, alur versioning/review/approval, ekspor CSV/XLSX, formula neutralization, no-store, dan cross-period denial. Klaim historis bahwa export atau non-empty snapshot assertions belum tersedia sudah superseded oleh PR #581 dan #583–#585.
- Finance MVP tetap belum selesai: dues/member payment workflow belum ada karena policy belum disetujui; bank reconciliation belum ditentukan; closeout/handover/adjustment journals, archive/retention/hold/destruction, role-scoped dashboards/notifications, serta production evidence operational gates masih perlu diselesaikan.


## 26 Desember 2026 — PR #613 merged; Cashbook adjustment posting in progress

- PR #613 merged sebagai `3e1d09d7c514f381df2cfc7235a864805d34422f`. Memperbarui README, indeks dokumentasi, sumber progres tunggal, dan rekonsiliasi Finance Core. Perubahan dokumentasi saja; tidak ada workflow push yang dipicu.
- Root `progress.md` tetap tidak ada. `docs/PROJECT_PROGRESS.md` tetap satu-satunya sumber progres resmi.
- **PR #614 (MERGED):** implementasi `POST /api/v1/operations/periods/{periodID}/cashbook/adjustments` di bawah permission yang sudah ada `finance.cashbook.adjust`. Handler mewajibkan nominal positif, arah, currency, account/category code, deskripsi, alasan, waktu, dan idempotency key; memakai serializable transaction dan period-first lock; ledger row, trigger-generated Cashbook event, serta audit actor/reason ditulis atomik. Exact-head run `51834427832` dan post-merge run `51835170482` SUCCESS 3/3; merge `4dcdff676113fdd592ff96cdba4bae1c1dc9c7c7`.
- Halaman Buku Kas memperoleh formulir penyesuaian yang menjelaskan secara eksplisit bahwa ini adalah satu baris Cashbook, bukan double-entry journal. Tidak ada account/category default, chart-of-accounts, threshold persetujuan, role grant produksi, atau asumsi kebijakan baru.
- PostgreSQL integration test mencakup ledger/event/audit atomik, idempotency, invalid direction/reason, unauthorized/anonymous denial, archived-period rejection, dan close-vs-adjustment concurrency (period lock harus menang sebelum insert). Browser E2E mencakup posting penyesuaian melalui UI. Pada head kode `943cccb185e39c99ba065cae450c20b2f41c6584`, run `51833900294` SUCCESS 3/3 (Web, Go API/database, real-API Browser E2E), termasuk tes race close-vs-adjustment. Run awal `51833706434` gagal hanya karena test real-API baru ikut suite Web-only; filter workflow diperbaiki dan head berikutnya lulus. Commit progres ini hanya memperbarui dokumentasi; exact-head CI final tetap harus lulus sebelum merge.
- Period-close runtime tetap tidak boleh diaktifkan sampai trusted Pembina provisioning/provenance, pembuktian Ketua/Pembina close authority, archived-history access boundaries, full cross-package writer/trigger audit, dan production privilege proof selesai. Ordinary protected-role API memang menolak provisioning `pembina`; E2E global Pembina seed hanya ada di database disposable, bukan bukti produksi.

## 26 Desember 2026 — PR #621 post-merge verification

- PR #621 telah merged pada `9bc7a6d9d34220919a8d7e3f93cad7a68fdd66f1` setelah exact-head run `51843848076` lulus 3/3 (Web, Go API/database, Browser E2E + PostgreSQL).
- Migration `00059_reject_archived_period_insert.sql` menolak INSERT periode baru dengan status `archived` atau closure metadata; lifecycle penutupan hanya melalui transisi aktif-ke-arsip yang diaudit. Tes PostgreSQL mencakup archived insert tanpa metadata dan dengan metadata forged serta memastikan row tidak tersimpan.
- Fixture test evidenceupload/member/operations yang sebelumnya membuat archived period langsung kini membuat draft lalu memakai lifecycle helper. Ini mempertahankan guard produksi dan membuat tes mengikuti state machine resmi.
- Post-merge push CI run `51845009871` selesai SUCCESS 3/3 (Web, Go API/database, Browser E2E dengan PostgreSQL).
- Scope ini menutup bypass INSERT, bukan bukti lengkap hak akses database produksi atau ketiadaan external SQL writer. Backlog tetap 91 PASS / 509 UNVERIFIED; tidak ada item otomatis dipromosikan dari merge ini.


## 26 Desember 2026 — PR #624/#625 merged; period archive deletion guards

- PR #625 documentation reconciliation merged as `1463e55c71e503dd5b0139aac6305d9bde3d0246`; exact-head CI run `51845579300` passed Web, Go API/database, and Browser E2E 3/3.
- PR #624 database finality guard merged as `d2e8a9e5655304b6bdd9eb886cf2c3872c3a0d1d` from exact head `61c12eb5c373a94fd12f32ca1f6f008096d650dd`; exact-head run `51845673180` passed 3/3.
- Migration `00060_reject_archived_period_delete.sql` rejects row-level DELETE of archived periods and separately rejects TRUNCATE on `organization.periods` while any archived row exists. PostgreSQL tests assert both operations fail specifically at the lifecycle guard and that `status`, `closed_at`, and `closed_by` remain intact.
- These guards preserve historical rows against ordinary trigger-respecting SQL paths. They do not establish protection against table owners/superusers, trigger disabling, schema alteration, replication/restore, or other elevated maintenance paths; production privilege/ownership review remains a deployment gate.
- PR #624's push-triggered post-merge CI was not returned by the workflow lookup; do not label a post-merge run successful without an actual run result. PR #625 post-merge push run `51846121783` had Web SUCCESS while Go API/database and Browser E2E were still running at this snapshot.
- Backlog row OWB-241 remains one PASS row with expanded evidence for migrations `00057`–`00060`; the total remains **91 PASS / 509 UNVERIFIED / 0 FIX / 0 BLOCKED / 0 NOT APPLICABLE**. No other backlog row is promoted by these schema tests.


## 26 Desember 2026 — PR #642 merged; period-close/Cashbook race behavior corrected

- PR #642 merged as `e114c183c8a4b1206057c46a251b94f321b0b36c` from exact head `b4ea25cb9eb5a404038a8a407f59265f734e968b`. Exact-head CI run `51852438867` passed all 3 jobs: Web checks, Go API/database checks, and real-API Browser E2E.
- PostgreSQL-backed real-HTTP integration tests hold the authoritative period row lock, start Cashbook income and exact income reversal requests, then commit archival first. Both waiting writers return 409 and persist no ledger/reversal row or audit event.
- The race exposed PostgreSQL SQLSTATE `40001` from serializable transactions that wait behind a committed period closure. `writeWritablePeriodLockError` now maps this lifecycle serialization conflict to 409 instead of generic 503. Other database failures remain 503; period-first locking and serializable transactions are unchanged.
- Scope is deliberately narrow: these tests prove Cashbook income and income-reversal writers, not every Operations, member, assignment, background-worker, or direct-SQL writer. OWB-243 and OWB-251 remain UNVERIFIED with partial evidence only; production DB ownership/privilege and trigger-bypass review remain open.
- OWB-179 also remains UNVERIFIED: PR #641 proves BIGINT-max exact serialization, but currency minor-unit/rounding policy has not been approved. Overall backlog remains 91 PASS / 509 UNVERIFIED.


## 26 Desember 2026 — PR #649 merged; evidence upload close-wins coverage expanded

- PR #649 merged to `main` as `424269540262a9101491e02d1eb5baf8a9055abd` from exact head `03776e07663a9f28e47be1f1d5e66de422b47f66`.
- Exact-head CI run `51857304540` completed SUCCESS 3/3: Web checks, Go API/database checks, and Browser E2E with Go API + PostgreSQL.
- The PostgreSQL integration coverage in the PR includes deterministic close-wins behavior for upload-session creation and upload-content handling, plus metadata assertions for the losing request. The upload-content test uses a controlled transport and verifies the external object PUT is not issued after the close lock wins; session state and success audit remain unchanged.
- Scope is limited to the paths and fixtures asserted by these tests. It does not prove the confirmUploaded route, every finalization/lease transition, scanner completion exception, or every evidence writer.
- PR #650 is merged as `fccfdeefc7362768238041f5f7736ac026895653`; exact-head CI run `51856624385` completed SUCCESS 3/3. It routes terminal expiry/rejection and lease-release errors through the evidence period-lock response mapper, preserving HTTP 409 for archived/serialization conflicts and 503 for unrelated database failures.
- Post-merge run for PR #649, `51857949598`, was queued when this documentation update was prepared; do not call it successful until all three jobs complete.
- Backlog evidence counts remain **91 PASS / 509 UNVERIFIED / 0 FIX / 0 BLOCKED / 0 NOT APPLICABLE**. These are acceptance-row evidence counts, not a project-completion percentage. No broad acceptance row is promoted by these narrowly scoped tests.
- Root `progress.md` remains absent; this file remains the single authoritative progress record. Finance Core, full period-close writer proof, and release readiness remain incomplete.


## 26 Desember 2026 — PR #652 merged; confirm-upload dan finalization lease close-wins

- PR #652 merged sebagai `d7d6da5f6552414d034a4d3f4c9db31a7147f162` dari exact head `c8648294f6cf9920e5699ce0c8c83af9e4228c76`.
- Exact-head CI run `51924748723` selesai SUCCESS 3/3: Web checks, Go API/database checks, dan Browser E2E dengan Go API + PostgreSQL.
- PostgreSQL integration test `TestConfirmUploadedReplayIsIdempotentForOwnedUploadedSession` kini juga menguji dua HTTP route secara bersamaan ketika transaksi penutup memegang lock periode: `POST .../{sessionID}/uploaded` dan `POST .../{sessionID}/finalize`.
- Setelah archival commit menang, kedua route harus mengembalikan 409. Konfirmasi tidak mengubah session dari `created`, tidak mengisi `uploaded_at`, dan tidak membuat audit `finance.evidence.uploaded`. Finalization tidak memperoleh token/lease/start timestamp, tidak membuat audit finalization, dan scanner stub tidak boleh dipanggil.
- Tes menghitung transitive PostgreSQL blocking chain agar kedua penulis yang mengantri pada lock sama-sama terdeteksi. Ini memperbaiki observabilitas tes; tidak mengubah aturan runtime.
- Bukti ini menutup dua jalur tambahan saja. Belum membuktikan seluruh terminal finalization transitions atau external object orphan reconciliation, seluruh evidence lifecycle, semua Operations/Finance writer, atau production DB ownership/effective grants. Exact pre-archive scanner lease completion after archive tetap didukung bukti terpisah PR #597/OWB-222.
- PR #651 docs reconciliation merged sebagai `a984dcd79e324df87810795a078e645da66ee0d6`. PR #652 tidak mengubah permission, role, schema, provider, atau policy.
- Backlog tetap **91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. OWB-243 tetap UNVERIFIED karena masih ada keluarga writer lain yang belum dibuktikan.


## 26 Desember 2026 — PR #653–#655 merged; evidence race dan finance conflict contract

- PR #654 merged sebagai `74dc65e59386abd92b903626645d8fe68a9a58a0`; exact-head CI `51926163688` lulus 3/3. Tes PostgreSQL-backed menjalankan pembuatan upload session dan pembuatan metadata evidence secara bersamaan melawan penutupan periode. Kedua route harus mengembalikan 409, tanpa session/metadata/audit sukses baru.
- PR #653 merged sebagai `d88f415a716a1c853451edbde03c8ba94eb6f68e`; exact-head CI lulus 3/3. Dokumentasi diselaraskan sampai #652 dan menegaskan exception scanner lease secara sempit.
- PR #655 merged sebagai `981aa7de9d1e85d157a3e5032f9f0ece4f05f8f1`; exact-head CI run `51927731988` lulus 3/3. Tes close-vs-create Budget Plan, Fund Request, dan Cashbook adjustment kini mensyaratkan HTTP 409 ketika penutupan periode memenangkan lock race; HTTP 503 generik tidak lagi dianggap lulus.
- **Batas bukti:** perubahan #655 hanya memperketat assertion pada race test yang telah ada. Ia tidak membuktikan semua writer, terminal evidence lifecycle, workers/direct SQL, external orphan reconciliation, atau production privileges. OWB-243 tetap UNVERIFIED.
- Post-merge workflow untuk #655 sedang berjalan saat snapshot ini ditulis; exact-head CI sudah lulus, tetapi jangan menyebut post-merge CI lulus sebelum semua job selesai.
- Backlog tetap 600 item: 91 PASS / 509 UNVERIFIED / 0 FIX / 0 BLOCKED / 0 NOT APPLICABLE. Ini evidence coverage, bukan persentase penyelesaian produk.


## 26 Desember 2026 — PR #657–#659: Operations create-route close-wins coverage

- PR #657 merged as `f57e45ceddea64cecf7a4698f905af835febdd55`; post-merge workflow run `51930073428` passed Web, Go API/database, and Browser E2E (3/3). Its exact-head CI was also green before merge. The PostgreSQL-backed real-HTTP test races Proker creation against archival and verifies the losing request returns HTTP 409 without a Proker row or success audit.
- PR #658 merged as `9ca70521d36cbc2ba176a41356d1f17b1c47e44f`; exact-head CI for head `976b584a504bba5430a33e0db8afd25b5b44099c` passed 3/3 (Web, Go API/database, Browser E2E). It races activity creation against archival, verifies the writer waits on the parent-period lock, then requires 409 and no activity/event/audit side effects. The fixture explicitly uses an approved Proker because activity creation rejects unapproved projects.
- PR #659 merged as `11bda546ab03cf6a2e6af184161d100af45aa8b6`; exact-head CI for head `74483447400cdcffb71fd5ee463ffc80f3552bca` passed 3/3. It races activity-need and rundown creation concurrently against archival and requires both requests to return 409 with no need/rundown rows, activity events, or success audit. Its fixture also uses an approved Proker.
- These are targeted create-route tests, not proof of every Operations writer. Activity update, need/rundown update, task, milestone/dependency, issue, committee, document, correspondence, worker/direct-SQL and external-writer paths remain separate inventory items unless independently covered.
- PR #660 adds issue creation close-wins coverage and is still under CI at the time of this update; do not treat it as merged or verified.
- Backlog remains 600 items: **91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. OWB-243 remains UNVERIFIED; no broad acceptance row is promoted by these narrow tests.
- Finance closeout/handover, balanced adjustment journals and reconciliation policy, configurable dues workflow, evidence retention/hold/destruction, production privilege/ownership evidence, and M2.5–M5 remain outstanding. This is not MVP completion or release approval.


## 26 Desember 2026 — PR #664 merged

- PR #664 menambahkan PostgreSQL-backed real-HTTP close-wins test untuk pembuatan versi dokumen sekretariat pada dokumen yang sudah ada. Saat archival memenangkan lock periode, route mengembalikan HTTP 409 dan tidak menulis `document_versions` maupun audit sukses.
- Exact-head CI run `51932104514` lulus 3/3; PR merged sebagai `d795e0f51dd01de9a2eb6b442deae277a0a5a5a8`.
- Bukti tetap terbatas pada pembuatan versi dokumen; bukan bukti semua jalur sekretariat atau seluruh writer Operations/Finance.


## 26 Desember 2026 — PR #671–#676 merged: Operations period-close race evidence

- PR #671 reconciles the previous #665–#670 implementation and period-close route inventory.
- PR #672 adds PostgreSQL-backed real-HTTP close-wins coverage for Activity need and rundown updates. Both writers wait on the authoritative period lock; archival commits first; both routes return HTTP 409; existing values and success event/audit history remain unchanged.
- PR #673 adds concurrent Committee Member assignment and end-membership coverage. Both requests wait on the period lock; archival wins; both return 409; no membership mutation, committee event, or success audit remains.
- PR #674 adds concurrent Proker role assignment and end-role coverage with the same close-wins contract: HTTP 409 and no role/event/audit side effects.
- PR #675 adds concurrent Proker checklist item creation and update coverage. Both routes return 409 after archival wins; no new checklist item, update event, or success audit is written, and the existing item remains unchanged.
- PR #676 adds concurrent Proker update and submit coverage. Both routes return 409 after archival wins; Proker fields/workflow state, version history, workflow events, and success-audit history remain unchanged.
- All six PRs (#671–#676) are merged. Exact-head CI passed all three required checks (Web, Go API/database, Browser E2E with PostgreSQL) for each merged code/test PR; #671 is the documentation reconciliation PR.
- These are targeted service/HTTP/PostgreSQL tests, not proof of every route, external side effect, background worker, direct SQL/DBA path, or production effective privilege/ownership boundary. Keep OWB-243 UNVERIFIED.
- The 600-row audit backlog remains **91 PASS / 509 UNVERIFIED / 0 FIX REQUIRED / 0 BLOCKED / 0 NOT APPLICABLE**. These are evidence-coverage counts, not product-completion percentage.
- Finance Core closeout/handover, balanced adjustment journals, reconciliation design, configurable dues workflow, evidence retention/hold/destruction operations, production privilege/ownership evidence, M2.5–M5, and release QA remain outstanding. No accounting policy, chart of accounts, currency/rounding default, payment provider, or production infrastructure is inferred or approved by these PRs.


## 26 Desember 2026 — PR #677 merged: checklist-template close-wins coverage

- PR #677 merged as `f4227112e675c33bd651b1505ae580c371bd8a0a`; exact-head workflow run `51936786650` passed all three required checks (Web, Go API/database, Browser E2E with PostgreSQL).
- Adds PostgreSQL-backed real-HTTP coverage for five checklist-template mutations: create template, add item, update item, publish template, and create a new version. All five requests wait on the authoritative period lock; archival commits first; every route returns HTTP 409.
- Assertions preserve draft/published template state, item contents/counts, version history, and success-audit history. The fixture creates the source item while the template is draft, then publishes it, preserving template immutability.
- This is route-specific evidence only. It does not complete OWB-243's full writer/worker/direct-SQL/external-effect/production privilege acceptance scope; retain UNVERIFIED and preserve the backlog evidence count 91 PASS / 509 UNVERIFIED.


## 26 Desember 2026 — Finance report Fund Request pipeline merged (#680)

- PR #680 merged sebagai `21b566ef53dd953dfb2355512b5b4b1742c42182`. Exact-head workflow run `51938213550` completed SUCCESS; all three required jobs passed: Web checks, Go API/database, and Browser E2E with PostgreSQL.
- Immutable Finance report snapshots now include additive `fund_request_pipeline` data grouped by every persisted Fund Request status and the currency of its linked budget revision. Each group contains request count and exact requested-amount sum represented as a decimal string; no currency conversion or floating-point arithmetic is introduced.
- PostgreSQL integration tests cover multiple status/currency groups (IDR draft, IDR submitted, USD draft), with exact counts and sums. No new migration, permission grant, status transition, accounting policy, or production configuration was added.
- This does not complete balanced adjustment journals, bank/cash reconciliation, formal book close and handover, member dues/payment workflow, or production evidence retention/hold/destruction. Those remain explicit Finance MVP/release gates. Dues parameters remain configurable; Midtrans remains unused; no account-code, rounding, or currency-minor-unit defaults are inferred.
- PR #679 was superseded and closed; #680 is the merged canonical change. The 600-row backlog evidence tally is unchanged until individual acceptance rows are fully verified; do not infer a project completion percentage from it.


## 26 Desember 2026 — PR #681 merged; evidence pipeline snapshot in progress

- PR #681 merged as 616f04a206541566de787e34b3c8de98e7ee8f93 after exact-head workflow run 51938755610 completed SUCCESS with Web checks, Go API/database, and Browser E2E + PostgreSQL all passing (3/3). It reconciles docs/PROJECT_PROGRESS.md with merged PR #680 and preserves outstanding Finance/release gates.
- Follow-up branch feat/finance-report-evidence-pipeline adds a read-only evidence scan summary to immutable Finance report snapshots. It groups each evidence metadata item by linked budget currency and its latest version scan status; an item without an uploaded version is explicitly missing. Historical versions are not double-counted, and requests with no evidence metadata are outside this item-level summary.
- The change is count-only and does not expose file metadata/content, alter permissions, add storage/deletion behavior, or claim that retention/hold/destruction or production scanner deployment is complete. PostgreSQL integration coverage includes IDR/USD and pending/missing states. Exact-head CI is required before merge.
- PR #681 merge does not change backlog acceptance counts or milestone completion status. The 600-row tally remains evidence coverage, not project-completion percentage.

- PR #682 CI follow-up: first Go integration run exposed a fixture-order issue (evidence metadata must be created before a Fund Request is submitted). The test now creates evidence before the status transition; the original failed run is not treated as passing, and the updated exact head requires a fresh complete 3-job CI run.


## 26 Desember 2026 — PR #683 merged; evidence scan summary in Finance snapshots

- PR #683 merged as `7eae4dd0a0b8c50bb99bc32d2d2828c397e77a1b` from exact head `5c47018dabbc24bb491ca86c39028a8d5c4dad7b`. Exact-head workflow run `51939753247` passed all three required checks: Web, Go API/database, and Browser E2E with PostgreSQL. A duplicate workflow for the same head remained in progress at merge time; it is not needed to establish the successful exact-head run.
- Immutable Finance report snapshots now include count-only `evidence_pipeline` groups by linked budget currency and latest evidence-version scan status. Evidence metadata with no uploaded version is `missing`; historical versions are not intended to inflate item counts. No filenames, checksums, object IDs, or file contents are exposed.
- PR #683 changes no schema, permissions, scanner deployment, storage provider, retention/hold/destruction, or accounting policy. Production evidence operations remain gated.
- Follow-up PR adds a PostgreSQL integration assertion that multiple historical versions of one evidence item still contribute exactly one item to the snapshot count. It does not alter runtime behavior.
- Finance book closeout/handover, balanced adjustment journals, bank/cash reconciliation, configurable dues workflow, retention/hold/destruction, and M2.5–M5 remain unfinished. Backlog tally and milestone status are not promoted by this PR.


## 26 Desember 2026 — PR #684 memperketat semantik versi bukti pada snapshot

- Fixture PostgreSQL kini menguji satu item bukti dengan dua versi: versi historis diberi verdict clean, sedangkan versi terbaru tetap pending. Snapshot harus melaporkan status versi terbaru saja dan menghitung satu item, bukan dua versi.
- Test juga memastikan snapshot laporan tidak membocorkan nama file, `storage_object_id`, atau `checksum_sha256`; ringkasan evidence hanya memuat currency, status scan terbaru, dan jumlah item.
- Perubahan hanya memperkuat pengujian dan dokumentasi. Tidak mengubah query/runtime, skema, permission, konfigurasi storage/scanner, kebijakan retensi, maupun aturan akuntansi.
- PR #684 masih menunggu seluruh pemeriksaan exact-head. Merge ditahan sampai Web, Go API/database, dan Browser E2E pada head terbaru lulus.


## 26 Desember 2026 — Cashbook report account-balance UI and CSV follow-up

- Follow-up PR #692 adds a dedicated account/currency net-balance table to the Cashbook report workspace and includes the same rows in its CSV export.
- Currency and account filters apply to account balances; the direction filter deliberately does not, because net balance includes both inflows and outflows. Exact amounts remain decimal strings and are formatted with BigInt, not floating-point arithmetic.
- The display is ledger-derived and does not claim bank-statement reconciliation or cross-currency netting. PR #692 requires exact-head Web, Go API/database, and Browser E2E validation before merge.


## 26 Desember 2026 — Finance closeout acceptance matrix

- Added a gate-by-gate acceptance matrix separating ledger-derived account balances and report snapshots from formal financial reconciliation, adjustment journals, close certification, custody handover, post-close correction, and evidence lifecycle controls.
- The matrix is a requirements clarification only; it does not mark any Finance closeout gate complete or change backlog acceptance counts.
- No account-code catalog, rounding/currency rule, dues default, Midtrans integration, storage provider, or production scanner deployment is assumed. Each gate still requires implementation and verifiable tests/operational evidence.


## 26 Desember 2026 — PR #698–#699: atomicity audit transaksi Cashbook

- PR #698 memverifikasi bahwa kegagalan pencatatan audit pada proses reversal menghasilkan respons gagal tanpa mengubah pemasukan asal, membuat ledger reversal, atau meninggalkan event/audit parsial. PR merged pada commit `de79c7fbe7c627bdfa24a64517b6e5c4adba04b6`.
- PR #699 memverifikasi atomicity pencatatan pemasukan: kegagalan audit tidak boleh meninggalkan ledger, event, atau audit parsial. Setelah rebase ke main terbaru, exact-head `867b03258f60d29c9f58cc0d098d4133baf678b1` lulus Web, Go API/database, dan Browser E2E. PR merged pada commit `cba7ff2de40e371f3c3713964e443ed1b9285d90`.
- Kedua perubahan menambah integration coverage untuk memastikan transaksi bisnis dan audit tidak terpisah saat audit gagal. Tidak ada perubahan kebijakan akuntansi, role/permission, skema produksi, ataupun konfigurasi infrastruktur.
- Backlog evidence tally dan status milestone tidak dinaikkan oleh PR pengujian ini. Finance closeout/handover, balanced adjustment journals, bank/cash reconciliation, configurable dues workflow, evidence retention/hold/destruction, serta M2.5–M5 tetap belum selesai dan memerlukan implementasi serta bukti penerimaan tersendiri.


## 26 Desember 2026 — PR #703–#705: kontrak validasi laporan Finance

- PR #703 merged sebagai `1f48706dd7e42561fcc8ecfd63032e1ed5b32e6b`. Menambahkan regression coverage untuk parsing rentang tanggal Cashbook: normalisasi offset RFC3339 ke UTC, batas from/to terbuka, dan penolakan parameter upper-bound berulang.
- PR #704 merged sebagai `ee3d5d4e1afcb3150108e84cee995df03d39bebc`. Menambahkan unit coverage untuk default, batas, dan input pagination laporan Finance yang tidak valid.
- PR #705 merged sebagai `67e8c63f2b93ce98912d347dead40e0f2612631e`. Helper pagination kini menolak parameter `limit` atau `offset` yang dikirim lebih dari sekali, agar interpretasi query tidak ambigu.
- Exact-head workflow run #703 `51950044773`, #704 `51950072179`, dan #705 `51950141920` masing-masing lulus ketiga job wajib: Web, Go API/database, dan Browser E2E dengan PostgreSQL.
- Perubahan ini memperketat kontrak input dan pengujian; tidak mengubah schema, role grants, workflow akuntansi, account-code policy, dues defaults, metode rekonsiliasi, atau produksi storage/scanner. Tidak ada backlog acceptance row atau milestone yang dinaikkan hanya karena perubahan ini.
- Finance book closeout, balanced adjustment journals, bank/cash reconciliation, formal handover, configurable dues workflow, evidence retention/hold/destruction operations, serta production readiness tetap menjadi pekerjaan terbuka.


## 26 Desember 2026 — PR #707–#715: strict pagination di seluruh daftar operasi

- PR #707 merged sebagai `92cce5fd677a30d29ff0d9311d705af31c49c6a9`: Budget plan list menolak parameter `limit`/`offset` berulang.
- PR #708 merged sebagai `9dcb203daab81859f68d869156ee45689dfbd0e3`: Cashbook list menolak parameter pagination berulang.
- PR #709 merged sebagai `19621de48f9351213035d860eb1a9d990cb160e7`: Fund Request list menolak parameter pagination berulang.
- PR #710 merged sebagai `e036570ea365e58447e83e48447d0f28f7ab9495`: evidence metadata list menolak parameter pagination berulang.
- PR #711 merged sebagai `865eaa4d5dcf4596686aff5173e35fc2acfa24cc`: document list menolak parameter pagination berulang.
- PR #712 merged sebagai `5322f63e53a707728b2e95208df1826a2a476c80`: correspondence list menolak parameter pagination berulang.
- PR #713 merged sebagai `72b47d66d3658c45fcf59c72235c5d5a40397a00`: eligible-member candidate list menolak parameter pagination berulang.
- PR #714 merged sebagai `fc8d3e727320e5a37e86aa7f22e61ee58c332a37`: parser bersama member API menolak query pagination ganda pada member list, change-request, appointment history, dan membership-change history.
- PR #715 merged sebagai `4553c5993400914f9d8fd41f83c03155f90d3ea2`: integration test authenticated HTTP untuk report list, version history, dan event history membuktikan query pagination ganda menghasilkan 400.
- Exact-head workflow run #706–#715 masing-masing lulus ketiga job wajib: Web, Go API/database, dan Browser E2E dengan PostgreSQL. Rincian #703–#705 tercatat pada bagian sebelumnya.
- PR #716 dan #717 ditutup tanpa merge karena integration tests dibuat sebelum fix dependensinya masuk ke main. Pengganti berbasis main terbaru adalah PR #718 (Budget/Cashbook HTTP tests) dan #719 (Fund Request/evidence HTTP tests); keduanya menunggu CI penuh pada snapshot ini. PR tertutup tidak dihitung sebagai deliverable.
- Seluruh perubahan di atas hanya menolak query pagination ambigu; tidak mengubah role, scope, alur keuangan, schema, atau kebijakan akuntansi. Tidak ada backlog acceptance row atau milestone yang dinaikkan. Closeout, jurnal penyesuaian, rekonsiliasi bank/kas, handover, iuran, dan operasional retensi bukti tetap terbuka.
