# Database

PostgreSQL is the approved relational database for OWEB.

## Local development

Start the local PostgreSQL service from the repository root:

```bash
docker compose --project-directory . -f infrastructure/docker/compose.yaml up -d
```

The service binds to localhost only and uses a named Docker volume. The command uses the repository root as the project directory so Docker Compose reads the root `.env` file.

Copy `.env.example` to `.env` and change the local password before starting the database. The example credentials are for local development only. Never use them in staging or production. The root `.env` file is ignored by Git.

## Next steps

Database schemas, migrations, seed data, and query conventions will be introduced in the Database Foundation milestone. Do not add production data to the development database.
