# Architecture

This document describes how the Smart Hiring Platform is put together, where each piece of data is authoritative, and what happens when a dependency fails. The wire contract remains [`api-contract.md`](api-contract.md); if this document and the contract disagree, the contract wins.

---

## 1. Components and responsibilities

| Component | Entry point | Owns | Does **not** own |
|---|---|---|---|
| **React SPA** | `frontend/` (`npm run dev`, port 5173) | Recruiter console, candidate apply form, live leaderboard, application detail/decision UI, analytics. Client-side validation and optimistic UI. | Business validation, scoring, persistence, ranking. |
| **Go API** | `backend/cmd/api`, `HTTP_ADDR=:8080` | HTTP contract (19 routes + `/dashboard/{job_id}`), auth middleware, job/application validation, Redis reservation, PostgreSQL writes, MongoDB CV writes, Kafka publish, leaderboard reads, change feed, SSE hub, stats/analytics queries. | Scoring math (delegated to the worker), durable event storage. |
| **Go worker** | `backend/cmd/worker` | Kafka/in-memory consumption, CV text normalization, pure scoring engine invocation, knockout detection, versioned score persistence, atomic Redis ranking update, retry/commit handling. | HTTP serving, candidate-facing validation. |
| **Scoring engine** | `backend/internal/scoring` | Pure functions: skill normalization, `S`/`E`/`D`/`T` components, weights, rounding, breakdown. | I/O, databases, Kafka, Redis. |
| **PostgreSQL 16** | `smart-hiring-postgres:5432` | Authoritative jobs, applications, decisions, processing status, score/breakdown/version, durable `job_changes` subset. | CV binaries, ranking structures, event transport. |
| **MongoDB 7** | `smart-hiring-mongodb:27017` | Authoritative uploaded CV document and extracted text (logical collection `cvs`), keyed by `application_id`. | Application status, score, decision. |
| **Redis 7.2** | `smart-hiring-redis:6379` | Job/application caches, atomic email reservation, leaderboard/knocked-out ZSETs, counters, histogram, change sequence and Stream. | System of record; ranking is rebuildable from PostgreSQL. |
| **Kafka 3.7 (KRaft)** | `smart-hiring-kafka:9092` | Durable, ordered event log for `applications` (key `application_id`) and `rescore` (key `job_id`). | Source of truth for scores; events are replayable but not the canonical record. |
| **Docker Compose** | `infrastructure/docker-compose.yml` | Local PostgreSQL, MongoDB, Redis, Kafka, health checks and named volumes. | Application process supervision in production. |
| **Python tooling** | `scripts/` | Simulator, load harness, terminal watcher and demo data generation. | Runtime path of the product. |

### Deployment shape

```mermaid
flowchart TB
  subgraph Edge
    B["Browser"]
  end
  subgraph App["Application tier (stateless)"]
    A1["API replica 1"]
    A2["API replica n"]
    W1["Worker replica 1"]
    W2["Worker replica n"]
  end
  subgraph Data["Stateful tier"]
    PG[("PostgreSQL primary<br/>+ read replica")]
    MG[("MongoDB replica set")]
    RD[("Redis")]
    KF[("Kafka")]
  end
  B --> A1
  B --> A2
  A1 --> PG
  A2 --> PG
  A1 --> MG
  A2 --> MG
  A1 --> RD
  A2 --> RD
  A1 --> KF
  A2 --> KF
  KF --> W1
  KF --> W2
  W1 --> PG
  W2 --> PG
  W1 --> RD
  W2 --> RD
```

The API and worker are stateless and can be replicated. SSE connections are held per API replica; any replica can serve them because the change feed lives in Redis and the durable subset lives in PostgreSQL.

---

## 2. Request lifecycle

### 2.1 Create a job

1. `POST /api/v1/jobs` passes auth (when `AUTH=1`), CORS and body-size middleware.
2. The handler validates required fields, `required_skills`, `min_education`, `top_n` and that `weights` sum to `1.0 ± 0.01`.
3. `job_id` is used as supplied or generated from `time.Now().UnixMilli()`.
4. PostgreSQL inserts the job with `status=OPEN`, `version=1`; a unique `job_id` collision returns a validation/conflict error rather than overwriting.
5. The Redis `job:{job_id}` cache is set/invalidated and the API returns `201 {"status":"created","job_id":...,"version":1}`.
6. The job is immediately readable through routes 4, 5, 6 and 15.

There is no update or close route in contract v1. `JOB_CLOSED` is part of the stream vocabulary for a job status transition performed out-of-band (admin/SQL or a future route); do not invent an endpoint for the demo.

### 2.2 Submit an application

```mermaid
sequenceDiagram
  autonumber
  participant C as Candidate (React)
  participant A as Go API
  participant P as PostgreSQL
  participant R as Redis
  participant M as MongoDB
  participant K as Kafka
  participant W as Worker

  C->>A: POST /jobs/2001/applications (multipart CV)
  A->>P: SELECT job (must be OPEN)
  A->>R: SET dedup:job:2001:email:sara@... NX EX 300 (PENDING:token)
  alt email already reserved
    A-->>C: 409 DUPLICATE_APPLICATION
  end
  A->>P: INSERT application (QUEUED)
  A->>R: confirm reservation -> CONFIRMED:app_id (PERSIST)
  A->>M: store CV document (best effort)
  A->>K: publish application.submitted (key = application_id)
  A-->>C: 202 accepted
  K->>W: deliver event (at-least-once)
  W->>P: load job + application
  W->>W: score + knockout + version check
  W->>P: UPDATE applications SET SCORED/FAILED, score, breakdown, scored_version
  W->>R: EVAL apply_score.lua (ZSET, KO ZSET, counters, histogram, seq, XADD SCORED)
  R-->>W: seq (0 = stale/redelivery, do not emit)
  W->>R: XADD TOP_CHANGED when the top-N membership changes
```

Behavioural details:

- **JSON submissions** must carry `cv_text`; **multipart** submissions carry a `cv` file (`.pdf`, `.docx`, `.txt`, ≤ 10 MB) from which text is extracted. Empty extraction still accepts (`202`) and the worker later marks the application `FAILED`.
- **Idempotency**: an existing `application_id` with the same payload returns `202` and the existing record; no second event is published. The same `application_id` with a different payload is `409 CONFLICT`.
- **Email uniqueness**: Redis `SET NX EX 300` is the fast path; `UNIQUE (job_id, email)` in PostgreSQL is the final defence. Email is lower-cased and trimmed before both checks.
- **MongoDB is best effort**: a Mongo outage must not reject an application. `GET /applications/{application_id}` simply returns `"cv": null` if the document is missing.
- **Queue publish** happens after the database stub exists, so the candidate can poll route 8 immediately and never sees a false `404`.

### 2.3 Score an application

1. The worker consumes one `application.submitted` event from `applications` or one `job.rescore_requested` event from `rescore`.
2. It loads the job (requirements, weights, `version`) and the application (`cv_text`, skills, experience, education) from PostgreSQL.
3. The pure scoring engine normalizes skills (lowercase, trim, aliases), computes `S`, `E`, `D`, `T`, applies weights, clamps to `0..100`, rounds to two decimals and produces the breakdown.
4. Knockout is evaluated separately: missing any `must_have` skill sets `knocked_out=true`; the application is still stored and scored but excluded from the main leaderboard.
5. The worker writes one batched `UPDATE ... FROM (VALUES ...)` per batch with `processing_status`, `score`, `breakdown`, `matched_skills`, `missing_skills`, `knocked_out`, `scored_version` and `scored_at`. It never overwrites a row whose `scored_version` is newer.
6. It calls `cache.Client.ApplyScore`, which runs `cache/scripts/apply_score.lua` atomically. Lua rejects `version <= score_version`, so Kafka redelivery and stale rescore results are no-ops (return `0`).
7. A successful Lua call increments `job:{job_id}:seq`, appends to `job:{job_id}:changes` and invalidates `app:{application_id}`. The API tails that stream and pushes SSE frames.

### 2.4 Read the leaderboard

1. `GET /jobs/{job_id}/leaderboard` validates `limit` (≤ 100), `offset`, `decision`, `min_score` and `include_knocked_out`.
2. Normal path: `ZRANGE job:{job_id}:leaderboard <offset> <offset+limit-1>` (ascending because members are stored with negative scores), decode `{applied_at_ms}:{application_id}`, then hydrate display fields from PostgreSQL. The knocked-out ZSET is used when `include_knocked_out=true`.
3. Fallback path: if Redis is unavailable or the ZSET is missing, the handler runs the PostgreSQL query with identical ordering: `score DESC, applied_at ASC, application_id ASC`, excluding `knocked_out` by default. The response shape does not change.
4. Blind review redacts `name` in every recruiter view when `jobs.blind_review=true`; `application_id`, score, skills and decision stay visible.

### 2.5 Record a decision

1. `POST /jobs/{job_id}/applications/{application_id}/decision` validates the enum `NEW|SHORTLISTED|REJECTED|HIRED` and that the application belongs to the job.
2. PostgreSQL updates `decision` and `decision_note`.
3. The API appends `DECISION_CHANGED` to the Redis change stream and persists the same type in `job_changes`.
4. SSE subscribers receive `DECISION_CHANGED`; analytics/funnel queries read the new value on their next query.

### 2.6 Re-score

- `POST /jobs/{job_id}/rescore` increments the job's scoring version, returns `202 {"status":"accepted","job_id":...,"job_version":N}`, publishes `job.rescore_requested` with `application_id: null` and processes every application in batches.
- `POST /jobs/{job_id}/applications/{application_id}/score` publishes the same event shape with a non-null `application_id`.
- New results must carry a version strictly greater than the stored `scored_version`, otherwise `apply_score.lua` discards them. This is what makes rescoring idempotent and order-independent.
- When the last batch completes, the worker emits `RESCORE_COMPLETED` (stream + `job_changes`).

---

## 3. Data ownership matrix

| Data | Authoritative store | Derived copies | Rebuildable? | Notes |
|---|---|---|---|---|
| Job definition, requirements, weights, `top_n`, `blind_review`, `status`, `version` | **PostgreSQL `jobs`** | Redis `job:{job_id}` (TTL 1 h) | Yes, from PostgreSQL | Redis cache is invalidated on update/close. |
| Application identity (`application_id`, `job_id`, name, email, phone, location, skills, experience, education) | **PostgreSQL `applications`** | Redis `app:{application_id}` (TTL 30 min) | Yes | Email stored lowercase; `UNIQUE (job_id, email)`. |
| Processing status (`QUEUED`/`SCORED`/`FAILED`), score, breakdown, matched/missing skills, `knocked_out`, `scored_version` | **PostgreSQL `applications`** | Redis `app:{id}:score` hash; leaderboard/histogram/counters | Yes, by re-scoring | Lua state is a materialized view, not the record of truth. |
| Recruiter decision (`NEW`/`SHORTLISTED`/`REJECTED`/`HIRED`, note) | **PostgreSQL `applications`** | SSE/change stream events | Yes | Decision is never inferred from score. |
| CV binary, original filename, MIME type, size, extraction status, extracted text | **MongoDB `cvs`** (logical) | PostgreSQL `cv_text` (scoring copy), `cv_sha256` | CV binary is not rebuildable if Mongo is lost; scoring text can be rebuilt only from the CV | Postgres `cv_text` is the authoritative scoring input. |
| Leaderboard order | **Redis ZSET** (`job:{id}:leaderboard`, `job:{id}:knocked_out`) | — | **Yes**, from PostgreSQL `applications` | Fallback query preserves identical ordering. |
| Counters, histogram | **Redis hashes** (`counters`, `histogram`) | Stats/analytics read paths | Yes, by scanning PostgreSQL | Histogram buckets are `0`-`9` (10 equal bands). |
| Change sequence and stream | **Redis** (`job:{id}:seq`, `job:{id}:changes`) | SSE frames | Partly: the stream can be rebuilt for persisted types from `job_changes`; `APPLICATION_SCORED`/`SCORED` high-volume entries are not persisted in SQL | `APPLICATION_SCORED` is intentionally not in `job_changes`. |
| Durable change audit | **PostgreSQL `job_changes`** | Redis Stream can be repopulated for these types | Yes | Only `TOP_CHANGED`, `DECISION_CHANGED`, `JOB_UPDATED`, `RESCORE_COMPLETED`, `JOB_CLOSED`. |
| Submitted events / rescore requests | **Kafka topics** | In-memory queue in dev | Events are replayable while retention allows | Kafka is transport + replay log, not the score record. |
| Email reservation (in-flight) | **Redis** `dedup:...` (`PENDING`/`CONFIRMED`) | PostgreSQL unique constraint | Yes, for confirmed emails from `applications` | `PENDING` expires after 300 s; rollback deletes it. |

Rules that follow from the matrix:

- Never rank from MongoDB or Kafka.
- Never treat a Redis ZSET score as final; PostgreSQL `applications.score` is the record.
- Never delete a PostgreSQL application because a CV is missing in MongoDB.
- A Redis flush is a cache/ranking incident, not data loss.

---

## 4. Consistency strategy

### 4.1 Idempotency

| Layer | Mechanism | Effect |
|---|---|---|
| HTTP submission | `application_id` is the idempotency key | Replay with the same payload returns the existing `202`; no duplicate event. |
| Email uniqueness | Redis `SET NX EX` → `CONFIRMED`; PostgreSQL `UNIQUE (job_id,email)` | One application per email per job, even under a race. |
| Kafka delivery | At-least-once + key = `application_id` | Duplicates are possible and expected. |
| Scoring | `scored_version` + Lua `version <= oldVersion → 0` | Duplicate/stale results cannot change the ranking. |
| Change feed | Monotonic `INCR job:{id}:seq` | SSE `id:` is unique and replayable. |
| Decision | Last write wins per application; each change is appended | The latest decision is authoritative; history remains in the stream. |

### 4.2 Versioning

- `jobs.version` increments on rescore requests (and any future job mutation).
- `applications.scored_version` records which job version produced the current score.
- The scoring engine is deterministic for a given `(job_version, application content)` pair.
- A result with `version <= scored_version` is ignored by both PostgreSQL and Redis.
- Readers may see the previous score until the new one lands; this is expected and is why the API exposes `scored_version`.

### 4.3 Write ordering

For a score result the worker does:

1. `UPDATE applications ... WHERE application_id=$1 AND (scored_version IS NULL OR scored_version < $version)`.
2. `EVAL apply_score.lua` with the same version.
3. Append/emit `TOP_CHANGED` and `RESCORE_COMPLETED` when applicable.

If step 1 succeeds and step 2 fails, PostgreSQL is already correct; the retry re-runs Lua (which is idempotent). The leaderboard may briefly lag and the fallback query stays correct. If step 1 fails, the worker does not call Lua, so the ranking is never ahead of the database.

### 4.4 Retries and backoff

- Kafka consumer: bounded exponential backoff for transient errors; commit only after the handler returns success or a permanent classification (`FAILED` for unparseable CV, etc.).
- Redis calls: short timeout, retry twice; on continued failure, log and leave PostgreSQL authoritative; a reconciliation pass can rebuild the ZSET from `applications`.
- MongoDB writes: bounded retry then drop (best effort), preserving acceptance.
- HTTP clients: the candidate can retry submission with the same `application_id`; the frontend should persist the generated ID for the retry window.

### 4.5 Graceful degradation

| Dependency down | Submission | Reads | Live updates | Mitigation |
|---|---|---|---|---|
| Redis | Falls back to PostgreSQL unique constraint for duplicate detection; caches bypassed | Leaderboard uses PostgreSQL ordering; stats may query SQL | SSE unavailable → client polls `GET /changes` and `GET /leaderboard` | Rebuild ZSET from `applications`; alert on `PING` failures. |
| MongoDB | Accept; CV metadata missing | `cv: null`; scoring still uses PostgreSQL `cv_text` | Unaffected | Re-upload/re-extract out-of-band. |
| Kafka | If `auto` selected Kafka at startup and it fails, publish retries; otherwise the in-memory driver keeps scoring in-process. If the event cannot be queued, the row stays `QUEUED` and can be re-queued via route 12 | Unaffected | Unaffected | Run `QUEUE_DRIVER=memory` for demos; add a `QUEUED` sweeper in production. |
| PostgreSQL | Writes fail (`500 INTERNAL`); submission cannot be accepted | Most read routes fail | Stream may still replay Redis changes | Restore primary; do not accept writes until it is back. |
| Worker | `202` still returned; rows stay `QUEUED` | Status shows `QUEUED` | `STATS.queued` grows | Alert on consumer lag; scale worker replicas. |
| SSE connection | — | — | Browser reconnects automatically; replay from last `id` | Poll `/changes?after_seq=` as fallback. |

### 4.6 Fallback leaderboard

The PostgreSQL fallback is not an approximation. It uses the same sort key and the same filters:

```sql
SELECT application_id, name, score, matched_skills, missing_skills,
       years_experience, education, decision, knocked_out, applied_at
FROM applications
WHERE job_id = $1
  AND processing_status = 'SCORED'
  AND ($2 OR knocked_out = FALSE)
ORDER BY score DESC, applied_at ASC, application_id ASC
LIMIT $3 OFFSET $4;
```

The Redis ZSET stores `score = -round(score*100)` and member `applied_at_ms:application_id`, so ascending `ZRANGE` yields exactly the same order, including ties. `updated_at` in the response is the newest score/change timestamp available in the chosen path.

---

## 5. Scaling notes

| Dimension | Approach | Limit / caveat |
|---|---|---|
| API throughput | Stateless replicas behind a load balancer; HTTP keep-alive; streaming only on SSE routes | SSE connections consume a goroutine and buffer each. |
| Kafka ingest | Partition `applications` by `application_id`; scale consumer replicas up to partition count | Ordering is guaranteed per application, not globally. |
| Worker throughput | Batch score writes; one Lua call per result; parallel consumers | Redis and PostgreSQL become the bottleneck before CPU. |
| PostgreSQL | Index `idx_app_rank`; batched updates; read replica for analytics; partition `applications` by `job_id` for very large datasets | `OFFSET` paging degrades at deep offsets; prefer keyset paging for exports. |
| Redis | One ZSET per job; O(log N) inserts; pipeline leaderboard hydration; per-job hot keys | A single very hot job lives on one shard; consider job-level sharding only if measured. |
| MongoDB | Shard by `application_id`; GridFS or object storage for large binaries | CV documents are write-once; no transactional coupling to PostgreSQL. |
| SSE fan-out | Hub per API replica; fan-out from one Redis Stream reader to local subscribers | Cap connections per replica; send `STATS` every 10 s, heartbeat every 15 s. |
| CV parsing | Worker pool with size/time limits; reject >10 MB before parsing | Extraction is CPU-bound and the most likely cause of lag. |
| Backpressure | Return `202` fast; monitor `queued`; cap batch size (500 for HTTP, configurable for worker) | Never block the HTTP handler on scoring. |

### Capacity targets

These are the team's acceptance targets for the load harness (see [`testing.md`](testing.md)); they are not claims about measured results:

- Ingest burst: **5,000 applications/s** accepted with `202` (short burst, no scoring dependency).
- Sustained ingest: **1,000 applications/s** for 60 s with `p95 < 200 ms` on route 7.
- Scoring lag: **p95 < 2 s** from Kafka publish to `SCORED`.
- SSE: **100 concurrent subscribers** per job with full leaderboard updates.
- Error rate: **< 1%** non-2xx under load, excluding intentional 409s.

---

## 6. Failure modes

| Failure | Detection | User impact | Recovery |
|---|---|---|---|
| Duplicate email race | Redis reservation or PostgreSQL unique violation | One request gets `409 DUPLICATE_APPLICATION` | Correct by design; no repair. |
| Kafka event redelivered | Lua returns `0`; `scored_version` unchanged | None | None needed. |
| Stale rescore result arrives after a newer one | Version check in SQL/Lua | None | Discard. |
| Redis restarted/flushed | `PING` fails; ZSET missing | Leaderboard falls back to PostgreSQL; caches cold | Repopulate on demand or run a rebuild job. |
| Redis/PostgreSQL divergence | ZSET rank differs from SQL | Wrong rank until rebuilt | Re-score or rebuild ZSET from `applications`. |
| Worker crash mid-batch | Offset not committed; rows partly updated | Some `QUEUED`, some `SCORED` | Redelivery; idempotent updates fix the rest. |
| Kafka broker unavailable | Producer errors; consumer lag alert | New applications stay `QUEUED` | Restore broker; re-queue via route 12 or sweeper. |
| MongoDB unavailable | Write errors/logs | Accepted application has `cv: null` | Backfill CV document later; score unaffected. |
| PostgreSQL primary failover | Connection errors; health reports `postgres: down` | Writes fail; reads may fail | Failover, retry with backoff; do not acknowledge writes. |
| SSE proxy timeout | Browser `onerror` / reconnect | Brief stale leaderboard | `Last-Event-ID` replay, then poll fallback. |
| Malformed CV | Extraction returns empty | `202`, later `FAILED` | Candidate re-applies with a readable file. |
| Oversized/unsupported CV | Validation at upload | `413` / `415` | Client shows a clear error. |
| Clock skew between API and worker | Ties/`applied_at` look odd | Ranking tie-break may shift | Use database `now()` for persisted timestamps; NTP on hosts. |

---

## 7. SSE flow

### 7.1 Connect and replay

```mermaid
sequenceDiagram
  autonumber
  participant B as Browser (EventSource)
  participant A as Go API SSE handler
  participant R as Redis Stream
  participant P as PostgreSQL

  B->>A: GET /jobs/2001/stream?after_seq=41<br/>Last-Event-ID: 41
  A->>P: verify job exists (404 otherwise)
  A-->>B: event: STATS (immediate snapshot)
  A->>R: XRANGE job:2001:changes (42-0) +
  R-->>A: missed entries
  A-->>B: replay id/event/data for each entry
  loop live
    A->>R: XREAD BLOCK job:2001:changes $
    R-->>A: new entry (seq-0)
    A-->>B: id: seq / event: type / data: JSON
  end
  Note over A,B: heartbeat ": ping" every 15 s<br/>STATS every 10 s
```

Implementation rules:

- Every frame uses the change `seq` as `id:` and the type as `event:`. `data:` is one-line JSON.
- The replay cursor is `max(after_seq query param, Last-Event-ID header)`. `EventSource` sends `Last-Event-ID` automatically on reconnect.
- `STATS` is sent immediately on connect and then every 10 s. A `: ping` comment is sent every 15 s to keep proxies from closing idle connections.
- Event vocabulary: `TOP_CHANGED`, `APPLICATION_SCORED`, `DECISION_CHANGED`, `JOB_UPDATED`, `RESCORE_COMPLETED`, `JOB_CLOSED`, `STATS`. Lua writes the high-volume entry as `SCORED`; the API maps it to `APPLICATION_SCORED` on the wire.
- If the Redis Stream is unavailable, the handler can replay the persisted subset from `job_changes` and keep the connection open for `STATS`; the frontend must also support polling `/changes` and `/leaderboard`.
- Disconnects are normal. The client should not create a new `EventSource` on every render; keep one per job and let the browser reconnect.

### 7.2 Frontend handling

| Event | UI reaction |
|---|---|
| `TOP_CHANGED` | Reorder the leaderboard rows with a subtle highlight; keep scroll position when possible. |
| `APPLICATION_SCORED` | Update counters/queue badge; if `include_knocked_out`, move the row to the knocked-out section. |
| `DECISION_CHANGED` | Update the decision chip; refresh analytics lazily. |
| `JOB_UPDATED` | Refresh job header/requirements. |
| `RESCORE_COMPLETED` | Stop the "re-scoring" spinner and refresh the full board. |
| `JOB_CLOSED` | Disable candidate apply/recruiter actions for the job. |
| `STATS` | Update queued/scored/knocked-out badges and the top list; used as a drift corrector. |

The zero-build page served at `/dashboard/{job_id}` follows the same rules and is the reference implementation for the live demo.

---

## 8. Scoring formula

```text
score = 100 × (w_skills × S + w_experience × E + w_education × D + w_text × T)
```

| Component | Definition | Range |
|---|---|---|
| `S` (skills) | Sum of weights of required skills the candidate has ÷ sum of all required weights. Skills normalized (lowercase, trim, aliases: `golang→go`, `postgres→postgresql`, `k8s→kubernetes`, `js→javascript`); duplicates count once. | 0..1 |
| `E` (experience) | `min(1, years_experience / min_years_experience)`; `1` when `min_years_experience <= 0`. | 0..1 |
| `D` (education) | Ranks `NONE=0, HIGH_SCHOOL=1, BACHELOR=2, MASTER=3, PHD=4`; `1` when candidate rank ≥ required rank or requirement is `NONE`; otherwise `candidate_rank / required_rank`. | 0..1 |
| `T` (text similarity) | Jaccard similarity of normalized token sets of `cv_text` and `description + required skill names + nice_to_have_skills`. | 0..1 |
| `w_*` | Job `weights`, must sum to `1.0 ± 0.01`. | 0..1 |

`final_score` is clamped to `0..100` and rounded to two decimals. Component values are stored unrounded in `breakdown`; `final_score` is the rounded value.

### 8.1 Worked example

Seed job `2001` has required `python` weight 5 (`must_have`), `kafka` weight 3, `redis` weight 2; `min_years_experience=3`, `min_education=BACHELOR`; weights `0.5 / 0.2 / 0.1 / 0.2`.

Candidate **Mona Fathy** (seed `seed-2001-000002`):

| Component | Calculation | Value |
|---|---|---|
| `S` | has `python` (5) + `kafka` (3) + `redis` (2) = 10 of 10 required weight | `1.00` |
| `E` | `min(1, 6 / 3)` | `1.00` |
| `D` | BACHELOR rank 2 ≥ required BACHELOR rank 2 | `1.00` |
| `T` | Jaccard overlap 0.80 for this example | `0.80` |
| Weighted | `0.5×1.00 + 0.2×1.00 + 0.1×1.00 + 0.2×0.80 = 0.96` | |
| **Final** | `100 × 0.96` | **`96.00`** |

This matches `seed.sql` (`score = 96.00`, breakdown skills 1.0, experience 1.0, education 1.0, text 0.8) and ranks above Sara Ali (`71.50`) in the seed data.

### 8.2 Knockout and ties

- **Knockout**: if any `must_have` skill is missing, `knocked_out=true`; the application keeps its score but is written to `job:{job_id}:knocked_out` and excluded from the main leaderboard unless `include_knocked_out=true`. Seed example: Omar Hassan misses required `python`, so he is knocked out even though his other skills match.
- **Tie-break**: score DESC, then `applied_at` ASC (earlier applicant wins), then `application_id` ASC (stable final key). In Redis the member is `applied_at_ms:application_id`, zero-padded to 13 digits, so lexicographic member order matches the tie-break.
- **Redis score encoding**: `-round(score × 100)` makes ascending `ZRANGE` return highest score first. Ties at 96.00 both become `-9600`, then member order breaks the tie.

---

## 9. Related documents

- [`api-contract.md`](api-contract.md) — route/field source of truth.
- [`database-design.md`](database-design.md) — PostgreSQL schema, indexes and consistency rules.
- [`../cache/REDIS_KEY_MODEL.md`](../cache/REDIS_KEY_MODEL.md) — Redis keys, TTLs, reservation lifecycle.
- [`setup-guide.md`](setup-guide.md) — running the stack.
- [`testing.md`](testing.md) — how to verify the behaviours above.
