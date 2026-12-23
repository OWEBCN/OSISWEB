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


## Password changes and manual account recovery

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/v1/auth/password/change` | Change the current user's password after verifying the current password |
| POST | `/api/v1/admin/users/{userID}/recover-password` | Admin performs a manually verified password recovery |
| POST | `/api/v1/admin/users/{userID}/mfa-reset-requests` | Admin requests an MFA reset for another account |
| POST | `/api/v1/pembina/mfa-reset-requests/{requestID}/approve` | A different Pembina approves an MFA reset |
| POST | `/api/v1/pembina/mfa-reset-requests/{requestID}/reject` | A different Pembina rejects an MFA reset |

A normal password change requires the current password and a new password of at least 12 bytes. The new password is hashed with Argon2id. The change is committed with audit events and revocation of all active sessions and outstanding authentication challenges. The response clears the current cookie; the user must sign in again.

Administrative password recovery requires an active Admin role assignment and an active MFA factor on the operator account. The Admin must verify the target person's identity out of band before making the request and record the verification method and reason. The operator cannot recover their own account. The target account must be active or locked; a disabled account must be separately re-enabled through the organization's account provisioning procedure. Recovery restores a locked account to active, sets `must_change_password=true`, writes an immutable recovery record, and revokes all sessions and outstanding challenges in the same transaction.

An MFA reset is a two-person process. An Admin with active MFA may request a reset only for another user. The request records the verification method, reason, requester, target, and a 24-hour approval deadline. A Pembina with active MFA must be a different person from both the requester and the target. Approval removes the target's existing MFA factor and recovery codes, revokes all target sessions and outstanding challenges, and records the decision transactionally. The target must enroll TOTP again at their next login. A Pembina may also reject the request with a recorded reason. Expired requests cannot be approved; a new request can be submitted after the expired record is marked.

These APIs record that out-of-band identity verification was performed; they do not independently prove the identity of a person standing before the operator. The school's approved manual verification procedure remains mandatory. Recovery reasons should describe the operational basis without copying identity documents, personal secrets, passwords, or OTP values into the record.

## Deployment configuration

- `MFA_ENCRYPTION_KEY`: required, base64-encoded 32-byte key. Generate a unique secret for each environment, store it only in a secret manager or untracked local `.env`, and keep a secure backup for key recovery. Losing the key makes stored TOTP factors undecryptable.
- `TRUSTED_ORIGINS`: comma-separated exact browser origins, including scheme and port when applicable; no paths or wildcards. Production values must use HTTPS.
- `APP_ENV=production` enforces HTTPS origins.
- `DATABASE_URL` must use a runtime database role with only the required privileges. Migration ownership credentials must not be reused as runtime credentials.

The login limiter currently uses bounded in-process memory (10 attempts per IP/normalized-username pair per 15 minutes, maximum 10,000 active keys). This protects a single API process. Before deploying multiple API replicas, replace or supplement it with a shared rate-limit store; do not assume in-process limits are cluster-wide.

The API does not emit permissive CORS headers. The browser frontend and API should be deployed under the same site for the configured `SameSite=Lax` session cookie. Revisit cookie policy before using genuinely cross-site frontend/API domains.
