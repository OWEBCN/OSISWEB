# OWEB Database

PostgreSQL is the approved relational database for OWEB.

## Local development

Copy `.env.example` to `.env` and change the local password before starting the database. The root `.env` file is ignored by Git and is loaded by the Go API and migration runner during local development.

Start PostgreSQL from the repository root:

```powershell
docker compose --project-directory . -f infrastructure/docker/compose.yaml up -d
```

The container listens on port 5432 internally and is published on `127.0.0.1:5433` by default. From Windows, the application connects to `localhost:5433`.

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

Migration files are stored in `database/migrations/` and are managed by Goose. See [migration runner instructions](../apps/api/cmd/migrate/README.md).

## Initial schema namespaces

The first migration creates these namespaces only:

- `identity`
- `organization`
- `access`
- `audit`

Business tables will be introduced in subsequent reviewed migrations after the database design and ERD have been reconciled. Do not create application tables manually.

## Safety

- Use only local development data in this database.
- Do not commit `.env`, credentials, production data, or personal data.
- Do not run destructive rollback commands against shared or production databases without a reviewed recovery plan.
