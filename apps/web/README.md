# OWEB Web Application

Next.js App Router application using TypeScript.

## Requirements

- Node.js 26 LTS
- npm

## Setup

From the repository root:

```bash
npm install
npm run dev:web
```

Open http://localhost:3000.

## Authentication UI

The `/login` page supports username/password login, TOTP challenge, initial TOTP enrollment, recovery-code verification, session summary, and logout. Configure `NEXT_PUBLIC_OWEB_API_URL` to the browser-reachable API origin when the API is not reverse-proxied under the web origin. Leave it unset when `/api/v1` is routed to the Go API by the deployment reverse proxy. The configured browser origin must be included exactly in the API `TRUSTED_ORIGINS`. For local development with separate ports, configure the API CORS trusted origin for `http://localhost:3000` and use the API origin in `NEXT_PUBLIC_OWEB_API_URL`.

The UI does not store session tokens; the API session is carried by its HttpOnly cookie. Use HTTPS outside local development.

## Checks

```bash
npm run typecheck:web
npm run build:web
```

The initial landing page is a scaffold only. Product screens and authenticated routes will be added in their relevant milestones.
