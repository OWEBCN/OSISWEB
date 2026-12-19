# Database

PostgreSQL is the approved relational database for OWEB.

## Local development

Start the local PostgreSQL service from the repository root:

```bash
docker compose -f infrastructure/docker/compose.yaml up -d
```

The service binds to localhost only and uses a named Docker volume.

Default credentials in the Compose file are for local development only. Override them through local environment variables or a root `.env` file. Never use these defaults in staging or production.

## Next steps

Database schemas, migrations, seed data, and query conventions will be introduced in the Database Foundation milestone. Do not add production data to the development database.
