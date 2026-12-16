# Database Design (PostgreSQL)

PostgreSQL is the **authoritative SQL database** for Smart Hiring API v1. The contract in `smart hiring api.md` (project spec) is the source of truth: do not rename routes/fields.

## What this branch adds
- `backend/migrations/` — SQL migrations (golang-migrate compatible naming)
- `backend/migrations/seed.sql` — sample dev data
- this doc

The Postgres service itself is already defined in `infrastructure/docker-compose.yml` (branch `feat/docker-compose` / PR #2).

## Tables (spec-matched)

### `jobs`
- `job_id BIGINT PRIMARY KEY` (client-chosen)
- `title`, `description`, `location`, `remote`
- `requirements JSONB` (required_skills, nice_to_have_skills, min_years_experience, min_education)
- `weights JSONB` (skills/experience/education/text_similarity)
- `top_n`, `blind_review`, `status (OPEN|CLOSED)`, `version`, `closes_at`, timestamps

### `applications`
- `application_id VARCHAR(64) PRIMARY KEY` (idempotency key)
- `job_id` FK -> `jobs(job_id) ON DELETE CASCADE`
- candidate/CV: `name`, `email` (**lower-case**), `phone`, `location`, `cv_text`, `cv_sha256`, `skills[]`, `years_experience`, `education`
- scoring: `processing_status (QUEUED|SCORED|FAILED)`, `score`, `breakdown JSONB`, `matched_skills[]`, `missing_skills[]`, `knocked_out`, `scored_version`, `applied_at`, `scored_at`
- decision: `decision (NEW|SHORTLISTED|REJECTED|HIRED)`, `decision_note`
- `UNIQUE (job_id, email)` — one application per email per job (DB last line of defense; Redis `HSETNX` is fast path)

### `job_changes`
- `PRIMARY KEY (job_id, seq)` (per-job cursor)
- `type`, `payload JSONB`, `ts`
- Persist ONLY: `TOP_CHANGED`, `DECISION_CHANGED`, `JOB_UPDATED`, `RESCORE_COMPLETED`, `JOB_CLOSED`
- **Do NOT persist `APPLICATION_SCORED`** (high volume; spec keeps it in Redis/feed)

## Indexes
- `idx_app_rank` (`job_id, score DESC, applied_at ASC, application_id ASC`) WHERE `knocked_out = FALSE`
- `idx_app_decision` (`job_id, decision`)
- `idx_app_job_status` (`job_id, processing_status`)
- `idx_app_job_applied` (`job_id, applied_at DESC`)
- `idx_app_applied_desc` (`applied_at DESC, application_id ASC`) — fast cross-job chronological listing
- `idx_app_score_desc` (`score DESC NULLS LAST, applied_at ASC, application_id ASC`)
- `idx_app_job_score_all` (`job_id, score DESC NULLS LAST, applied_at ASC, application_id ASC`)
- `idx_app_email_applied` (`email, applied_at DESC`) — fast candidate status lookup by email
- `idx_jobs_status_updated` (`status, updated_at DESC`)
- `idx_job_changes_lookup` (`job_id, seq`)

## Consistency rules (backend/worker must follow)
- Same `application_id` replay => idempotent (no double count).
- Different `application_id` + same email (same job) => DB UNIQUE conflict -> API `409 DUPLICATE_APPLICATION`.
- After 202, insert `QUEUED` stub so GET application never 404.
- Score writes are batched (`UPDATE ... FROM (VALUES ...)`), never row-by-row.
- Never overwrite a newer `scored_version` with an older result.
- Ranking order: score DESC, applied_at ASC, application_id ASC.

## Run locally (uses repo docker-compose)

```bash
cp .env.example .env
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d
```

Connect:

```bash
docker exec -it smart-hiring-postgres psql -U postgres -d smart_hiring
```

## Apply migrations

Migrations are plain SQL in `backend/migrations/` (golang-migrate naming).

With golang-migrate:
```bash
migrate -path backend/migrations -database "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable" up
```

Or manually (in order) with psql:
```bash
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/000001_create_jobs.up.sql
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/000002_create_applications.up.sql
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/000003_create_job_changes.up.sql
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/000004_optimize_indexes.up.sql
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/000005_email_lookup_index.up.sql
```

## Seed

```bash
docker exec -i smart-hiring-postgres psql -U postgres -d smart_hiring < backend/migrations/seed.sql
```

## Smoke tests

```sql
-- ranked candidates
SELECT application_id, score, applied_at, decision
FROM applications
WHERE job_id = 2001 AND processing_status = 'SCORED' AND knocked_out = FALSE
ORDER BY score DESC, applied_at ASC, application_id ASC;

-- should fail (duplicate email, same job)
INSERT INTO applications (application_id, job_id, name, email, cv_text, cv_sha256, applied_at)
VALUES ('dup-email', 2001, 'Dup', 'sara.ali@example.com', 'cv', 'x', now());

-- should fail (idempotency replay)
INSERT INTO applications (application_id, job_id, name, email, cv_text, cv_sha256, applied_at)
VALUES ('seed-2001-000001', 2001, 'Replay', 'replay@example.com', 'cv', 'y', now());
```
