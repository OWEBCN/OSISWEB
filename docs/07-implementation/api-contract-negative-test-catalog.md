# API Contract Negative Test Catalog

**Status:** test planning baseline.

## Shared request validation
- Reject malformed JSON, multiple JSON values, unknown fields where strict decoding is required, and invalid content types.
- Reject malformed UUIDs and path/body identity mismatches.
- Reject invalid enum values, out-of-range integers, negative amounts, and invalid date ranges.
- Bound page size, page number, query length, and sort/filter allowlists.
- Return stable client errors without leaking SQL, filesystem paths, secrets, or internal stack traces.

## Authorization and scope
- Unauthenticated requests are rejected before protected data access.
- Authenticated users without the exact permission are denied.
- Resource IDs cannot widen period/division scope.
- Revoked assignments and expired delegations stop authorizing new requests.
- Archived-period writes are denied even when a stale session or previously valid scope exists.
- Historical reads require the existing permission and exact parent/period relationship.

## Mutation integrity
- Failed validation produces no business mutation.
- Failed audit insertion rolls back the corresponding mutation.
- Duplicate idempotency/replay requests do not create duplicate state transitions.
- Concurrent updates respect row versions and parent-period lock ordering.
- Errors do not disclose whether an unauthorized foreign resource exists.

## Evidence required
Every negative test records the request class, actor fixture, expected status, side-effect assertion, and exact CI SHA. Tests use synthetic fixtures and isolated databases only.