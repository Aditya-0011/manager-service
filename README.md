# Manager service

A highly relational, strictly-typed Headless CMS built to manage portfolio data.

[![Go Version](https://img.shields.io/badge/Go-%3E%3D1.27.4-00add8?style=flat-square&logo=go)](https://go.dev/)
[![gRPC](https://img.shields.io/badge/gRPC-API-244c5a?style=flat-square&logo=grpc)](https://grpc.io/)
[![PostgreSQL](https://img.shields.io/badge/Database-PostgreSQL-4169E1?style=flat-square&logo=postgresql)](https://www.postgresql.org/)

## Overview

The manager service operates as the core Headless Portfolio CMS. It models and manages user profiles, work experiences, showcase projects, technologies, and incoming contact messages. It orchestrates complex timeline histories and relational tagging purely through locked-down PostgreSQL stored procedures.

> [!NOTE]
> The database schema and service architecture are multi-user: every row belongs to its owning user, so each tenant with Manager access runs a separate portfolio.

## Architecture

This section explains the technologies and physical layout of the manager service.

- **Framework**: Standard library `net` with `google.golang.org/grpc` for the RPC server
- **Database driver**: Direct PostgreSQL interactions via `jackc/pgx/v5` with custom composite type registration
- **Validation**: Incoming RPC requests are intercepted by a custom middleware using `buf.build/go/protovalidate`
- **Logging**: Idiomatic structured logging via `log/slog`

### Project structure

- `controller/`: gRPC service implementations (`portfolio/`, `user/`, and `userdata/` for the gateway-only purge and orphan listing)
- `db/`: Database connection setup, pooling, and custom pg type registration, plus the SQL integration tests
- `internal/`: Internal models and gRPC status errors (interceptors and server setup come from `grpcx` in the contracts module)
- `sql/`: Schema definitions, stored procedures, and role grants
- `internal/chatmodels/`: Reads the model list from AI Gateway, so the service needs outbound HTTPS to `ai-gateway.vercel.sh`
- `main.go`: Application entrypoint and dependency wiring
- `go.mod`: Dependency management

## Features

This section outlines the capabilities of the manager service.

- **High-performance API**: Concurrent gRPC server built with modern Go.
- **Automated validation**: Real-time payload validation via a gRPC unary interceptor to reject invalid requests early.
- **Relational integrity**: Uses PostgreSQL stored procedures to safely handle complex writes, cascading deletions, and relational upserts.
- **Technology category and visibility**: Each technology stores a `category` (what it is: Frontend 1, Backend 2, Data & Messaging 3, Language 4, DevOps & Tooling 5, APIs & Protocols 8, Cloud & Hosting 9, Other 10) and a `visibility` (where the Portfolio shows it: Shown 1, Academic 2, Hidden 3). The old categories Academics (6) and None (7) are deprecated in the contract; requests with them are rejected, and check constraints keep both columns to the allowed values.
- **User purge**: `UserDataService.PurgeUser` deletes all of a user's profile, technologies, projects, experiences, positions and messages, and `ListUserIds` feeds the Console orphan report. Both are called only by the gateway.
- **Graceful shutdown**: Safely drains active connections and closes database pools on OS signals.

## Database security

- Operates strictly under the `portfolio` schema of the shared `infra` database
- Connects using the `manager_service` database role, which does **not** have direct `INSERT`, `UPDATE`, or `DELETE` permissions on tables
- All writes go through `security definer` database functions that return an `outcode`
- No foreign keys; the functions check and clean up linked rows
- Contact messages are grouped per sender: one thread per portfolio owner and email (case-insensitive, stored lower-case), at most 3 messages per thread, enforced atomically by a unique index. The inbox is ordered by the latest message (`updated_at`)

## Getting started

This section explains how to run the manager service locally.

### Prerequisites

- Go 1.27.4 or higher
- PostgreSQL 18+ database instance
- Protocol buffer compilation tools if modifying definitions

### Database setup

The scripts in `sql/` assume a PostgreSQL 18 database named `infra`. Create the database, then run the scripts as the database owner in this order:

```bash
createdb infra
for f in master user message technology project experience; do
  psql -d infra -v ON_ERROR_STOP=1 -1 -f sql/$f.sql
done
```

They set up a new server. Re-running them is safe (tables and indexes use `if not exists`, and functions and grants are re-created), but it doesn't change existing tables: an existing database is changed only through one-off scripts.

The `manager_service` role is created with a placeholder password, so set a real one with `alter role manager_service password '…';`.

### Configuration

Export these variables directly in your shell environment (see `.env.sample`; production passes the same keys with `--env-file`):

| Variable | Description | Required |
| :--- | :--- | :---: |
| `POSTGRES_URL` | Connection string for the PostgreSQL database | **Yes** |
| `PORT` | The port on which the gRPC server will listen (Default: `7296`) | No |
| `INTERNAL_BIND_IP` | Private IP to listen on (the address the gateway dials). No default | **Yes** |
| `INTERNAL_AUTH_TOKEN` | Shared secret (32+ chars) the gateway must send as `authorization: Bearer <token>`. Same value on every service and the gateway | **Yes** |
| `INTERNAL_TLS_CERT` / `INTERNAL_TLS_KEY` | PEM certificate and key; enables TLS on the gRPC listener when both are set | No |
| `RPC_TIMEOUT_MS` | Upper bound per RPC (default `5000`). A shorter deadline sent by the gateway wins | No |
| `METRICS_ADDR` | `host:port` of the plain-HTTP Prometheus `/metrics` listener (gRPC counts and latency by service, method and code, plus Go runtime and process metrics), scraped by the local Alloy. Default `127.0.0.1:9296`; keep it on loopback, it has no authentication | No |

### Running locally

Run the service using the Go CLI:

```bash
go run main.go
```

To watch for file changes and automatically rebuild and restart the server, use [air](https://github.com/air-verse/air):

```bash
go install github.com/air-verse/air@latest
air
```

## Testing

`go test ./...` runs the unit tests. The stored procedures have integration tests in `db/` behind the `integration` build tag. They call the real handlers as the restricted `manager_service` role, so a missing grant fails them too. They need a disposable PostgreSQL 18 database named `infra` and a superuser connection string, and they drop and re-create the `portfolio` schema:

```bash
MANAGER_TEST_POSTGRES_URL="postgres://postgres:<password>@127.0.0.1:5432/infra?sslmode=disable" go test -tags integration ./...
```

Never point them at a real database. Without the variable they are skipped.

## Deployment

The tests run in GitHub Actions on every push (`.github/workflows/test.yml`), against a fresh PostgreSQL 18. The deploy workflow runs them first and stops if they fail.

The service is containerized and deployed by a manually triggered GitHub Actions workflow (`.github/workflows/main.yml`, `workflow_dispatch`), which builds the image and runs it with Podman on the applications box. The deploy step checks the box's SSH host key against the `VM_SSH_FINGERPRINT` repository secret (the SHA256 fingerprint `ssh-keygen -lf` prints for the box's ECDSA host key, or RSA, then Ed25519, if it has none) and also needs `VM_IP`, `VM_USER`, `VM_KEY` and `PAT_TOKEN`. The container runs with `--restart always`, so the rootless `podman-restart` user service brings it back after a reboot. That needs a one-time setup on the box: `sudo loginctl enable-linger <user>` and `systemctl --user enable --now podman-restart.service`.
