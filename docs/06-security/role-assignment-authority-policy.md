# M1.6.7 — Role Assignment Authority Policy

**Status:** approved policy baseline  
**Decision:** Ketua OSIS and technical Admin have separate, non-overlapping responsibilities.

## Purpose

Define who may assign and revoke OWEB roles without allowing technical account administration to become organizational authority. All authorization remains default-deny and all changes must be auditable.

## Authority matrix

| Operation | Ketua OSIS | Technical Admin |
|---|---|---|
| Assign/revoke `anggota` role | Allowed within an authorized active period | Not allowed |
| Assign/revoke `sekretaris` or `bendahara` role | Allowed within an authorized active period and matching scope | Not allowed |
| Assign/revoke `ketua_osis` or `wakil_ketua_osis` role | Not through the ordinary role-assignment API | Not allowed |
| Assign/revoke `pembina` role | Not allowed through the ordinary API | Not allowed unilaterally; protected provisioning procedure required |
| Provision/maintain technical Admin account | Not allowed | Technical account lifecycle only, through a separate provisioning procedure |
| Organizational proposal or finance approval | Only permissions separately granted to Ketua; never final Pembina approval | Never |

## Ketua OSIS — organizational assignment authority

- The `ketua_osis` role may receive `access.role_assignment.manage` as a direct role permission.
- The permission is effective only when the actor has an active, period-scoped Ketua assignment and the service evaluates the exact requested period/division scope.
- Ordinary assignment operations are limited to period/division scopes and eligible organizational roles. The existing assignment service validates active account, member, membership, division appointment, and executive appointment requirements.
- Ketua cannot assign or revoke their own role.
- Ketua cannot use this permission to create global assignments or provision protected `admin`/`pembina` roles.
- Wakil Ketua does not inherit this permission and cannot manage assignments merely because a Ketua delegation exists. Role assignment management is not part of the approved delegation baseline.

## Technical Admin — technical provisioning boundary

- The `admin` role does not receive `access.role_assignment.manage`.
- Technical Admin may perform technical account lifecycle operations only through a separately reviewed provisioning workflow.
- Technical Admin must not create, revoke, or alter organizational appointments or role assignments for Ketua, Wakil Ketua, Sekretaris, Bendahara, or Anggota.
- Technical Admin must not grant itself additional organizational authority or approve organizational proposals/financial transactions.
- Provisioning or changing a protected `admin` account must use a separate auditable technical procedure; it is not exposed through the ordinary scoped role-assignment API.
- A `pembina` assignment is protected and cannot be granted unilaterally by technical Admin. Its bootstrap/change procedure must be separately documented and approved by the competent school authority before implementation.

## Protected executive and Pembina roles

The existing role-assignment service and HTTP API intentionally reject global assignments and protected `admin`/`pembina` roles. Executive roles also require a matching active organization-wide appointment in the active period.

No ordinary assignment endpoint may be used to appoint or remove a Ketua, Wakil Ketua, or Pembina. These changes require a separately reviewed provisioning/organizational appointment workflow with documented authority, reason, and audit trail.

## Required implementation controls

1. Add only the `ketua_osis` → `access.role_assignment.manage` role-permission link in the next reviewed migration. Do not grant it to `admin`, `wakil_ketua_osis`, `pembina`, `sekretaris`, `bendahara`, or `anggota`.
2. Preserve exact scope checks in the service. A period-scoped Ketua assignment must not authorize another period; a division-scoped assignment must not authorize another division.
3. Keep global/protected-role provisioning outside the ordinary API.
4. Keep role assignment management non-delegable unless a future governance decision explicitly approves otherwise.
5. Audit every successful assignment/revocation and every denied attempt. Record actor, target, role, scope, reason, and request context without logging secrets.
6. Add integration tests proving Ketua success within scope, denial outside scope, and denial for Admin/Wakil/other roles, self-assignment, and protected roles.
7. Do not implement the technical provisioning endpoint until its permitted operations, approver, and bootstrap procedure are separately specified.

## Existing API compatibility

The current endpoints remain:

- `POST /api/v1/admin/role-assignments`
- `POST /api/v1/admin/role-assignments/{assignmentID}/revoke`

Despite the route prefix, authorization must be based on `access.role_assignment.manage`, not on a hard-coded Admin role check. The endpoint must remain unavailable to Admin unless a distinct future permission and technical workflow are implemented.

## Deferred decisions

- The competent authority and two-person/bootstrap process for creating or replacing a Pembina account/assignment.
- The exact technical Admin provisioning operations and their separate permission codes.
- Whether executive appointment changes should be handled by a dedicated organizational appointment workflow rather than role assignment.

These items must remain closed/default-deny until approved.