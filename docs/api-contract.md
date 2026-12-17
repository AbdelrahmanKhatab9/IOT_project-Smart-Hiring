# Smart Hiring API — Implementation Contract (v1)

This document is the **single source of truth** for the backend, frontend, tests and demo scripts in
this repository. It refines `smart hiring api.md` into the exact shapes implemented here. If code and
this document disagree, the document wins and the code must be fixed.

- Base URL: `http://localhost:8080/api/v1`
- Dashboard HTML: `http://localhost:8080/dashboard/{job_id}`
- Content type: `application/json` (except CV upload = `multipart/form-data`, stream = `text/event-stream`)
- All timestamps: ISO-8601 UTC (`2026-01-01T10:00:00Z`)
- IDs: `job_id` is a client-supplied integer (int64). `application_id` is a client-supplied string (<=64 chars);
  when omitted the server generates one (`app_<uuid>`).
- Money-free, UTF-8, no envelope on success responses except the documented shapes.

## Authentication

Disabled by default. When the server runs with `AUTH=1`, every recruiter route requires:

```
X-API-Key: <API_KEY>
```

Unauthorized requests return `401` with `{"error":{"code":"UNAUTHORIZED",...}}`.
Public (candidate) routes stay open: `GET /jobs/{job_id}/public`, `POST /jobs/{job_id}/applications`,
`GET /applications/{application_id}`, `GET /health`, `GET /dashboard/{job_id}` and every SSE/asset route.

## Error format

Every non-2xx JSON response:

```json
{ "error": { "code": "VALIDATION_ERROR", "message": "weights must sum to 1.0", "details": ["..."] } }
```

| HTTP | code | when |
|---|---|---|
| 400 | `VALIDATION_ERROR` | malformed body / invalid or missing fields |
| 401 | `UNAUTHORIZED` | `AUTH=1` and missing/invalid `X-API-Key` |
| 403 | `JOB_CLOSED` | action not allowed on a closed job |
| 404 | `NOT_FOUND` | job or application does not exist |
| 409 | `DUPLICATE_APPLICATION` | same email already applied to the same job |
| 409 | `CONFLICT` | idempotency collision with different payload |
| 413 | `PAYLOAD_TOO_LARGE` | CV upload > 10 MB |
| 415 | `UNSUPPORTED_MEDIA_TYPE` | CV is not PDF/DOCX/TXT |
| 500 | `INTERNAL` | unexpected server error |

## Domain objects

### Job

```json
{
  "job_id": 2001,
  "title": "Senior Backend Engineer",
  "description": "Build high-throughput event pipelines with Kafka and Redis.",
  "location": "Cairo",
  "remote": true,
  "requirements": {
    "required_skills": [
      { "name": "go", "weight": 5, "must_have": true },
      { "name": "kafka", "weight": 3, "must_have": false }
    ],
    "nice_to_have_skills": ["docker", "kubernetes"],
    "min_years_experience": 3,
    "min_education": "BACHELOR"
  },
  "weights": { "skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2 },
  "top_n": 10,
  "blind_review": false,
  "status": "OPEN",
  "version": 1,
  "applications_count": 42,
  "closes_at": null,
  "created_at": "2026-01-01T10:00:00Z",
  "updated_at": "2026-01-01T10:00:00Z"
}
```

Create also accepts the **flat** form (`required_skills`, `nice_to_have_skills`,
`min_years_experience`, `min_education` at the top level) and an optional `weights` object.

Rules:
- `title` and `description` required, non-blank.
- `required_skills` non-empty; each `name` non-blank; `weight` > 0; `must_have` optional (default false).
- `weights` must be present on create (defaults ARE applied only for missing keys) and sum to 1.0 ± 0.01.
- `min_education` ∈ `NONE|HIGH_SCHOOL|BACHELOR|MASTER|PHD`.
- `top_n` ∈ 1..100 (default 10). `status` defaults `OPEN`.

### Application (recruiter view)

```json
{
  "application_id": "app_9f2...",
  "job_id": 2001,
  "name": "Sara Ali",
  "email": "sara.ali@example.com",
  "phone": "+20100000000",
  "location": "Cairo",
  "skills": ["go", "redis"],
  "years_experience": 4,
  "education": "BACHELOR",
  "processing_status": "QUEUED",
  "score": null,
  "breakdown": null,
  "matched_skills": null,
  "missing_skills": null,
  "knocked_out": false,
  "decision": "NEW",
  "decision_note": null,
  "scored_version": null,
  "applied_at": "2026-01-01T10:00:00Z",
  "scored_at": null,
  "cv": {
    "original_filename": "sara.pdf",
    "file_type": "application/pdf",
    "size_bytes": 91234,
    "extraction_status": "SUCCESS",
    "excerpt": "Backend engineer, 4 years..."
  }
}
```

`cv` comes from MongoDB and may be `null` if the document was not stored. `excerpt` is the first
400 characters of `extracted_text`.

### Score breakdown

```json
{
  "skills": 0.95,
  "experience": 1.0,
  "education": 1.0,
  "text_similarity": 0.75,
  "weights": { "skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2 },
  "final_score": 91.5
}
```

Component values are 0..1; `final_score` is 0..100 rounded to 2 decimals.

## Scoring algorithm

```
score = 100 * (w_s * S + w_e * E + w_d * D + w_t * T)
```

- **S (skills)**: sum of weights of required skills the candidate has ÷ sum of all required weights.
  Skills are normalized (lowercase, trimmed, aliases such as `golang→go`, `postgres→postgresql`,
  `k8s→kubernetes`, `js→javascript`). Duplicates count once.
- **Knockout**: if a candidate misses any required skill with `must_have = true`, the application is
  still stored + scored, but `knocked_out = true` and it is excluded from the main leaderboard.
- **E (experience)**: `min(1, years / min_years_experience)`; `1` when `min_years_experience <= 0`.
- **D (education)**: rank `NONE=0, HIGH_SCHOOL=1, BACHELOR=2, MASTER=3, PHD=4`.
  `1` when candidate rank ≥ required rank or requirement is `NONE`; otherwise `candidate/required`.
- **T (text similarity)**: Jaccard similarity of normalized token sets of `cv_text` and
  `description + required skills + nice-to-have skills`.

The engine is pure and lives in `backend/internal/scoring` so it can be unit-tested without
databases, Kafka or Redis.

## Endpoints (19 JSON routes + dashboard + stream)

### 1. `GET /health`
Public. Checks dependencies; a failing optional dependency is reported but keeps HTTP 200.

```json
{ "status": "ok", "dependencies": { "postgres": "ok", "redis": "ok", "mongo": "ok", "kafka": "ok" }, "version": "1.0.0" }
```

### 2. `GET /stats`
Recruiter. Global counters.

```json
{ "jobs": 3, "open_jobs": 2, "applications": 1200, "queued": 12, "scored": 1180, "failed": 8, "uptime_seconds": 512 }
```

### 3. `POST /jobs`
Recruiter. `201`.

Request: job object (see above). `job_id` optional; server picks `time.Now().UnixMilli()` if missing.

```json
{ "status": "created", "job_id": 2001, "version": 1 }
```

### 4. `GET /jobs`
Recruiter. Query: `status=OPEN|CLOSED`, `search`, `limit` (default 50, max 200), `offset`.

```json
{ "jobs": [ { ...job... } ], "count": 1, "total": 1, "limit": 50, "offset": 0 }
```

### 5. `GET /jobs/{job_id}`
Recruiter. Full job object. `404` when missing.

### 6. `GET /jobs/{job_id}/public`
Public candidate view. Same as job object minus `weights` and recruiter-only fields, plus
`required_skills` list with `must_have`.

```json
{
  "job_id": 2001, "title": "Senior Backend Engineer", "description": "...",
  "location": "Cairo", "remote": true, "status": "OPEN",
  "required_skills": [{ "name": "go", "weight": 5, "must_have": true }],
  "nice_to_have_skills": ["docker"], "min_years_experience": 3, "min_education": "BACHELOR",
  "closes_at": null
}
```

### 7. `POST /jobs/{job_id}/applications`
Public. Accepts **either** `application/json` **or** `multipart/form-data`.

JSON body:

```json
{
  "application_id": "optional-id",
  "name": "Sara Ali",
  "email": "sara@example.com",
  "phone": "+2010...",
  "location": "Cairo",
  "cv_text": "raw CV text (required for JSON submissions)",
  "skills": ["go", "redis"],
  "years_experience": 4,
  "education": "BACHELOR",
  "applied_at": "2026-01-01T10:00:00Z"
}
```

Multipart fields: same names, plus file part `cv` (`.pdf`, `.docx`, `.txt`; <= 10 MB). `skills` may be
repeated fields or a JSON array string. If `cv_text` is absent it is extracted from the file; if
extraction yields nothing the application is still accepted (`202`) and later marked `FAILED` by the worker.

Behaviour:
1. Validate the job exists and is `OPEN` (else `404` / `403 JOB_CLOSED`).
2. Reserve the email atomically in Redis (fast duplicate check) → `409 DUPLICATE_APPLICATION`.
3. Insert a `QUEUED` row in PostgreSQL (unique `(job_id,email)` is the last line of defence).
4. Store the CV document in MongoDB (best-effort, never blocks acceptance).
5. Publish an `applications` event to Kafka (or the in-memory queue).
6. Return immediately.

Replays with the **same** `application_id` are idempotent: return `202` with the existing record and
do not publish another event.

```json
{
  "status": "accepted",
  "application_id": "app_9f2...",
  "job_id": 2001,
  "processing_status": "QUEUED",
  "score": null
}
```

### 8. `GET /applications/{application_id}`
Public candidate status view.

```json
{
  "application_id": "app_9f2...",
  "job_id": 2001,
  "processing_status": "SCORED",
  "score": 91.5,
  "breakdown": { ...score breakdown... },
  "decision": "SHORTLISTED",
  "applied_at": "2026-01-01T10:00:00Z",
  "scored_at": "2026-01-01T10:00:03Z"
}
```

When blind review is enabled, `decision` is still shown but candidate identity is never exposed
on this route (it never returns name/email anyway).

### 9. `POST /jobs/{job_id}/applications/batch`
Recruiter. JSON body `{ "applications": [ ...same as route 7 JSON... ] }` (max 500). Each item is
processed independently; partial success is normal. `202`.

```json
{
  "accepted": 48, "rejected": 2,
  "results": [
    { "application_id": "a1", "status": "accepted" },
    { "application_id": "a2", "status": "rejected", "error": "DUPLICATE_APPLICATION" }
  ]
}
```

### 10. `GET /jobs/{job_id}/applications`
Recruiter. Query: `search` (name/email), `decision`, `processing_status`, `min_score`, `max_score`,
`include_knocked_out` (default false), `sort` (`score|applied_at|name`, default `score`), `order`
(`asc|desc`, default `desc`), `limit` (default 50, max 200), `offset`.

```json
{ "job_id": 2001, "items": [ { ...application... } ], "total": 120, "limit": 50, "offset": 0 }
```

When blind review is on, `name`, `email`, `phone` and `location` are `null` in every recruiter view.

### 11. `GET /jobs/{job_id}/applications/{application_id}`
Recruiter. Full application (with `cv`). `404` if the application does not belong to the job.

### 12. `POST /jobs/{job_id}/applications/{application_id}/score`
Recruiter. Re-queues a single application for scoring. `202`.

```json
{ "status": "queued", "application_id": "app_9f2...", "job_id": 2001 }
```

### 13. `POST /jobs/{job_id}/rescore`
Recruiter. Re-scores **all** applications of the job (e.g. after requirements changed). `202`.

```json
{ "status": "accepted", "job_id": 2001, "job_version": 2 }
```

Emits `RESCORE_COMPLETED` when the worker finishes.

### 14. `POST /jobs/{job_id}/applications/{application_id}/decision`
Recruiter.

```json
{ "decision": "SHORTLISTED", "note": "Strong systems background" }
```

`decision` ∈ `NEW|SHORTLISTED|REJECTED|HIRED`. `200`:

```json
{ "status": "updated", "application_id": "app_9f2...", "decision": "SHORTLISTED" }
```

Emits `DECISION_CHANGED` (also persisted in `job_changes`).

### 15. `GET /jobs/{job_id}/leaderboard`
Recruiter + dashboard. Query: `limit` (default `top_n`, max 100), `offset`, `include_knocked_out`
(default false), `decision`, `min_score`.

```json
{
  "job_id": 2001,
  "blind_review": false,
  "items": [
    {
      "rank": 1,
      "application_id": "app_9f2...",
      "name": "Sara Ali",
      "score": 96.5,
      "matched_skills": ["go", "kafka"],
      "missing_skills": ["redis"],
      "years_experience": 5,
      "education": "MASTER",
      "decision": "NEW",
      "knocked_out": false,
      "applied_at": "2026-01-01T10:00:00Z"
    }
  ],
  "total": 120,
  "updated_at": "2026-01-01T10:00:05Z"
}
```

Order: score DESC, then `applied_at` ASC, then `application_id` ASC. Knocked-out candidates are
excluded unless `include_knocked_out=true`. If Redis is unavailable the handler falls back to a
PostgreSQL query with identical ordering.

### 16. `GET /jobs/{job_id}/changes`
Recruiter. Query: `after_seq` (default 0), `limit` (default 100, max 500).

```json
{
  "job_id": 2001,
  "changes": [
    { "seq": 12, "type": "TOP_CHANGED", "payload": { "top": ["app_9f2..."] }, "ts": "2026-01-01T10:00:05Z" }
  ],
  "last_seq": 12
}
```

### 17. `GET /jobs/{job_id}/stream` (SSE)
Recruiter + dashboard. `text/event-stream`. Supports `?after_seq=` and the `Last-Event-ID` header
(reconnection). Every message uses the change `seq` as `id:` and the change type as `event:`.

```
id: 12
event: TOP_CHANGED
data: {"seq":12,"type":"TOP_CHANGED","job_id":2001,"payload":{"top":["app_9f2..."]},"ts":"2026-01-01T10:00:05Z"}

event: STATS
data: {"job_id":2001,"queued":3,"scored":120,"knocked_out":4,"top":["app_9f2..."]}
```

`STATS` is pushed immediately on connect and then every 10 s. A comment heartbeat (`: ping`) is sent
every 15 s. Event types: `TOP_CHANGED`, `APPLICATION_SCORED`, `DECISION_CHANGED`, `JOB_UPDATED`,
`RESCORE_COMPLETED`, `JOB_CLOSED`, `STATS`.

### 18. `GET /jobs/{job_id}/stats`
Recruiter.

```json
{
  "job_id": 2001,
  "applications": { "total": 120, "queued": 3, "scored": 117, "failed": 0 },
  "decisions": { "NEW": 100, "SHORTLISTED": 12, "REJECTED": 8, "HIRED": 0 },
  "score_histogram": { "0": 1, "1": 2, "5": 20, "...": 0 },
  "average_score": 71.4,
  "knocked_out": 4,
  "top": [ { "rank": 1, "application_id": "app_9f2...", "score": 96.5 } ],
  "skills": { "go": 80, "kafka": 40 },
  "updated_at": "2026-01-01T10:00:05Z"
}
```

### 19. `GET /jobs/{job_id}/analytics`
Recruiter. Funnel + histogram + skill coverage + score bands.

```json
{
  "job_id": 2001,
  "funnel": { "applied": 120, "scored": 117, "shortlisted": 12, "hired": 0 },
  "score_histogram": { "0": 1, "1": 2, "5": 20 },
  "skills": { "go": 80, "kafka": 40 },
  "average_score": 71.4,
  "median_score": 70.2,
  "education_mix": { "BACHELOR": 60, "MASTER": 30 },
  "updated_at": "2026-01-01T10:00:05Z"
}
```

### Dashboard
`GET /dashboard/{job_id}` → small HTML page (no build step) that shows the live leaderboard and
subscribes to the SSE stream. Used for the live demo and by `scripts/watch.py`-style tooling.

## Event contracts

### Kafka topic `applications` (key = `application_id`)
```json
{
  "event": "application.submitted",
  "job_id": 2001,
  "application_id": "app_9f2...",
  "job_version": 1,
  "candidate": { "name": "Sara Ali", "email": "sara@example.com" },
  "cv_text": "Backend engineer with 4 years...",
  "skills": ["go", "redis"],
  "years_experience": 4,
  "education": "BACHELOR",
  "received_at": "2026-01-01T10:00:00Z"
}
```

### Kafka topic `rescore` (key = `job_id`)
```json
{ "event": "job.rescore_requested", "job_id": 2001, "job_version": 2, "application_id": null, "requested_at": "2026-01-01T10:00:00Z" }
```

`application_id` is present (non-null) for single-application re-scoring.

### Redis change feed
- `job:{job_id}:seq` — integer cursor (INCR).
- `job:{job_id}:changes` — Redis Stream; each entry ID is `{seq}-0` and carries `type` plus
  type-specific fields (`application_id`, `score`, `job_version`, `top`, `decision`, ...).
- Scores are applied atomically by `cache/scripts/apply_score.lua` (sorted sets, histogram, counters,
  seq + stream, cache invalidation).

## Demo credentials / flags

| Variable | Default | Meaning |
|---|---|---|
| `AUTH` | `0` | enable recruiter API-key auth |
| `API_KEY` | `dev-recruiter-key` | key checked when `AUTH=1` |
| `QUEUE_DRIVER` | `auto` | `auto` → Kafka if brokers configured, else in-memory |
| `AUTO_MIGRATE` | `true` | apply SQL migrations on API startup |

## Example flow

```bash
curl -s -X POST localhost:8080/api/v1/jobs -H 'Content-Type: application/json' -d '{
  "job_id": 2001, "title": "Senior Backend Engineer", "description": "Kafka, Redis, Go",
  "required_skills": [{"name":"go","weight":5,"must_have":true},{"name":"kafka","weight":3}],
  "min_years_experience": 3, "min_education": "BACHELOR",
  "weights": {"skills":0.5,"experience":0.2,"education":0.1,"text_similarity":0.2}
}'

curl -s -X POST localhost:8080/api/v1/jobs/2001/applications \
  -F name='Sara Ali' -F email='sara@example.com' -F skills='go,redis' \
  -F years_experience=5 -F education='MASTER' -F cv=@sara.pdf

curl -s localhost:8080/api/v1/jobs/2001/leaderboard
curl -sN localhost:8080/api/v1/jobs/2001/stream
```
