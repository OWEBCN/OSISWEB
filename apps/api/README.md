# OWEB Go API

Minimal HTTP API foundation. Business modules, PostgreSQL integration, authentication, and authorization will be added in their planned milestones.

## Requirements

- Go 1.27.5

## Run

From the repository root:

```bash
go run ./apps/api/cmd/api
```

The API listens on port 8080 by default. Set `PORT` to override it.

## Endpoints

- `GET /healthz` — basic process health.
- `GET /api/v1` — API identity and version.

## Checks

```bash
go test ./apps/api/...
go vet ./apps/api/...
```
