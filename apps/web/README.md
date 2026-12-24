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

By default, next.config.ts rewrites same-origin /api requests to the Go API at http://127.0.0.1:8080; no browser API-origin variable is needed for this local path. If the API is at a different internal address, set OWEB_API_INTERNAL_URL in apps/web/.env.local or the Next.js server process environment. For a deliberate browser split-origin setup, set NEXT_PUBLIC_OWEB_API_URL in apps/web/.env.local to the browser-reachable API origin. In that mode, the API TRUSTED_ORIGINS must include the exact web origin (http://localhost:3000 for local web development). The .env.local file is ignored by Git and must never contain values committed to the repository.

The UI does not store session tokens; the API session is carried by an HttpOnly cookie. Use HTTPS outside local development. UI visibility is not an authorization boundary: protected operations must always be enforced by the API.

## Checks
Run from the repository root:

```bash
npm run typecheck:web
npm run build:web
```

The isolated real-API browser E2E suite is run by GitHub Actions with the Go API and PostgreSQL. See the root README and CONTRIBUTING.md for the full local setup and contribution workflow.
