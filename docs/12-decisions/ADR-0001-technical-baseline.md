# ADR-0001: Technical Baseline

- **Status:** Accepted
- **Decision date:** 2026-12-19
- **Scope:** Initial OWEB implementation

## Context

OWEB needs a maintainable foundation for a web application, backend API, and relational data store. Development is planned as a single-repository project with milestone-based delivery.

## Decision

The approved baseline is:

- Web application: Next.js
- Frontend language: TypeScript
- Backend API: Go
- Database: PostgreSQL
- Repository strategy: one monorepo

## Consequences

- Frontend and backend code are maintained in one repository.
- Shared contracts and implementation conventions must be documented.
- Supporting libraries, package manager, router, migration tool, hosting, storage, and email provider remain separate decisions until selected.
- This ADR does not claim that the application or infrastructure has already been implemented.

## Related documents

- Project implementation readiness document
- Technical architecture specification
- Repository setup and environment guide
