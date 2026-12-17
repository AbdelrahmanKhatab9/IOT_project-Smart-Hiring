# Issue Backlog — 29 GitHub Issues

Ready-to-create backlog for the Smart Hiring Platform. Every issue is scoped to this repository and the frozen contract in [`api-contract.md`](api-contract.md). Milestones are exactly:

| Milestone | Issues |
|---|---|
| `M0 Foundation` | #1-#5 |
| `M1 Intake Pipeline` | #6-#10, #20-#22 |
| `M2 Scoring & Live Ranking` | #11-#19 |
| `M3 Recruiter Experience` | #23-#25 |
| `M4 Hardening & Delivery` | #26-#29 |

## Summary

| # | Title | Assignee | Milestone | Labels | Branch |
|---|---|---|---|---|---|
| 1 | Bootstrap the Go API service | `@member1-backend` | M0 Foundation | `type/feature`, `area/backend`, `priority/p0` | `feat/1-api-bootstrap` |
| 2 | PostgreSQL pool and migration runner | `@member1-backend` | M0 Foundation | `type/feature`, `area/backend`, `area/database`, `priority/p0` | `feat/2-postgres-migrations` |
| 3 | Harden Docker Compose infrastructure | `@member5-redis` | M0 Foundation | `type/chore`, `area/infra`, `priority/p0` | `chore/3-compose-hardening` |
| 4 | Finalise PostgreSQL schema, constraints and indexes | `@member3-database` | M0 Foundation | `type/chore`, `area/database`, `priority/p0` | `feat/4-schema-finalization` |
| 5 | Deterministic seed dataset and SQL smoke checks | `@member3-database` | M0 Foundation | `type/chore`, `area/database`, `priority/p1` | `chore/5-seed-data` |
| 6 | Jobs create/read API | `@member1-backend` | M1 Intake Pipeline | `type/feature`, `area/backend`, `priority/p0` | `feat/6-jobs-api` |
| 7 | Application submission: multipart + idempotency | `@member1-backend` | M1 Intake Pipeline | `type/feature`, `area/backend`, `area/cache`, `priority/p0` | `feat/7-submit-application` |
| 8 | Candidate status, batch intake and recruiter application reads | `@member1-backend` | M1 Intake Pipeline | `type/feature`, `area/backend`, `priority/p0` | `feat/8-application-reads` |
| 9 | Kafka producer, event contracts and memory fallback | `@member4-kafka` | M1 Intake Pipeline | `type/feature`, `area/kafka`, `priority/p0` | `feat/9-event-producer` |
| 10 | Worker skeleton and Kafka consumer | `@member4-kafka` | M1 Intake Pipeline | `type/feature`, `area/kafka`, `area/backend`, `priority/p0` | `feat/10-scoring-worker` |
| 11 | Pure scoring engine with unit tests | `@member4-kafka` | M2 Scoring & Live Ranking | `type/feature`, `area/scoring`, `priority/p0` | `feat/11-scoring-engine` |
| 12 | Knockout and versioned score persistence | `@member4-kafka` | M2 Scoring & Live Ranking | `type/feature`, `area/scoring`, `area/database`, `priority/p0` | `feat/12-knockout-versioning` |
| 13 | Atomic Redis ranking integration | `@member5-redis` | M2 Scoring & Live Ranking | `type/feature`, `area/cache`, `priority/p0` | `feat/13-redis-ranking` |
| 14 | Redis caches and email reservation integration | `@member5-redis` | M2 Scoring & Live Ranking | `type/feature`, `area/cache`, `priority/p1` | `feat/14-redis-dedup-cache` |
| 15 | Leaderboard API with PostgreSQL fallback | `@member3-database` | M2 Scoring & Live Ranking | `type/feature`, `area/backend`, `area/database`, `priority/p0` | `feat/15-leaderboard-fallback` |
| 16 | Change feed, SSE stream and dashboard page | `@member1-backend` | M2 Scoring & Live Ranking | `type/feature`, `area/backend`, `area/realtime`, `priority/p0` | `feat/16-sse-dashboard` |
| 17 | Rescore workflows (job and single application) | `@member5-redis` | M2 Scoring & Live Ranking | `type/feature`, `area/cache`, `area/kafka`, `priority/p1` | `feat/17-rescore` |
| 18 | Global stats, job stats and analytics | `@member3-database` | M2 Scoring & Live Ranking | `type/feature`, `area/database`, `area/backend`, `priority/p1` | `feat/18-stats-analytics` |
| 19 | Decision endpoint and `DECISION_CHANGED` | `@member4-kafka` | M2 Scoring & Live Ranking | `type/feature`, `area/backend`, `priority/p0` | `feat/19-decisions` |
| 20 | React scaffold and typed API client | `@member2-frontend` | M1 Intake Pipeline | `type/feature`, `area/frontend`, `priority/p0` | `feat/20-frontend-scaffold` |
| 21 | Recruiter job list and create form | `@member2-frontend` | M1 Intake Pipeline | `type/feature`, `area/frontend`, `priority/p1` | `feat/21-job-console` |
| 22 | Candidate apply form with CV upload | `@member2-frontend` | M1 Intake Pipeline | `type/feature`, `area/frontend`, `priority/p0` | `feat/22-apply-form` |
| 23 | Live leaderboard dashboard with SSE | `@member2-frontend` | M3 Recruiter Experience | `type/feature`, `area/frontend`, `area/realtime`, `priority/p0` | `feat/23-live-dashboard` |
| 24 | Application detail, blind review and decisions UI | `@member2-frontend` | M3 Recruiter Experience | `type/feature`, `area/frontend`, `priority/p0` | `feat/24-application-detail` |
| 25 | Analytics and stats UI | `@member2-frontend` | M3 Recruiter Experience | `type/feature`, `area/frontend`, `priority/p2` | `feat/25-analytics-ui` |
| 26 | Automated test suite and CI | `@member6-qa` | M4 Hardening & Delivery | `type/test`, `area/ci`, `priority/p0` | `test/26-test-suite` |
| 27 | Load-test harness and performance report | `@member6-qa` | M4 Hardening & Delivery | `type/test`, `area/infra`, `priority/p1` | `test/27-load-test` |
| 28 | Documentation pack and demo runbook | `@member6-qa` | M4 Hardening & Delivery | `type/docs`, `area/frontend`, `area/backend`, `priority/p1` | `docs/28-docs-pack` |
| 29 | Release hardening, security review and v1.0 | `@member6-qa` | M4 Hardening & Delivery | `type/chore`, `area/infra`, `area/docs`, `priority/p0` | `chore/29-release-hardening` |

> **Assignee placeholders:** `@member1-backend` … `@member6-qa` are placeholders. Replace them with real GitHub usernames before creating issues; the automation script skips assignees that don't exist.
>
> **Label palette:** `type/feature`, `type/chore`, `type/test`, `type/docs`, `type/bug`, `area/backend`, `area/frontend`, `area/database`, `area/kafka`, `area/scoring`, `area/cache`, `area/infra`, `area/realtime`, `area/ci`, `priority/p0`, `priority/p1`, `priority/p2`.

---

### Issue #1 — Bootstrap the Go API service

**Labels:** `type/feature`, `area/backend`, `priority/p0`  
**Assignee:** `@member1-backend`  
**Milestone:** `M0 Foundation`  
**Branch:** `feat/1-api-bootstrap`

**Description**

Create the `backend` Go module and a production-shaped API entrypoint. This is the shell every other backend issue builds on: configuration from environment, router, middleware, health endpoint, graceful shutdown and logging. Do not implement job or application business logic here.

**Tasks**

- [ ] Create `backend/go.mod` (`go 1.22`) and `backend/cmd/api/main.go`.
- [ ] Add `internal/config` loading `HTTP_ADDR`, `AUTH`, `API_KEY`, `DATABASE_URL`, `REDIS_ADDR`, `MONGO_URI`, `MONGO_DB`, `KAFKA_BROKERS`, `KAFKA_TOPIC_APPLICATIONS`, `KAFKA_TOPIC_RESCORE`, `KAFKA_GROUP`, `QUEUE_DRIVER`, `AUTO_MIGRATE`, `MIGRATIONS_DIR`, `CORS_ORIGINS`, `UPLOAD_DIR` with the documented defaults.
- [ ] Add `internal/api` router with `/api/v1` and `/dashboard` groups.
- [ ] Middleware: request ID, structured logging, panic recovery, CORS from `CORS_ORIGINS`, JSON error envelope, body-size limit.
- [ ] Implement `GET /health` with per-dependency status; return `200` even when an optional dependency is down.
- [ ] Add graceful shutdown on `SIGINT`/`SIGTERM` with a drain timeout.
- [ ] Add `GET /stats` shell or a stub wired to a storage interface (no fake numbers).
- [ ] Document local run and env defaults in `README.md`/`docs/setup-guide.md`.

**Acceptance criteria**

- [ ] `cd backend && go build ./...` succeeds with no missing modules.
- [ ] `GET /api/v1/health` returns `{"status":"ok","dependencies":{...},"version":"1.0.0"}` when all services are up.
- [ ] Unknown routes return a JSON `404` envelope, not an HTML page.
- [ ] A panic in a handler returns `500 INTERNAL` and does not kill the process.
- [ ] `AUTH=1` without `X-API-Key` returns `401 UNAUTHORIZED` on a recruiter route; public routes stay open.
- [ ] A poisoned `HTTP_ADDR` fails fast with a clear message.
- [ ] `go vet ./...` passes.

**Dependencies**

None. Blocks #2, #6, #9, #20. If importing `cache/`, add a `replace` directive because it is a separate module.

---

### Issue #2 — PostgreSQL pool and migration runner

**Labels:** `type/feature`, `area/backend`, `area/database`, `priority/p0`  
**Assignee:** `@member1-backend`  
**Milestone:** `M0 Foundation`  
**Branch:** `feat/2-postgres-migrations`

**Description**

Wire PostgreSQL into the API with a bounded connection pool, health check, repositories for jobs/applications/`job_changes`, and a migration runner controlled by `AUTO_MIGRATE` and `MIGRATIONS_DIR`.

**Tasks**

- [ ] Add a `pgx` pool configured from `DATABASE_URL` with max/min connections, lifetime and connect timeout.
- [ ] Ping on startup; fail fast with a clear error when the database is unreachable.
- [ ] Implement a migration runner that applies `backend/migrations/*.up.sql` in lexical order and records applied versions (golang-migrate compatible or a small `schema_migrations` table).
- [ ] Honour `AUTO_MIGRATE=false` (skip) and `MIGRATIONS_DIR` (path override).
- [ ] Add repositories for jobs, applications and `job_changes` with context-aware methods.
- [ ] Implement batched score updates (`UPDATE ... FROM (VALUES ...)`) and never overwrite a newer `scored_version`.
- [ ] Report PostgreSQL status in `/health`.
- [ ] Add unit tests for query builders and an integration test gated on `DATABASE_URL`.

**Acceptance criteria**

- [ ] Fresh database + `AUTO_MIGRATE=true` creates `jobs`, `applications`, `job_changes` and their indexes.
- [ ] Restarting the API is a no-op (migrations are idempotent).
- [ ] `AUTO_MIGRATE=false` starts against an already-migrated schema without applying anything.
- [ ] A killed connection does not leak; pool stats are logged on shutdown.
- [ ] Duplicate `(job_id, email)` and stale `scored_version` are rejected at the repository level.
- [ ] Repository tests skip cleanly when `DATABASE_URL` is unset.

**Dependencies**

#1, #3, #4.

---

### Issue #3 — Harden Docker Compose infrastructure

**Labels:** `type/chore`, `area/infra`, `priority/p0`  
**Assignee:** `@member5-redis`  
**Milestone:** `M0 Foundation`  
**Branch:** `chore/3-compose-hardening`

**Description**

The Compose file already defines PostgreSQL 16, MongoDB 7.0, Redis 7.2 and Kafka 3.7 (KRaft). Make it reliable for a fresh clone and for the demo: health checks, volumes, restart policy, documented ports and a short infrastructure runbook.

**Tasks**

- [ ] Validate `infrastructure/docker-compose.yml` with `docker compose config`.
- [ ] Confirm every service has a health check and `restart: unless-stopped`.
- [ ] Confirm named volumes for PostgreSQL, MongoDB, Redis (AOF) and Kafka.
- [ ] Verify Kafka KRaft listeners, controller quorum and advertised listener work from the host.
- [ ] Document startup order, health checks and ports in `infrastructure/README.md`.
- [ ] Ensure `.env.example` covers every variable the Compose file reads.
- [ ] Add a short "reset" and "logs" section; no secrets in the repo.
- [ ] Test a fresh `down -v` → `up -d` cycle on Windows and Linux/macOS.

**Acceptance criteria**

- [ ] `docker compose -f infrastructure/docker-compose.yml --env-file .env up -d` brings all four services to `healthy`.
- [ ] All ports are reachable from the host: 5432, 27017, 6379, 9092.
- [ ] Data survives `docker compose restart` and `down`/`up`.
- [ ] `docker compose config` reports no warnings.
- [ ] `infrastructure/README.md` is enough to start and reset the stack without reading the YAML.

**Dependencies**

None. Blocks #2 and every integration test.

---

### Issue #4 — Finalise PostgreSQL schema, constraints and indexes

**Labels:** `type/chore`, `area/database`, `priority/p0`  
**Assignee:** `@member3-database`  
**Milestone:** `M0 Foundation`  
**Branch:** `feat/4-schema-finalization`

**Description**

Review the three existing migrations against `docs/api-contract.md` and `docs/database-design.md`, close any gaps, and prove the schema can move up and down cleanly. Changes must remain contract-compatible.

**Tasks**

- [ ] Map every job/application field in the contract to a column or JSONB key; list intentional derivations.
- [ ] Verify defaults: `status=OPEN`, `version=1`, `top_n=10`, `processing_status=QUEUED`, `decision=NEW`, `knocked_out=false`.
- [ ] Verify checks: status/decision/education enums, `top_n 1..100`, `score 0..100`, `years_experience 0..60`, lowercase email.
- [ ] Verify `UNIQUE (job_id, email)` and the `(job_id, score DESC, applied_at ASC, application_id ASC) WHERE knocked_out = FALSE` index.
- [ ] Add any missing indexes needed by list/decision/status/changes queries.
- [ ] Ensure down migrations drop objects in dependency order.
- [ ] Add a migration test: apply all, insert valid/invalid rows, roll back one step, re-apply.
- [ ] Record any deviation in `docs/database-design.md` (requires team review).

**Acceptance criteria**

- [ ] `migrate up` on an empty database succeeds; `migrate down 1` three times returns to empty.
- [ ] Invalid enum/`top_n`/score values are rejected by constraints.
- [ ] Duplicate `(job_id, email)` insert fails.
- [ ] `EXPLAIN` for the leaderboard query uses `idx_app_rank`.
- [ ] No contract field is missing or renamed.
- [ ] Both `.up.sql` and `.down.sql` exist for every migration.

**Dependencies**

#3. Blocks #2, #5, #12, #15, #18.

---

### Issue #5 — Deterministic seed dataset and SQL smoke checks

**Labels:** `type/chore`, `area/database`, `priority/p1`  
**Assignee:** `@member3-database`  
**Milestone:** `M0 Foundation`  
**Branch:** `chore/5-seed-data`

**Description**

Make `backend/migrations/seed.sql` the canonical demo dataset: deterministic IDs, one OPEN job, and applications covering `SCORED`, `QUEUED`, knocked-out and tie-break cases. Add repeatable SQL checks that prove the data behaves as expected.

**Tasks**

- [ ] Keep job `2001` with required `python` (must-have), `kafka`, `redis`, weights `0.5/0.2/0.1/0.2`.
- [ ] Include at least: two scored candidates, one knocked-out candidate, one queued candidate, and two equal scores with different `applied_at`.
- [ ] Ensure all inserts are idempotent (`ON CONFLICT DO NOTHING`).
- [ ] Use valid 64-character `cv_sha256` values and lowercase emails.
- [ ] Add documented smoke queries for ranking, duplicate email and idempotent replay.
- [ ] Ensure the seed can run before or after the API starts without breaking migrations.

**Acceptance criteria**

- [ ] Running `seed.sql` twice leaves the same row counts.
- [ ] `SELECT ... ORDER BY score DESC, applied_at ASC, application_id ASC` returns the intended order.
- [ ] The duplicate-email insert fails with the unique constraint.
- [ ] The replay insert with an existing `application_id` fails with the primary key.
- [ ] The queued application is visible via route 8 immediately.
- [ ] Demo instructions reference the seeded job `2001`.

**Dependencies**

#4.

---

### Issue #6 — Jobs create/read API

**Labels:** `type/feature`, `area/backend`, `priority/p0`  
**Assignee:** `@member1-backend`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/6-jobs-api`

**Description**

Implement contract routes 3-6: create, list, get and public view. Validation must match the contract exactly, including flat and nested job payloads and weights summing to `1.0 ± 0.01`.

**Tasks**

- [ ] `POST /jobs`: accept nested or flat skill fields, optional `job_id`, optional `weights`, defaults for `top_n`/`status`/`blind_review`.
- [ ] `GET /jobs`: `status`, `search`, `limit` (default 50, max 200), `offset`; return `jobs`, `count`, `total`, `limit`, `offset`.
- [ ] `GET /jobs/{job_id}`: full job, `404 NOT_FOUND` when missing.
- [ ] `GET /jobs/{job_id}/public`: omit weights and recruiter-only fields; expose `required_skills` with `must_have`.
- [ ] Validate education enum, non-empty title/description, positive skill weights, non-empty required skills, `top_n 1..100`.
- [ ] Invalidate/set the `job:{job_id}` cache on write.
- [ ] Add handler tests for valid/invalid payloads and both create shapes.

**Acceptance criteria**

- [ ] `POST /jobs` returns `201 {"status":"created","job_id":...,"version":1}`.
- [ ] Weights summing to 0.90 return `400 VALIDATION_ERROR`.
- [ ] Missing `job_id` generates a millisecond timestamp ID.
- [ ] List filters and paging return consistent `count`/`total`.
- [ ] Public view never leaks `weights` or recruiter-only fields.
- [ ] Unknown job returns `404 NOT_FOUND` everywhere.
- [ ] Handler tests cover happy path and at least five validation failures.

**Dependencies**

#1, #2, #4. Blocks #7, #21.

---

### Issue #7 — Application submission: multipart + idempotency

**Labels:** `type/feature`, `area/backend`, `area/cache`, `priority/p0`  
**Assignee:** `@member1-backend`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/7-submit-application`

**Description**

Implement contract route 7. This is the highest-risk path: JSON and multipart, CV validation/extraction, atomic email reservation, idempotent replay, best-effort MongoDB storage and event publication. The API must return quickly with `202`.

**Tasks**

- [ ] Parse `application/json` (`cv_text` required) and `multipart/form-data` (file part `cv`, ≤10 MB, PDF/DOCX/TXT; repeated `skills` fields or a JSON array string).
- [ ] Validate job exists and is `OPEN` (`404` / `403 JOB_CLOSED`).
- [ ] Reserve the normalized email with `cache.Client.ReserveEmail` (`PENDING`, 300 s TTL); on duplicate return `409 DUPLICATE_APPLICATION`.
- [ ] Insert a `QUEUED` row in PostgreSQL with `application_id` (supplied or `app_<uuid>`), lowercased email, `cv_sha256`, `applied_at`.
- [ ] Confirm the reservation after the DB commit; release it if the insert fails.
- [ ] Store the CV document in MongoDB (`application_id`, `job_id`, metadata, extracted text) best effort; never block acceptance.
- [ ] Publish `application.submitted` with the exact contract shape (key = `application_id`), or enqueue in memory.
- [ ] Implement idempotency: same `application_id` + same payload → `202` existing record, no second event; different payload → `409 CONFLICT`.
- [ ] Enforce `413 PAYLOAD_TOO_LARGE` and `415 UNSUPPORTED_MEDIA_TYPE`.
- [ ] Add tests for duplicate email, replay, closed job, oversized file, unsupported type and extraction failure.

**Acceptance criteria**

- [ ] JSON and multipart submissions both return `202` with `status`, `application_id`, `job_id`, `processing_status: "QUEUED"`, `score: null`.
- [ ] The candidate can `GET /applications/{id}` immediately after `202`.
- [ ] A second submission with the same email and a new ID returns `409 DUPLICATE_APPLICATION`.
- [ ] Replaying the same `application_id` returns `202` and publishes exactly one event.
- [ ] Reusing an `application_id` with changed fields returns `409 CONFLICT`.
- [ ] A 12 MB CV returns `413`; a `.png` returns `415`.
- [ ] An unreadable CV is accepted and later becomes `FAILED` after scoring.
- [ ] MongoDB down does not change the `202`; the application still scores from `cv_text`.
- [ ] A unique-constraint race still ends with one row and one `409`.

**Dependencies**

#6, #9. Uses the existing `cache` reservation helpers. Blocks #8, #14, #22, #27.

---

### Issue #8 — Candidate status, batch intake and recruiter application reads

**Labels:** `type/feature`, `area/backend`, `priority/p0`  
**Assignee:** `@member1-backend`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/8-application-reads`

**Description**

Implement contract routes 8-11: candidate status, recruiter batch intake, recruiter list with filters/sort/paging, and recruiter detail. Blind-review redaction must be enforced server-side, not only in the UI.

**Tasks**

- [ ] `GET /applications/{application_id}`: public status view with `processing_status`, `score`, `breakdown`, `decision`, timestamps.
- [ ] `POST /jobs/{job_id}/applications/batch`: max 500, process each item independently, return `accepted`, `rejected`, `results`.
- [ ] `GET /jobs/{job_id}/applications`: `search`, `decision`, `processing_status`, `min_score`, `max_score`, `include_knocked_out`, `sort`, `order`, `limit` (max 200), `offset`.
- [ ] `GET /jobs/{job_id}/applications/{application_id}`: full record with `cv` metadata/excerpt; `404` when it does not belong to the job.
- [ ] Apply blind-review redaction (`name`, `email`, `phone`, `location` → `null`) in recruiter list/detail when the job flag is on.
- [ ] Hydrate `cv` from MongoDB (null if missing); excerpt = first 400 chars of extracted text.
- [ ] Add handler tests for filters, sort order, blind review and cross-job access.

**Acceptance criteria**

- [ ] Candidate status never exposes name/email/phone/location.
- [ ] Batch partial success returns correct per-item errors (`DUPLICATE_APPLICATION`, validation, etc.).
- [ ] Batch > 500 items returns `400 VALIDATION_ERROR`.
- [ ] Recruiter list default sort is `score DESC`; order/limit/offset behave.
- [ ] `include_knocked_out=false` excludes knocked-out rows.
- [ ] Blind review nulls all four PII fields in both list and detail.
- [ ] Cross-job `application_id` returns `404`.
- [ ] A queued application without a score does not break sorting.

**Dependencies**

#7. Blocks #15, #19, #24, #26.

---

### Issue #9 — Kafka producer, event contracts and memory fallback

**Labels:** `type/feature`, `area/kafka`, `priority/p0`  
**Assignee:** `@member4-kafka`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/9-event-producer`

**Description**

Build the queue abstraction used by the API: a Kafka producer for `applications` and `rescore`, an in-memory implementation, and `QUEUE_DRIVER=auto` selection. Event JSON must match the contract byte-for-byte in field names.

**Tasks**

- [ ] Define `Queue` interface (`PublishApplication`, `PublishRescore`, `Close`).
- [ ] Implement Kafka producer with key = `application_id` for applications and `job_id` for rescore.
- [ ] Use configured topics `KAFKA_TOPIC_APPLICATIONS` / `KAFKA_TOPIC_RESCORE`.
- [ ] Enable idempotent producer and bounded retries/timeouts.
- [ ] Implement in-memory queue with the same semantics.
- [ ] Resolve `auto`: Kafka when `KAFKA_BROKERS` is non-empty and reachable at startup; otherwise memory; log the choice.
- [ ] Serialize exactly: `event`, `job_id`, `application_id`, `job_version`, `candidate`, `cv_text`, `skills`, `years_experience`, `education`, `received_at`; rescore adds `requested_at` and nullable `application_id`.
- [ ] Add unit tests for serialization and driver selection.

**Acceptance criteria**

- [ ] With Kafka up, `applications` contains one message per accepted application with the right key.
- [ ] Rescore messages have key `job_id` and the documented shape.
- [ ] `QUEUE_DRIVER=memory` and empty brokers never attempt a Kafka connection.
- [ ] A broker outage does not panic the API; the error is logged and surfaced to the caller.
- [ ] No event contains fields outside the contract.
- [ ] Serialization tests compare against golden JSON.

**Dependencies**

#1. Blocks #7, #10, #17.

---

### Issue #10 — Worker skeleton and Kafka consumer

**Labels:** `type/feature`, `area/kafka`, `area/backend`, `priority/p0`  
**Assignee:** `@member4-kafka`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/10-scoring-worker`

**Description**

Create `backend/cmd/worker` with a Kafka consumer group, graceful shutdown, manual commit after processing and the rescorer dispatch. At this milestone the handler can log/no-op scoring; #11/#12 fill it in.

**Tasks**

- [ ] Create `cmd/worker/main.go` with config, logging and signal handling.
- [ ] Consume `applications` and `rescore` in group `KAFKA_GROUP`.
- [ ] Commit offsets only after successful processing; retry transient failures with backoff.
- [ ] Handle malformed messages: log, mark the application `FAILED` when possible, do not poison the partition.
- [ ] Add a `Processor` interface so scoring can be tested without Kafka.
- [ ] Skip startup with a clear message when `QUEUE_DRIVER=memory` (no cross-process queue).
- [ ] Log topic/partition/offset/application_id per message.
- [ ] Document worker run commands in the setup guide.

**Acceptance criteria**

- [ ] Worker consumes a published event and logs the expected identifiers.
- [ ] `Ctrl+C` stops consumption and closes the consumer cleanly.
- [ ] A handler error does not commit the offset; a retry is attempted.
- [ ] Malformed JSON does not crash the worker.
- [ ] `go test ./...` covers the processor dispatch with a fake queue.
- [ ] Consumer group is visible in `kafka-consumer-groups.sh --describe`.

**Dependencies**

#9, #2. Blocks #11, #12, #17.

---

### Issue #11 — Pure scoring engine with unit tests

**Labels:** `type/feature`, `area/scoring`, `priority/p0`  
**Assignee:** `@member4-kafka`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/11-scoring-engine`

**Description**

Implement `backend/internal/scoring` exactly as specified in `api-contract.md`: skill normalization/aliases, `S`, `E`, `D`, `T`, weights, knockout, breakdown and two-decimal rounding. No database, Kafka or Redis imports.

**Tasks**

- [ ] Normalize skills: lowercase, trim, aliases (`golang→go`, `postgres→postgresql`, `k8s→kubernetes`, `js→javascript`), dedupe.
- [ ] Compute `S` from required weights; `E` from years; `D` from education ranks; `T` via Jaccard of normalized token sets.
- [ ] Apply weights, clamp `0..100`, round `final_score` to 2 decimals.
- [ ] Produce `breakdown` with `skills`, `experience`, `education`, `text_similarity`, `weights`, `final_score` and matched/missing skills.
- [ ] Detect knockout on missing `must_have` skills.
- [ ] Handle empty CV/token sets, zero required weight (reject upstream), `min_years_experience <= 0`, education `NONE`.
- [ ] Add table-driven unit tests including the worked example (Mona Fathy → 96.00).

**Acceptance criteria**

- [ ] `go test ./internal/scoring/...` passes and requires no external services.
- [ ] Skill aliases and duplicates are covered.
- [ ] A perfect match scores `100.00`; a total miss scores `0.00`.
- [ ] Knockout is true only when a `must_have` skill is missing.
- [ ] `min_years_experience=0` yields `E=1`.
- [ ] Education below requirement yields a fraction, never >1.
- [ ] Breakdown weights equal the job weights and sum to ~1.
- [ ] Tests cover rounding boundaries (e.g. 89.995).

**Dependencies**

#10 (for wiring; the package itself has no I/O dependencies).

---

### Issue #12 — Knockout and versioned score persistence

**Labels:** `type/feature`, `area/scoring`, `area/database`, `priority/p0`  
**Assignee:** `@member4-kafka`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/12-knockout-versioning`

**Description**

Connect the scoring engine to the worker and persist results: `SCORED`/`FAILED`, `score`, `breakdown`, matched/missing skills, `knocked_out`, `scored_version` and `scored_at`. Enforce monotonic versions and batch writes.

**Tasks**

- [ ] Load job + application (including `cv_text`) from PostgreSQL for each event.
- [ ] Run the engine; set `scored_version = job.version`.
- [ ] Batch `UPDATE ... FROM (VALUES ...)`; never overwrite a row with a newer `scored_version`.
- [ ] Mark `FAILED` when CV text is empty/unusable, with a reason in logs (not PII).
- [ ] Set `scored_at` from the database clock.
- [ ] Handle a missing/deleted application or job without retrying forever.
- [ ] Add integration tests against PostgreSQL for new score, newer version and stale version.

**Acceptance criteria**

- [ ] A queued application becomes `SCORED` with a 0-100 score and full breakdown.
- [ ] `scored_version` equals the job version that produced it.
- [ ] A duplicate event does not change score or `scored_at`.
- [ ] An older version cannot overwrite a newer one.
- [ ] Empty CV text produces `FAILED`, not a crash.
- [ ] Batch writes use one statement per batch, not one per row.
- [ ] Tests skip cleanly without `DATABASE_URL`.

**Dependencies**

#8, #11, #4. Blocks #13, #17, #18.

---

### Issue #13 — Atomic Redis ranking integration

**Labels:** `type/feature`, `area/cache`, `priority/p0`  
**Assignee:** `@member5-redis`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/13-redis-ranking`

**Description**

Wire the worker to `cache.Client.ApplyScore` so every accepted score updates the leaderboard ZSET, knocked-out ZSET, counters, histogram, sequence and change stream atomically. The Lua script already exists; integrate, test and document it.

**Tasks**

- [ ] Call `ApplyScore` after a successful PostgreSQL score write with the same version.
- [ ] Ensure member format `applied_at_ms:application_id` (13-digit padding) and score `-round(score*100)`.
- [ ] Verify the leaderboard order: score DESC, `applied_at` ASC, `application_id` ASC.
- [ ] Verify counters (`scored`, `knocked_out`), histogram buckets 0-9 and `seq` increment.
- [ ] Invalidate `app:{application_id}` on every update.
- [ ] Treat Lua return `0` as stale/redelivery (no SSE event, no error).
- [ ] Add tests for ties, re-score, knockout move between ZSETs and concurrent updates.
- [ ] Document the key layout and read commands.

**Acceptance criteria**

- [ ] Redis order matches the SQL order for the same dataset.
- [ ] A lower version after a higher one changes nothing.
- [ ] A knocked-out score moves the member to `job:{id}:knocked_out`.
- [ ] Counters/histogram stay consistent after re-scores.
- [ ] `job:{id}:changes` receives one entry per accepted score.
- [ ] Cache tests pass against a local Redis and skip when unavailable.
- [ ] Writes are one atomic `EVAL`, not multiple round trips.

**Dependencies**

#10, #12, existing `cache` package (no code changes to `cache/` expected).

---

### Issue #14 — Redis caches and email reservation integration

**Labels:** `type/feature`, `area/cache`, `priority/p1`  
**Assignee:** `@member5-redis`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/14-redis-dedup-cache`

**Description**

Integrate the existing cache/reservation package into the API: `job:{id}` and `app:{id}` caches with TTLs, the `PENDING → CONFIRMED` email lifecycle, rollback on DB failure, and cache invalidation on job/decision changes. Redis must never be the only guard against duplicates.

**Tasks**

- [ ] Cache job reads (`job:{job_id}`, TTL 1 h) and application status (`app:{application_id}`, TTL 30 min).
- [ ] Invalidate on job create/update, score apply and decision change.
- [ ] Use `ReserveEmail` → `ConfirmEmail` on the happy path and `ReleaseEmail` on persistence failure.
- [ ] Normalize email (lowercase, trim) before every key.
- [ ] Fall back to PostgreSQL unique constraint when Redis is unavailable.
- [ ] Add tests for reserve/confirm/release, TTL expiry, rollback retry and Redis-down submission.
- [ ] Document cache TTLs and reservation semantics (link `cache/REDIS_KEY_MODEL.md`).

**Acceptance criteria**

- [ ] Concurrent submissions for one email produce exactly one success.
- [ ] A DB failure releases the reservation so the candidate can retry immediately.
- [ ] A confirmed reservation blocks future duplicates.
- [ ] Cached job/application reads never serve stale data after an update.
- [ ] Redis down: submission still works or fails safely on the DB unique constraint; no orphan application.
- [ ] No cache key embeds raw PII beyond the normalized email hash/key documented in the Redis key model.
- [ ] Tests are deterministic and clean up their keys.

**Dependencies**

#7, #13.

---

### Issue #15 — Leaderboard API with PostgreSQL fallback

**Labels:** `type/feature`, `area/backend`, `area/database`, `priority/p0`  
**Assignee:** `@member3-database`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/15-leaderboard-fallback`

**Description**

Implement contract route 15. Read the Redis ZSET for the normal path, hydrate display fields from PostgreSQL, apply filters, and fall back to an identical PostgreSQL ordering when Redis is unavailable or empty.

**Tasks**

- [ ] `GET /jobs/{job_id}/leaderboard` with `limit` (default `top_n`, max 100), `offset`, `include_knocked_out`, `decision`, `min_score`.
- [ ] Read `ZRANGE job:{id}:leaderboard` (or `:knocked_out`), decode members and hydrate names/skills/experience/education/decision from PostgreSQL.
- [ ] Return `rank`, `blind_review`, `items`, `total`, `updated_at`.
- [ ] Implement the SQL fallback with `score DESC, applied_at ASC, application_id ASC`.
- [ ] Apply blind-review redaction (`name` → null) when enabled.
- [ ] Handle missing job → `404`; empty job → empty items with `total: 0`.
- [ ] Add a parity test: same dataset through Redis and SQL returns identical order.

**Acceptance criteria**

- [ ] Redis and PostgreSQL paths return the same order for scores, ties and knocked-out flags.
- [ ] `include_knocked_out=false` excludes knocked-out candidates in both paths.
- [ ] `decision` and `min_score` filters apply in both paths.
- [ ] `limit > 100` is clamped or rejected per contract.
- [ ] Deep offsets do not crash and ranks are absolute.
- [ ] A Redis outage produces a correct response, not a `500`.
- [ ] Blind review never exposes names.

**Dependencies**

#8, #12, #13, #14.

---

### Issue #16 — Change feed, SSE stream and dashboard page

**Labels:** `type/feature`, `area/backend`, `area/realtime`, `priority/p0`  
**Assignee:** `@member1-backend`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/16-sse-dashboard`

**Description**

Implement contract routes 16-17 and the `/dashboard/{job_id}` page: durable change polling, an SSE endpoint with replay and heartbeats, and a zero-build dashboard that renders the live leaderboard. SSE `id` must be the change `seq`.

**Tasks**

- [ ] Persist only `TOP_CHANGED`, `DECISION_CHANGED`, `JOB_UPDATED`, `RESCORE_COMPLETED`, `JOB_CLOSED` to `job_changes`; never persist `APPLICATION_SCORED`.
- [ ] `GET /jobs/{job_id}/changes?after_seq=&limit=` returns `changes`, `last_seq`.
- [ ] `GET /jobs/{job_id}/stream` supports `?after_seq=` and `Last-Event-ID`.
- [ ] Send `STATS` immediately on connect and every 10 s; send `: ping` every 15 s.
- [ ] Replay missed entries from the Redis Stream, then live-tail; map Lua `SCORED` to SSE `APPLICATION_SCORED`.
- [ ] Use `id: <seq>`, `event: <TYPE>`, one-line JSON `data:`.
- [ ] Serve `/dashboard/{job_id}` with vanilla HTML/JS and `EventSource`; no build step.
- [ ] Protect against slow clients with a bounded per-connection buffer.
- [ ] Add tests for replay, reconnect, monotonic IDs and event-type mapping.

**Acceptance criteria**

- [ ] First SSE frame is `STATS`; subsequent frames carry monotonic `id`s.
- [ ] Reconnect with `Last-Event-ID: N` does not duplicate or skip `N+1`.
- [ ] `?after_seq=N` replays the same decisions as the header.
- [ ] Heartbeats arrive within 15-20 s on an idle connection.
- [ ] `APPLICATION_SCORED` is streamed but absent from `job_changes`.
- [ ] Dashboard updates without a reload when a score or decision lands.
- [ ] Job `404` closes the stream with an error, not an endless hang.
- [ ] Redis restart closes cleanly and allows reconnect.

**Dependencies**

#13, #15. Blocks #19, #23.

---

### Issue #17 — Rescore workflows (job and single application)

**Labels:** `type/feature`, `area/cache`, `area/kafka`, `priority/p1`  
**Assignee:** `@member5-redis`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/17-rescore`

**Description**

Implement contract routes 12-13 and the worker's rescore path. Job rescore increments the scoring version and re-processes all applications in batches; single-application rescore re-queues one. Both must be idempotent and emit `RESCORE_COMPLETED` for the job-level run.

**Tasks**

- [ ] `POST /jobs/{job_id}/rescore`: increment `jobs.version`, return `202`, publish `job.rescore_requested` with `application_id: null`.
- [ ] `POST /jobs/{job_id}/applications/{application_id}/score`: validate ownership, publish with non-null `application_id`, return `202`.
- [ ] Worker consumes rescore events, pages applications in batches, scores and writes with a strictly greater version.
- [ ] Ensure single-application rescore produces a version that `apply_score.lua` will not discard.
- [ ] Emit `RESCORE_COMPLETED` to the stream and `job_changes` when the job run finishes.
- [ ] Handle a rescore racing with new applications without losing either.
- [ ] Add tests for version bump, stale result rejection and completion event.

**Acceptance criteria**

- [ ] Job rescore returns `{"status":"accepted","job_id":...,"job_version":N}`.
- [ ] All applications eventually carry `scored_version=N`.
- [ ] A stale in-flight score from version `N-1` cannot win.
- [ ] Single-application rescore updates that application and no other.
- [ ] `RESCORE_COMPLETED` is persisted and streamed.
- [ ] Rescore is safe to trigger twice.
- [ ] Batch size and progress are logged without PII.

**Dependencies**

#10, #12, #13, #16.

---

### Issue #18 — Global stats, job stats and analytics

**Labels:** `type/feature`, `area/database`, `area/backend`, `priority/p1`  
**Assignee:** `@member3-database`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/18-stats-analytics`

**Description**

Implement contract routes 2, 18 and 19: global counters, per-job stats and analytics. Queries must be efficient and match the documented response shapes, including histogram buckets, skill coverage and median score.

**Tasks**

- [ ] `GET /stats`: jobs, open jobs, applications, queued, scored, failed, uptime.
- [ ] `GET /jobs/{job_id}/stats`: application counters, decision counts, 0-9 histogram, average, knocked-out, top N, skill coverage.
- [ ] `GET /jobs/{job_id}/analytics`: funnel (`applied`, `scored`, `shortlisted`, `hired`), histogram, skills, average, median, education mix.
- [ ] Use SQL aggregates with the existing indexes; avoid loading all rows into Go.
- [ ] Define empty-job behaviour (zeros/empty objects, not nulls) and `404` for unknown jobs.
- [ ] Add query tests against seeded data and `EXPLAIN` notes for the heavy queries.
- [ ] Document the histogram bucket rule (10 equal bands, max score in the last).

**Acceptance criteria**

- [ ] Response keys match the contract exactly.
- [ ] Counters reconcile with `applications` and `job_changes`.
- [ ] Histogram sums to the number of scored applications.
- [ ] Average/median handle zero scored applications without dividing by zero.
- [ ] Skill coverage counts normalized skills.
- [ ] Queries use indexes and remain under 200 ms on the seed dataset.
- [ ] Unknown job returns `404`.

**Dependencies**

#8, #12, #15.

---

### Issue #19 — Decision endpoint and `DECISION_CHANGED`

**Labels:** `type/feature`, `area/backend`, `priority/p0`  
**Assignee:** `@member4-kafka`  
**Milestone:** `M2 Scoring & Live Ranking`  
**Branch:** `feat/19-decisions`

**Description**

Implement contract route 14: set `NEW|SHORTLISTED|REJECTED|HIRED` with an optional note, validate ownership, persist, and emit `DECISION_CHANGED` to the Redis stream plus `job_changes` so the dashboard and analytics update.

**Tasks**

- [ ] Validate enum and `application_id` ownership (`404` otherwise).
- [ ] Update `decision` and `decision_note`; return `{"status":"updated","application_id":...,"decision":...}`.
- [ ] Append `DECISION_CHANGED` to `job:{job_id}:changes` and persist in `job_changes`.
- [ ] Include the previous and new decision in the payload for the UI/audit.
- [ ] Ensure decisions survive rescore (score changes must not reset a decision).
- [ ] Enforce blind review: the endpoint works without exposing PII in the response.
- [ ] Add tests for every enum, invalid value, cross-job access and event emission.

**Acceptance criteria**

- [ ] All four decisions return `200` and persist.
- [ ] Invalid decision returns `400 VALIDATION_ERROR`.
- [ ] Cross-job application returns `404`.
- [ ] `DECISION_CHANGED` appears in SSE and `job_changes`.
- [ ] Analytics funnel reflects the new decision on the next query.
- [ ] Rescore preserves decisions.
- [ ] Decision note is optional and length-limited.
- [ ] No PII in the change payload beyond `application_id`.

**Dependencies**

#8, #16.

---

### Issue #20 — React scaffold and typed API client

**Labels:** `type/feature`, `area/frontend`, `priority/p0`  
**Assignee:** `@member2-frontend`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/20-frontend-scaffold`

**Description**

Create the React + TypeScript + Vite app with routing, layout, environment config and a typed client for the 19 contract routes. This unblocks the job console, apply form and dashboard even while the backend is still landing.

**Tasks**

- [ ] Scaffold `frontend/` with Vite + React + TypeScript, ESLint and Prettier.
- [ ] Add routing: `/jobs`, `/jobs/new`, `/jobs/:jobId`, `/jobs/:jobId/live`, `/apply/:jobId`, `/applications/:applicationId`.
- [ ] Create typed API client for all contract routes, including error envelope parsing.
- [ ] Configure `VITE_API_BASE_URL` and a Vite dev proxy to `http://localhost:8080`.
- [ ] Add app shell, navigation, theme tokens, error boundary, 404 page and toast/notification pattern.
- [ ] Add `useApi`/fetch helpers with loading/error states and abort support.
- [ ] Document `npm install`, `npm run dev`, `npm run build`, env vars.

**Acceptance criteria**

- [ ] `npm run dev` starts and the shell renders on port 5173.
- [ ] `npm run build` and `npm run lint` pass.
- [ ] API client calls `/health` and renders the result.
- [ ] A failed API call shows a readable error, not a blank screen.
- [ ] No `any` on contract payloads; enums match `QUEUED|SCORED|FAILED` and `NEW|SHORTLISTED|REJECTED|HIRED`.
- [ ] Routes are deep-linkable and refresh-safe.

**Dependencies**

None for the scaffold; #1 for live integration. Blocks #21-#25.

---

### Issue #21 — Recruiter job list and create form

**Labels:** `type/feature`, `area/frontend`, `priority/p1`  
**Assignee:** `@member2-frontend`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/21-job-console`

**Description**

Build the recruiter landing experience: list/filter jobs and create one with required skills, weights, `top_n` and blind review. Contract v1 has no edit/close route, so the UI must not imply those actions.

**Tasks**

- [ ] Jobs list with `status`/`search` filters and paging.
- [ ] Create form: title, description, location, remote, required skills with weight + `must_have`, nice-to-haves, experience, education, weights, `top_n`, `blind_review`.
- [ ] Live weights-sum indicator and submit disabled unless `1.0 ± 0.01`.
- [ ] Skill editor with add/remove/reorder and duplicate-name validation.
- [ ] Submit to `POST /jobs`, navigate to the job detail/live page on success.
- [ ] Show field-level API errors (`400`) without losing form state.
- [ ] Empty, loading and API-error states with retry.

**Acceptance criteria**

- [ ] Creating a job succeeds against the real API and appears in the list.
- [ ] Invalid weights/skills are blocked client-side and also handled server-side.
- [ ] Refresh keeps the selected filters (query params).
- [ ] All inputs have labels; form is keyboard-operable.
- [ ] No edit/close buttons are shown (not in v1).
- [ ] The list handles 200+ jobs with pagination.

**Dependencies**

#6, #20.

---

### Issue #22 — Candidate apply form with CV upload

**Labels:** `type/feature`, `area/frontend`, `priority/p0`  
**Assignee:** `@member2-frontend`  
**Milestone:** `M1 Intake Pipeline`  
**Branch:** `feat/22-apply-form`

**Description**

Build the public application page: read the public job, collect candidate details, upload a CV and submit multipart, then show the generated `application_id` and queued status.

**Tasks**

- [ ] Fetch `GET /jobs/{job_id}/public`; show required/nice-to-have skills, experience and education.
- [ ] Form: name, email, phone, location, skills, years, education, CV file.
- [ ] Client validation: required name/email, ≤10 MB, PDF/DOCX/TXT, readable file name.
- [ ] Drag-and-drop upload with progress and file removal.
- [ ] Submit multipart (`cv`, repeated `skills`), handle `202`, `409 DUPLICATE_APPLICATION`, `403 JOB_CLOSED`, `413`, `415`, validation errors.
- [ ] Success screen with `application_id`, queued status and a link to the status page.
- [ ] Persist the generated `application_id` in session storage for safe retry/replay.
- [ ] Mobile-first responsive layout and accessible error announcements.

**Acceptance criteria**

- [ ] A valid application returns `202` and shows the queued confirmation.
- [ ] Duplicate email shows a clear message, not a generic failure.
- [ ] Oversized/unsupported files are blocked before upload and handled if the API rejects them.
- [ ] Job closed shows a friendly closed state.
- [ ] Refresh after success can recover the status using the stored ID.
- [ ] Keyboard-only submission works.
- [ ] No PII is logged in the browser console.

**Dependencies**

#7, #20.

---

### Issue #23 — Live leaderboard dashboard with SSE

**Labels:** `type/feature`, `area/frontend`, `area/realtime`, `priority/p0`  
**Assignee:** `@member2-frontend`  
**Milestone:** `M3 Recruiter Experience`  
**Branch:** `feat/23-live-dashboard`

**Description**

Build the recruiter live board: ranked candidates, score/breakdown cues, queue/scored counters, connection state and SSE-driven reordering with reconnect and polling fallback.

**Tasks**

- [ ] Fetch initial data from `GET /jobs/{job_id}/leaderboard` and `GET /jobs/{job_id}/stats`.
- [ ] Create a single `EventSource` per job; parse `TOP_CHANGED`, `APPLICATION_SCORED`, `DECISION_CHANGED`, `RESCORE_COMPLETED`, `JOB_CLOSED`, `STATS`.
- [ ] Track `Last-Event-ID`; on reconnect, resync via leaderboard/changes.
- [ ] Show connection badge: live / reconnecting / polling.
- [ ] Fallback polling every 5 s when SSE fails twice.
- [ ] Animate rank changes without losing scroll position; respect `prefers-reduced-motion`.
- [ ] Counters: queued, scored, knocked-out, total; top-N limit selector.
- [ ] Blind-review-safe columns (no name/email when enabled).
- [ ] Empty state for a job with no scored applications.

**Acceptance criteria**

- [ ] A new score reorders the board without a page reload.
- [ ] Killing the SSE connection shows "reconnecting" and recovers automatically.
- [ ] Polling fallback keeps the board correct when SSE is unavailable.
- [ ] Reconnect does not duplicate rows or lose a rank change.
- [ ] Blind review hides candidate identity.
- [ ] 100 rows render smoothly; no layout thrash on every event.
- [ ] Page is usable at 1280 px and 768 px.

**Dependencies**

#15, #16, #20, #21.

---

### Issue #24 — Application detail, blind review and decisions UI

**Labels:** `type/feature`, `area/frontend`, `priority/p0`  
**Assignee:** `@member2-frontend`  
**Milestone:** `M3 Recruiter Experience`  
**Branch:** `feat/24-application-detail`

**Description**

Build the application detail view and decision workflow: profile, CV metadata/excerpt, score breakdown, matched/missing skills, knockout badge and decision actions with notes. Blind-review jobs must never render PII.

**Tasks**

- [ ] Detail route/drawer fetching `GET /jobs/{job_id}/applications/{application_id}`.
- [ ] Render candidate fields, CV excerpt, processing status, score and breakdown bars.
- [ ] Show matched/missing skills and knockout explanation.
- [ ] Decision control (`NEW|SHORTLISTED|REJECTED|HIRED`), optional note, optimistic update with rollback on error.
- [ ] Blind review: hide name/email/phone/location and any derived identifiers.
- [ ] Handle `cv: null`, `FAILED` extraction, missing score and stale `scored_version`.
- [ ] Trigger single-application rescore and show progress/pending state.
- [ ] Link back to the live board preserving filters.

**Acceptance criteria**

- [ ] Detail loads from the list and from a deep link.
- [ ] Every decision persists and shows immediately; failures roll back.
- [ ] Blind review renders zero PII even if the API mistakenly sends it (defence in depth).
- [ ] `FAILED` and `QUEUED` states are explained to the recruiter.
- [ ] Rescore updates the score without a full reload.
- [ ] Keyboard focus is trapped correctly in the drawer/modal.
- [ ] No unescaped CV text is injected as HTML.

**Dependencies**

#8, #19, #23.

---

### Issue #25 — Analytics and stats UI

**Labels:** `type/feature`, `area/frontend`, `priority/p2`  
**Assignee:** `@member2-frontend`  
**Milestone:** `M3 Recruiter Experience`  
**Branch:** `feat/25-analytics-ui`

**Description**

Visualise `GET /jobs/{job_id}/stats` and `GET /jobs/{job_id}/analytics`: funnel, score histogram, skill coverage, education mix, average/median and top candidates. Keep it lightweight and honest about empty data.

**Tasks**

- [ ] Funnel: applied → scored → shortlisted → hired.
- [ ] Histogram 0-9 with counts and axis labels.
- [ ] Skill coverage bars using normalized skill names.
- [ ] Education mix and average/median cards.
- [ ] Top candidates table linking to detail.
- [ ] Empty state when no applications/scores exist.
- [ ] Refresh control and "updated at" timestamp.
- [ ] Choose a small chart approach (CSS/SVG or a lightweight library) and document it.

**Acceptance criteria**

- [ ] Charts match API values (no client-side invention).
- [ ] Empty job shows zeros/empty states, not `NaN`.
- [ ] Values update after a decision or rescore.
- [ ] Charts are readable without color alone; labels/tooltips provided.
- [ ] Bundle size impact documented if a chart library is added.
- [ ] Page works on a 1280 px laptop without horizontal scrolling.

**Dependencies**

#18, #23.

---

### Issue #26 — Automated test suite and CI

**Labels:** `type/test`, `area/ci`, `priority/p0`  
**Assignee:** `@member6-qa`  
**Milestone:** `M4 Hardening & Delivery`  
**Branch:** `test/26-test-suite`

**Description**

Turn the manual checks into a repeatable suite: Go unit tests, integration tests with Compose services, frontend tests/build, and CI that runs on push/PR. Unit tests must not require Docker; integration tests must skip cleanly when services are absent.

**Tasks**

- [ ] Backend unit tests: validation, scoring, handlers with fakes, queue serialization.
- [ ] Cache tests: reservation, ranking, stale version, counters (Redis service in CI).
- [ ] Integration tests: PostgreSQL migrations, submission → queued, scoring → Redis/PG, leaderboard parity.
- [ ] Contract checks for status codes, error envelope, enums and required fields.
- [ ] Frontend: at least component tests for the apply form and SSE hook; build in CI.
- [ ] CI workflow: Go build/test, cache tests with Redis, frontend install/build; optional Postgres/Redis services.
- [ ] Coverage report artifact; target ≥70% for `internal/scoring` and API handlers (report, don't game).
- [ ] Document exact commands and how to run a single test.

**Acceptance criteria**

- [ ] `go test ./...` passes for backend and `cache` (with Redis available for cache tests).
- [ ] `npm run build` passes.
- [ ] CI is green on `main` and on a PR.
- [ ] Integration tests skip with a clear message when services are missing.
- [ ] No test depends on execution order or shared mutable state.
- [ ] The suite catches a deliberately broken scoring formula and a duplicate-email regression.
- [ ] Coverage artifacts are published.

**Dependencies**

#8, #13, #19, #23, #25.

---

### Issue #27 — Load-test harness and performance report

**Labels:** `type/test`, `area/infra`, `priority/p1`  
**Assignee:** `@member6-qa`  
**Milestone:** `M4 Hardening & Delivery`  
**Branch:** `test/27-load-test`

**Description**

Create `scripts/load_test.py` to drive ingest and SSE load, measure real latency/throughput and produce a reproducible report. Never publish invented numbers; include the exact command, hardware and dataset.

**Tasks**

- [ ] Async HTTP client (aiohttp/httpx) generating unique candidates and CV text.
- [ ] Modes: steady rate, burst, ramp; configurable `--rate`, `--duration`, `--concurrency`, `--job-id`, `--base-url`.
- [ ] Measure accepted/duplicate/error counts, p50/p95/p99 latency, actual throughput.
- [ ] Optional SSE mode: N concurrent streams, event counts, reconnect test.
- [ ] Sample consumer lag via Kafka CLI or an admin client.
- [ ] Emit JSON/CSV results and a markdown summary table.
- [ ] Add a preflight health check and clean-up/report guidance.
- [ ] Document targets: 5k/s burst, 1k/s sustained for 60 s, p95 API < 200 ms, scoring lag p95 < 2 s, < 1% errors.

**Acceptance criteria**

- [ ] `python scripts/load_test.py --help` documents every flag.
- [ ] A 30 s smoke run completes and writes a machine-readable report.
- [ ] Results include environment, git commit, command and timestamp.
- [ ] The harness fails loudly if the API is unhealthy.
- [ ] Duplicate handling is counted, not treated as a server error.
- [ ] The report template is added to `docs/testing.md`.
- [ ] No claim of performance without a corresponding report artifact.

**Dependencies**

#7, #9, #23.

---

### Issue #28 — Documentation pack and demo runbook

**Labels:** `type/docs`, `area/frontend`, `area/backend`, `priority/p1`  
**Assignee:** `@member6-qa`  
**Milestone:** `M4 Hardening & Delivery`  
**Branch:** `docs/28-docs-pack`

**Description**

Make the repository understandable and demo-ready: verify the README, architecture, setup, testing, security and demo documents against the actual code; add missing examples/screenshots; fix every broken link and stale command.

**Tasks**

- [ ] Verify quick start on a clean machine (Windows and bash if possible).
- [ ] Add/refresh API examples for every route family (jobs, submit, status, leaderboard, SSE, decision).
- [ ] Add screenshots or a short recording of the live dashboard and apply flow.
- [ ] Check all relative links and anchors across `README.md` and `docs/`.
- [ ] Document environment variables and defaults in one table.
- [ ] Add a troubleshooting section for errors actually encountered.
- [ ] Write release notes and a known-limitations list.
- [ ] Ensure no document claims unrun tests or invented benchmarks.

**Acceptance criteria**

- [ ] A new teammate can go from clone to `202 QUEUED` using only the README/setup guide.
- [ ] All links resolve; no orphan documents.
- [ ] Commands are copy-pasteable on PowerShell and bash.
- [ ] Screenshots match the current UI.
- [ ] `docs/api-contract.md` is unchanged unless reviewed by the team.
- [ ] Known limitations are explicit (no job edit/close route, no OCR, dev auth).

**Dependencies**

#1-#27 (content), #29 for final link pass.

---

### Issue #29 — Release hardening, security review and v1.0

**Labels:** `type/chore`, `area/infra`, `area/docs`, `priority/p0`  
**Assignee:** `@member6-qa`  
**Milestone:** `M4 Hardening & Delivery`  
**Branch:** `chore/29-release-hardening`

**Description**

Final gate before the demo: security review, secrets scan, auth/upload/blind-review checks, demo rehearsal, tag `v1.0` and publish release notes. This issue does not add features.

**Tasks**

- [ ] Run a secrets scan over the repo; confirm `.env` is ignored.
- [ ] Enable `AUTH=1` in a test run; verify `401` for recruiter routes and open candidate routes.
- [ ] Verify upload limits/MIME checks and that CVs are not served as static files.
- [ ] Verify blind review on list, detail, SSE and logs.
- [ ] Confirm PII handling in Kafka events and log redaction.
- [ ] Review rate-limit suggestions and document what is/isn't implemented.
- [ ] Run the full test suite and a load smoke; attach results.
- [ ] Rehearse the 10-minute demo twice, including one failure fallback.
- [ ] Tag `v1.0`, write release notes, archive a demo screenshot set.

**Acceptance criteria**

- [ ] No secrets, credentials or `.env` in the repository or build artifacts.
- [ ] Auth, upload and blind-review checks pass with evidence.
- [ ] CI is green on the release commit.
- [ ] Demo completes within 10 minutes with the documented fallback.
- [ ] `v1.0` tag exists and release notes link to docs.
- [ ] Known limitations are documented honestly.
- [ ] No P1/P0 bug open against the demo path.

**Dependencies**

#26, #27, #28.

---

## How to create these issues

### Option A — GitHub UI

1. Create the five milestones (`M0 Foundation`, `M1 Intake Pipeline`, `M2 Scoring & Live Ranking`, `M3 Recruiter Experience`, `M4 Hardening & Delivery`) under **Issues → Milestones**.
2. Create the labels listed in the summary table under **Issues → Labels**.
3. For each block above: **Issues → New issue**, copy the title and body, then set assignee, labels, milestone and branch name manually.
4. Add the branch name as a comment or in the issue body so the creator can find it.

### Option B — `gh` CLI

Create labels once:

```bash
gh label create "type/feature" --color "1D76DB" --description "New capability"
gh label create "type/chore" --color "FBCA04" --description "Tooling or maintenance"
gh label create "type/test" --color "0E8A16" --description "Tests and CI"
gh label create "type/docs" --color "5319E7" --description "Documentation"
gh label create "area/backend" --color "C2E0C6" --description "Go API and worker"
gh label create "area/frontend" --color "F9D0C4" --description "React application"
gh label create "area/database" --color "D4C5F9" --description "PostgreSQL schema and queries"
gh label create "area/kafka" --color "BFDADC" --description "Kafka producer and consumer"
gh label create "area/scoring" --color "FEF2C0" --description "Scoring engine"
gh label create "area/cache" --color "BFD4F2" --description "Redis and Lua"
gh label create "area/infra" --color "E6E6E6" --description "Docker, CI, scripts"
gh label create "area/realtime" --color "D93F0B" --description "SSE and change feed"
gh label create "area/ci" --color "0E8A16" --description "Continuous integration"
gh label create "priority/p0" --color "B60205" --description "Blocks the demo"
gh label create "priority/p1" --color "D93F0B" --description "Should ship"
gh label create "priority/p2" --color "FBCA04" --description "Nice to have"
```

Create a milestone:

```bash
gh api repos/OWNER/REPO/milestones -f title="M0 Foundation" -f state=open
```

Create one issue (repeat for all 29):

```bash
gh issue create \
  --repo OWNER/REPO \
  --title "Bootstrap the Go API service" \
  --body-file /tmp/issue-1.md \
  --label "type/feature" --label "area/backend" --label "priority/p0" \
  --milestone "M0 Foundation" \
  --assignee YOUR_GITHUB_USERNAME
```

The branch name is part of the body, but GitHub cannot set it through the issues API; create it yourself with:

```bash
git switch -c feat/1-api-bootstrap
```

### Option C — PowerShell automation (recommended)

[`scripts/create_github_issues.ps1`](../scripts/create_github_issues.ps1) embeds all 29 definitions, checks `gh auth status`, creates missing labels and milestones, optionally assigns issues and prints the created URLs.

```powershell
# Always dry-run first: no network writes
.\scripts\create_github_issues.ps1 -Repo owner/IOT_project -DryRun

# Create for real
.\scripts\create_github_issues.ps1 -Repo owner/IOT_project
```

If scripts are blocked by execution policy:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\create_github_issues.ps1 -Repo owner/IOT_project -DryRun
```

Options:

| Flag | Meaning |
|---|---|
| `-Repo owner/name` | Target repository. If omitted, uses the current `gh` repository. |
| `-DryRun` | Print what would be created; make no writes. |
| `-SkipAssignees` | Create issues without assignees (useful before handles exist). |
| `-SkipExisting` | Skip issues whose exact title already exists. |

The script never pushes code and never runs automatically.
