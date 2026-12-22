# Division Placement Governance

**Status:** Business rule clarified; workflow implementation pending.

## 1. Scope of a division move

A division-placement review applies to the member's complete set of active appointments in the active organizational period. It is not a request to move one appointment or position independently.

The review must consider whether the member should move at all. Submitting a request does not itself move the member, change a position, or end an appointment.

If a move is ultimately approved, all affected active placements are transitioned together as one atomic operation. Existing appointment rows remain as history; the system must not overwrite or delete the old placement. Position identity is preserved unless a separate, explicitly authorized appointment/position decision is made.

## 2. Organizational consideration

A proposed move is subject to organizational consideration by the BPH and the relevant Division Head (Kadiv). They consider organizational needs and whether a move is appropriate; a move may be declined.

The organizational leadership hierarchy is:
- The Chairperson and Vice Chairperson of OSIS select the BPH.
- The BPH selects Division Heads (Kadiv).

This hierarchy determines organizational leadership selection. It does not by itself grant application permissions or technical access; those remain server-enforced through current role assignments and resource scopes.

## 3. Approval and execution boundary

The existing M2.1 security policy designates division-placement changes as approval-required. Therefore, the existing distinct Pembina approval requirement remains in force unless a later explicit policy decision changes it.

Organizational consideration by BPH/Kadiv and formal Pembina approval are separate concerns:
- BPH/Kadiv consideration determines the organizational recommendation.
- Pembina approval authorizes the protected system mutation under the currently approved M2.1 policy.
- No requester may approve their own request.
- Pending, revised, rejected, or cancelled requests leave all active appointments unchanged.

The system must not treat an AI assistant, a chat response, or a submitted form as approval.

## 4. Data integrity requirements

- Resolve the member, active membership, period, and all active appointments from PostgreSQL; do not trust client-supplied scope identifiers.
- Validate every affected appointment belongs to the same membership and active period.
- Validate the target division belongs to that period and is active.
- Apply the complete move atomically, with an immutable before/after snapshot and audit event in the same transaction.
- Preserve all prior appointment history.
- Do not alter position assignments as a side effect of changing division placement.
- Do not allow the division-placement workflow to become a back door for appointment/position administration.

## 5. Implementation boundary

This document records the clarified business rule. The division-placement API, organizational-consideration recording, and integration tests must be implemented before the feature is considered complete. Existing role-specific scope limits remain in force: Ketua PSDM is limited to PSDM scope; Sekretaris BPH may submit an eligible division-placement request but may not change positions or appointment history; Ketua OSIS has the wider organizational scope; Pembina retains the separate approval permission.
