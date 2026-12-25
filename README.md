# OWEB

OWEB is an actively developed web-based information and operations platform for the OSIS organization of SMK Citra Negara. This repository is a monorepo, not an uninitialized scaffold.

## Technology baseline
- Web: Next.js App Router + TypeScript
- API: Go HTTP API
- Database: PostgreSQL
- Package manager: npm workspaces
- Migrations: Goose SQL

The approved technology baseline does not imply a production hosting provider. Production infrastructure remains a separately gated decision.

## Repository layout
- apps/api — Go API, migration runner, and isolated E2E seed
- apps/web — Next.js application and Playwright browser tests
- database/migrations — ordered Goose SQL migrations
- docs — requirements, architecture, security, QA, operations, decisions, and runbooks
- infrastructure/docker — local PostgreSQL Compose definition
- .github/workflows — CI workflows
- docs/PROJECT_PROGRESS.md — single authoritative implementation status, decisions, PR/CI history, backlog, and blockers

## Requirements
- Node.js >=26.0.0 and <27 (root package.json)
- Go 1.27.5 (apps/api/go.mod)
- Docker Engine with Docker Compose
- PostgreSQL 18.7 for local Compose

## Local development (PowerShell)
Run from the repository root.

1. Create a local environment file:
   Copy-Item .env.example .env

   Change the local-only PostgreSQL password. Keep the MFA key local; never commit .env or real credentials.

2. Start PostgreSQL:
   docker compose --project-directory . -f infrastructure/docker/compose.yaml up -d

   The database is published on 127.0.0.1:5433 by default.

3. Install dependencies and apply migrations:
   npm install
   go run ./apps/api/cmd/migrate up
   go run ./apps/api/cmd/migrate status

4. Start the API in one terminal:
   go run ./apps/api/cmd/api

   The API listens on port 8080 by default. Check http://localhost:8080/healthz and http://localhost:8080/readyz.

5. Start the web application in another terminal:
   npm run dev:web

   Open http://localhost:3000.

For the default same-origin local setup, Next.js rewrites /api requests to the Go API at http://127.0.0.1:8080. If that internal API address differs, set OWEB_API_INTERNAL_URL in the Next.js process environment (for example, apps/web/.env.local). For a deliberate browser split-origin setup, set NEXT_PUBLIC_OWEB_API_URL in apps/web/.env.local to the browser-reachable API origin and include the exact web origin in the API TRUSTED_ORIGINS. Do not put browser-exposed values or secrets in committed files. See apps/web/README.md, apps/api/README.md, and database/README.md.

## Validation
Run from the repository root:
- npm run typecheck:web
- npm run build:web
- go test ./apps/api/...
- go vet ./apps/api/...

GitHub Actions additionally runs isolated real-API browser E2E against PostgreSQL. Follow CONTRIBUTING.md and module-specific test instructions before opening a PR.

## Project status and delivery rules
- docs/PROJECT_PROGRESS.md is the sole authoritative rolling record for verified repository state, merged work, open PRs, CI evidence, decisions, blockers, and next tasks.
- docs/README.md is the documentation index. Do not create or maintain a duplicate root progress.md.
- The 600-item backlog is a verification matrix, not a claim that 600 defects exist or a target number of PRs. UNVERIFIED means evidence is incomplete, not that a defect is confirmed.
- Changes affecting permissions, data lifecycle, period closure, audit, or finance require approved policy and backend/database tests. UI visibility is not an authorization boundary.
- Production deployment, object-storage credentials/bucket/CORS, scanner deployment, and production database privileges remain gated by explicit infrastructure selection and operational verification.

## Security
- Never commit credentials, tokens, private keys, MFA secrets, recovery codes, production data, or real user information.
- Keep populated .env files local; .env.example contains safe placeholders only.
- Use HTTPS outside local development.
- Report suspected vulnerabilities privately to repository maintainers.
- A successful build or CI run is not production-readiness certification.
