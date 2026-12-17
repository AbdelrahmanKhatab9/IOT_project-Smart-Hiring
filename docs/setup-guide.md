# Setup Guide

Step-by-step local setup for the Smart Hiring Platform on **Windows PowerShell** and **bash**. The goal is a working API, worker, dashboard and React app on one machine using Docker for infrastructure.

- [Prerequisites](#1-prerequisites)
- [Clone and configure](#2-clone-and-configure)
- [Start infrastructure](#3-start-infrastructure)
- [Apply migrations](#4-apply-migrations)
- [Run the API](#5-run-the-api)
- [Run the worker](#6-run-the-worker)
- [Run the frontend](#7-run-the-frontend)
- [Verification checklist](#8-verification-checklist)
- [Troubleshooting](#9-troubleshooting)
- [Reset data](#10-reset-data)
- [Run without Docker](#11-run-without-docker)
- [Run without Kafka](#12-run-without-kafka)

> The API and worker live in `backend/` and are created by M0-M1 issues. The frontend lives in `frontend/` and is created by issue #20. Until those land, only the documentation, migrations, Redis package and Compose stack can be exercised.

---

## 1. Prerequisites

| Tool | Required | Verify |
|---|---|---|
| Docker Desktop with Compose v2 | 24+ | `docker --version` and `docker compose version` |
| Go | 1.22+ | `go version` |
| Node.js + npm | 20+ | `node --version` and `npm --version` |
| Python | 3.11+ (load/demo scripts) | `python --version` |
| Git | any recent | `git --version` |
| GitHub CLI | 2.40+ (issue automation only) | `gh --version` |
| golang-migrate | optional | `migrate -version` |
| curl | Windows 10+ ships `curl.exe`; bash has `curl` | `curl.exe --version` / `curl --version` |

Allocate at least **4 GB RAM** to Docker Desktop; Kafka and PostgreSQL are the heaviest services.

---

## 2. Clone and configure

### 2.1 Clone

**PowerShell**

```powershell
git clone https://github.com/AbdelrahmanKhatab9/IOT_project.git
cd IOT_project
```

**bash**

```bash
git clone https://github.com/AbdelrahmanKhatab9/IOT_project.git
cd IOT_project
```

### 2.2 Create `.env`

The committed `.env.example` contains the variables consumed by Docker Compose. Copy it, then append the API/worker variables so one file documents the whole stack.

**PowerShell**

```powershell
Copy-Item .env.example .env

@'
# ---- API / worker runtime (defaults match the compose stack) ----
HTTP_ADDR=:8080
AUTH=0
API_KEY=dev-recruiter-key
DATABASE_URL=postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable
REDIS_ADDR=localhost:6379
MONGO_URI=mongodb://root:rootpassword@localhost:27017/?authSource=admin
MONGO_DB=smart_hiring
KAFKA_BROKERS=localhost:9092
KAFKA_TOPIC_APPLICATIONS=applications
KAFKA_TOPIC_RESCORE=rescore
KAFKA_GROUP=smart-hiring-workers
QUEUE_DRIVER=auto
AUTO_MIGRATE=true
MIGRATIONS_DIR=./migrations
CORS_ORIGINS=http://localhost:5173
UPLOAD_DIR=./uploads
'@ | Add-Content -Path .env -Encoding utf8
```

**bash**

```bash
cp .env.example .env

cat >> .env <<'EOF'
# ---- API / worker runtime (defaults match the compose stack) ----
HTTP_ADDR=:8080
AUTH=0
API_KEY=dev-recruiter-key
DATABASE_URL=postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable
REDIS_ADDR=localhost:6379
MONGO_URI=mongodb://root:rootpassword@localhost:27017/?authSource=admin
MONGO_DB=smart_hiring
KAFKA_BROKERS=localhost:9092
KAFKA_TOPIC_APPLICATIONS=applications
KAFKA_TOPIC_RESCORE=rescore
KAFKA_GROUP=smart-hiring-workers
QUEUE_DRIVER=auto
AUTO_MIGRATE=true
MIGRATIONS_DIR=./migrations
CORS_ORIGINS=http://localhost:5173
UPLOAD_DIR=./uploads
EOF
```

The API does **not** parse `.env` itself. Either keep the defaults (no export needed), or export the file before starting a process:

**PowerShell**

```powershell
Get-Content .env |
  Where-Object { $_ -match '^\s*[^#][^=]*=' } |
  ForEach-Object {
    $name, $value = $_ -split '=', 2
    Set-Item -Path "Env:$($name.Trim())" -Value $value.Trim()
  }
```

**bash**

```bash
set -a
source .env
set +a
```

> `AUTH=0` disables recruiter auth for local testing. If you set `AUTH=1`, every recruiter route needs `-H "X-API-Key: dev-recruiter-key"`.
>
> `MIGRATIONS_DIR=./migrations` is relative to the **API working directory** (`backend/`). If you run `go run` from the repository root, set `MIGRATIONS_DIR=./backend/migrations`.

---

## 3. Start infrastructure

The Compose file starts PostgreSQL 16, MongoDB 7.0, Redis 7.2 and Kafka 3.7 (KRaft) with named volumes and health checks.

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

Wait for all four services to become `healthy` (Kafka typically needs 30-60 s):

```bash
docker compose -f infrastructure/docker-compose.yml ps --format "table {{.Name}}\t{{.Status}}"
```

Container names are fixed:

| Service | Container | Host address |
|---|---|---|
| PostgreSQL | `smart-hiring-postgres` | `localhost:5432` |
| MongoDB | `smart-hiring-mongodb` | `localhost:27017` |
| Redis | `smart-hiring-redis` | `localhost:6379` |
| Kafka | `smart-hiring-kafka` | `localhost:9092` |

If a service is unhealthy, inspect it before continuing:

```bash
docker logs --tail 100 smart-hiring-kafka
docker inspect --format '{{json .State.Health}}' smart-hiring-kafka
```

---

## 4. Apply migrations

Migrations use golang-migrate naming under `backend/migrations/`:

```text
000001_create_jobs.up.sql
000002_create_applications.up.sql
000003_create_job_changes.up.sql
seed.sql
```

### Option A — let the API migrate (recommended)

`AUTO_MIGRATE=true` and `MIGRATIONS_DIR=./migrations` on startup. Start the API from `backend/` and it applies `000001`-`000003` in order.

### Option B — golang-migrate

Install once:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

Apply:

```bash
migrate -path backend/migrations \
  -database "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable" up
```

Roll back:

```bash
migrate -path backend/migrations \
  -database "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable" down 1
```

### Option C — psql inside the container

**PowerShell**

```powershell
Get-Content -Raw backend/migrations/000001_create_jobs.up.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
Get-Content -Raw backend/migrations/000002_create_applications.up.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
Get-Content -Raw backend/migrations/000003_create_job_changes.up.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
```

**bash**

```bash
for f in backend/migrations/*.up.sql; do
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < "$f"
done
```

### Load the dev seed

The seed is idempotent (`ON CONFLICT DO NOTHING`) and creates job `2001` plus four applications: two `SCORED`, one knocked out, one `QUEUED`.

**PowerShell**

```powershell
Get-Content -Raw backend/migrations/seed.sql |
  docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring
```

**bash**

```bash
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/seed.sql
```

Verify:

```bash
docker exec -it smart-hiring-postgres psql -U postgres -d smart_hiring -c \
  "SELECT job_id, title, status, version FROM jobs; SELECT application_id, processing_status, score, knocked_out FROM applications ORDER BY application_id;"
```

---

## 5. Run the API

Use a dedicated terminal. Run from `backend/` so `MIGRATIONS_DIR=./migrations` resolves.

**PowerShell**

```powershell
cd backend
$env:AUTO_MIGRATE = "true"
$env:QUEUE_DRIVER = "auto"
go run ./cmd/api
```

**bash**

```bash
cd backend
AUTO_MIGRATE=true QUEUE_DRIVER=auto go run ./cmd/api
```

Expected log lines: config loaded, PostgreSQL connected, Redis connected, MongoDB connected, queue driver selected, migrations applied, HTTP listening on `:8080`.

Smoke test:

```bash
curl.exe -s http://localhost:8080/api/v1/health
```

```json
{"status":"ok","dependencies":{"postgres":"ok","redis":"ok","mongo":"ok","kafka":"ok"},"version":"1.0.0"}
```

Open `http://localhost:8080/dashboard/2001` after the seed is loaded.

---

## 6. Run the worker

Use a second terminal. The worker consumes `applications` and `rescore` as group `smart-hiring-workers`.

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

Expected: subscribed to `applications` and `rescore`, and scoring logs as seed/queued applications arrive. Stop with `Ctrl+C`; the consumer commits cleanly.

If `QUEUE_DRIVER=memory`, **do not start the worker**: the API processes its own in-process queue (see [Run without Kafka](#12-run-without-kafka)).

---

## 7. Run the frontend

Use a third terminal. Requires Node 20+.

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

Open `http://localhost:5173`. The Vite dev server proxies `/api` to `http://localhost:8080`; `VITE_API_BASE_URL` can override the API origin. The SSE connection goes to `/api/v1/jobs/{job_id}/stream`.

Production build check:

```bash
npm run build
npm run preview
```

---

## 8. Verification checklist

Run these in order. On Windows use `curl.exe` (PowerShell aliases `curl` to `Invoke-WebRequest`).

### 8.1 Health

```bash
curl.exe -s http://localhost:8080/api/v1/health
```

- [ ] HTTP 200, all four dependencies `ok` (a failing optional dependency is reported but still 200).

### 8.2 Public job view

```bash
curl.exe -s http://localhost:8080/api/v1/jobs/2001/public
```

- [ ] Returns title, `required_skills`, `min_years_experience`, `min_education`; **no** `weights`.

### 8.3 Create a job

**PowerShell**

```powershell
$job = @'
{
  "job_id": 3001,
  "title": "Platform Engineer",
  "description": "Go services, Kafka pipelines and Redis ranking.",
  "location": "Cairo",
  "remote": true,
  "required_skills": [
    {"name": "go", "weight": 5, "must_have": true},
    {"name": "kafka", "weight": 3},
    {"name": "redis", "weight": 2}
  ],
  "nice_to_have_skills": ["docker", "kubernetes"],
  "min_years_experience": 3,
  "min_education": "BACHELOR",
  "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
  "top_n": 10,
  "blind_review": false
}
'@
curl.exe -s -X POST http://localhost:8080/api/v1/jobs -H "Content-Type: application/json" -d $job
```

**bash**

```bash
curl -s -X POST http://localhost:8080/api/v1/jobs -H 'Content-Type: application/json' -d '{
  "job_id": 3001,
  "title": "Platform Engineer",
  "description": "Go services, Kafka pipelines and Redis ranking.",
  "location": "Cairo",
  "remote": true,
  "required_skills": [
    {"name": "go", "weight": 5, "must_have": true},
    {"name": "kafka", "weight": 3},
    {"name": "redis", "weight": 2}
  ],
  "nice_to_have_skills": ["docker", "kubernetes"],
  "min_years_experience": 3,
  "min_education": "BACHELOR",
  "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
  "top_n": 10,
  "blind_review": false
}'
```

- [ ] HTTP 201 with `{"status":"created","job_id":3001,"version":1}`.
- [ ] Invalid weights (e.g. sum 0.9) returns `400 VALIDATION_ERROR`.

### 8.4 Submit an application (multipart)

Create a small text CV:

**PowerShell**

```powershell
@"
Sara Ali
Backend engineer with 6 years of Go, Kafka, Redis, Docker and Kubernetes.
BSc Computer Science.
"@ | Set-Content -Path sara.txt -Encoding utf8
```

**bash**

```bash
cat > sara.txt <<'EOF'
Sara Ali
Backend engineer with 6 years of Go, Kafka, Redis, Docker and Kubernetes.
BSc Computer Science.
EOF
```

Submit:

**PowerShell**

```powershell
curl.exe -s -X POST http://localhost:8080/api/v1/jobs/3001/applications `
  -F "name=Sara Ali" `
  -F "email=sara@example.com" `
  -F "skills=go" -F "skills=kafka" -F "skills=redis" `
  -F "years_experience=6" `
  -F "education=MASTER" `
  -F "cv=@sara.txt"
```

**bash**

```bash
curl -s -X POST http://localhost:8080/api/v1/jobs/3001/applications \
  -F 'name=Sara Ali' \
  -F 'email=sara@example.com' \
  -F 'skills=go' -F 'skills=kafka' -F 'skills=redis' \
  -F 'years_experience=6' \
  -F 'education=MASTER' \
  -F 'cv=@sara.txt'
```

- [ ] HTTP 202 with `application_id`, `processing_status: "QUEUED"`, `score: null`.
- [ ] Save the `application_id`; route 8 must return it immediately.

### 8.5 Wait for scoring

```bash
curl.exe -s http://localhost:8080/api/v1/applications/<application_id>
```

Poll every second for ~5 s.

- [ ] `processing_status` moves `QUEUED → SCORED` (or `FAILED` for an unreadable CV).
- [ ] `score` is between 0 and 100 and `breakdown` contains the four components plus `final_score`.

### 8.6 Leaderboard and changes

```bash
curl.exe -s "http://localhost:8080/api/v1/jobs/3001/leaderboard?limit=10"
curl.exe -s "http://localhost:8080/api/v1/jobs/3001/changes?after_seq=0"
```

- [ ] Leaderboard returns `rank`, `application_id`, `score`, `matched_skills`, `missing_skills`, `total`, `updated_at`.
- [ ] The new application appears with rank 1 if its score is highest.
- [ ] `changes` contains the scoring/decision events with increasing `seq`.

### 8.7 SSE

```bash
curl.exe -N --max-time 6 http://localhost:8080/api/v1/jobs/3001/stream
```

- [ ] First frame is `event: STATS`.
- [ ] Frames have `id:` equal to a change sequence and `event:` in the documented vocabulary.
- [ ] `: ping` keeps the connection alive; reconnect with `Last-Event-ID` replays missed events.

```bash
curl.exe -N --max-time 6 -H "Last-Event-ID: 1" "http://localhost:8080/api/v1/jobs/3001/stream?after_seq=1"
```

### 8.8 Decision

```bash
curl.exe -s -X POST http://localhost:8080/api/v1/jobs/3001/applications/<application_id>/decision \
  -H "Content-Type: application/json" \
  -d "{\"decision\":\"SHORTLISTED\",\"note\":\"Strong systems background\"}"
```

- [ ] HTTP 200 `{"status":"updated",...}`.
- [ ] `GET /jobs/3001/applications?decision=SHORTLISTED` includes it.
- [ ] SSE receives `DECISION_CHANGED`.

### 8.9 Duplicate and idempotent replay

Repeat the exact submission from 8.4:

- [ ] Different generated ID + same email → `409 DUPLICATE_APPLICATION`.
- [ ] Same `application_id` + same payload → `202` and no new leaderboard entry.

### 8.10 Dashboard, stats, analytics

- [ ] `http://localhost:8080/dashboard/3001` renders and updates live.
- [ ] `GET /jobs/3001/stats` has `applications`, `decisions`, `score_histogram`, `average_score`, `top`, `skills`.
- [ ] `GET /jobs/3001/analytics` has `funnel`, `score_histogram`, `skills`, `average_score`, `median_score`, `education_mix`.

---

## 9. Troubleshooting

### 9.1 Port already in use

| Symptom | Check | Fix |
|---|---|---|
| `bind: address already in use` on 8080 | `Get-NetTCPConnection -LocalPort 8080 -State Listen` then `Get-Process -Id <pid>` (PowerShell); `lsof -i :8080` or `ss -ltnp` (bash) | Stop the other process or run the API with `HTTP_ADDR=:8081` and update the frontend proxy. |
| `port is already allocated` for 5432/27017/6379/9092 | `docker ps` and local services | Stop the local service or change `POSTGRES_PORT` / `MONGO_PORT` / `REDIS_PORT` / `KAFKA_PORT` in `.env`, then update `DATABASE_URL`/`MONGO_URI`/`REDIS_ADDR`/`KAFKA_BROKERS`. |
| Docker Desktop says WSL integration off | Docker Desktop → Settings → Resources → WSL integration | Enable for the distro you use, restart Docker. |

### 9.2 Kafka is not healthy

```bash
docker logs --tail 200 smart-hiring-kafka
docker inspect --format '{{json .State.Health}}' smart-hiring-kafka
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-broker-api-versions.sh --bootstrap-server localhost:9092
```

Common causes:

- **Still starting.** KRaft startup can take 30-60 s; wait and re-check.
- **Advertised listener mismatch.** The compose file advertises `PLAINTEXT://localhost:9092` for host clients. If you change `KAFKA_PORT`, the advertised listener follows the env var; do not hard-code `9092` in `KAFKA_BROKERS`.
- **Old volume after an image/config change.** `docker compose ... down` (keep volumes) then `up -d`; if it still fails, `down -v` and recreate (destroys data).
- **Host clock skew.** Restart Docker Desktop; KRaft is sensitive to large clock jumps.
- **Auto-create topics disabled.** The compose stack sets `KAFKA_AUTO_CREATE_TOPICS_ENABLE=true`; if you override it, create `applications` and `rescore` manually.

List topics and consumer groups:

```bash
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --list
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server localhost:9092 --describe --group smart-hiring-workers
```

### 9.3 MongoDB authentication fails

```bash
docker exec -it smart-hiring-mongodb mongosh -u root -p rootpassword --authenticationDatabase admin --eval "db.adminCommand('ping')"
```

- The Compose root user is created in the **admin** database; the URI must include `authSource=admin`.
- If the password contains `@`, `:`, `/` or `?`, URL-encode it in `MONGO_URI` (or use the `mongodb://user:pass@host` form with encoded credentials).
- Changing `MONGO_USER`/`MONGO_PASSWORD` in `.env` does **not** change an existing volume. Either keep the old credentials or remove the volume (`down -v`) and recreate.
- The application database `smart_hiring` is created on first write; it does not need to exist at startup.

### 9.4 Redis issues

```bash
docker exec -it smart-hiring-redis redis-cli ping
docker exec -it smart-hiring-redis redis-cli INFO server
```

- Expected `PONG`. The Compose service has no password. If you point `REDIS_ADDR` at a password-protected Redis, the current client config has no password field; use a local no-auth instance or add the setting in the Redis package config.
- `cache` tests run against `localhost:6379` and call `FLUSHDB` in setup/cleanup. **Never run them against a shared Redis**; they will delete that database.
- If the leaderboard is empty after scoring, check `ZRANGE job:<job_id>:leaderboard 0 -1 WITHSCORES` and the API logs for Lua errors.
- Redis persistence is enabled with AOF (`--appendonly yes`), but ranking data is still rebuildable from PostgreSQL.

### 9.5 PowerShell blocks the issue script

```text
cannot be loaded because running scripts is disabled on this system
```

Use a process-scoped bypass (no permanent machine change):

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\scripts\create_github_issues.ps1 -Repo owner/repo -DryRun
```

Or invoke it directly:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\create_github_issues.ps1 -Repo owner/repo -DryRun
```

### 9.6 API fails at startup

| Error | Likely cause | Fix |
|---|---|---|
| `connection refused` on PostgreSQL | Stack not up / wrong port | `docker compose ps`, check `DATABASE_URL`. |
| `no such file or directory: migrations` | Wrong working directory | `cd backend` or set `MIGRATIONS_DIR=./backend/migrations`. |
| `weights must sum to 1.0` on a request | Request validation, not startup | Send weights that sum to `1.0 ± 0.01`. |
| `queue: kafka unavailable` | Broker not ready | Wait for health, or set `QUEUE_DRIVER=memory` for a quick demo. |
| CORS error in the browser | Origin not allowed | Add the dev origin to `CORS_ORIGINS`, e.g. `http://localhost:5173,http://127.0.0.1:5173`. |

### 9.7 Uploads fail

| Status | Cause | Fix |
|---|---|---|
| `413 PAYLOAD_TOO_LARGE` | CV > 10 MB | Compress or submit text/JSON. |
| `415 UNSUPPORTED_MEDIA_TYPE` | Not `.pdf`, `.docx` or `.txt` | Convert the file; check the multipart field is named `cv`. |
| `400 VALIDATION_ERROR` | Missing `cv_text` on JSON submission | Add `cv_text`, or use multipart. |
| Accepted but `FAILED` | Text extraction produced nothing | Use a text-based PDF/DOCX/TXT (scanned images are not OCR'd). |

### 9.8 `go` dependency issues

```bash
cd backend
go mod tidy
go mod download
go build ./...
```

The `cache/` package is a **separate Go module** (`github.com/AbdelrahmanKhatab9/IOT_project/cache`). If the API imports it, add a `replace` directive in `backend/go.mod` or a workspace file; do not copy the Lua scripts.

---

## 10. Reset data

### Full reset (recommended for demos)

```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env down -v
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d
```

Then re-apply migrations and seed (section 4). This deletes PostgreSQL, MongoDB, Redis and Kafka volumes.

### Keep containers, reset only application data

**PostgreSQL**

```bash
docker exec -it smart-hiring-postgres psql -U postgres -d smart_hiring -c \
  "TRUNCATE TABLE job_changes, applications, jobs RESTART IDENTITY CASCADE;"
```

Then re-seed.

**Redis**

```bash
docker exec -it smart-hiring-redis redis-cli FLUSHDB
```

**MongoDB**

```bash
docker exec -it smart-hiring-mongodb mongosh -u root -p rootpassword --authenticationDatabase admin smart_hiring \
  --eval "db.cvs.deleteMany({})"
```

**Kafka** — remove and recreate the topics if you need a clean log:

```bash
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --delete --topic applications
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --delete --topic rescore
```

**Local uploads**

```powershell
Remove-Item -Recurse -Force backend/uploads -ErrorAction SilentlyContinue
```

```bash
rm -rf backend/uploads
```

---

## 11. Run without Docker

Use this when Docker is unavailable or you want native services. Versions must match the Compose stack closely.

1. **Install and start** PostgreSQL 16, MongoDB 7, Redis 7.2 (and optionally Kafka 3.7).
2. **Create the database and user** (adjust to your local superuser):

   ```bash
   psql -U postgres -c "CREATE DATABASE smart_hiring;"
   ```

   If you use a password, put it in `DATABASE_URL`.

3. **MongoDB**: enable auth or run a local no-auth instance. For the default URI, create the root user in `admin`:

   ```javascript
   // mongosh
   use admin
   db.createUser({ user: "root", pwd: "rootpassword", roles: ["root"] })
   ```

4. **Redis**: `redis-server` on `localhost:6379` (no password for the current client config).
5. **Kafka**: run a local KRaft broker on `localhost:9092`, or skip it and use `QUEUE_DRIVER=memory`.
6. Export the variables (section 2.2) and run:

   ```bash
   cd backend
   AUTO_MIGRATE=true go run ./cmd/api
   ```

   ```bash
   cd backend
   go run ./cmd/worker      # only when using Kafka
   ```

   ```bash
   cd frontend && npm install && npm run dev
   ```

7. Run the verification checklist (section 8).

---

## 12. Run without Kafka

Kafka is optional for local development and demos. The contract defines `QUEUE_DRIVER=auto` (Kafka when brokers are configured, otherwise in-memory) and an explicit `memory` mode.

### Memory mode

**PowerShell**

```powershell
cd backend
$env:QUEUE_DRIVER = "memory"
$env:KAFKA_BROKERS = ""
go run ./cmd/api
```

**bash**

```bash
cd backend
QUEUE_DRIVER=memory KAFKA_BROKERS= go run ./cmd/api
```

**Do not start `cmd/worker` in memory mode.** The in-memory queue belongs to the API process; a separate worker cannot see it. The API runs an in-process consumer that executes the same scoring path, writes PostgreSQL and calls `apply_score.lua`.

| Works in memory mode | Does not work / differs |
|---|---|
| Job creation, submission, dedup, CV storage | No durable event log; a crash loses queued (not yet scored) events |
| Scoring, ranking, SSE, leaderboard, decisions | No consumer-group lag demo and no independent worker scaling |
| Seed data and full demo flow | Kafka topic/consumer commands in the demo must be skipped |

To recover events after a crash, re-queue applications with `POST /jobs/{job_id}/applications/{application_id}/score` or run a job-level rescore.

You can also run **Kafka in Docker and everything else locally**: start only Kafka with

```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d kafka
```

and keep `QUEUE_DRIVER=auto` with `KAFKA_BROKERS=localhost:9092`.

---

## Next steps

- [`architecture.md`](architecture.md) — how the pieces interact.
- [`testing.md`](testing.md) — test commands and edge cases.
- [`demo-script.md`](demo-script.md) — 10-minute runbook.
- [`issue-backlog.md`](issue-backlog.md) — what to build next.
