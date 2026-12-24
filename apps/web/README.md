# OWEB Web Application

Next.js App Router application using TypeScript. The application includes authentication/session flows and protected organization and operations screens; it is not limited to the original landing-page scaffold.

## Requirements
- Node.js 26 (the root package requires >=26.0.0 and <27)
- npm

## Setup
Run from the repository root:

```bash
npm install
npm run dev:web
```

Open http://localhost:3000.

## API connectivity and authentication
The login flow supports username/password authentication, TOTP challenge and enrollment, recovery-code verification, session summary, and logout.

Configure NEXT_PUBLIC_OWEB_API_URL to the browser-reachable API origin when the API is not reverse-proxied under the web origin. Leave it unset when /api/v1 is routed to the Go API by the reverse proxy. The API TRUSTED_ORIGINS must include the exact browser origin. For a local split-origin setup, use the API origin in NEXT_PUBLIC_OWEB_API_URL and include http://localhost:3000 in TRUSTED_ORIGINS.

The UI does not store session tokens; the API session is carried by an HttpOnly cookie. Use HTTPS outside local development. UI visibility is not an authorization boundary: protected operations must always be enforced by the API.

## Checks
Run from the repository root:

```bash
npm run typecheck:web
npm run build:web
```

The isolated real-API browser E2E suite is run by GitHub Actions with the Go API and PostgreSQL. See the root README and CONTRIBUTING.md for the full local setup and contribution workflow.
