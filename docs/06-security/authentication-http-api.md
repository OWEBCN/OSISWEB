# Authentication HTTP API

**Status:** M1.5.4 implementation baseline  
**Scope:** Login, logout, MFA challenges/enrollment, recovery-code rotation, CSRF origin checks, and explicit credentialed CORS.

## Endpoints

All request bodies use strict JSON, reject unknown fields, and are limited to 16 KiB. Authentication responses use `Cache-Control: no-store`.

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/v1/auth/login` | Verify username/password; issue a session or MFA challenge |
| POST | `/api/v1/auth/mfa/enroll/start` | Start TOTP enrollment using an enrollment challenge or an existing session |
| POST | `/api/v1/auth/mfa/enroll/confirm` | Confirm initial TOTP; returns recovery codes once |
| POST | `/api/v1/auth/mfa/verify` | Complete an MFA login challenge with TOTP or one recovery code |
| POST | `/api/v1/auth/mfa/recovery-codes/rotate` | Re-authenticate with TOTP and replace all recovery codes |
| POST | `/api/v1/auth/logout` | Revoke the current session and clear its cookie |
| GET | `/api/v1/auth/me` | Return the current authenticated user summary |

### Login responses

- `200`: authentication is complete; the API sets `__Host-oweb_session`.
- `202`: the password was accepted but the account requires MFA. The response contains a five-minute, purpose-bound `challenge_token`; it is not an authenticated session.
- For Admin/Pembina accounts without an active TOTP factor, the challenge is limited to MFA enrollment. No full session is issued until enrollment is confirmed.
- Invalid usernames, passwords, and inactive account states return the same generic `401` response.

### MFA

TOTP uses six digits and a 30-second period with a one-step clock-skew window. An accepted time step cannot be reused. TOTP shared secrets are encrypted with AES-256-GCM before storage.

Enrollment start returns the provisioning secret and `otpauth://` URI for initial setup only. Confirmation activates the factor and returns ten random recovery codes once. Only SHA-256 hashes of recovery codes are stored. Recovery-code use is atomic and single-use.

Challenges are opaque random tokens. Only their SHA-256 hashes are stored; challenges expire after five minutes and are consumed after five failed factor attempts or one successful completion.

## CSRF and CORS

Every state-changing authentication endpoint requires an exact trusted `Origin` or same-origin `Referer`. An absent or untrusted origin is rejected. `SameSite=Lax` is defense in depth, not the sole CSRF control.

Credentialed CORS is enabled only for exact configured origins. Wildcards are rejected, and production origins must use HTTPS. Only the required methods and `Content-Type` request header are allowed.

## Deployment configuration

- `MFA_ENCRYPTION_KEY`: required, base64-encoded 32-byte key. Generate a unique secret for each environment, store it only in a secret manager or untracked local `.env`, and keep a secure backup for key recovery. Losing the key makes stored TOTP factors undecryptable.
- `TRUSTED_ORIGINS`: comma-separated exact browser origins, including scheme and port when applicable; no paths or wildcards. Production values must use HTTPS.
- `APP_ENV=production` enforces HTTPS origins.
- `DATABASE_URL` must use a runtime database role with only the required privileges. Migration ownership credentials must not be reused as runtime credentials.

The login limiter currently uses bounded in-process memory (10 attempts per IP/normalized-username pair per 15 minutes, maximum 10,000 active keys). This protects a single API process. Before deploying multiple API replicas, replace or supplement it with a shared rate-limit store; do not assume in-process limits are cluster-wide.

The API does not emit permissive CORS headers. The browser frontend and API should be deployed under the same site for the configured `SameSite=Lax` session cookie. Revisit cookie policy before using genuinely cross-site frontend/API domains.
