# Midtrans Snap adapter boundary

**Status:** server-side provider adapter implementation submitted for CI; not yet connected to a dues/invoice workflow.

## Provider contract verified against current Midtrans documentation

- Snap transaction creation is a server-to-server `POST /snap/v1/transactions`.
- The request uses Basic authentication with `base64(ServerKey + ":")`.
- The merchant supplies a unique `order_id` (maximum 50 characters, alphanumeric plus `-`, `_`, `~`, and `.`) and integer `gross_amount`.
- The server receives a Snap `token` and `redirect_url`; the Server Key is never returned to the browser.
- The adapter validates the provider redirect URL as HTTPS and restricts it to the official Midtrans Snap hosts and supported hosted-checkout path families (`/snap/v2/vtweb/` and `/snap/v3/redirection/`); arbitrary hosts, ports, credentials, fragments, and unexpected paths fail closed.
- Notification authenticity uses `SHA512(order_id + status_code + gross_amount + SignatureSecretKey)`. Since 28 October 2026, the Signature Secret Key is separate from Server Keys for newly generated credentials.

Official references:
- https://docs.midtrans.com/docs/snap-snap-integration-guide
- https://docs.midtrans.com/docs/access-keys
- https://docs.midtrans.com/docs/https-notification-webhooks

## Implemented adapter boundary

- `internal/midtrans.Client` requires an explicit HTTPS origin and Server Key; it does not silently choose Sandbox or Production.
- Snap requests are server-side, use Basic auth, include secure card configuration, bound provider response size, and do not echo provider response bodies.
- `VerifyNotificationSignature` uses the separate Signature Secret Key and constant-time comparison.
- Unit tests cover authentication, request body, malformed inputs, provider errors, environment URL validation, valid signatures, tampering, and key separation.

## Not included / blocked by workflow decisions

- No actual credentials, merchant ID, environment selection, or production URL are stored in the repository.
- No payment endpoint or webhook route is registered yet.
- No payment is marked paid from a browser redirect or unsigned callback.
- Invoice/dues records, order-ID persistence, webhook idempotency/reconciliation, and Cashbook income posting must be implemented together after the approved dues/billing inputs and lifecycle are defined.
- Amounts, cadence, due dates, exemptions, late fees, and member-facing payment policy remain explicit inputs; no defaults are invented.
