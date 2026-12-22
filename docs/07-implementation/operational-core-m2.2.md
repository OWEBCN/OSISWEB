# M2.2 — Operational Core Foundation

**Status:** schema, persisted Proker authorization-scope resolution, default-deny Proker read API, permission-gated Proker create/update endpoints, and input primitive tests implemented; other operational workflows and UI remain in progress.  
**Migration:** `00019_create_operational_core.sql`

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

## Permission catalog introduced

- `proker.read`, `proker.create`, `proker.update`, `proker.manage_roles`
- `committee.manage`
- `task.read`, `task.manage`
- `activity.manage`
- `issue.manage`

All are non-delegable at this stage. This is a catalog only, not an authorization matrix. No direct role grant is implied for Ketua OSIS, Kadiv, Wakadiv, Ketua Pelaksana, Sekretaris, or members.

## Delivery sequence

1. Schema and migration/integrity tests.
2. Persisted Proker scope resolution in the authorization service, including period/division inheritance from the database; integration coverage verifies cross-division denial.
3. Read-only Proker list/detail HTTP API protected by `proker.read` and default-deny authorization.
4. Proker create/update HTTP workflows implemented behind `proker.create` / `proker.update`. Create binds to active period, validates input, relies on database division/period integrity, handles duplicate codes, and writes its audit event atomically. Update limits editable fields, uses an `updated_at` concurrency token, and writes its audit event atomically. Unit tests cover date parsing and UUID validation.
5. Proker list/detail UI and project-role history.
6. Committee sections and member roster, with printable/exportable view.
7. Tasks, assignee scope, status/progress history and overdue queries.
8. Milestones/dependencies, cycle-safe scheduling and timeline view.
9. Activities, rundown, needs/readiness and execution state.
10. Issue reporting, follow-up, escalation and project activity feed.
11. Real PostgreSQL/API browser E2E, security boundary tests and progress traceability.

The sequence may be delivered in a small number of cohesive PRs, but each PR must leave `main` deployable and all CI checks green.

## Validation completed

- GitHub Actions run #331 passed all three jobs: Web checks, Go API/database checks, and browser E2E against the real Go API and PostgreSQL.
- The Proker list/detail endpoints and persisted project-scope authorization changes passed CI run #331.
- Proker create/update workflows and primitive validation tests were added after run #331. CI for the current branch commit is running and must pass before this increment is considered validated.

## Deferred authority decisions

Before role grants are added, approve a role-to-action matrix for:
- Proker creation and ownership (period-wide vs division-scoped).
- Proker edits by Ketua OSIS, Kadiv/Wakadiv and project leadership.
- Appointment/ending of project roles and committee membership.
- Task assignment, reassignment, completion and escalation.
- Who may change activity schedule/readiness and close issues.
- Which actions, if any, can be explicitly delegated to Wakil Ketua.

Until then, the API remains default-deny for ungranted permissions. Technical Admin does not gain organizational authority by default, and Pembina approval is not added to project workflows unless a separate policy requires it.
