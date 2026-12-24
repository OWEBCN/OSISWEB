# OWEB Database

PostgreSQL is the approved relational database for OWEB. The repository contains ordered Goose migrations for identity, organization, access control, audit, and application domains.

## Local development

Copy .env.example to .env and change the local password before starting the database. The root .env file is ignored by Git and is loaded by the Go API and migration runner during local development.

Start PostgreSQL from the repository root:

```powershell
docker compose --project-directory . -f infrastructure/docker/compose.yaml up -d
```

The container listens on port 5432 internally and is published on 127.0.0.1:5433 by default. From Windows, the application connects to localhost:5433.

Check readiness:

```powershell
docker compose --project-directory . -f infrastructure/docker/compose.yaml exec postgres pg_isready -U oweb_dev -d oweb_dev
```

## Migrations

Apply pending migrations:

```powershell
go run ./apps/api/cmd/migrate up
```

Check migration status:

```powershell
go run ./apps/api/cmd/migrate status
```

Migration files are stored in database/migrations/ and managed by Goose. See the migration runner instructions in apps/api/cmd/migrate/README.md.

## Schema and change discipline

- The initial migration establishes the identity, organization, access, and audit foundations.
- Subsequent reviewed migrations add domain schemas and business tables. The current schema is therefore not limited to the initial four namespaces; inspect the ordered migration set and current migration status before making schema assumptions.
- Do not create application tables manually or edit a migration that has already been applied in a shared environment. Add a new sequential migration instead.
- Review foreign keys, indexes, constraints, trigger behavior, lock ordering, and rollback safety as part of each schema change.

## Safety

- Use only local development data in this database.
- Do not commit .env, credentials, production data, or personal data.
- Do not run destructive rollback commands against shared or production databases without a reviewed recovery plan and verified backup.
- A local Compose database is not a production deployment configuration or evidence of production DB privilege hardening.
