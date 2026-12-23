# M3 — Public Portal and Membership Data Boundaries

**Status:** privacy and architecture planning. No personal or organizational data is approved for publication by this document.

## Objective
Separate public information from authenticated member services. Public pages must use an explicit publication projection, not expose internal API responses or database rows.

## Data publication classes

| Class | Examples | Default handling |
|---|---|---|
| Public-approved | Organization description, approved announcements, public event summaries | Publish only after an authorized publication decision |
| Authenticated member | A member's own profile and permitted self-service data | Require session and object-level authorization |
| Internal operational | Proker details, committee assignments, tasks, meeting notes | Private; existing scoped roles only |
| Restricted | Finance evidence, payment status, private member data, confidential correspondence | Never expose through public endpoints or generic search |

Each field and endpoint still requires an explicit owner and approval.

## Public API requirements
- Use dedicated response DTOs with an allowlist of fields.
- Never serialize database models or internal API payloads directly to public clients.
- Exclude member numbers, private contact details, payment status, evidence metadata, internal notes, and authorization state.
- Require explicit publication state and authorized publisher for announcements/events.
- Draft, rejected, archived, or withdrawn content is not public.
- Public lists need bounded pagination, stable ordering, and intentional cache policy.
- Public identifiers are not authorization credentials.
- Rate limiting, abuse monitoring, and safe errors are required.

## Member self-service requirements
- Authenticate every request and verify the target member is the caller or an explicitly authorized delegate.
- Expose only fields mapped in the member-data authority document.
- Do not infer authority to change global member status, membership dates, appointment positions, or coaching data.
- Preserve audit history for profile changes.
- Prevent enumeration through guessed member IDs and cross-period appointment IDs.

## Required negative tests
- Anonymous users cannot access internal routes or private object identifiers.
- Public DTOs contain only allowlisted fields.
- Unpublished, withdrawn, and archived content is not returned.
- A member cannot read or mutate another member's private record by changing an ID.
- Public search cannot reveal restricted records or infer their existence.
- Public and authenticated caches do not leak one user's data to another.

## Exit criteria
No public endpoint ships until field allowlists, publication authority, moderation/correction lifecycle, cache behavior, rate limits, and negative E2E coverage are reviewed.