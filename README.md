# Hospital Middleware API

Middleware between hospital staff clients and Hospital Information Systems (HIS).
Staff authenticate against the middleware, and every patient query they make is
automatically restricted to their own hospital.

**Stack:** Go 1.25 · Gin · PostgreSQL 16 · nginx 1.27 · Docker Compose

---

## Table of contents

1. [Quick start](#quick-start)
2. [Interactive API docs (Swagger)](#interactive-api-docs-swagger)
3. [Project structure](#project-structure)
4. [Architecture](#architecture)
5. [ER diagram](#er-diagram)
6. [API specification](#api-specification)
7. [Tenant isolation](#tenant-isolation)
8. [Configuration](#configuration)
9. [Testing](#testing)
10. [Design notes](#design-notes)

---

## Quick start

```bash
cp .env.example .env          # then edit JWT_SECRET
docker compose up -d --build
```

Three containers come up: `nginx` (public, port 80) → `api` (Go, internal 8080)
→ `postgres` (internal 5432). Schema migrations and hospital seeding run
automatically on API start-up.

Verify:

```bash
curl http://localhost/healthz    # {"status":"ok"}
curl http://localhost/readyz     # {"status":"ok","database":"ok"}
```

End-to-end smoke test:

```bash
# 1. Create a staff account
curl -X POST http://localhost/api/v1/staff/create \
  -H 'Content-Type: application/json' \
  -d '{"username":"nurse.somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}'

# 2. Log in and keep the token
TOKEN=$(curl -s -X POST http://localhost/api/v1/staff/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"nurse.somchai","password":"Str0ngPassw0rd","hospital":"hospital-a"}' \
  | jq -r .access_token)

# 3. Pull a patient from Hospital A's HIS into the middleware
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost/api/v1/patient/search/1102003456789

# 4. Search the local records
curl -X POST http://localhost/api/v1/patient/search \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"first_name":"somchai"}'
```

Running without Docker requires a reachable Postgres:

```bash
export DATABASE_URL='postgres://hospital:hospital@localhost:5432/hospital?sslmode=disable'
export JWT_SECRET='a-sufficiently-long-secret'
go run ./cmd/api
```

## Interactive API docs (Swagger)

Swagger UI is served by the service itself — no extra container, no build step:

| URL | What it is |
| --- | --- |
| <http://localhost/docs/> | Swagger UI, with **Try it out** enabled |
| <http://localhost/docs/openapi.yaml> | The raw OpenAPI 3.0 document |

To call the protected endpoints from the UI: run `/staff/login`, copy
`access_token`, press **Authorize**, and paste it. `persistAuthorization` keeps
it across reloads.

The spec lives at [internal/docs/openapi.yaml](internal/docs/openapi.yaml) and is
embedded into the binary with `go:embed`, so the docs can never drift away from
the image that is running. Handlers additionally carry swaggo-style annotations,
so the project can move to `swag init` generation later without rewriting them.
A test asserts that every route the router exposes appears in the spec.

## Project structure

```
.
├── cmd/api/                     Entry point: config → wiring → HTTP server
├── internal/
│   ├── config/                  Environment configuration + validation
│   ├── domain/                  Entities, sentinel errors, search filter
│   ├── db/                      Connection pool and embedded SQL migrations
│   │   └── migrations/          0001_init.sql, 0002_seed_hospitals.sql
│   ├── repository/              PostgreSQL implementations (hospital/staff/patient)
│   ├── service/                 Business rules (auth, search, HIS sync)
│   ├── hisclient/               Adapter for external HIS APIs (Hospital A)
│   ├── handler/                 Gin handlers, request/response DTOs, router
│   ├── middleware/              Auth, request id, logging, panic recovery
│   ├── httpx/                   Error envelope + domain-error → HTTP mapping
│   └── docs/                    OpenAPI spec + Swagger UI endpoint
├── deploy/nginx/                Reverse-proxy configuration
├── docker-compose.yml           nginx + api + postgres
├── Dockerfile                   Multi-stage build (builder / tester / runtime)
└── Makefile                     Common development commands
```

The dependency direction is strictly inward:

```
handler → service → repository → database
              ↘ hisclient → external HIS
```

Each layer depends on **interfaces declared by its consumer**, never on the
concrete type below it. That is what lets the entire service layer be tested
with hand-written fakes and no database.

## Architecture

```mermaid
flowchart LR
    client[Staff client] -->|HTTP| nginx[nginx :80]
    nginx -->|proxy| api[Go API :8080]
    api -->|SQL| pg[(PostgreSQL)]
    api -->|GET /patient/search/id| his[Hospital A HIS]
```

`nginx` terminates the public port, adds security headers, rate-limits the auth
endpoints and forwards a request id. The Go service is never exposed directly.

## ER diagram

```mermaid
erDiagram
    HOSPITALS ||--o{ STAFFS   : employs
    HOSPITALS ||--o{ PATIENTS : owns

    HOSPITALS {
        uuid        id PK
        varchar     code UK "hospital-a"
        varchar     name_th
        varchar     name_en
        timestamptz created_at
        timestamptz updated_at
    }

    STAFFS {
        uuid        id PK
        uuid        hospital_id FK
        varchar     username "UK with hospital_id"
        text        password_hash "bcrypt"
        timestamptz created_at
        timestamptz updated_at
    }

    PATIENTS {
        uuid        id PK
        uuid        hospital_id FK
        varchar     patient_hn "UK with hospital_id"
        varchar     first_name_th
        varchar     middle_name_th
        varchar     last_name_th
        varchar     first_name_en
        varchar     middle_name_en
        varchar     last_name_en
        date        date_of_birth
        varchar     national_id "UK with hospital_id, partial"
        varchar     passport_id "UK with hospital_id, partial"
        varchar     phone_number
        varchar     email
        char        gender "M or F"
        timestamptz created_at
        timestamptz updated_at
    }
```

Schema decisions worth calling out:

- **`hospital_id` on both `staffs` and `patients`.** The isolation requirement
  becomes a `WHERE hospital_id = $1` that every patient query starts with,
  rather than a rule someone has to remember.
- **Usernames are unique per hospital**, not globally — which is exactly why
  `hospital` is part of both `/staff/create` and `/staff/login`.
- **`(hospital_id, patient_hn)` is the patient's natural key.** HN is what the
  HIS assigns, so re-syncing a patient updates the same row.
- **National/passport ids use *partial* unique indexes.** They are unique when
  present, but many patients legitimately have only one of the two.
- **Optional patient columns are nullable**, and the API maps empty strings from
  the HIS to `NULL`, so "unknown" and "blank" stay distinguishable.
- **`gender` is a `CHAR(1)` with a `CHECK (gender IN ('M','F'))`**, matching the
  values the HIS documents.

## API specification

Base path: `/api/v1`. All bodies are JSON. Errors always use the same envelope:

```json
{ "code": "invalid_credentials", "message": "invalid username, password or hospital" }
```

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| POST | `/api/v1/staff/create` | – | Create a staff account |
| POST | `/api/v1/staff/login` | – | Log in, receive a JWT |
| POST | `/api/v1/patient/search` | Bearer | Search patients in the caller's hospital |
| GET | `/api/v1/patient/search/{id}` | Bearer | Sync one patient from the HIS |
| GET | `/healthz`, `/readyz` | – | Probes |
| GET | `/docs/` | – | Swagger UI |

The assignment names the routes without a version prefix, so the same handlers
are also mounted at the root: `/staff/create`, `/staff/login`,
`/patient/search`, `/patient/search/{id}` all work identically. `/api/v1` is the
canonical, versioned surface.

### POST /api/v1/staff/create

```jsonc
// request
{ "username": "nurse.somchai", "password": "Str0ngPassw0rd", "hospital": "hospital-a" }
// 201
{ "id": "…", "username": "nurse.somchai", "hospital": "hospital-a", "created_at": "…" }
```

`400` validation · `404` unknown hospital · `409` username taken in that hospital.

### POST /api/v1/staff/login

```jsonc
// request
{ "username": "nurse.somchai", "password": "Str0ngPassw0rd", "hospital": "hospital-a" }
// 200
{ "access_token": "eyJ…", "token_type": "Bearer", "expires_at": "…", "staff": { … } }
```

`401` for a wrong password, an unknown user **and** the wrong hospital — the
three are deliberately indistinguishable.

### POST /api/v1/patient/search  *(requires `Authorization: Bearer <token>`)*

All fields optional, **at least one required**:
`national_id`, `passport_id`, `first_name`, `middle_name`, `last_name`,
`date_of_birth` (`YYYY-MM-DD`), `phone_number`, `email`, plus `limit`
(default 20, max 100) and `offset`.

Matching rules: identifiers and phone match exactly, email matches
case-insensitively, and the three name fields match *partially* against both the
Thai and the English column. Multiple criteria are combined with `AND`.

```jsonc
// 200
{ "count": 1, "data": [ { "id": "…", "patient_hn": "HN-000123", "first_name_en": "Somchai", … } ] }
```

`400` no criteria supplied or malformed `date_of_birth` · `401` missing/expired token.

### GET /api/v1/patient/search/{id}  *(requires bearer token)*

Calls the hospital's HIS — for Hospital A,
`GET https://hospital-a.api.co.th/patient/search/{id}` where `{id}` is a
national id or a passport id — upserts the record under the caller's hospital,
and returns the stored row.

`404` no such patient upstream · `502` HIS unreachable *and* nothing cached
locally. If the HIS is down but the patient was synced before, the cached copy
is returned with `200`.

The full machine-readable contract, including every schema and example, is at
[`/docs/`](http://localhost/docs/).

## Tenant isolation

The requirement "each staff can only search for patients in the same hospital as
the staff" is enforced in three places, so no single mistake defeats it:

1. **Schema** — `patients.hospital_id` is `NOT NULL` with a foreign key.
2. **Token** — `hospital_id` is a signed JWT claim, set at login from the staff
   row. It cannot be edited by the client without invalidating the signature.
3. **Handler** — `PatientSearchFilter.HospitalID` is populated *only* from the
   verified claims. A `hospital_id` in the request body is ignored;
   `TestSearchPatient_UsesHospitalFromTokenNotBody` pins that behaviour down.

The service layer additionally refuses any search whose `HospitalID` is empty,
so a future caller cannot accidentally run an unscoped query.

## Configuration

| Variable | Default | Notes |
| --- | --- | --- |
| `DATABASE_URL` | — | **Required.** Postgres DSN |
| `JWT_SECRET` | — | **Required.** Minimum 16 characters |
| `JWT_TTL` | `1h` | Access-token lifetime |
| `APP_ENV` | `development` | `production` switches Gin to release mode |
| `HTTP_PORT` | `8080` | Port the Go service listens on |
| `HIS_HOSPITAL_A_BASE_URL` | `https://hospital-a.api.co.th` | Point at a stub for local testing |
| `HIS_TIMEOUT` | `10s` | Hard timeout per HIS call |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful-shutdown budget |

## Testing

```bash
make test     # go test ./... -race
make cover    # per-function coverage report
```

Or inside Docker, with no local Go toolchain:

```bash
docker build --target tester .
```

The suite covers each API with positive and negative cases and needs neither a
database nor network access. Statement coverage of the packages that carry
logic:

| Package | Coverage |
| --- | --- |
| `docs`, `domain` | 100.0% |
| `hisclient` | 95.7% |
| `handler` | 95.2% |
| `config`, `service` | 94.7% |
| `token` | 88.9% |

`repository` and `db` sit low by design — most of their statements are SQL
execution paths that only a live Postgres can exercise, so only their pure
helpers (`escapeLike`, `splitStatements`) are unit-tested. See
[known limitations](#known-limitations).

What each package pins down:

| Package | What is covered |
| --- | --- |
| `handler` | Every route end-to-end through the real gin router with stubbed services: success bodies, validation failures, malformed JSON, missing/garbage/expired tokens, hospital-from-token isolation, error-code mapping, internal errors not leaking |
| `service` | Password hashing, login failure modes (wrong password vs unknown user vs infrastructure error), empty-criteria rejection, limit capping, HIS payload mapping, cache fallback when the HIS is down, rejection of invalid upstream data |
| `hisclient` | Success, 404, 5xx, malformed JSON, timeout, identifier escaping, empty-HN handling |
| `token` | Round-trip, wrong secret, expiry, `alg: none` downgrade, tokens without a tenant |
| `config` | Defaults, overrides, required-variable validation |
| `docs` | Swagger UI and spec are served; every route is documented |
| `db` | Migration statement splitting: comments, quoted semicolons, escaped quotes; and that the real migration files split into complete commands |
| `domain` / `repository` | Filter emptiness, gender validation, `LIKE` wildcard escaping |

## Design notes

- **Why a local patient table at all?** The middleware has to answer
  multi-criteria searches (name + date of birth + email …) that the HIS exposes
  only as a single-identifier lookup. `GET /patient/search/{id}` is the sync
  path; `POST /patient/search` queries the local projection. The HIS stays the
  source of truth, and `(hospital, HN)` upserts keep the copy current.
- **Passwords** use bcrypt. Login hashes a dummy value when the user does not
  exist so that timing does not reveal which usernames are real.
- **Errors** are sentinel values in `domain`, mapped to HTTP status codes in one
  place (`httpx.FailFromError`). Unrecognised errors always become a generic
  500, so internals never reach the client.
- **Migrations** are embedded and applied at boot in a transaction each, with a
  `schema_migrations` ledger — one less moving part in the compose file. Each
  file is split into individual statements before execution, so it does not
  matter which wire protocol the driver picks for a multi-command batch.
- **Graceful shutdown**: `SIGTERM` drains in-flight requests before exit, and the
  same context cancels the Postgres wait loop, so a Ctrl-C during boot exits at
  once.

### Known limitations

- Only Hospital A's HIS adapter exists. Adding another hospital means a second
  `hisclient.Client` implementation and a per-hospital lookup at wiring time.
- Access tokens are not revocable before expiry; a refresh-token/denylist scheme
  would be the next step.
- Repository code is exercised through the service fakes rather than a live
  Postgres. Integration tests with `testcontainers-go` would close that gap.
- Swagger UI loads its assets from a CDN, so the docs page needs internet
  access; the spec itself at `/docs/openapi.yaml` is served offline.

## Deliverables checklist

| Assignment deliverable | Where |
| --- | --- |
| Project structure | [Project structure](#project-structure) |
| API spec | [API specification](#api-specification) + live Swagger at `/docs/` |
| ER diagram | [ER diagram](#er-diagram) (Mermaid; renders on GitHub) |
| docker compose: nginx + Go + Postgres | [`docker-compose.yml`](docker-compose.yml) |
| Unit tests | [Testing](#testing) — `make test` |

The planning documentation is written here rather than only in a Google Doc, so
it stays next to the code it describes. Sections 3, 6 and 5 above are the
Project Structure / API Spec / ER Diagram content to paste into the shared doc.
