# Member Data Field Authority Map

**Status:** Schema inventory and implementation boundary for M2.1. This document does not create new permissions or approve fields beyond the existing authority matrix.

## 1. Current persisted member data

The current organization schema defines these fields:

| Table | Field | Meaning / current use | M2.1 boundary |
|---|---|---|---|
| `organization.members` | `full_name` | Member's recorded name | Direct correction through `member.profile.manage` |
| `organization.members` | `member_number` | Organization member number | Direct correction through `member.number.manage` |
| `organization.members` | `status` | Global member lifecycle: active, inactive, alumni, removed | Not interchangeable with period membership status; no direct M2.1 mutation route |
| `organization.members` | `joined_at` | Optional joining date | Existing column, but no explicit field-level mutation contract yet; keep read/write out of scope until mapped |
| `organization.memberships` | `status` | Period membership: active, inactive, completed | Request by authorized officers; Pembina approval required before applying |
| `organization.memberships` | `starts_on`, `ends_on` | Period membership dates | No separate mutation contract yet |
| `organization.member_appointments` | `position_id`, `division_id`, `status`, `starts_on`, `ends_on` | Period-scoped appointments and placement history | Division-placement workflow may transition all active placements atomically; position identity and history remain protected |

The schema currently has no dedicated member coaching/development table or persisted coaching fields. The permission catalog contains `member.coaching.manage`, but that permission alone is not a data model or authorization to invent fields. Coaching data remains unimplemented until its actual fields, lifecycle, scope, and audit requirements are designed.

## 2. Existing role boundaries

- **Ketua OSIS:** `member.profile.manage` and `member.number.manage`; may request membership-status changes; may execute division placement.
- **Ketua PSDM:** `member.profile.manage` and `member.coaching.manage` within PSDM scope; may request membership-status changes; is not a division-placement executor.
- **Sekretaris BPH:** `member.number.manage` and `membership.administer`; may request membership-status changes; may execute division placement. This does not grant general member-directory access.
- **Pembina:** `member.change.approve` for the designated membership-status workflow. Pembina approval is not part of division placement.
- **Admin teknis:** no organization data access is implied by technical administration.

## 3. Implemented mutation contracts

- `full_name`: direct audited correction for roles with `member.profile.manage`.
- `member_number`: direct audited correction for roles with `member.number.manage`.
- `membership_status`: request for `inactive` or `completed`; membership remains unchanged while pending; Pembina approval applies the transition.
- `division_id`: Ketua OSIS or Sekretaris BPH executes a complete active-period placement transition after organizational consideration; all active appointment rows transition together, old rows remain history, and `position_id` is preserved.

Every mutation remains period-scoped and server-authorized. Audit and before/after records are written transactionally. Contact information remains excluded.

## 4. Explicitly not inferred

The existence of a database column or permission does not by itself authorize a new API mutation. In particular:

- `joined_at` is not added to profile mutation until its field-level authority and correction rules are explicitly mapped.
- Global member `status` is not treated as period membership `status`.
- Membership date fields are not added to the membership-status request as side effects.
- No coaching/development fields are invented; the current schema has no such dedicated table.
- Division/position catalog maintenance and appointment-position changes remain separate from division placement and require their own approved execution authority.

## 5. Next implementation boundary

The next safe work is to complete membership-administration contracts using the existing membership model and permissions, while preserving Pembina approval for membership-status transitions. New profile, coaching, contact, division-catalog, or position mutations must not be added by inference from a broad permission label.
