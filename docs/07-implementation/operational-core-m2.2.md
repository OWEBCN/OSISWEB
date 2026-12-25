# M2.2 — Operational Core Foundation

**Status:** M2.2 operational slices implemented: Proker proposal and amendment workflow; task lifecycle and history; committee roster; milestone/dependency lifecycle; activity, needs and rundown; project roles; issue follow-up and immutable history. Scoped member selectors are implemented for project roles, committee, issues, tasks and activity needs. Operational E2E coverage for the implemented slices is passing against the real Go API and PostgreSQL. Production role-to-permission grants remain default-deny and require separately approved role-to-action authority decisions. A date-scaled milestone timeline is implemented; it renders duration bars only when both dates exist, a point marker when only one date exists, and no fabricated duration when neither exists. All operational permissions remain default-deny until grants are explicitly approved.  
**Migrations:** `00019` through `00028` (operational core, workflow, amendments, task/committee/milestone/activity/project-role/issue history, and optional milestone start dates).

## Purpose

Create one reusable, period-bound operating model for Proker and its work. Division and role dashboards must be views over these shared records, not parallel implementations.

## Domain model

- **Proker:** period, optional owning division, unique period code, title, purpose, description, date range, lifecycle, progress and outcome.
- **Proker roles:** project-scoped assignments for `ketua_pelaksana`, `wakil_pelaksana`, and `sekretaris_proker`. Ending an assignment retains its row and actor/reason metadata; it does not mutate a permanent OSIS appointment.
- **Committee:** sections and period-bound member assignments, including a role label and PJ marker. Historical assignments are retained with `ends_at`.
- **Tasks:** parent Proker, optional same-period assignee, priority, status, progress and due date. State changes have a separate event-history table.
- **Timeline:** milestones and directed dependencies. Self-dependencies are prohibited; cycle detection and completion gating belong in the service layer before dependencies can be used to block work.
- **Activities:** Proker-linked activity concept, schedule, venue, readiness and lifecycle.
- **Needs/resources:** activity requirements, quantity/unit, fulfillment state and optional same-period responsible membership.
- **Issues:** Proker-linked (optionally activity-linked) obstacles with severity, owner, follow-up, status and resolution timestamp.

## Invariants

1. Every Proker belongs to one organization period. An optional division must belong to that same period.
2. Project role assignments and committee membership point to memberships in the Proker's period.
3. Task, activity, need and issue ownership references are constrained to the same period through composite foreign keys.
4. Activity-linked issues must reference an activity belonging to the same Proker.
5. Proker roles and committee assignments are project-level records. They never create, edit or end `organization.member_appointments`.
6. History is retained. Lifecycle transitions and consequential edits will be audited by the application service in the same transaction as the write.
7. Scope is derived by loading the persisted Proker and resolving its period/division. Client-supplied period or division identifiers are never trusted as authorization scope.
8. No role-permission grants are created by migration 00019. New permission catalog entries remain default-deny until the actor, scope and decision policy are explicitly approved.

## Approved Proker authority and workflow policy

These decisions are approved and must be preserved in implementation:

- Ketua Divisi may propose and edit Proker within the division scope; Ketua PSDM has the equivalent scope for PSDM.
- Ketua OSIS reviews all organization-wide Proker and may act across the organization within the approved authority.
- Secretary performs administrative review in the proposal workflow; Wakil Ketua may approve only through an explicit, active delegation from Ketua OSIS.
- Significant changes to budget, goals, or schedule require re-approval. A Proker cancellation requires a reason.
- Version, change, approval, and cancellation history is immutable.
- The Proker record identifies the responsible person, division, period, schedule, and funding. A budget must be approved before use.
- Treasurer records financial realization. Pembina is the final approver for funds.
- The responsible person drafts the completion report; Ketua Divisi/PSDM reviews within scope, Ketua OSIS reviews organization-wide, and Pembina may comment within authority. Approved reports are archived for the period; corrections create new versions rather than rewriting the archive.

Implementation status: API kini mendukung pengajuan draft, pemeriksaan administratif Sekretaris, persetujuan Ketua/Wakil melalui delegasi, pembatalan dengan alasan wajib, snapshot versi immutable, workflow events append-only, dan riwayat read-only. Pengeditan draft dikunci selama proposal diperiksa. Endpoint tetap default-deny: migration 00020 hanya menambah katalog permission tanpa role grants. Permintaan revisi oleh Sekretaris dan penolakan beralasan oleh Ketua/Wakil kini memiliki transisi tersendiri. Perubahan signifikan pada Proker yang sudah disetujui kini diajukan melalui amendemen terpisah: snapshot usulan dan versi dasar disimpan, Sekretaris melakukan pemeriksaan administratif, dan Ketua OSIS/Wakil dengan delegasi aktif memberi keputusan. Data Proker aktif tidak berubah sampai amendemen disetujui; keputusan persetujuan menerapkan perubahan dan membuat versi baru dalam satu transaksi. Permintaan revisi/penolakan dicatat sebagai riwayat dan tidak mengubah versi aktif. Persetujuan anggaran dan arsip laporan masih pending. Pemetaan role-to-position dan grant scope harus selesai sebelum workflow digunakan oleh jabatan organisasi. Kode posisi organisasi tidak di-hardcode karena ditetapkan per periode; sampai kode resmi disediakan dan divalidasi terhadap appointment aktif, tidak ada role grants yang diberikan.

## Permission catalog introduced

- `proker.read`, `proker.create`, `proker.update`, `proker.submit`, `proker.admin_review`, `proker.approve`, `proker.cancel`, `proker.manage_roles`
- `committee.manage`
- `task.read`, `task.manage`
- `activity.manage`
- `issue.manage`

`proker.approve` delegable hanya melalui mekanisme delegasi eksplisit dan aktif Ketua OSIS → Wakil Ketua. Permission workflow lainnya non-delegable. Katalog ini bukan matriks otorisasi; tidak ada role grants yang dibuat.

## Delivery sequence

1. Schema and migration/integrity tests.
2. Persisted Proker scope resolution in the authorization service, including period/division inheritance from the database; integration coverage verifies cross-division denial.
3. Read-only Proker list/detail HTTP API protected by `proker.read` and default-deny authorization.
4. Proker create/update HTTP workflows implemented behind `proker.create` / `proker.update`. Create binds to active period, validates input, relies on database division/period integrity, handles duplicate codes, and writes its audit event atomically. Update limits editable fields, uses an `updated_at` concurrency token, and writes its audit event atomically. Unit tests cover date parsing and UUID validation.
5. Proker list/create/draft-edit UI exposes submit, administrative review, request-changes, approve/reject, cancellation, workflow history, staged amendment submission, and amendment review/decision controls. All controls remain subject to server-side permission checks.
6. Task API supports list/create/update, active same-period assignee validation, due date, priority, status/progress and append-only before/after history. Initial UI supports task creation and status progression; richer assignee picker, overdue views and filtering remain pending.
7. Committee sections and member roster, with printable/exportable view.
8. Milestones/dependencies, cycle-safe scheduling and timeline view.
9. Activities, rundown, needs/readiness and execution state.
10. Issue reporting, follow-up, escalation and project activity feed.
11. Real PostgreSQL/API browser E2E, security boundary tests and progress traceability.

The sequence may be delivered in a small number of cohesive PRs, but each PR must leave `main` deployable and all CI checks green.

## Validation

- Commit `3c198522` (run `51013259755`) passed all three CI jobs: Web checks, Go API/database checks, and Browser E2E against the real Go API and PostgreSQL.
- The real-API browser suite now covers default-deny across 13 operational read endpoints; separate submitter, administrative reviewer and approver identities; immutable Proker workflow history; approved amendment/versioning; task and issue history; committee and project-role lifecycle; activity needs/readiness; milestone dependency cycle prevention and prerequisite gating; stale optimistic-concurrency conflicts; and issue resolution/closure with closed-issue no-reopen enforcement.
- Test-only roles, permissions, and synthetic membership are seeded exclusively into a disposable database whose name ends in `_test`. No production role grants are seeded.
- Earlier green runs are retained in PR #57 validation notes. The latest run above includes the final issue-status SQL typing fix and supersedes earlier pending/failed E2E runs.
- CI success validates the current PR branch; merge and production authorization remain separate decisions. All operational permissions remain default-deny until role-to-action grants are explicitly approved.

## Deferred authority decisions

Before role grants are added, approve a role-to-action matrix for:
- Proker creation and ownership (period-wide vs division-scoped).
- Proker edits by Ketua OSIS, Kadiv/Wakadiv and project leadership.
- Appointment/ending of project roles and committee membership.
- Task assignment, reassignment, completion and escalation.
- Who may change activity schedule/readiness and close issues.
- Which actions, if any, can be explicitly delegated to Wakil Ketua.

Until then, the API remains default-deny for ungranted permissions. Technical Admin does not gain organizational authority by default, and Pembina approval is not added to project workflows unless a separate policy requires it.


## Proposal workflow API slice

- `POST /api/v1/operations/prokers/{id}/submit`: membuat snapshot JSON immutable dan memindahkan status dari `draft` ke `submitted`.
- `POST /api/v1/operations/prokers/{id}/administrative-review`: mencatat pemeriksaan administratif Sekretaris dan memindahkan `submitted` ke `admin_reviewed`.
- `POST /api/v1/operations/prokers/{id}/decision`: mencatat persetujuan dari `admin_reviewed`; authorization mendukung Ketua OSIS atau delegasi aktif Ketua kepada Wakil Ketua.
- `POST /api/v1/operations/prokers/{id}/request-changes`: Sekretaris mengembalikan proposal dengan alasan wajib.
- `POST /api/v1/operations/prokers/{id}/reject`: Ketua OSIS atau Wakil dengan delegasi aktif menolak proposal dengan alasan wajib.
- `POST /api/v1/operations/prokers/{id}/cancel`: mewajibkan alasan pembatalan.
- `GET /api/v1/operations/prokers/{id}/history`: mengembalikan snapshot versi, workflow events, dan metadata amendemen secara kronologis.
- `POST /api/v1/operations/prokers/{id}/amendments`: menyimpan snapshot usulan perubahan terpisah dari data aktif.
- `GET /api/v1/operations/prokers/{id}/amendments` dan `GET /api/v1/operations/prokers/{id}/amendments/{amendmentID}`: membaca daftar/detail amendemen.
- Endpoint amendemen `administrative-review`, `request-changes`, `approve`, dan `reject` menerapkan pemeriksaan Sekretaris serta keputusan Ketua/Wakil dengan delegasi aktif. Persetujuan menerapkan perubahan dan membuat versi baru secara atomik; base version yang kedaluwarsa ditolak.
- Migration 00020 menambahkan trigger append-only untuk versi/workflow events. Migration 00021 melindungi isi amendemen, metadata keputusan, transisi status, dan menolak rollback setelah riwayat amendemen tercatat. Migration 00022 menambahkan trigger append-only untuk task events.
- Setiap transisi memakai serializable transaction, row lock, permission middleware, trusted-Origin guard, dan audit event.


## Task API slice

- `GET /api/v1/operations/prokers/{prokerID}/tasks`: daftar tugas dalam scope Proker.
- `POST /api/v1/operations/prokers/{prokerID}/tasks`: membuat tugas hanya pada Proker yang telah disetujui; penanggung jawab opsional harus merupakan membership aktif pada periode Proker yang sama.
- `PUT /api/v1/operations/prokers/{prokerID}/tasks/{taskID}`: memperbarui detail, prioritas, tenggat, penanggung jawab, status dan progres dengan optimistic concurrency melalui `expected_updated_at`. Status selesai wajib memiliki progres 100%; status lain tidak boleh 100%.
- `GET /api/v1/operations/prokers/{prokerID}/tasks/{taskID}/history`: menampilkan jejak perubahan sebelum/sesudah secara kronologis.
- Semua write memakai trusted-Origin guard, serializable transaction, row lock, audit event, dan permission middleware. `task.read` / `task.manage` tetap catalog-only tanpa grants otomatis.


## Committee management slice

- Migration 00023 adds `ended_by`, enforces one active assignment per member per Proker and one active PIC per section, and records append-only committee events. Assignment source fields cannot be rewritten or deleted; ending an assignment is a one-time transition with actor and timestamp.
- `GET /api/v1/operations/prokers/{prokerID}/committee` returns sections and current/past committee assignments.
- `POST /api/v1/operations/prokers/{prokerID}/committee/sections` creates a section.
- `POST /api/v1/operations/prokers/{prokerID}/committee/members` assigns an active membership from the same Proker period, optionally to a section and PIC role.
- `POST /api/v1/operations/prokers/{prokerID}/committee/members/{committeeMemberID}/end` ends an active assignment without deleting history.
- All writes require an approved Proker, serializable transaction, audit event, trusted-origin guard and `committee.manage`; reads use `proker.read`. No role grants are seeded.
- Initial UI supports section creation, member assignment, viewing active/past assignments and ending an assignment. The membership selector is scoped to active memberships in the Proker period and displays only full name and membership ID.


## Milestone and timeline slice

- Migration 00024 adds append-only milestone events and one-time dependency retirement with actor/timestamp metadata. Milestone dependency permissions remain catalog-only.
- `GET /api/v1/operations/prokers/{prokerID}/milestones`, `POST .../milestones`, and `PUT .../milestones/{milestoneID}` support list/create/update/status with optimistic concurrency.
- Dependency endpoints add/remove edges only within the same Proker. A recursive graph check rejects cycles; a milestone cannot be marked done while any active dependency is unfinished.
- All writes require an approved Proker, serializable transaction, audit event, trusted-origin guard and `milestone.manage`; reads use `milestone.read`.
- UI supports timeline listing, milestone creation, inline editing of title/description/start date/due date, status progression, dependency management, drag-and-drop ordering, and accessible up/down ordering controls. Migration 00028 adds an optional `starts_on` date and a database constraint preventing a start date later than the due date; existing milestones remain valid with a null start date. API create/update/list and immutable before/after snapshots expose both dates, and the server rejects invalid ranges. The timeline scales bars against the earliest/latest dates present: milestones with both dates render as duration bars, one date renders as a point, and records without dates do not receive fabricated durations. Atomic reorder still requires the complete milestone set, unique IDs and optimistic-concurrency timestamps, and records immutable history plus audit events. Unit coverage includes valid/invalid date ranges and reorder request validation.


## Activity, needs and rundown slice

- Migration 00025 adds structured activity rundown rows and immutable activity event history; `activity.read` is catalog-only and no role grants are seeded.
- Activity endpoints list, create and update activities inside an approved Proker. Updates use optimistic concurrency and all writes emit audit plus append-only activity events.
- Activity needs can be listed and created with optional quantity, unit and same-period responsible membership validation through existing foreign keys.
- Rundown items can be listed, created, and edited with ordered agenda entries, optional start/end timestamps and location. Edits use optimistic concurrency and append before/after event history; source records are not deleted.
- The first UI supports activity creation, needs capture/status progression, rundown creation/editing, and activity status changes. Rundown edits use an inline form for title, description, start/end time, location, and sort order; client validation rejects invalid order and end times that do not follow start times. Updates use the item's updated_at concurrency token and are audited with append-only before/after history. Need creation and status updates recompute readiness from non-cancelled needs; activities cannot be marked ready/running/completed until readiness reaches 100%, and adding a new unmet need automatically moves a ready activity back to preparation. Needs owner selection now uses a scope-isolated active-membership picker; real-API E2E verifies need creation, transition to available, and automatic readiness recomputation.


## Project roles and issue follow-up slice

- Migration 00026 adds immutable Proker role assignment source fields and append-only assignment/end events. A role can be ended once with actor and reason; active role uniqueness remains enforced by the base schema.
- Proker role APIs list, assign and end the period-bound roles `ketua_pelaksana`, `wakil_pelaksana`, and `sekretaris_proker`. Assignment requires active membership in the same Proker period. No role grants are seeded.
- Migration 00027 adds append-only issue history. Issue APIs list, report, update, escalate, resolve and close issues within an approved Proker, with audit events and optimistic concurrency.
- Initial UI panels support role assignment/history and issue reporting/status progression. Issue owners can now be selected from active memberships in the same Proker period; the API independently validates that scope on create/update. The issue panel exposes append-only event history, and users with read-only Proker access can still view issues even when they cannot load the management-only owner picker. Rich issue evidence/document attachment is intentionally deferred to the shared evidence/document library milestone rather than accepting arbitrary URLs or unverified files.


## Minimal membership picker and issue history

- Scoped `eligible-members/roles`, `eligible-members/committee`, `eligible-members/issues`, `eligible-members/tasks`, and `eligible-members/activities` endpoints return only membership UUID and full name for active memberships in the Proker's period. Results are server-paginated (maximum 100/page, offset ceiling 10,000); the UI collects all pages before caching the selector, and explicitly errors rather than silently presenting a partial candidate list if the ceiling is reached. No member number, contact data, or profile details are returned.
- The UI now uses member selectors instead of requiring users to type raw membership UUIDs for Proker roles and committee assignments. Each selector cache is isolated by its permission scope so a member list loaded through one management permission cannot silently enable another module’s assignment controls.
- Issue history is exposed as a read-only event timeline with actor, event type, before/after state and timestamp.


### Penugasan anggota pada tugas dan kebutuhan aktivitas

- Pemilihan penanggung jawab tugas dan kebutuhan aktivitas menggunakan daftar anggota aktif pada periode Proker yang sama; antarmuka tidak meminta pengguna memasukkan UUID secara manual.
- Endpoint daftar anggota untuk tugas dilindungi `task.manage`, sedangkan endpoint daftar anggota untuk kebutuhan aktivitas dilindungi `activity.manage`. Keduanya hanya mengembalikan ID keanggotaan dan nama lengkap, dibatasi maksimal 500 anggota.
- Validasi server tetap menjadi otoritas: penanggung jawab harus merupakan keanggotaan aktif dalam periode Proker. Pengguna yang hanya memiliki akses baca tetap dapat melihat daftar tugas/aktivitas, tetapi tidak memperoleh akses daftar anggota atau kontrol penugasan.

## Operational Core browser authorization regression

- The real-API browser suite now includes `operations.default-deny.real-api.spec.ts`, executed against the ephemeral Go API and PostgreSQL environment.
- The isolated E2E seed creates a persisted synthetic active-period Proker and authenticates with the dedicated ordinary account (which receives no privileged role assignment); project-scope requests therefore resolve a real resource before authorization is evaluated. The test verifies that Proker, workflow history/amendments, tasks/history, committee, milestones, activities/rundown/needs, issues/history, and project-role reads all return HTTP 403.
- This guards the approved default-deny baseline and prevents a future route or permission regression from exposing operational records to an ordinary account.
- This default-deny test is complemented by `operations.workflow.real-api.spec.ts`, which uses only the disposable E2E database and test-only period-scoped roles.
- The positive workflow test uses separate submitter, administrative reviewer, and final approver accounts; it verifies submitted → admin_reviewed → approved, three immutable history events, and three distinct actor IDs.
- After approval, the same test exercises task creation/history, milestone creation with start/due dates, activity creation, need creation and availability/readiness recomputation, rundown creation, issue reporting/history, committee section/member assignment, and Proker role assignment/end.
- The E2E seed creates one synthetic active member/membership for committee and Proker-role validation. It refuses to seed any database whose name does not end in `_test`; production migrations and role grants remain unchanged.
- Commit `78bc679` passed all three CI jobs in run `51009712108`; the PostgreSQL-backed browser job reports 6 passing real-API tests.
