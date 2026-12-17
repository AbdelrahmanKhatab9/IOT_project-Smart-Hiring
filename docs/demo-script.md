# Demo Script — 10 Minutes

A live runbook for the Smart Hiring Platform. Use a **fresh job ID** (`4001`) for the staged flow and keep seeded job `2001` as a backup. Every command below is copy-pasteable; PowerShell users should use `curl.exe`, not the `curl` alias.

- [Pre-flight (T-60 min)](#pre-flight-t-60-min)
- [Timeline](#timeline)
- [Scene-by-scene commands](#scene-by-scene-commands)
- [Failure fallbacks](#failure-fallbacks)
- [Q&A cheat sheet](#qa-cheat-sheet)
- [Closing](#closing)

---

## Pre-flight (T-60 min)

| Check | Command | Expected |
|---|---|---|
| Docker running | `docker compose -f infrastructure/docker-compose.yml ps` | Four services `healthy` |
| Migrations + seed | `docker exec -it smart-hiring-postgres psql -U postgres -d smart_hiring -c "\dt"` | `jobs`, `applications`, `job_changes`; job 2001 exists |
| API up | `curl.exe -s http://localhost:8080/api/v1/health` | `status: ok`, four dependencies `ok` |
| Worker up | worker terminal shows subscribed to `applications` and `rescore` | No crash loop |
| Frontend up | open `http://localhost:5173` | Job list renders |
| SSE dashboard | open `http://localhost:8080/dashboard/2001` | `STATS` badge, no console errors |
| Kafka topics | `docker exec smart-hiring-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --list` | `applications`, `rescore` |
| Demo CV | `demo-sara.txt` exists in the working directory | 3 lines of text |
| Backup | screenshots/short recording of the dashboard and Redis output | Ready in a second tab |

**Terminals to prepare**

1. API logs (`go run ./cmd/api`).
2. Worker logs (`go run ./cmd/worker`).
3. Commands (`curl`, `docker exec`).
4. Browser: job list, dashboard, analytics.

**Pre-stage the demo CV**

**PowerShell**

```powershell
@"
Sara Ali
Backend engineer with 6 years of Python, Kafka, Redis, Docker and Kubernetes.
BSc Computer Science.
"@ | Set-Content -Path demo-sara.txt -Encoding utf8
```

**bash**

```bash
cat > demo-sara.txt <<'EOF'
Sara Ali
Backend engineer with 6 years of Python, Kafka, Redis, Docker and Kubernetes.
BSc Computer Science.
EOF
```

**Reset if the demo data is messy**

```bash
docker compose -f infrastructure/docker-compose.yml --env-file .env down -v
docker compose -f infrastructure/docker-compose.yml --env-file .env up -d
```

Then re-apply migrations/seed and restart API/worker. Do this **before** the audience arrives, never during the talk.

---

## Timeline

| Time | Scene | On screen | Message |
|---|---|---|---|
| 0:00-0:45 | Problem and pitch | Title slide / README | "Hiring teams drown in CVs; we rank them in real time." |
| 0:45-1:30 | Architecture | `docs/architecture.md` diagram | Go API, PostgreSQL, MongoDB, Redis, Kafka, worker, SSE. |
| 1:30-2:15 | Stack is healthy | Terminal + `/health` | Four dependencies, one command. |
| 2:15-3:00 | Recruiter creates a job | `POST /jobs` → `GET public` | Validation, weights, skills. |
| 3:00-3:45 | Candidate applies with CV | Multipart `POST` → `202` | Atomic dedup, queued immediately. |
| 3:45-4:30 | Data lands | PostgreSQL row + MongoDB doc | SQL is authoritative; Mongo stores the CV. |
| 4:30-5:15 | Event pipeline | Kafka topics + consumer group + worker log | At-least-once, idempotent scoring. |
| 5:15-6:00 | Ranking engine | Redis ZSET, counters, stream | Atomic Lua, score order, ties. |
| 6:00-6:45 | Live dashboard | Browser + SSE curl | Best match on top, no refresh. |
| 6:45-7:45 | Burst | 20-50 more candidates | Watch the board reorder live. |
| 7:45-8:30 | Decision + analytics | Detail UI, shortlist, charts | Human decision, not auto-reject. |
| 8:30-9:15 | Resilience | Stop Redis, fallback, restart | Graceful degradation. |
| 9:15-10:00 | Wrap + Q&A | Architecture slide | What we learned, what is next. |

---

## Scene-by-scene commands

### 0:00 — Pitch (45 s)

> "Recruiters receive hundreds of CVs per role. Today the shortlist is manual and stale. Smart Hiring Platform scores every application against the job requirements, ranks candidates the moment they apply, and streams the new order to a live dashboard. The recruiter still makes the decision — the system makes the ranking instant and explainable."

Say the stack in one breath: **Go API + worker, React, PostgreSQL, MongoDB, Redis, Kafka, SSE**.

### 0:45 — Architecture (45 s)

Show the Mermaid/ASCII diagram in [`architecture.md`](architecture.md#1-components-and-responsibilities). Trace one request with a finger:

`React → Go API → PostgreSQL (system of record) + MongoDB (CV) + Redis (dedup) → Kafka → worker → Redis ZSET → SSE → React`.

Mention the one rule that matters: **PostgreSQL is authoritative; Redis is a rebuildable materialized view**.

### 1:30 — Health (45 s)

```bash
curl.exe -s http://localhost:8080/api/v1/health
```

Expected:

```json
{"status":"ok","dependencies":{"postgres":"ok","redis":"ok","mongo":"ok","kafka":"ok"},"version":"1.0.0"}
```

Then:

```bash
docker compose -f infrastructure/docker-compose.yml ps --format "table {{.Name}}\t{{.Status}}"
```

Point out health checks and named volumes. One command starts the whole stack.

### 2:15 — Create a job (45 s)

Write the body to a file first; this avoids PowerShell quote mangling.

**PowerShell**

```powershell
@'
{
  "job_id": 4001,
  "title": "Senior Python Engineer",
  "description": "Build Kafka event pipelines and Redis-backed ranking services.",
  "location": "Cairo",
  "remote": true,
  "required_skills": [
    {"name": "python", "weight": 5, "must_have": true},
    {"name": "kafka", "weight": 3, "must_have": false},
    {"name": "redis", "weight": 2, "must_have": false}
  ],
  "nice_to_have_skills": ["docker", "kubernetes"],
  "min_years_experience": 3,
  "min_education": "BACHELOR",
  "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
  "top_n": 10,
  "blind_review": false
}
'@ | Set-Content -Path job.json -Encoding utf8
```

**bash**

```bash
cat > job.json <<'EOF'
{
  "job_id": 4001,
  "title": "Senior Python Engineer",
  "description": "Build Kafka event pipelines and Redis-backed ranking services.",
  "location": "Cairo",
  "remote": true,
  "required_skills": [
    {"name": "python", "weight": 5, "must_have": true},
    {"name": "kafka", "weight": 3, "must_have": false},
    {"name": "redis", "weight": 2, "must_have": false}
  ],
  "nice_to_have_skills": ["docker", "kubernetes"],
  "min_years_experience": 3,
  "min_education": "BACHELOR",
  "weights": {"skills": 0.5, "experience": 0.2, "education": 0.1, "text_similarity": 0.2},
  "top_n": 10,
  "blind_review": false
}
EOF
```

Create and read the public view:

```bash
curl.exe -s -X POST http://localhost:8080/api/v1/jobs -H "Content-Type: application/json" --data-binary "@job.json"
curl.exe -s http://localhost:8080/api/v1/jobs/4001/public
```

Show:

- `201 {"status":"created","job_id":4001,"version":1}`.
- Public view has skills and no `weights` (recruiter-only data stays private).

Optional 10-second validation moment: change weights to `0.9` and show `400 VALIDATION_ERROR`, then restore the file. Do not spend more than 10 seconds.

### 3:00 — Candidate applies (45 s)

```bash
curl.exe -s -X POST http://localhost:8080/api/v1/jobs/4001/applications \
  -F "name=Sara Ali" \
  -F "email=sara.ali@example.com" \
  -F "skills=python" -F "skills=kafka" -F "skills=redis" \
  -F "years_experience=6" \
  -F "education=MASTER" \
  -F "cv=@demo-sara.txt"
```

Copy the returned `application_id` into a shell variable (or just select it on screen).

Show `202`:

```json
{"status":"accepted","application_id":"app_...","job_id":4001,"processing_status":"QUEUED","score":null}
```

Then duplicate the exact submission with a new generated ID:

```bash
curl.exe -s -o dup.json -w "%{http_code}\n" -X POST http://localhost:8080/api/v1/jobs/4001/applications \
  -F "name=Duplicate Sara" -F "email=sara.ali@example.com" -F "cv_text=duplicate"
```

Say: **"409 before we touch the database, because Redis reserves the email atomically; the unique constraint in PostgreSQL is the last line of defence."**

Show the candidate status immediately:

```bash
curl.exe -s http://localhost:8080/api/v1/applications/<application_id>
```

`QUEUED` first, then `SCORED` within a second or two.

### 3:45 — PostgreSQL and MongoDB (45 s)

PostgreSQL — system of record:

```bash
docker exec -it smart-hiring-postgres psql -U postgres -d smart_hiring -c \
  "SELECT application_id, processing_status, score, scored_version, decision FROM applications WHERE job_id=4001 ORDER BY score DESC NULLS LAST;"
```

MongoDB — CV document (logical collection `cvs`; if the team renamed it, run `db.getCollectionNames()` first):

```bash
docker exec -it smart-hiring-mongodb mongosh -u root -p rootpassword --authenticationDatabase admin smart_hiring \
  --eval "db.cvs.findOne({application_id:'<application_id>'},{extracted_text:0})"
```

Say: **"SQL owns identity, status, score and decisions. Mongo owns the uploaded CV and extracted text. Losing Mongo must not lose the application."**

### 4:30 — Kafka pipeline (45 s)

```bash
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --list
docker exec -it smart-hiring-kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server localhost:9092 --describe --group smart-hiring-workers
```

Then show the worker terminal line for `application_id`, `job_id`, `job_version`, `score`.

Say: **"The API returns 202 after enqueueing. Scoring is async. Kafka is keyed by application_id, so per-candidate order is preserved; delivery is at-least-once, and the scoring version makes duplicates harmless."**

Optional: produce one message by hand to show the contract? Skip unless asked; it wastes time.

### 5:15 — Redis ranking (45 s)

```bash
docker exec -it smart-hiring-redis redis-cli ZRANGE job:4001:leaderboard 0 -1 WITHSCORES
docker exec -it smart-hiring-redis redis-cli HGETALL job:4001:counters
docker exec -it smart-hiring-redis redis-cli HGETALL job:4001:histogram
docker exec -it smart-hiring-redis redis-cli XRANGE job:4001:changes - + COUNT 3
```

Explain the member format:

```text
member = zero-padded applied_at_ms : application_id
score  = -round(score * 100)
```

Ascending `ZRANGE` therefore returns **score DESC, applied_at ASC, application_id ASC** — exactly the SQL fallback order. The negative encoding is deliberate.

Say: **"One Lua script updates the ZSET, knocked-out ZSET, counters, histogram, sequence and change stream in one atomic step. A stale version returns 0 and changes nothing."**

Optional: `HGETALL app:<application_id>:score` to show the per-application hash.

### 6:00 — Live dashboard (45 s)

Open `http://localhost:8080/dashboard/4001` and `http://localhost:5173/jobs/4001/live`.

In a second terminal, show the raw SSE frames:

```bash
curl.exe -N --max-time 8 http://localhost:8080/api/v1/jobs/4001/stream
```

Point at:

- First frame `event: STATS`.
- `id:` is the change sequence.
- `event: APPLICATION_SCORED` and `TOP_CHANGED`.
- Heartbeat comment `: ping`.

Say: **"SSE, not WebSocket: the server only pushes, EventSource reconnects for free, and `Last-Event-ID` replays the gap. The dashboard is a 200-line HTML page for the demo and the same stream powers the React board."**

### 6:45 — Live burst (60 s)

**PowerShell**

```powershell
1..20 | ForEach-Object {
  curl.exe -s -X POST http://localhost:8080/api/v1/jobs/4001/applications `
    -F "name=Demo Candidate $_" `
    -F "email=demo$_@example.com" `
    -F "skills=python" -F "skills=kafka" `
    -F "years_experience=$((Get-Random -Minimum 1 -Maximum 8))" `
    -F "education=BACHELOR" `
    -F "cv_text=Python Kafka Redis Docker engineer with backend experience." | Out-Null
}
```

**bash**

```bash
for i in $(seq 1 20); do
  curl -s -X POST http://localhost:8080/api/v1/jobs/4001/applications \
    -F "name=Demo Candidate $i" \
    -F "email=demo$i@example.com" \
    -F "skills=python" -F "skills=kafka" \
    -F "years_experience=$((i % 8 + 1))" \
    -F "education=BACHELOR" \
    -F 'cv_text=Python Kafka Redis Docker engineer with backend experience.' > /dev/null
done
```

While it runs, show:

```bash
curl.exe -s http://localhost:8080/api/v1/jobs/4001/stats
```

Point out the queue badge rising and then draining, `scored` increasing, the histogram moving. If a candidate lacks `python`, they are knocked out and excluded from the main board.

If `scripts/simulator.py` exists, use its documented command instead; the loop above has no hidden dependencies and is the safest stage fallback.

### 7:45 — Decision and analytics (45 s)

Open a candidate in the React app, show the breakdown bars (skills, experience, education, text similarity), matched/missing skills, and the CV excerpt.

Shortlist with a note via the UI. Then show the endpoint in a terminal:

```bash
# PowerShell
'{"decision":"SHORTLISTED","note":"Strong systems background"}' |
  Set-Content decision.json -Encoding utf8
curl.exe -s -X POST http://localhost:8080/api/v1/jobs/4001/applications/<application_id>/decision `
  -H "Content-Type: application/json" --data-binary "@decision.json"
```

```bash
# bash
curl -s -X POST http://localhost:8080/api/v1/jobs/4001/applications/<application_id>/decision \
  -H 'Content-Type: application/json' \
  -d '{"decision":"SHORTLISTED","note":"Strong systems background"}'
```

Show the funnel/analytics page updating. Say: **"The score is decision support. A human marks the decision, and every change is streamed and persisted."**

### 8:30 — Resilience (45 s)

Stop Redis:

```bash
docker stop smart-hiring-redis
```

Immediately call the leaderboard:

```bash
curl.exe -s "http://localhost:8080/api/v1/jobs/4001/leaderboard?limit=5"
```

Say: **"The endpoint falls back to PostgreSQL with the exact same ordering. The dashboard shows reconnecting and switches to polling. Ranking is a cache, not the source of truth."**

Restart Redis:

```bash
docker start smart-hiring-redis
```

The board reconnects; caches warm on demand. If this feels risky on the demo machine, show the fallback code/response from a screenshot instead and say so.

### 9:15 — Wrap (45 s)

Tie back to the course requirements: Go, React, SQL, NoSQL, caching, Kafka, APIs, UI/UX, GitHub issues. Mention the 29 issues, CI, test plan and security notes. Then Q&A.

---

## Failure fallbacks

| Failure | Symptom | What to do on stage | What to say |
|---|---|---|---|
| **Redis down** | Leaderboard error or dashboard polling | Run the fallback demo (8:30); `docker start smart-hiring-redis` | "PostgreSQL is authoritative; Redis is rebuildable." |
| **Kafka down** | Applications stay `QUEUED`; worker idle | Restart Kafka, or switch to `QUEUE_DRIVER=memory` and restart the API; re-queue via route 12 | "The queue driver is pluggable; memory mode keeps the demo path alive." |
| **Worker down** | `STATS.queued` grows | Restart worker; it resumes from committed offsets | "At-least-once consumption plus scoring versions makes replay safe." |
| **MongoDB down** | `cv: null` in detail | Continue with PostgreSQL score breakdown | "CV storage is best effort and never blocks acceptance." |
| **PostgreSQL down** | Writes fail, health reports down | Do not fake writes. Show the pre-recorded flow and explain recovery | "This is the system of record; we stop accepting writes rather than lose consistency." |
| **Frontend down** | React app fails to load | Use `http://localhost:8080/dashboard/4001` | "The SSE dashboard has no build step." |
| **Internet/projector** | Browser cannot reach localhost | Use local screenshots/recording | "The whole stack runs locally; here is the recorded run." |
| **Port 8080 taken** | API will not start | Restart on `HTTP_ADDR=:8081`; update the dashboard URL | Keep a note with the alternate URL. |
| **Demo data polluted** | Duplicate emails / weird scores | Use job `2001` seed or reset with `down -v` **before** the talk | Never reset during the talk. |

**Golden fallback:** seeded job `2001` + the zero-build dashboard + a saved screenshot set. It requires only PostgreSQL and the API.

---

## Q&A cheat sheet

### Why Kafka instead of calling the scorer directly?

- The API must return `202` fast; scoring is CPU-bound (CV parsing, tokenization).
- Kafka provides buffering, replay, consumer scaling and backpressure isolation.
- If the worker is down, applications are still accepted and ranked later.
- Events are keyed by `application_id`, preserving per-candidate order.
- The in-memory driver (`QUEUE_DRIVER=memory`) proves the queue is an interface, not a hard dependency.

### Why Redis sorted sets for the leaderboard?

- `ZADD`/`ZRANGE` are `O(log N)`; no full table sort per dashboard refresh.
- One ZSET per job; ranking and pagination are cheap.
- The member encodes the tie-break (`applied_at_ms:application_id`), so ordering is deterministic.
- Score is stored as `-round(score*100)`, so ascending range = highest score first.
- It is a **derived view**: PostgreSQL remains authoritative and the fallback query is identical.

### Why both PostgreSQL and MongoDB?

- PostgreSQL gives transactions, constraints, foreign keys, joins and the unique `(job_id, email)` guarantee — exactly what application status and decisions need.
- MongoDB fits the write-once CV document and extracted text without bloating the relational row or forcing a schema for every file type.
- CV storage is best effort: an accepted application survives a Mongo outage; it does not survive a PostgreSQL outage.

### Why SSE instead of WebSockets?

- The dashboard is one-way: server → browser. SSE is the simpler protocol.
- `EventSource` reconnects automatically and sends `Last-Event-ID`; replay is straightforward.
- It works over plain HTTP/2, through proxies, with no upgrade handshake.
- We would choose WebSockets if we needed bidirectional low-latency input; we do not.

### How is idempotency guaranteed?

- `application_id` is the idempotency key for submissions; same payload returns the existing `202`.
- Redis `SET NX EX` reserves the email; PostgreSQL `UNIQUE (job_id,email)` is the final guard.
- Kafka is at-least-once, so duplicates are expected.
- `scored_version` plus the Lua version check make duplicate and stale score results no-ops.
- SSE uses a monotonic sequence for replay without duplicates.

### What does the atomic Lua script actually do?

`cache/scripts/apply_score.lua` runs one `EVAL` that:

1. Rejects `version <= score_version` (returns `0`).
2. Updates the histogram/counters (removing the old contribution when re-scoring).
3. Moves the member between the main and knocked-out ZSETs.
4. Writes the per-application score hash and invalidates its JSON cache.
5. Increments `job:{id}:seq` and appends the change to the stream.
6. Computes the new top-N for the event payload.

No other client can see a half-applied score.

### How do you handle a late or stale score?

The worker writes with the job version that produced the result. PostgreSQL only updates if the incoming `scored_version` is newer. Redis applies the same check inside Lua. A late result is discarded — the newer score wins in both stores.

### What happens when Redis dies?

Submission falls back to the PostgreSQL unique constraint; caches are bypassed. The leaderboard handler runs the SQL query with the same ordering. SSE reconnects and the frontend polls `/changes` and `/leaderboard`. When Redis returns, caches warm on demand and the ZSET can be rebuilt from `applications`.

### How does blind review work?

`jobs.blind_review=true` makes the recruiter list/detail return `name`, `email`, `phone` and `location` as `null`. The candidate status route never returns identity anyway. The UI also refuses to render those fields, as defence in depth. Decisions and scores stay visible.

### Is the scoring biased or final?

The score is a transparent, weighted heuristic: required skills, experience, education and CV/job text overlap. It is decision support, not an automatic reject. Knockouts are shown, not silently discarded, and a human makes the final decision. We document the formula and limit the claims; real hiring needs validation, adverse-action review and bias testing.

### Why is there no job edit/close endpoint?

Contract v1 exposes 19 routes and none of them mutates a job after creation. We deliberately did not invent one. `JOB_CLOSED` is part of the event vocabulary for an out-of-band status transition; adding an admin route is a v2 change with contract review.

### Why no OCR for scanned CVs?

The contract accepts PDF/DOCX/TXT and extracts text. Scanned images produce empty text and the application is marked `FAILED` after acceptance, rather than blocking the candidate at upload. OCR is a future enhancement with cost and accuracy trade-offs.

### How would this scale?

Stateless API replicas; Kafka partitions by `application_id`; more workers up to partition count; batched PostgreSQL writes and read replicas for analytics; one ZSET per job; SSE fan-out per replica; object storage for CVs at larger scale. The bottleneck order is Redis/PostgreSQL before CPU.

### What was the hardest part?

Pick a real one: atomic email dedup under concurrency, keeping Redis and PostgreSQL in the same order including ties, or SSE replay without gaps. Explain the test that proves it, not just the design.

### What would you do with two more weeks?

Job edit/close and audit history, real recruiter auth (OIDC), OCR, cursor pagination for exports, OpenTelemetry metrics, a reconciliation job for the ZSET, and bias/quality evaluation on labelled hiring data.

---

## Closing

> "The platform accepts thousands of CVs, scores them asynchronously, ranks them atomically in Redis, and streams the result to a live dashboard. PostgreSQL owns the truth, MongoDB owns the documents, Kafka owns the work, and Redis owns the speed. The recruiter keeps the decision."

Then stop talking and take questions.
