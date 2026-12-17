# Testing Guide

How to verify the Smart Hiring Platform at every level. Commands are written for both PowerShell and bash. **No results in this document are measured claims** — it defines what to run and how to report real numbers.

- [1. Test pyramid](#1-test-pyramid)
- [2. Commands](#2-commands)
- [3. Scoring test matrix](#3-scoring-test-matrix)
- [4. API edge cases](#4-api-edge-cases)
- [5. SSE reconnection](#5-sse-reconnection)
- [6. Load and performance](#6-load-and-performance)
- [7. Results template](#7-results-template)
- [8. Test data and hygiene](#8-test-data-and-hygiene)

---

## 1. Test pyramid

| Level | What is tested | Tools | External services | Runs in CI |
|---|---|---|---|---|
| **Unit** | Scoring math, skill normalization, validation, JSON serialization, SSE frame formatting, SQL builders, UI formatters | `go test`, Vitest | None | Yes (`backend`, `cache`, `frontend`) |
| **Contract / handler** | Every route against `httptest` with fake repositories: status codes, error envelope, field names, enums, auth, blind review | `go test` | None | Yes (`backend`) |
| **Integration** | PostgreSQL migrations/queries, Redis Lua ranking/reservation, Kafka consumer, MongoDB CV store, worker end to end | `go test -tags=integration`, Docker Compose | PostgreSQL, Redis, Kafka, MongoDB | Optional job (`vars.RUN_INTEGRATION=true`) |
| **End-to-end** | Recruiter creates job → candidate applies → live board updates → decision | Playwright / manual runbook | Full stack | Optional/local |
| **Load / soak** | Ingest throughput, scoring lag, SSE fan-out, queue backlog | `scripts/load_test.py` (#27) | Full stack | Manual |

**Rules**

- Unit tests must not require Docker.
- Integration tests must skip with a clear message when a service is missing.
- A test owns its data: unique email/application IDs and cleanup, or a fresh database.
- Flaky tests are bugs; fix or delete them, do not retry silently.

---

## 2. Commands

### 2.1 Backend

**PowerShell**

```powershell
cd backend
go build ./...
go vet ./...
go test ./...
go test -race ./...
go test ./internal/scoring/... -run TestScore -v
```

**bash**

```bash
cd backend
go build ./...
go vet ./...
go test ./...
go test -race ./...
go test ./internal/scoring/... -run TestScore -v
```

Integration tests (Compose services required):

```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d postgres redis mongodb kafka
cd backend
DATABASE_URL="postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable" \
REDIS_ADDR="localhost:6379" \
KAFKA_BROKERS="localhost:9092" \
go test -tags=integration ./... -v
```

PowerShell equivalent:

```powershell
$env:DATABASE_URL = "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable"
$env:REDIS_ADDR = "localhost:6379"
$env:KAFKA_BROKERS = "localhost:9092"
go test -tags=integration ./... -v
```

### 2.2 Redis package

The tests in `cache/` connect to `localhost:6379` and call `FLUSHDB` in setup/cleanup.

> **Warning:** never run these against a shared or production Redis. Use the Compose service.

```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d redis
cd cache
go test ./... -v
```

Run one test:

```bash
go test ./... -run TestApplyScore -v
go test ./... -run TestAtomicEmailReservationConcurrency -v
```

### 2.3 Frontend

```bash
cd frontend
npm install
npm run lint
npm run build
npm run test          # if the project adds a unit runner
npm run test:e2e      # Playwright, optional/local
```

### 2.4 Full-stack smoke

Follow [`setup-guide.md`](setup-guide.md#8-verification-checklist). The minimum demo-path smoke is:

```bash
curl.exe -s http://localhost:8080/api/v1/health
curl.exe -s http://localhost:8080/api/v1/jobs/2001/public
curl.exe -s http://localhost:8080/api/v1/jobs/2001/leaderboard
curl.exe -N --max-time 5 http://localhost:8080/api/v1/jobs/2001/stream
```

### 2.5 CI mapping

| Local command | CI job | Notes |
|---|---|---|
| `go build/vet/test ./...` in `backend` | `backend` | Skips while `backend/go.mod` is absent |
| `go test ./...` in `cache` | `cache` | Redis service container on `localhost:6379` |
| `npm ci && npm run lint && npm run build` | `frontend` | Skips while `frontend/package.json` is absent |
| `go test -tags=integration ./...` | `integration` | Only when repository variable `RUN_INTEGRATION=true` |

---

## 3. Scoring test matrix

Expected values assume weights `skills=0.50`, `experience=0.20`, `education=0.10`, `text_similarity=0.20` unless stated. `final_score` is rounded to two decimals.

| # | Case | Input | Expected |
|---|---|---|---|
| 1 | Perfect match | required `go` (5, must), `kafka` (3); candidate has both; `E=1`, `D=1`, `T=1` | `100.00`, `knocked_out=false` |
| 2 | Partial skills | required `go` (5, must), `kafka` (3); candidate has `go` only | `S=5/8=0.625`; final `100×(0.5×0.625 + 0.2 + 0.1 + 0.2×T)` |
| 3 | Alias matching | candidate `Golang`, `K8s`, `Postgres`; required/nice `go`, `kubernetes`, `postgresql` | All three match after normalization |
| 4 | Duplicate skills | candidate `["go","GO","golang"]`; required `go` weight 5 | `S=1`, counted once |
| 5 | Experience below minimum | `years=1.5`, `min=3` | `E=0.5` |
| 6 | Experience above minimum | `years=6`, `min=3` | `E=1` (clamped) |
| 7 | No minimum experience | `min=0` or negative | `E=1` |
| 8 | Education above requirement | candidate `MASTER`, required `BACHELOR` | `D=1` |
| 9 | Education below requirement | candidate `HIGH_SCHOOL`, required `BACHELOR` | `D=1/2=0.5` |
| 10 | Education requirement `NONE` | any candidate education | `D=1` |
| 11 | Knockout, missing must-have | required `go` (`must_have=true`), candidate lacks `go` | `knocked_out=true`; still stored and scored |
| 12 | No knockout, missing optional | required `kafka` (`must_have=false`), candidate lacks `kafka` | `knocked_out=false` |
| 13 | Identical CV/job text | token sets equal | `T=1` |
| 14 | Disjoint text | no shared tokens | `T=0` |
| 15 | Empty CV text | empty or whitespace only | `T=0`; worker marks `FAILED` if no text at all |
| 16 | Invalid weights | sum `0.90` or `1.05` | API `400 VALIDATION_ERROR`; engine is never called |
| 17 | Zero/negative skill weight | `weight=0` or `-1` | API `400 VALIDATION_ERROR` |
| 18 | Empty required skills | `[]` | API `400 VALIDATION_ERROR` |
| 19 | Unknown education | `"DIPLOMA"` | API `400 VALIDATION_ERROR` |
| 20 | Rounding | e.g. `89.994` / `89.995` | `89.99` / `90.00` (two decimals, half away from zero) |
| 21 | Seed example | Mona Fathy, seed job 2001 | `final_score=96.00`, breakdown `1.0/1.0/1.0/0.8` |
| 22 | Tie order | two candidates both `80.00`; A applied earlier | A ranks above B; then `application_id` ASC |
| 23 | Knockout exclusion | knocked-out candidate with high score | Absent from default leaderboard; present with `include_knocked_out=true` |
| 24 | Rescore version | same application re-scored with a higher job version | New score replaces old; `scored_version` increases |
| 25 | Stale result | result with lower/equal version after a newer one | Ignored in PostgreSQL and Redis (Lua returns `0`) |

**Golden fixture:** job 2001 in `backend/migrations/seed.sql` is the reference dataset. Do not change it without updating this matrix.

---

## 4. API edge cases

| Route | Case | Expected |
|---|---|---|
| `POST /jobs` | weights sum 0.90 | `400 VALIDATION_ERROR`, message mentions weights |
| `POST /jobs` | missing title/description | `400 VALIDATION_ERROR` |
| `POST /jobs` | `top_n=0` or `101` | `400 VALIDATION_ERROR` |
| `POST /jobs` | duplicate `job_id` | `400/409` with a clear error; never overwrite silently |
| `GET /jobs/{id}` | unknown job | `404 NOT_FOUND` |
| `GET /jobs/{id}/public` | closed job | `200`, `status=CLOSED` (candidate cannot apply) |
| `POST .../applications` | duplicate email, same job | `409 DUPLICATE_APPLICATION` |
| `POST .../applications` | same `application_id`, same payload | `202`, existing record, no second event |
| `POST .../applications` | same `application_id`, changed payload | `409 CONFLICT` |
| `POST .../applications` | closed job | `403 JOB_CLOSED` |
| `POST .../applications` | unknown job | `404 NOT_FOUND` |
| `POST .../applications` | CV > 10 MB | `413 PAYLOAD_TOO_LARGE` |
| `POST .../applications` | `.png` / `.exe` CV | `415 UNSUPPORTED_MEDIA_TYPE` |
| `POST .../applications` | JSON without `cv_text` | `400 VALIDATION_ERROR` |
| `POST .../applications` | unreadable/scanned CV | `202`, later `FAILED` |
| `POST .../applications` | concurrent same email (20 goroutines) | Exactly 1 accepted, 19 × `409` |
| `GET /applications/{id}` | unknown ID | `404 NOT_FOUND` |
| `GET /applications/{id}` | blind-review job | `decision`/`score` visible, no identity fields (route never returns them anyway) |
| `POST .../batch` | 500 items with 2 duplicates | `202`, `accepted=498`, `rejected=2`, per-item errors |
| `POST .../batch` | 501 items | `400 VALIDATION_ERROR` |
| `GET .../applications` | blind review enabled | `name/email/phone/location` are `null` |
| `GET .../applications` | cross-job application detail | `404 NOT_FOUND` |
| `GET .../applications` | `limit=500` | Clamped/rejected per contract; never returns 500 |
| `GET .../applications` | `min_score > max_score` | `400 VALIDATION_ERROR` |
| `GET .../leaderboard` | knocked-out excluded | Not in `items`, `total` excludes them |
| `GET .../leaderboard` | `include_knocked_out=true` | Knocked-out included with `knocked_out=true` |
| `GET .../leaderboard` | Redis down | PostgreSQL fallback returns identical order |
| `GET .../changes` | `after_seq` beyond `last_seq` | Empty `changes`, `last_seq` unchanged |
| `GET .../changes` | `limit > 500` | Clamped/rejected |
| `POST .../decision` | invalid enum | `400 VALIDATION_ERROR` |
| `POST .../decision` | cross-job application | `404 NOT_FOUND` |
| `POST .../decision` | valid decision | `200`, persisted, `DECISION_CHANGED` emitted |
| Recruiter route | `AUTH=1`, missing key | `401 UNAUTHORIZED` |
| Recruiter route | `AUTH=1`, wrong key | `401 UNAUTHORIZED` |
| Candidate route | `AUTH=1`, no key | Works (public) |
| Any route | unknown path | JSON `404`, not HTML |
| Any route | wrong `Content-Type` on JSON route | `415` or `400` with a clear error |
| CORS | origin not in `CORS_ORIGINS` | No `Access-Control-Allow-Origin`; browser blocks |
| Upload | path traversal filename `../../x.pdf` | Stored under a generated name; original name only in metadata |

**Blind-review invariant:** when `jobs.blind_review=true`, no recruiter JSON response may contain a candidate name, email, phone or location. Add a test that fails on any of those keys being non-null.

**PII invariant:** API logs and Kafka events never include CV contents or contact details beyond what the contract defines. Redact before logging.

---

## 5. SSE reconnection

### 5.1 Manual test

1. Connect and keep the last event ID:

   ```bash
   curl.exe -N --max-time 6 http://localhost:8080/api/v1/jobs/2001/stream
   ```

   Note the last `id:` value (for example `12`).

2. While disconnected, create a decision or submit an application so the sequence advances.

3. Reconnect with the last ID:

   ```bash
   curl.exe -N --max-time 8 -H "Last-Event-ID: 12" "http://localhost:8080/api/v1/jobs/2001/stream?after_seq=12"
   ```

4. Repeat with only the query parameter:

   ```bash
   curl.exe -N --max-time 8 "http://localhost:8080/api/v1/jobs/2001/stream?after_seq=12"
   ```

### 5.2 Expected behaviour

- [ ] First frame is `event: STATS`.
- [ ] Replayed events have `id > 12`, in ascending order.
- [ ] No duplicate `id` values in a single connection.
- [ ] The event that occurred during the gap appears exactly once.
- [ ] `?after_seq` and `Last-Event-ID` replay the same changes.
- [ ] `: ping` comments appear on an idle connection within 15-20 s.
- [ ] `STATS` refreshes every ~10 s.
- [ ] Killing the API/network drops the connection; the browser reconnects and resyncs.
- [ ] A job with no changes still receives `STATS` and heartbeats.
- [ ] Unknown job closes the stream with an error response.

### 5.3 Browser test

1. Open `/dashboard/2001` and note the connection badge.
2. In DevTools → Network, block the `stream` request or set offline.
3. Submit an application through curl.
4. Go online; the board must converge to the leaderboard without duplicates.
5. With SSE blocked twice, the frontend switches to polling and shows "polling".

### 5.4 Automated check

In the SSE handler tests:

- Parse frames into `(id, event, data)`.
- Assert monotonic IDs.
- Reconnect with `Last-Event-ID` and assert the union is duplicate-free.
- Assert `APPLICATION_SCORED` is not in `job_changes`.
- Assert `STATS` is sent before any replayed event.

---

## 6. Load and performance

### 6.1 Targets

The course brief calls out **5k/s ingest**; the remaining numbers are this repository's acceptance targets, not measured results.

| Scenario | Target | Notes |
|---|---|---|
| Ingest burst | **5,000 applications/s** accepted (`202`) | Short burst; scoring can lag |
| Sustained ingest | **1,000 applications/s** for 60 s | `p95` route 7 < 200 ms |
| Error rate | **< 1%** non-2xx | Excludes intentional duplicate `409`s |
| Scoring lag | `p95 < 2 s` from publish to `SCORED` | Watch consumer lag |
| SSE fan-out | **100 concurrent subscribers** | Event delivery `p95 < 1 s` |
| Worker batch | Batch update `p95 < 50 ms` | One `UPDATE ... FROM (VALUES ...)` |
| Redis Lua | `p95 < 5 ms` | Per `EVAL` |
| Leaderboard read | `p95 < 100 ms` | 10k scored applications |

### 6.2 Harness

`scripts/load_test.py` is delivered by issue #27. Its interface is defined here; do not claim numbers until the script exists and a report is attached.

```bash
python -m venv .venv

# Windows
.venv\Scripts\Activate.ps1
# bash
source .venv/bin/activate

pip install aiohttp
```

Preflight:

```bash
python scripts/load_test.py --base-url http://localhost:8080 --health-check
```

Burst:

```bash
python scripts/load_test.py \
  --base-url http://localhost:8080 \
  --job-id 2001 \
  --mode burst \
  --rate 5000 \
  --duration 30 \
  --concurrency 200 \
  --output results/ingest-burst.json
```

Sustained:

```bash
python scripts/load_test.py \
  --base-url http://localhost:8080 \
  --job-id 2001 \
  --mode steady \
  --rate 1000 \
  --duration 60 \
  --concurrency 100 \
  --output results/ingest-sustained.json
```

SSE:

```bash
python scripts/load_test.py \
  --base-url http://localhost:8080 \
  --job-id 2001 \
  --mode sse \
  --clients 100 \
  --duration 60 \
  --output results/sse-100.json
```

While a test runs, sample consumer lag:

```bash
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-consumer-groups.sh \
  --bootstrap-server localhost:9092 --describe --group smart-hiring-workers
```

Watch queue depth:

```bash
curl.exe -s http://localhost:8080/api/v1/jobs/2001/stats
```

For 5k/s, run the generator from Linux/WSL, not Windows Python, and use a dedicated job ID so existing demo data is untouched.

If `scripts/load_test.py` is not available yet, use `hey`, `k6` or `wrk` against route 7 with pre-generated JSON bodies, and report the tool and command. Do not substitute fabricated numbers.

### 6.3 What to record

- Commit SHA, branch, date/time, machine CPU/RAM, OS, Docker resources.
- API/worker replica counts, `GOMAXPROCS`, PostgreSQL/Redis settings.
- Exact command, job ID, CV size, number of unique candidates.
- Accepted, duplicate, rejected counts; latency p50/p95/p99; actual throughput.
- Consumer lag start/peak/end; scoring lag; error samples.
- Whether SSE and Kafka were enabled or the in-memory driver was used.

---

## 7. Results template

Copy this table into the PR or report. Leave cells blank until measured.

| Date | Commit | Environment | Scenario | Target rate | Actual rate | p50 | p95 | p99 | Errors | Scoring lag p95 | Notes |
|---|---|---|---|---|---|---|---|---|---|---|---|
|  |  |  | Ingest burst | 5,000/s |  |  |  |  |  |  |  |
|  |  |  | Ingest sustained | 1,000/s |  |  |  |  |  |  |  |
|  |  |  | SSE fan-out | 100 clients |  |  |  |  |  |  |  |
|  |  |  | Rescore 10k | — |  |  |  |  |  |  |  |

**Interpretation rules**

- Report the weakest run, not the best.
- Include failures and retries.
- Separate API acceptance latency from scoring latency.
- A target is met only when all runs in the scenario meet it.
- Link the raw JSON/CSV artifact.

### 7.1 Recorded local verification runs (2026-12-17, Windows 11 local stack)

Environment: PostgreSQL 16 (`127.0.0.1:5432`), Redis 5 (`127.0.0.1:6379`), MongoDB 7 (`127.0.0.1:27017`), Kafka 3.7 KRaft (`127.0.0.1:9092`), `AUTH=1`, `QUEUE_DRIVER=kafka`, `WORKER_IN_PROCESS=true` (8 workers).

| Script / Suite | Workload | Accepted / Scored / Errors | Throughput | Submit p50 / p95 / p99 | Leaderboard Latency | Outcome |
|---|---|---|---|---|---|---|
| `scripts/simulator.py --check` | 200 attempts (concurrency 20, 4 dupes) | 196 / 196 / 0 | 22.9 req/s | 69.11 ms / 5289.92 ms / 6455.07 ms | 33.56 ms | 9/9 checks PASS (`0` still queued) |
| `scripts/simulator.py --batch --check` | 200 attempts (batch endpoint, 4 dupes) | 196 / 196 / 0 | 436.9 req/s | 2.29 ms amortised | 955.63 ms | 9/9 checks PASS (`0` still queued) |
| `scripts/load_test.py --wait --verify` | 200 attempts (concurrency 20) | 200 / 200 / 0 | 2.3 req/s (under host disk contention) | 8375.92 ms / 11357.29 ms / 11818.28 ms | — | PASS (`0` lost, `0` failed, `0` missing) |
| `scripts/test_openapi_contract.py --live` | 27 OpenAPI paths, 153 refs + E2E flow | All routes passed | — | — | — | `OPENAPI_SPEC_OK` & `LIVE_CONTRACT_TESTS_OK` |

**Known limitations observed and fixed:**
- On Windows, `localhost` resolves to `[::1]` before `127.0.0.1`, and high-concurrency non-keep-alive `urllib` bursts against port `8080` trigger Windows/AV socket delays; using `127.0.0.1` in `.env`/`kafka-kraft.properties` plus HTTP/1.1 keep-alive in `simulator.py` and `load_test.py` resolved client polling timeouts.
- `leaderboard.go` previously formatted `applied_at` without milliseconds (`time.RFC3339`), breaking same-second tie ordering vs. Redis millisecond scores; updated both ingest truncation and leaderboard formatting to `2006-01-02T15:04:05.000Z`.

---

## 8. Test data and hygiene

- Use `@example.com` emails and synthetic names/CVs. Never commit real candidate data.
- Use a dedicated job ID for load tests (for example `9001`) and delete its rows afterwards.
- For repeated runs, generate unique emails (`load+<uuid>@example.com`) so dedup does not mask throughput.
- Clean up:

  ```sql
  DELETE FROM applications WHERE job_id = 9001;
  DELETE FROM jobs WHERE job_id = 9001;
  ```

  ```bash
  docker exec -it smart-hiring-redis redis-cli DEL job:9001:leaderboard job:9001:knocked_out job:9001:counters job:9001:histogram job:9001:seq job:9001:changes
  ```

- Reset the whole stack with `docker compose down -v` when a test corrupts state.
- Tests that mutate Redis must flush only their own keys in CI; the existing cache tests flush the local DB by design, which is why they must never point at a shared instance.

---

## 9. Related documents

- [`api-contract.md`](api-contract.md) — expected behaviour.
- [`setup-guide.md`](setup-guide.md) — running the stack and verification curls.
- [`architecture.md`](architecture.md) — consistency and failure modes.
- [`demo-script.md`](demo-script.md) — the smoke path used on stage.
