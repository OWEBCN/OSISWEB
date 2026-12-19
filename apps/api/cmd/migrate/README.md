# OWEB Database Migration Runner

Migrations use Goose SQL files and the pgx PostgreSQL driver.

Run commands from the repository root so the runner can load the root `.env` file and find `database/migrations`.

## Commands

Apply all pending migrations:

```powershell
go run ./apps/api/cmd/migrate up
```

Show migration status:

```powershell
go run ./apps/api/cmd/migrate status
```

Show the current database migration version:

```powershell
go run ./apps/api/cmd/migrate version
```

Roll back one migration:

```powershell
go run ./apps/api/cmd/migrate down
```

Use `down` only in local development after checking what the migration removes. Never roll back a production migration without an approved recovery plan and verified backup.

## Migration conventions

- Use sequential names: `00001_description.sql`, `00002_description.sql`.
- Every SQL migration must have `-- +goose Up`.
- Add a `-- +goose Down` section where rollback is safe.
- Do not edit a migration after it has been applied in a shared environment; create a new migration instead.
- Review destructive statements carefully.
