# OWEB Go API

Go HTTP API for OWEB. The API uses PostgreSQL through pgx and reads local development configuration from the repository root `.env` file.

## Requirements

- Go 1.27.5
- PostgreSQL 18.7 (via Docker Compose for local development)

## Configure

Copy `.env.example` to `.env` in the repository root. Set `DATABASE_URL` to the local PostgreSQL URL. The default host port for the repository development setup is 5433.

## Run

From the repository root:

```powershell
go run ./apps/api/cmd/api
```

The API listens on port 8080 by default. Set `PORT` to override it.

## Endpoints

- `GET /healthz` — liveness; confirms the HTTP process is running.
- `GET /readyz` — readiness; confirms PostgreSQL is reachable.
- `GET /api/v1` — API identity and version.\n\nAll HTTP responses include a server-generated `X-Request-ID` header. The API attaches that ID, the direct peer IP, and the user-agent to the request context for future audit events. Caller-provided request IDs and forwarded-IP headers are not trusted until trusted-proxy configuration is introduced.

## Migrations

See [Migration Runner](cmd/migrate/README.md).

## Checks

```powershell
go test ./apps/api/...
go vet ./apps/api/...
```
