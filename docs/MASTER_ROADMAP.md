# OWEB — Master Roadmap & Feature Traceability

> Status: proposed authoritative delivery roadmap, based on the current repository, the available ROLE NEEDS and MASTER CHECKLIST documents, and previously approved project decisions.
> Last reviewed: 22 December 2026.
> This document does not replace milestone history or authorize changes to role permissions. It separates shipped work, in-flight work, future scope, and conditional engineering controls.

## 1. Sources and confidence

This roadmap reconciles:
- Repository implementation and migrations on `main`.
- The active changes in PR #55 (branch `feat/m2.1-member-mutation-foundation`), which are not yet merged.
- `ROLE NEEDS.txt` as the role-based product feature inventory.
- `CHECKLIST.txt` as a broad engineering/quality checklist, not a promise that every listed technology or capability must be built.
- Approved decisions recorded in repository security/decision documents and project context.

A standalone, approved PRD/FRS was not found in the current repository documentation inventory. Therefore this is the best consolidated roadmap from available evidence, but it must not be represented as a signed-off PRD. Keep the original source documents; this file is the traceability and sequencing layer.

## 2. Rules that prevent duplicate work

1. A feature is **Done** only when it is on `main` and its required checks pass. A branch or open PR is **In progress**, never Done.
2. Reuse the existing authentication, authorization, audit, identity, and organization foundations. Do not rebuild them inside business modules.
3. Build shared business primitives once. Division dashboards and workflows must consume shared Proker, Task, Event, Document, Report, Agenda, and Notification records rather than create duplicate parallel systems.
4. A feature can be shared by many roles without being implemented multiple times. Role-specific pages are views and permission scopes over the same domain capability.
5. Do not grant a role because its name appears in ROLE NEEDS. Each permission must have an approved actor, scope, and decision rule. Default-deny remains in force.
6. Keep current milestone identifiers. M2 remains the business-module umbrella; M2.1 is the existing member/organization work. Do not renumber historical milestones.
7. The checklist's conditional, optional, and not-applicable items must be classified before implementation. Do not turn the entire checklist into product scope.

## 3. Verified implementation baseline

### Done on `main` (do not rebuild)

| Area | Verified baseline |
|---|---|
| M0–M1.1 | Monorepo foundation, web/API scaffold, PostgreSQL connectivity, health/readiness, migrations, CI |
| M1.2 | Identity and organization schema: users, sessions/MFA, periods, divisions, positions, members, memberships, appointments |
| M1.3 | Authorization schema: roles, permissions, scoped assignments, delegation data |
| M1.4 | Append-only audit schema, audit writer, request/actor context and HTTP integration |
| M1.5 | Password hashing, session lifecycle, TOTP MFA, recovery codes, authentication HTTP, account recovery |
| M1.6 | Authorization service, default-deny, scoped RBAC/ABAC, delegation enforcement, role/permission catalog, role assignment lifecycle and APIs, scoped read/catalog APIs, Ketua role management UI |
| M1.7 | Admin account recovery UI and Pembina MFA reset review UI |
| M1.5+ QA | Real API + PostgreSQL browser E2E for login/session/logout, MFA enrollment/challenge/replay prevention, recovery code single-use/rotation, password change/session revocation, Admin recovery, Pembina MFA reset review and role-management paths |

The authoritative detailed history remains in `docs/PROJECT_PROGRESS.md` and the associated implementation/security specifications. Some progress entries in that file need synchronization with PR #55 and the latest QA status; this roadmap does not erase the historical PR record.

### In progress — M2.1 Member & Organization Operations

PR #55 is open, draft, and unmerged. It contains:
- Permission-gated member directory and limited placement lookup.
- Direct, audited corrections for approved member fields.
- Membership status request/review workflow for `inactive` and `completed`, with revisions and immutable events/snapshots.
- Division placement execution within the active period, atomically transitioning the active appointment set while preserving position identity and history.
- Read-only organization structure and member appointment/change histories.
- Narrow role grants and policy documentation.

**Current gate:** CI run #319 (commit `81b78fc2b562fad47c7c6d1143e0b70529b9c847`) failed in Go/API tests. Web checks and real API browser E2E passed. The failing test is `TestMemberChangeRequestReadViewsSeparateSubmitterAndPembinaScope`; the Pembina review queue included an `awaiting_approval` request that the test expected to be excluded. Fix and rerun CI before treating M2.1 as complete. Do not merge without explicit approval.

**Explicitly not included in M2.1:** contact-data access, broad `member.manage`, general directory read for PSDM/BPH Secretary, organization-structure CRUD, position CRUD, or speculative coaching fields. These remain excluded or separately gated by authority and data-model decisions.

## 4. Fixed delivery sequence after M2.1

### M2.2 — Operational Core: Proker, Activities, Tasks, Timeline & Committees

Build this before division-specific modules. It is the central operating model for the organization.

Scope:
- Proker master record, purpose, description, owner division, period, lifecycle/status, dates, progress and outcome.
- Proker roles: Ketua Pelaksana, Wakil Pelaksana, Sekretaris Proker, with period/project-scoped authority and immutable assignment history.
- Committee membership, sections/seksi, role in committee, person-in-charge (PJ), membership transitions and printable/exportable roster.
- Tasks and follow-ups: assignee, deadline, priority, status, progress, notes, revision/history and overdue handling.
- Timeline/milestones and dependencies.
- Activities/events under a Proker: concept, plan, date/time/place, participants, rundown, needs/resources, readiness checklist and execution status.
- Issues/constraints: report, severity/impact, owner, follow-up, escalation and history.
- Proker activity feed and monitoring data.

Primary ROLE NEEDS coverage: Ketua OSIS Proker and Monitoring Divisi; Kadiv/Wakadiv Proker and Tasks; Ketua Pelaksana Proker dashboard/detail, committee, task, timeline, activity, planning, rundown, needs, monitoring and issue tracking; member/committee self views.

Acceptance boundary:
- All records are period-bound and linked to the correct Proker/division.
- Proker roles never mutate permanent OSIS appointments.
- Authorization derives resource scope from persisted records, not untrusted client scope.
- All important transitions are audited and tested.
- No separate copy of task/timeline/committee features is created for each division.

### M2.3 — Proposal, Documents & Secretariat Administration

Build proposal and administrative workflows on top of the Operational Core.

Scope:
- Proposal draft, submission, review, revision, rejection, approval, cancellation and immutable decision/revision history.
- Proposal content: background, purpose, concept, target/audience, schedule/place, committee, rundown, budget plan, funding source, needs and attachments.
- Staged review: Ketua OSIS stage review where authorized; final Pembina approval remains exclusive and non-delegable where required by existing policy.
- Administrative completeness checklist for each Proker/activity.
- Organization documents: upload, metadata, preview/download, version/history, controlled replacement, retention and archive.
- Incoming/outgoing letters, letter lifecycle, follow-up, templates and generated numbering with uniqueness/concurrency guarantees.
- Meeting records, minutes, decisions and action items are shared with the cross-cutting operations phase if they can be delivered more efficiently there; do not implement separate meeting systems for each role.
- SK, cooperation documents, supporting documents and project administrative package.

Primary ROLE NEEDS coverage: Ketua proposal review/approval; Secretary dashboard, letters, numbering, proposal administration, documents, meeting/minutes, reports, archives and search; project leader proposal/documents/admin completeness.

Acceptance boundary:
- Revision notes and rejection reasons are mandatory where specified.
- Every approval records actor, time, decision and reason/note.
- Final Pembina approval and final finance approval are not delegable.
- File authorization, size/type validation, private storage and audit are implemented before production use.

### M2.4 — Finance Core

Build one finance ledger and workflow; Proker/division/BUMF screens consume it through scoped views.

Scope:
- Cash ledger, opening/closing balances, income, expenses, categories and transaction history.
- Funding requests linked to Proker/activity, review, revision, recommendation and final approval.
- Budget plan, approved amount, disbursement, expenditure, remaining budget and variance.
- Transaction verification, rejection/cancellation with reasons, receipts/evidence and audit history.
- Member dues/payments and manual payment records; QR/payment-provider integration only after provider and legal/operational requirements are approved.
- Cash reconciliation: system vs actual balance, discrepancies, adjustments and review history.
- Finance reports by period, Proker, division, source and category; PDF/Excel/print exports.
- Separation of duties: Treasurer may prepare/record/disburse only within approved authority; Pembina final approval remains exclusive where policy requires.

Primary ROLE NEEDS coverage: Treasurer dashboard, cash, transactions, funding requests, approvals, disbursements, member payments, QR payments (conditional), Proker/division finance, reconciliation, evidence, reporting and archive; Ketua finance monitoring; Proker leader budget/funding visibility.

Acceptance boundary:
- No duplicate balance calculation in each module; one source-of-truth ledger.
- A disbursement cannot bypass required Pembina approval.
- Transactions are not silently overwritten; corrections are traceable and auditable.
- Financial exports respect scope and permissions.

### M2.5 — Shared Organization Operations

Deliver shared capabilities once and expose role-specific views.

Scope:
- Agenda/calendar (month/week/day) for Proker, activities, meetings, deadlines, school/organization events and follow-up dates.
- Meetings, attendance lists, agenda, materials, minutes, decisions, owners and due dates.
- Reports: Proker, division, activity, administration and finance; draft/submit/review/revision/final/archive lifecycle.
- Shared document and evidence library, searchable by period/division/Proker/type/status/owner.
- Shared issue/obstacle tracking and follow-up where not already included in M2.2.
- Notifications: in-app first, with categories, read/unread, deduplication, delivery history, retry and deep links. Email/push/SMS are conditional integrations, not assumed.
- Global search across authorized Proker, tasks, proposals, documents, reports, meetings, members and divisions.
- Period-aware archive for Proker, proposals, reports, decisions, correspondence, documents, finance, structure and committee history.

Primary ROLE NEEDS coverage: Secretary, Ketua, Treasurer, Kadiv/Wakadiv, project leaders and division members. This phase covers repeated requirements such as calendar, meeting, reports, notifications, search and archive without building each one per role.

### M2.6 — Division Workflows (extensions over shared core)

Implement division-specific data and screens only after M2.2–M2.5 provide reusable primitives.

| Division | Distinct extension scope |
|---|---|
| HUMAS | Sponsor and partnership pipeline, school/agency directory, outreach/follow-up, communications, cooperation records and HUMAS reporting |
| PSDM | Member development/evaluation, attendance insights, birthday reminders, follow-up, member activity and PSDM programs |
| MENFOKOM | Content calendar, briefs, content production/review/revision, design/video/photo assets, talent assignments, publication records and publication monitoring |
| KESBUD | Cultural/activity concepts, participant and committee management, practices/rehearsals, rundown, resource needs, attendance and activity reporting |
| BUMF | Product catalog, stock movements, production, sales, orders, payment recording, suppliers, costs, profit/loss, sales targets and BUMF reporting |

Rules:
- Division identities and membership are period-specific; divisions may change between periods.
- Kadiv/Wakadiv authority is division-scoped. A division role cannot mutate permanent OSIS structure or access another division without an explicit grant.
- BUMF implementation is intentionally scheduled after the system core is stable, consistent with the approved project decision.
- BUMF must use the finance foundation for money movement; inventory/production/sales are BUMF-specific domain records.

### M3 — Member Self-Service, Recruitment & Public Experience

Scope:
- Member self-service: own profile fields approved for self-edit, own tasks, attendance, activities, follow-ups, permitted evaluation feedback, documents, notifications and account settings.
- Recruitment: applicant account/application, required information/documents, review stages, status tracking, acceptance/rejection and transition to member onboarding.
- AspiWa/public aspiration or feedback channel, with intake, moderation, routing, response status and privacy/abuse controls. Preserve the product name; confirm its final operational definition against its source specification before implementation.
- Public portal: organization profile, current structure/period as approved for publication, public programs/activities, news/publications, announcements and public contact/information.
- Content publishing and public-facing archive with publication approval and visibility controls.

The public and internal experiences are planned for simultaneous launch. This phase must therefore be completed and accepted before the shared release gate; it is not a reason to launch internal first.

### M4 — Help, Mascot, AI Assistant & PWA Enhancements

Scope:
- In-app help focused on app-use tutorials and step-by-step guidance, narrated by the OWEB mascot; it is not a formal course/certification system.
- AI Assistant after core workflows are stable, with role/scope-aware access, safe tool boundaries, source-grounded answers, privacy controls and explicit confirmation for consequential actions.
- Mascot voice direction: male, childlike/chibi, cute, cheerful, light and friendly. Keep mascot name configurable until a final name is chosen.
- PWA installability, update handling, offline fallback and carefully scoped offline behavior. Do not cache sensitive member/finance data or permit unsafe offline writes.
- Push notifications only after browser/device support, permission UX and delivery controls are tested.

### M5 — Production Readiness & Simultaneous Release

This is a release gate, not a substitute for feature delivery.

Required gates:
- Complete end-to-end use cases for every approved role and permission scope.
- Regression CI: Go/API/database, web type-check/build, browser E2E against real API and PostgreSQL.
- Security review: authorization/IDOR, session/MFA/recovery, CSRF/CORS, input validation, file upload/download, secret handling, security headers and dependency scanning.
- Privacy/data review: data inventory, minimization, contact-data restrictions, retention/deletion policy, privacy notice and Indonesian personal-data protection review.
- Mobile-first QA on common Android browsers, low-end devices, small viewports and poor network conditions.
- Accessibility checks (semantic structure, keyboard/focus, labels/errors, contrast, screen reader essentials and reduced motion).
- Performance budgets, API/database query review and load testing appropriate to expected school usage.
- Production infrastructure: HTTPS/domain, trusted origins, secret manager, distributed rate limiting if multi-replica, least-privilege DB runtime role, object storage policy, backup/restore test, monitoring/alerts and rollback procedure.
- Operational documentation: admin manual, user guides, incident/recovery runbooks, deployment and maintenance procedures.
- Admin use-case testing and Pembina approval within the Pembina's authority.
- Public and internal experiences released together after all gates pass.

## 5. Role-to-module traceability

This table is the anti-duplication map. It describes which shared modules serve each role, not separate implementations per role.

| Role / user group | Shared modules and specific views |
|---|---|
| Admin | Technical account lifecycle, sessions, recovery, audit, system configuration, operational dashboard. No automatic organizational approval or structure authority. |
| Pembina | Oversight dashboards, final proposal/finance approvals, designated membership decisions, MFA reset review, audit/oversight within authority. |
| Ketua OSIS | Organization dashboard, Proker/division monitoring, scoped role assignment, proposal stage approval, directions/follow-up, finance and report overview. |
| Wakil Ketua OSIS | Ketua-scoped delegated work only when explicit, permission/time/scope-valid delegation exists; no implicit inherited management. |
| Sekretaris / Sekretaris BPH | Correspondence, numbering, proposal/document administration, meetings/minutes, agenda, reports, archives; BPH member workflows only within approved scope. |
| Bendahara | Finance ledger, requests, transactions, disbursement, evidence, reconciliation and finance reporting within approved separation of duties. |
| Kadiv / Wakadiv | Shared Proker/tasks/events/committee/reports/agenda/issues for their division scope; no permanent OSIS structure mutation by implication. |
| Ketua Pelaksana Proker | Project-scoped dashboard, committee, tasks, timeline, activities, needs, budget visibility, documents, issues and reports. |
| Division members / committee members | Own assignments, tasks, attendance, activity, permitted documents, reports and follow-ups in their scope. |
| PSDM leadership | PSDM extension plus approved member-data and coaching/evaluation scope; sensitive fields remain separately controlled. |
| HUMAS leadership | HUMAS extension: partnership, sponsor, outreach, communications and cooperation records. |
| MENFOKOM leadership | MENFOKOM extension: content pipeline, production, assets, talent, publication and monitoring. |
| KESBUD leadership | KESBUD extension: concepts, participants, committees, practices, rundown, needs and attendance. |
| BUMF leadership | BUMF extension: inventory, production, sales, orders, supplier and business performance, connected to finance core. |
| Anggota | Member self-service and participation views; no general access to other members' private data. |
| Calon Anggota | Recruitment application and status views only. |
| Public visitor | Publicly approved content only; no access to internal organization data by default. |

## 6. Cross-cutting engineering checklist classification

The MASTER CHECKLIST is a completeness control, not a backlog of 300+ separate features. Apply it to every phase.

**Required for OWEB:** mobile-first responsive behavior; secure authentication/authorization; API validation and error handling; database integrity/migrations/backup; audit of sensitive actions; accessibility baseline; Indonesian localization; privacy/data minimization; unit/integration/E2E/regression tests; CI/CD gates; production monitoring/logging; deployment/rollback; user/admin documentation.

**Conditional — implement only when the related capability/provider is selected:** email/SMS/push delivery, payment QR/provider integration, object storage provider, external APIs/webhooks, background queues, distributed rate limiting (required if multiple API replicas), offline synchronization, advanced analytics, advanced media processing.

**Optional or not currently justified:** A/B testing, multi-tenant isolation, SMS, complex BI/cohort analytics, multiple external provider fallbacks, canary/blue-green deployment, and elaborate experimentation systems. Reassess only if actual usage, risk, or hosting design justifies them.

**Do not treat as automatic requirements:** every checklist item involving technologies, integrations, analytics, and deployment patterns. Record a decision and reason before adding them to scope.

## 7. Deferred decisions and hard boundaries

- Structure/division/position CRUD and appointment authority require separate actor-specific governance approval; read-only structure does not imply mutation rights.
- Member contact data remains excluded until a specific access policy is approved.
- Coaching/evaluation data needs its own approved data model and field-level authority; do not invent fields in the member profile.
- Complete Secretary, Treasurer, Kadiv/Wakadiv, and member permission matrices before granting capabilities not already approved.
- Technical Admin provisioning and Pembina bootstrap/replacement remain separate protected procedures.
- Public AspiWa workflow details must be confirmed against the product decision/source specification.
- Hosting, storage, email, payment, analytics and other providers remain undecided until explicit technical selection.

## 8. Immediate execution order

1. Resolve the single failing Go integration test in PR #55, rerun all CI jobs, then request review. Do not merge without explicit approval.
2. Keep M2.1 as the member/organization foundation; do not add unrelated profile or structure features to it.
3. Start M2.2 Operational Core as the next new product module: Proker → committee/project roles → tasks/timeline → activities/rundown/needs → issues/progress.
4. In parallel with M2.2 design, finalize only the permissions needed for those flows; do not reopen completed authentication/authorization foundations.
5. Deliver M2.3 proposal/admin workflows, then M2.4 finance, then M2.5 shared organization operations.
6. Build M2.6 division extensions using the shared modules; BUMF stays after core stability.
7. Deliver M3 public/recruitment/AspiWa and M4 help/AI/PWA before the simultaneous launch gate.
8. Run M5 readiness gates, Admin use-case testing and Pembina approval before release.

## 9. Definition of Done for every milestone

A milestone is Done only when:
- Its requirements and acceptance criteria are mapped to ROLE NEEDS and this traceability document.
- Its data model, API, UI and permission/scope boundaries are implemented.
- Audit events and history behavior are implemented for consequential actions.
- Migrations are safe and integration tests cover allowed and denied paths.
- Web checks, Go/API/database tests, production build and relevant real-browser E2E pass.
- Documentation and `docs/PROJECT_PROGRESS.md` are updated.
- The change is merged into `main` after the required review/approval.

A feature not yet approved remains Deferred; a feature in an open PR remains In progress; a feature with failing checks remains Blocked.
