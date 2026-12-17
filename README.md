# Smart Hiring Platform

A high-throughput candidate intake and ranking platform: recruiters publish a job, candidates apply with a CV, a Kafka-backed worker scores every application against the job requirements, Redis keeps the live ranking in a sorted set, and every browser watching the dashboard receives the new order over Server-Sent Events. Go serves the API and worker, React renders the recruiter and candidate experiences, PostgreSQL is the system of record, MongoDB stores the CV documents, Redis holds caches plus the ranking and change feed, and Kafka carries the scoring events.

> **Status:** complete local implementation — includes the Go API and scoring worker, React 18 + Vite UI, Redis Lua cache/ranking, PostgreSQL migrations + seed data, MongoDB CV storage, Kafka + in-memory queue drivers, and automated backend/frontend test suites.

---

## Business workflow

```text
Recruiter creates job ──▶ Candidate applies with CV ──▶ 202 QUEUED
                                                          │
                                                          ▼
                                          Kafka `applications` event
                                                          │
                                                          ▼
                                    Go worker: normalize + score 0-100
                                                          │
                              ┌───────────────────────────┴──────────────────────┐
                              ▼                                                  ▼
              PostgreSQL: SCORED / FAILED, breakdown, version      Redis Lua: ZSET rank, counters,
                                                                  histogram, change stream
                                                                             │
                                                                             ▼
                                                     SSE `GET /jobs/{job_id}/stream`
                                                                             │
                                                                             ▼
                                                    React live dashboard: best match on top
```

1. **Recruiter creates a job** (`POST /api/v1/jobs`) with required skills, weights, `top_n` and optional blind review.
2. **Candidate applies** (`POST /api/v1/jobs/{job_id}/applications`) with JSON or multipart CV upload. The API reserves the email atomically in Redis, inserts a `QUEUED` row, stores the CV in MongoDB, publishes an `application.submitted` event and returns `202` immediately.
3. **Worker scores** the application (skills, experience, education, CV/job text similarity), detects knockout on `must_have` skills and writes `SCORED`/`FAILED` back with a scoring version.
4. **Redis ranks** every score atomically (`apply_score.lua`): leaderboard ZSET, knocked-out ZSET, counters, histogram, sequence and change stream.
5. **SSE pushes** `TOP_CHANGED`, `APPLICATION_SCORED`, `DECISION_CHANGED`, `JOB_UPDATED`, `RESCORE_COMPLETED`, `JOB_CLOSED` and periodic `STATS` to the dashboard; the best match is always on top.
6. **Recruiters decide** (`NEW → SHORTLISTED / REJECTED / HIRED`) with an optional note; the decision is persisted and streamed live.

---

## Architecture

### Mermaid overview

```mermaid
flowchart LR
  subgraph Clients
    R["React SPA<br/>recruiter console + candidate form"]
  end

  subgraph API["Go API :8080"]
    H["HTTP handlers<br/>19 routes + dashboard page"]
    S["SSE hub<br/>id = change seq"]
  end

  subgraph Storage
    PG[("PostgreSQL 16<br/>jobs · applications · job_changes")]
    MG[("MongoDB 7<br/>CV documents")]
    RD[("Redis 7.2<br/>cache · ZSET · change Stream")]
  end

  K["Kafka 3.7 (KRaft)<br/>applications · rescore"]
  W["Go worker<br/>scoring consumer"]

  R -->|"JSON / multipart"| H
  S -->|"text/event-stream"| R
  H --> PG
  H --> MG
  H --> RD
  H -->|"publish"| K
  K -->|"consume"| W
  W --> PG
  W -->|"apply_score.lua"| RD
  RD -->|"change feed"| S
```

### ASCII fallback

```text
┌──────────────┐   JSON / multipart    ┌───────────────────┐
│  React SPA   │ ────────────────────▶ │   Go API :8080    │
│  recruiter   │ ◀──────────────────── │ handlers + SSE hub│
│  + candidate │   text/event-stream   └─────────┬─────────┘
└──────────────┘                                 │
          ┌──────────────────────┬───────────────┼────────────────┐
          ▼                      ▼               ▼                ▼
   PostgreSQL 16           MongoDB 7        Redis 7.2         Kafka 3.7
   jobs, applications,     CV documents,    cache, dedup,     applications,
   job_changes             extracted text   ZSET, Stream      rescore
          ▲                      ▲               ▲                │
          └──────────────────────┴───────────────┘                │
                          Go worker ◀────────────────── consume ──┘
                          score, batch-write PG, apply_score.lua
```

Deeper detail: [`docs/architecture.md`](docs/architecture.md).

### Database ER diagram

```mermaid
erDiagram
  JOBS ||--o{ APPLICATIONS : receives
  JOBS ||--o{ JOB_CHANGES : records
  APPLICATIONS ||--o| CV_DOCUMENTS : "stores metadata (MongoDB)"
  APPLICATIONS ||--o{ CV_EXTRACTION_HISTORY : "audits rescores (MongoDB)"

  JOBS {
    bigint job_id PK
    varchar title
    jsonb requirements
    jsonb weights
    varchar status
    int version
  }
  APPLICATIONS {
    varchar application_id PK
    bigint job_id FK
    varchar email
    varchar processing_status
    numeric score
    boolean knocked_out
    varchar decision
    text decision_note
  }
  JOB_CHANGES {
    bigint job_id PK
    bigint seq PK
    varchar type
    jsonb payload
  }
  CV_DOCUMENTS {
    string _id PK "application_id"
    bigint job_id
    string original_filename
    string extraction_status
    string extracted_text
  }
  CV_EXTRACTION_HISTORY {
    objectId _id PK
    string application_id
    int version
    double score
  }
```

Database schemas & lifecycle details: [`docs/database-design.md`](docs/database-design.md) (PostgreSQL) and [`docs/mongodb-design.md`](docs/mongodb-design.md) (MongoDB).

---

## Tech stack

| Technology | Version | Role in this project |
|---|---|---|
| **Go** | 1.22+ | API server (`backend/cmd/api`) and scoring worker (`backend/cmd/worker`); pure scoring engine in `backend/internal/scoring`; reusable Redis package in `cache/`. |
| **React + TypeScript + Vite** | Node 20+ | Recruiter console, candidate application form, live leaderboard, application detail, analytics. Talks to the API with JSON/multipart; consumes SSE. |
| **PostgreSQL** | 16 | Authoritative transactional store: `jobs`, `applications`, `job_changes`. Ranking order `score DESC, applied_at ASC, application_id ASC`; unique `(job_id, email)` is the last defence against duplicates. |
| **MongoDB** | 7.0 | Document store for uploaded CVs and extracted text (logical collection `cvs`). Best-effort writes never block application acceptance. |
| **Redis** | 7.2 | Job/application cache, atomic email reservation, leaderboard/knocked-out ZSETs, counters, histogram, change stream and sequence. All score mutations run in `cache/scripts/apply_score.lua`. |
| **Kafka** | 3.7 (KRaft) | Durable event log for `applications` (key `application_id`) and `rescore` (key `job_id`); consumer group `smart-hiring-workers`. `QUEUE_DRIVER=memory` provides a no-Kafka fallback. |
| **Docker Compose** | v2 | Local PostgreSQL, MongoDB, Redis and Kafka with health checks and named volumes. |
| **SSE** | — | One-way live updates from API to dashboard. Event `id:` is the change `seq`, so reconnects replay with `Last-Event-ID`. |
| **Python** | 3.11+ | Simulator/load/watch tooling in `scripts/` (delivered by QA issues #27-#28). Not part of the production runtime. |
| **golang-migrate** | latest | Optional external migration runner; the API can also auto-apply migrations (`AUTO_MIGRATE=true`). |

---

## Repository structure

Target layout; `cache/`, `backend/migrations/`, `infrastructure/` and `docs/` exist today, the API/worker/frontend directories are created by M0-M1 issues.

```text
IOT_project/
├── backend/
│   ├── cmd/
│   │   ├── api/                 # HTTP server entrypoint
│   │   └── worker/              # Kafka consumer + scoring entrypoint
│   ├── internal/
│   │   ├── api/                 # router, middleware, handlers, SSE, dashboard HTML
│   │   ├── config/              # environment loading + validation
│   │   ├── domain/              # Job, Application, score and event types
│   │   ├── scoring/             # pure scoring engine (unit-tested, no I/O)
│   │   ├── storage/             # PostgreSQL repositories, MongoDB CV store
│   │   ├── queue/               # Kafka + in-memory queue implementations
│   │   └── realtime/            # change feed, SSE hub, fallback polling
│   ├── migrations/              # 000001-000005 SQL migrations, mongo/000001 init, seed.sql
│   ├── uploads/                 # local CV landing area (gitignored, dev only)
│   ├── go.mod
│   └── go.sum
├── cache/                       # Redis module (own go.mod)
│   ├── redis_client.go          # cache + atomic email reservation
│   ├── ranking.go               # ApplyScore -> apply_score.lua
│   ├── scripts/
│   │   ├── reserve_email.lua
│   │   ├── confirm_email.lua
│   │   ├── release_email.lua
│   │   └── apply_score.lua
│   ├── redis_client_test.go
│   ├── ranking_test.go
│   └── REDIS_KEY_MODEL.md
├── frontend/
│   ├── src/
│   │   ├── api/                 # typed client for the 19 contract routes
│   │   ├── components/
│   │   ├── pages/               # jobs, apply, live dashboard, analytics
│   │   ├── hooks/               # useSSE, useLeaderboard
│   │   └── main.tsx
│   ├── package.json
│   └── vite.config.ts
├── infrastructure/
│   ├── docker-compose.yml
│   └── README.md
├── scripts/
│   ├── create_github_issues.ps1 # issue automation (safe, dry-run first)
│   ├── simulator.py             # bulk candidate simulator (QA)
│   ├── load_test.py             # ingest/SSE load harness (QA)
│   └── watch.py                 # terminal leaderboard watcher (QA)
├── docs/
│   ├── api-contract.md          # source of truth
│   ├── openapi.yaml             # OpenAPI 3.0.3 Swagger specification
│   ├── database-design.md
│   ├── mongodb-design.md
│   ├── architecture.md
│   ├── setup-guide.md
│   ├── team-roadmap.md
│   ├── issue-backlog.md
│   ├── testing.md
│   ├── demo-script.md
│   ├── security.md
│   └── vision.md
├── .github/
│   ├── ISSUE_TEMPLATE/
│   ├── workflows/ci.yml
│   ├── CODEOWNERS
│   └── PULL_REQUEST_TEMPLATE.md
├── .env.example
├── .gitignore
└── README.md
```

---

## Quick start

### Prerequisites

| Tool | Minimum | Check |
|---|---|---|
| Docker Desktop (Compose v2) | 24+ | `docker compose version` |
| Go | 1.22 | `go version` |
| Node.js + npm | 20 | `node --version` && `npm --version` |
| Python | 3.11 | `python --version` |
| `golang-migrate` (optional) | latest | `migrate -version` |
| GitHub CLI (issue automation) | 2.40+ | `gh --version` |

### 1. Clone and configure

**PowerShell**

```powershell
git clone https://github.com/AbdelrahmanKhatab9/IOT_project-Smart-Hiring.git
cd IOT_project-Smart-Hiring
Copy-Item .env.example .env
```

**bash**

```bash
git clone https://github.com/AbdelrahmanKhatab9/IOT_project-Smart-Hiring.git
cd IOT_project-Smart-Hiring
cp .env.example .env
```

### 2. Start infrastructure

**PowerShell**

```powershell
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d
docker compose -f infrastructure/docker-compose.yml ps
```

**bash**

```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d
docker compose -f infrastructure/docker-compose.yml ps
```

Wait until `postgres`, `mongodb`, `redis` and `kafka` report `healthy` (Kafka can take 30-60 s).

### 3. Apply migrations

The API applies them automatically when `AUTO_MIGRATE=true` (default). To apply manually:

**PowerShell**

```powershell
Get-Content -Raw backend/migrations/000001_create_jobs.up.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
Get-Content -Raw backend/migrations/000002_create_applications.up.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
Get-Content -Raw backend/migrations/000003_create_job_changes.up.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
Get-Content -Raw backend/migrations/seed.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
```

**bash**

```bash
for f in backend/migrations/*.up.sql; do
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < "$f"
done
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/seed.sql
```

Or with golang-migrate:

```bash
migrate -path backend/migrations \
  -database "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable" up
```

### 4. Run the API

Defaults already match the Compose stack, so no environment export is required for a first run.

**PowerShell**

```powershell
cd backend
$env:AUTO_MIGRATE = "true"
go run ./cmd/api
```

**bash**

```bash
cd backend
AUTO_MIGRATE=true go run ./cmd/api
```

API: `http://localhost:8080/api/v1` · dashboard: `http://localhost:8080/dashboard/2001`.

### 5. Run the worker (second terminal)

**PowerShell**

```powershell
cd backend
go run ./cmd/worker
```

**bash**

```bash
cd backend
go run ./cmd/worker
```

Skip this step when `QUEUE_DRIVER=memory`; the API then scores in-process (see [`docs/setup-guide.md`](docs/setup-guide.md#run-without-kafka)).

### 6. Run the frontend (third terminal)

**PowerShell**

```powershell
cd frontend
npm install
npm run dev
```

**bash**

```bash
cd frontend
npm install
npm run dev
```

Open `http://localhost:5173`. The dev server proxies `/api` to `http://localhost:8080`.

Full walkthrough, verification curls and troubleshooting: [`docs/setup-guide.md`](docs/setup-guide.md).

---

## Environment variables

Backend/worker variables (defaults are safe for local development):

| Variable | Default | Used by | Purpose |
|---|---|---|---|
| `HTTP_ADDR` | `:8080` | API | Listen address for the HTTP server. |
| `AUTH` | `0` | API | `1` enables recruiter API-key authentication. |
| `API_KEY` | `dev-recruiter-key` | API | Key checked in `X-API-Key` when `AUTH=1`. Never use this value in production. |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable` | API, worker | PostgreSQL DSN. |
| `REDIS_ADDR` | `localhost:6379` | API, worker | Redis host:port. |
| `MONGO_URI` | `mongodb://root:rootpassword@localhost:27017/?authSource=admin` | API | MongoDB connection string. |
| `MONGO_DB` | `smart_hiring` | API | MongoDB database for CV documents. |
| `KAFKA_BROKERS` | `localhost:9092` | API, worker | Comma-separated broker list. Empty → in-memory queue with `QUEUE_DRIVER=auto`. |
| `KAFKA_TOPIC_APPLICATIONS` | `applications` | API, worker | Submitted-application topic. |
| `KAFKA_TOPIC_RESCORE` | `rescore` | API, worker | Job/application re-score topic. |
| `KAFKA_GROUP` | `smart-hiring-workers` | Worker | Consumer group. |
| `QUEUE_DRIVER` | `auto` | API, worker | `auto` = Kafka when brokers exist, otherwise memory; `kafka`; `memory`. |
| `AUTO_MIGRATE` | `true` | API | Apply SQL migrations on startup. |
| `MIGRATIONS_DIR` | `./migrations` | API | Migration directory, relative to the API working directory. |
| `CORS_ORIGINS` | `http://localhost:5173` | API | Comma-separated allowed browser origins. |
| `UPLOAD_DIR` | `./uploads` | API | Temporary CV landing directory (dev). |

Compose variables shipped in `.env.example`:

| Variable | Default | Purpose |
|---|---|---|
| `POSTGRES_USER` / `POSTGRES_PASSWORD` / `POSTGRES_DB` | `postgres` / `postgres` / `smart_hiring` | PostgreSQL container credentials and database. |
| `POSTGRES_PORT` | `5432` | Host port mapped to PostgreSQL. |
| `MONGO_USER` / `MONGO_PASSWORD` / `MONGO_DB` | `root` / `rootpassword` / `smart_hiring` | MongoDB root credentials and database. |
| `MONGO_PORT` | `27017` | Host port mapped to MongoDB. |
| `REDIS_PORT` | `6379` | Host port mapped to Redis. |
| `KAFKA_PORT` | `9092` | Host port mapped to Kafka. |

> The API/worker do not auto-read `.env`; export variables or set them in your shell when overriding defaults. If you keep all settings in `.env`, add the backend keys above to it as well (the file is gitignored, `.env.example` is the committed template).

---

## API summary

Base URL `http://localhost:8080/api/v1`; OpenAPI 3.0 spec: [`docs/openapi.yaml`](docs/openapi.yaml), human-readable contract: [`docs/api-contract.md`](docs/api-contract.md).

| # | Method & path | Access | Purpose |
|---|---|---|---|
| 1 | [`GET /health`](docs/api-contract.md#1-get-health) | Public | Dependency health; optional dependency failures still return HTTP 200. |
| 2 | [`GET /stats`](docs/api-contract.md#2-get-stats) | Recruiter | Global jobs/applications counters. |
| 3 | [`POST /jobs`](docs/api-contract.md#3-post-jobs) | Recruiter | Create a job; validates weights, skills, `top_n`. |
| 4 | [`GET /jobs`](docs/api-contract.md#4-get-jobs) | Recruiter | List/filter jobs (`status`, `search`, paging). |
| 5 | [`GET /jobs/{job_id}`](docs/api-contract.md#5-get-jobsjob_id) | Recruiter | Full job. |
| 6 | [`GET /jobs/{job_id}/public`](docs/api-contract.md#6-get-jobsjob_idpublic) | Public | Candidate-facing job view (no weights). |
| 7 | [`POST /jobs/{job_id}/applications`](docs/api-contract.md#7-post-jobsjob_idapplications) | Public | JSON or multipart application; idempotent on `application_id`. |
| 8 | [`GET /applications/{application_id}`](docs/api-contract.md#8-get-applicationsapplication_id) | Public | Candidate status/score view. |
| 9 | [`POST /jobs/{job_id}/applications/batch`](docs/api-contract.md#9-post-jobsjob_idapplicationsbatch) | Recruiter | Batch intake, max 500, partial success. |
| 10 | [`GET /jobs/{job_id}/applications`](docs/api-contract.md#10-get-jobsjob_idapplications) | Recruiter | Ranked/filtered application list; blind-review redaction. |
| 11 | [`GET /jobs/{job_id}/applications/{application_id}`](docs/api-contract.md#11-get-jobsjob_idapplicationsapplication_id) | Recruiter | Full application including CV metadata/excerpt. |
| 12 | [`POST /jobs/{job_id}/applications/{application_id}/score`](docs/api-contract.md#12-post-jobsjob_idapplicationsapplication_idscore) | Recruiter | Re-queue one application (`202`). |
| 13 | [`POST /jobs/{job_id}/rescore`](docs/api-contract.md#13-post-jobsjob_idrescore) | Recruiter | Re-score the whole job (`202`). |
| 14 | [`POST /jobs/{job_id}/applications/{application_id}/decision`](docs/api-contract.md#14-post-jobsjob_idapplicationsapplication_iddecision) | Recruiter | Set `NEW`/`SHORTLISTED`/`REJECTED`/`HIRED` + note. |
| 15 | [`GET /jobs/{job_id}/leaderboard`](docs/api-contract.md#15-get-jobsjob_idleaderboard) | Recruiter | Live ranked leaderboard; PostgreSQL fallback when Redis is down. |
| 16 | [`GET /jobs/{job_id}/changes`](docs/api-contract.md#16-get-jobsjob_idchanges) | Recruiter | Durable change feed polling with `after_seq`. |
| 17 | [`GET /jobs/{job_id}/stream`](docs/api-contract.md#17-get-jobsjob_idstream-sse) | Public (dashboard) | SSE live stream with replay. |
| 18 | [`GET /jobs/{job_id}/stats`](docs/api-contract.md#18-get-jobsjob_idstats) | Recruiter | Per-job counters, histogram, top list, skill coverage. |
| 19 | [`GET /jobs/{job_id}/analytics`](docs/api-contract.md#19-get-jobsjob_idanalytics) | Recruiter | Funnel, histogram, education mix, median score. |
| — | [`GET /dashboard/{job_id}`](docs/api-contract.md#dashboard) | Public | Zero-build HTML dashboard subscribing to SSE. |

With `AUTH=1`, recruiter routes require `X-API-Key: <API_KEY>`. Candidate routes (`/public`, submit, application status, health, dashboard, SSE) stay open. Errors always use `{"error":{"code":"...","message":"...","details":[...]}}`.

---

## Testing

```bash
# Go API + worker
cd backend && go test ./...

# Redis package (starts Redis first; the tests FLUSHDB the local database)
docker compose -f infrastructure/docker-compose.yml up -d redis
cd cache && go test ./...

# Scoring engine only
cd backend && go test ./internal/scoring/...

# Frontend
cd frontend && npm test && npm run build

# Optional integration/load tooling
python scripts/load_test.py --base-url http://localhost:8080 --job-id 2001 --rate 500 --duration 60
```

Test pyramid, scoring matrix, API edge cases, SSE reconnection and load targets: [`docs/testing.md`](docs/testing.md). CI runs Go build/test and the frontend build on every push and PR (`.github/workflows/ci.yml`).

---

## Demo in 10 minutes

```bash
curl.exe -s http://localhost:8080/api/v1/health
curl.exe -s -X POST http://localhost:8080/api/v1/jobs -H "Content-Type: application/json" -d '{
  "job_id": 2001, "title": "Senior Backend Engineer", "description": "Kafka, Redis, Go",
  "required_skills": [{"name":"go","weight":5,"must_have":true},{"name":"kafka","weight":3}],
  "min_years_experience": 3, "min_education": "BACHELOR",
  "weights": {"skills":0.5,"experience":0.2,"education":0.1,"text_similarity":0.2}
}'
curl.exe -s -X POST http://localhost:8080/api/v1/jobs/2001/applications \
  -F "name=Sara Ali" -F "email=sara@example.com" -F "skills=go" -F "skills=redis" \
  -F "years_experience=5" -F "education=MASTER" -F "cv=@sara.pdf"
curl.exe -s http://localhost:8080/api/v1/jobs/2001/leaderboard
```

Then open `http://localhost:8080/dashboard/2001` and watch the SSE-driven leaderboard. A full timestamped script with Redis/Kafka/Postgres/Mongo inspection commands and failure fallbacks is in [`docs/demo-script.md`](docs/demo-script.md).

---

## Team

| Member | Role | Primary ownership | Issues |
|---|---|---|---|
| Member 1 | Backend Architect / Lead | API bootstrap, PostgreSQL layer, jobs, submission/idempotency, application reads, change feed/SSE | #1, #2, #6, #7, #8, #16 |
| Member 2 | Frontend / UI-UX | React scaffold, job console, apply form, live dashboard, application detail, analytics UI | #20, #21, #22, #23, #24, #25 |
| Member 3 | Database | Schema/constraints/indexes, seed data, leaderboard fallback query, stats/analytics SQL | #4, #5, #15, #18 |
| Member 4 | Kafka / Scoring | Producer/contracts, consumer/worker, scoring engine, knockout/versioning, rescore, decisions | #9, #10, #11, #12, #19 |
| Member 5 | Redis / Infrastructure | Compose stack, atomic ranking, caches/dedup, rescore flow, change-feed infrastructure | #3, #13, #14, #17 |
| Member 6 | QA / Docs | Test suite + CI, load harness, documentation, release hardening/demo | #26, #27, #28, #29 |

Replace the placeholder handles in [`.github/CODEOWNERS`](.github/CODEOWNERS) and in [`docs/issue-backlog.md`](docs/issue-backlog.md) with real GitHub usernames.

---

## Documentation

| Document | What it covers |
|---|---|
| [`docs/api-contract.md`](docs/api-contract.md) | **Source of truth**: routes, payloads, errors, scoring, events. Do not edit without team review. |
| [`docs/openapi.yaml`](docs/openapi.yaml) | OpenAPI 3.0.3 specification covering all API endpoints, schemas, auth, and error envelopes. |
| [`docs/database-design.md`](docs/database-design.md) | PostgreSQL table shapes, indexes, consistency rules, migration/seed commands. |
| [`docs/mongodb-design.md`](docs/mongodb-design.md) | MongoDB CV collection schemas, indexes, file storage separation, retention, and failure rules. |
| [`docs/architecture.md`](docs/architecture.md) | Components, request lifecycle, data ownership, consistency, scaling, failure modes, SSE, worked scoring example. |
| [`docs/setup-guide.md`](docs/setup-guide.md) | Local setup for Windows and bash, verification curls, troubleshooting, reset, no-Docker/no-Kafka modes. |
| [`docs/team-roadmap.md`](docs/team-roadmap.md) | Roles, branches, commits, PR rules, milestones M0-M4, 8-week plan, dependency graph. |
| [`docs/issue-backlog.md`](docs/issue-backlog.md) | 29 ready-to-create GitHub issues with tasks, acceptance criteria and dependencies. |
| [`docs/testing.md`](docs/testing.md) | Test pyramid, commands, scoring/API matrices, SSE reconnect, load targets and results template. |
| [`docs/demo-script.md`](docs/demo-script.md) | 10-minute live demo runbook and Q&A cheat sheet. |
| [`cache/REDIS_KEY_MODEL.md`](cache/REDIS_KEY_MODEL.md) | Redis key schema, TTLs and atomic email reservation contract. |

---

## Course requirements coverage

| Requirement | How this project covers it | Evidence |
|---|---|---|
| **Programming language (any)** | Go 1.22 for API, worker and scoring engine. | `backend/`, `cache/` |
| **Front-end (React)** | React 18 + Vite SPA: job console, apply form, live dashboard, analytics. | `frontend/`, issues #20-#25 |
| **Back-end** | Go HTTP API with middleware, graceful shutdown, repository layer and background worker. | `backend/cmd`, `backend/internal` |
| **APIs** | 19 contract routes + HTML dashboard; JSON, multipart and SSE; structured errors. | `docs/api-contract.md` |
| **Database (SQL)** | PostgreSQL 16 authoritative schema with constraints, indexes and migrations. | `backend/migrations/`, `docs/database-design.md` |
| **Database (NoSQL)** | MongoDB 7 CV document store with extracted text and metadata. | issue #7, `docs/architecture.md` |
| **Caching** | Redis job/application caches, histogram/counters, atomic email reservation with TTL. | `cache/`, `cache/REDIS_KEY_MODEL.md` |
| **Kafka (message queue / event registrar)** | `applications` and `rescore` topics, keyed events, consumer group, in-memory fallback. | `docs/api-contract.md#event-contracts`, issues #9-#10 |
| **Satisfying UI/UX** | Live leaderboard, connection indicator, skeleton/empty/error states, blind-review-safe views, accessible forms. | issues #21-#25 |
| **GitHub issues** | 29 issues with labels, milestones, acceptance criteria and dependencies. | `docs/issue-backlog.md`, `scripts/create_github_issues.ps1` |
| **Collaboration on GitHub** | CODEOWNERS, PR template, issue templates, CI, branch/commit conventions. | `.github/`, `docs/team-roadmap.md` |

---

## License

Course project — see the repository owner for reuse permission.
