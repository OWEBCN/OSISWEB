# OWEB

OWEB is a web-based information and operations platform for an OSIS organization.

## Technology baseline

- **Web:** Next.js + TypeScript
- **API:** Go
- **Database:** PostgreSQL
- **Repository:** Monorepo

The technology choices above are the project's approved baseline. Supporting libraries, deployment providers, and detailed implementation conventions will be recorded as they are selected.

## Planned repository layout

```text
apps/
  web/          # Next.js application
  api/          # Go HTTP API
  worker/       # Background jobs
packages/
  contracts/    # Shared API contracts and schemas
  shared/       # Shared, non-application-specific utilities
database/
  migrations/
  seeds/
infrastructure/
  docker/
  deployment/
  monitoring/
docs/
  00-project/
  01-requirements/
  02-analysis-design/
  03-architecture/
  04-database/
  05-api/
  06-security/
  07-implementation/
  08-quality-assurance/
  09-deployment/
  10-operations/
  11-training/
  12-decisions/
  13-runbooks/
  archive/
scripts/
.github/
  workflows/
```

Directories will be introduced as their corresponding implementation work begins.

## Development status

The repository is being initialized. Application code and environment-specific configuration have not yet been added.

## Getting started

Setup instructions will be added when the web application, Go API, and local PostgreSQL environment are scaffolded.

## Security

- Never commit credentials, tokens, private keys, production data, or real user information.
- Keep local environment files out of Git.
- Use `.env.example` only for variable names and safe placeholders.
- Report suspected security issues privately to the repository maintainers; do not publish exploit details in public issues.

## Documentation

See [docs/README.md](docs/README.md) for the documentation structure and [CONTRIBUTING.md](CONTRIBUTING.md) for repository conventions.
