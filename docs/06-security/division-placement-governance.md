# Division Placement Governance

**Status:** Business rule clarified; API implementation added in PR #55 (integration verification pending).

## 1. Scope of a division move

A division-placement review is evaluated independently for each organizational period. Within a given period, it applies to the member's complete set of active appointments in that period; it is not a request to move one appointment or position independently. A decision or placement in one period does not automatically carry over as a decision for a later period. When a new period is established, its appointments and division placements are determined from that period's own organizational structure and needs.

The review must consider whether the member should move at all. A proposal does not itself move the member, change a position, or end an appointment.

If a move is decided, all affected active placements are transitioned together as one atomic operation. Existing appointment rows remain as history; the system must not overwrite or delete the old placement. Position identity is preserved unless a separate, explicitly authorized appointment/position decision is made.

## 2. Organizational consideration and authority

A proposed move is considered by the BPH together with the relevant Division Head (Kadiv). They assess organizational needs and whether the move is appropriate; the outcome may be to keep the member in the current division or move the member.

The organizational leadership hierarchy is:
- The Chairperson and Vice Chairperson of OSIS select the BPH.
- The BPH selects Division Heads (Kadiv).

The BPH and relevant Kadiv handle this organizational consideration. **Pembina approval is not a required step** in this division-placement workflow. The workflow should remain simple and should not introduce an additional Pembina approval queue.

The hierarchy above describes organizational selection and consideration; it does not automatically grant every office-holder unrestricted technical access. OWEB must still enforce the current role assignments and resource scopes on the server.

## 3. Execution boundary

- A decision to keep the member in the current division leaves all appointments unchanged.
- A decision to move the member updates the complete set of affected active placements together.
- The **Ketua OSIS and Sekretaris BPH are both authorized to execute** the recorded division-placement decision for the active period. Either may carry out the operation; the system must record the actual executor. This execution authority does not include changing appointment positions or independently rewriting/deleting placement history.
- Execution by either role remains subject to the actor's active role assignment, period/resource scope, and server-side authorization. Ketua PSDM may participate in consideration within PSDM scope but does not receive execution authority from this rule.
- The system must not change positions as a side effect of a division move.
- The application must record who submitted and executed the change, the organizational reason, the before/after placement, and the time. Authorized `member.read` users can inspect the read-only `GET /api/v1/organization/members/{memberID}/appointment-history` view for the active period. It returns appointment status, position/division labels, and effective dates, including ended rows; it does not permit editing or deleting history. The endpoint does not broaden access beyond the existing member-read permission.
- An AI assistant or chat response is not itself an organizational decision or authorization.

The implementation uses a direct execution endpoint after the BPH/Kadiv organizational consideration, without a separate Pembina approval stage. `POST /api/v1/organization/members/{memberID}/change-requests/division-placement` accepts the target `division_id` and an organizational reason; the server derives the active period from the member's active membership. The `member.division_placement.execute` permission is granted to Ketua OSIS and Sekretaris BPH only. Because one execution transitions the member's complete active appointment set for a period, the API authorizes this operation against the actor's period-level assignment; a division-only assignment is insufficient to move a member's complete set of appointments. The scoped options endpoint `GET /api/v1/organization/members/{memberID}/division-placement` returns only the member's name, active appointment labels, and active-period destination divisions to the two authorized executor roles. It does not grant general member-directory access. The web action screen is available at `/organization/members/{memberID}/division-placement`. A separate `GET /api/v1/organization/division-placement/capability` check lets the member-directory UI show the action link only to authorized executors. The directory itself continues to require `member.read`; this feature does not grant that permission to Sekretaris BPH. For Sekretaris BPH, the dedicated `GET /api/v1/organization/division-placement/member-search?q=...` endpoint supports a limited name/number lookup with at most 10 matches and returns only member ID and name. It is guarded by the same execution permission and does not expose a browsable member directory, member numbers, or contact data. The endpoint records an applied change request and immutable before/after appointment snapshots in the same transaction as the appointment transition and audit event. The policy and permissions can be revised later if the organization changes its governance.

## 4. Data integrity requirements

- Resolve the member, active membership, period, and all active appointments from PostgreSQL; do not trust client-supplied scope identifiers. The operation must be bound to exactly one active period.
- Validate every affected appointment belongs to the same membership and active period.
- Validate the target division belongs to that period and is active.
- Apply the complete move atomically, with an immutable before/after snapshot and audit event in the same transaction.
- Preserve all prior appointment history.
- Do not alter position assignments as a side effect of changing division placement.
- Do not allow the division-placement workflow to become a back door for appointment/position administration.

## 5. Implementation boundary

This document records the clarified business rule. The endpoint, permission migration, and integration coverage are present in PR #55. The organizational consideration itself remains an operational BPH/Kadiv process; OWEB records the executor and reason rather than introducing a second approval queue. The feature is not considered complete until CI and database-backed integration tests pass. Existing role-specific scope limits remain in force: Ketua PSDM is limited to PSDM scope and may participate in consideration but is not an executor under this decision; Ketua OSIS and Sekretaris BPH may execute division-placement changes within their authorized period/resource scope. Neither executor may change positions or independently rewrite/delete appointment history. Pembina's separate permission remains available for other designated workflows but is not required for division placement.


## 6. Read-only structure catalog

The active-period structure catalog is exposed at `GET /api/v1/organization/structure` under the existing `member.read` permission. It returns the active period's division and position catalog, including inactive entries, descriptions, status, and sort order. It does not return member assignments, appointment history, or contact data, and it does not grant create/update/deactivate permissions. Access therefore remains limited to the existing member-read roles; the endpoint does not expand Sekretaris BPH or Ketua PSDM directory access.

This read view is a foundation for later structure-management workflows. Create, edit, deactivate, reorder, and appointment-position assignment operations remain disabled until their actor-specific authority, lifecycle rules, and audit behavior are separately approved.
