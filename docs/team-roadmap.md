# Team Roadmap

Practical delivery plan for the 6-person team building the Smart Hiring Platform over 8 weeks. The issue numbers and milestone mapping here are the same as [`issue-backlog.md`](issue-backlog.md); the contract in [`api-contract.md`](api-contract.md) is frozen.

- [1. Team and ownership](#1-team-and-ownership)
- [2. Branch strategy](#2-branch-strategy)
- [3. Commit conventions](#3-commit-conventions)
- [4. Pull request rules](#4-pull-request-rules)
- [5. Milestones M0-M4](#5-milestones-m0-m4)
- [6. Weekly plan](#6-weekly-plan)
- [7. Dependency graph](#7-dependency-graph)
- [8. Definition of done](#8-definition-of-done)
- [9. Working agreement and risks](#9-working-agreement-and-risks)

---

## 1. Team and ownership

| Member | Role | Primary ownership | Issues | Review focus |
|---|---|---|---|---|
| **Member 1** | Backend Architect / Lead | API bootstrap, config, PostgreSQL access, jobs API, submission/idempotency, application reads, change feed/SSE, integration | #1, #2, #6, #7, #8, #16 | `backend/`, contract compliance, API errors |
| **Member 2** | Frontend / UI-UX | React scaffold, recruiter console, candidate apply form, live dashboard, application detail, analytics UI | #20-#25 | `frontend/`, UX states, accessibility |
| **Member 3** | Database | Schema, constraints, indexes, migrations, seed, leaderboard fallback SQL, stats/analytics SQL | #4, #5, #15, #18 | `backend/migrations/`, query plans |
| **Member 4** | Kafka / Scoring | Producer/contracts, consumer/worker, scoring engine, knockout/versioning, decisions | #9, #10, #11, #12, #19 | `backend/internal/scoring`, `backend/internal/queue` |
| **Member 5** | Redis / Infrastructure | Compose stack, atomic ranking, caches/dedup, rescore flow, change-feed infrastructure | #3, #13, #14, #17 | `cache/`, `infrastructure/`, Lua scripts |
| **Member 6** | QA / Docs | Test suite and CI, load harness, documentation pack, release/demo hardening | #26-#29 | `docs/`, `.github/`, test coverage |

Replace placeholder handles (`@member1-backend` … `@member6-qa`) with real GitHub usernames in [`.github/CODEOWNERS`](../.github/CODEOWNERS) and [`issue-backlog.md`](issue-backlog.md).

### Ownership rules

- Every file has exactly one owning member; the owner is the default reviewer.
- **Shared contract files** (`docs/api-contract.md`, `docs/database-design.md`) are changed only with all-member review, because every layer depends on them.
- Owner approves changes in their area even if someone else authored them.
- Cross-area work is normal; open a draft PR early and tag the owner for direction.
- Nobody merges their own PR without one approval.

---

## 2. Branch strategy

Trunk-based development with short-lived branches from `main`. `main` must always be demo-able after M0.

```text
main ──●──────●──────●──────●──────●──────●────▶  (protected, squash merges only)
        \      \      \      \      \
         ●──●   ●──●   ●──●   ●──●   ●──●        feature branches (< 3 days)
```

### Branch naming

```text
<type>/<issue-number>-<short-slug>
```

| Type | Use for | Example |
|---|---|---|
| `feat/` | New user-visible capability | `feat/7-submit-application` |
| `fix/` | Defect repair | `fix/15-leaderboard-tie-order` |
| `docs/` | Documentation only | `docs/28-docs-pack` |
| `test/` | Tests and fixtures | `test/26-test-suite` |
| `chore/` | Tooling, CI, dependencies | `chore/3-compose-hardening` |
| `refactor/` | Internal cleanup, no behaviour change | `refactor/11-scoring-engine` |

Rules:

1. Branch from up-to-date `main`; rebase on `main` if the PR lives longer than a day.
2. One issue per branch; if scope grows, split the issue/PR.
3. Keep branches under ~3 days; open a draft PR on day one.
4. Never force-push a branch after review comments without telling the reviewer.
5. Delete the branch after merge.
6. No direct pushes to `main` after the M0 bootstrap commit.

### Release branches

At M4, cut `release/v1.0` from `main` for the demo. Only fixes and documentation go there; `main` continues.

---

## 3. Commit conventions

Use [Conventional Commits](https://www.conventionalcommits.org/): `<type>(<scope>): <summary>`.

| Type | Meaning | Example |
|---|---|---|
| `feat` | New behaviour | `feat(api): add idempotent application submission (#7)` |
| `fix` | Bug fix | `fix(cache): reject stale score versions (#13)` |
| `docs` | Documentation only | `docs(architecture): add failure-mode table (#28)` |
| `test` | Tests/fixtures | `test(scoring): cover skill aliases and knockout (#11)` |
| `refactor` | No behaviour change | `refactor(worker): extract batch writer (#12)` |
| `perf` | Performance | `perf(redis): pipeline leaderboard hydration (#15)` |
| `chore` | Tooling/dependencies | `chore(ci): cache Go modules (#26)` |
| `ci` | CI/CD changes | `ci: add frontend build job (#26)` |
| `build` | Build system | `build(compose): pin Kafka 3.7.0 (#3)` |

Scopes: `api`, `worker`, `scoring`, `cache`, `db`, `ui`, `sse`, `infra`, `ci`, `docs`, `test`.

Rules:

- Subject in imperative mood, ≤ 72 characters, no trailing period.
- Reference the issue in the subject or body: `(#7)`.
- Explain **why** in the body for non-trivial changes; include trade-offs.
- One logical change per commit; do not mix formatting with behaviour.
- Never commit `.env`, credentials, dumps, `node_modules/`, binaries or large CV samples.

---

## 4. Pull request rules

### Before opening

- [ ] Branch is rebased on `main`.
- [ ] `go build ./...`, `go test ./...` (backend), `npm run build` (frontend) pass locally.
- [ ] New/changed behaviour has tests or a documented manual verification.
- [ ] Docs updated (`README`, `docs/`, `api-contract` only by agreement).
- [ ] No secrets, no debug prints, no commented-out code.
- [ ] Migrations include both `.up.sql` and `.down.sql`.

### PR description

Use [`.github/PULL_REQUEST_TEMPLATE.md`](../.github/PULL_REQUEST_TEMPLATE.md):

- Summary of the change and screenshots for UI work.
- `Closes #<issue>` for the primary issue; `Refs #<issue>` for related work.
- Type: feature / fix / docs / test / chore / refactor.
- Verification commands and results (state clearly if something was not run).
- Risk, rollout and rollback notes.

### Review and merge

| Rule | Detail |
|---|---|
| Size | Target ≤ 400 changed lines (excluding generated files); split if larger. |
| Approval | At least **1** approval; the area owner must approve changes in their area. |
| CI | `backend`, `cache` and `frontend` jobs green. |
| Contract | API/field changes require approval from Members 1, 3 and 4. |
| Merge | **Squash and merge** only; the squash title follows Conventional Commits and includes the issue number. |
| Branch | Delete after merge. |
| Review SLA | First response within **24 h** on working days. |
| Stale PR | Rebase and re-request review after 48 h without activity. |

### Code review checklist

- Correctness against the contract (status codes, field names, enum values).
- Error paths: duplicate email, closed job, knockout, stale version, missing dependency.
- No PII in logs; blind review redaction preserved.
- Timeouts/contexts on every DB, Redis, Kafka and HTTP call.
- Tests exercise the behaviour, not just the happy path.
- Naming consistent: `job_id`, `application_id`, `QUEUED/SCORED/FAILED`, `NEW/SHORTLISTED/REJECTED/HIRED`.

---

## 5. Milestones M0-M4

Milestone titles are used verbatim by the issue script: `M0 Foundation`, `M1 Intake Pipeline`, `M2 Scoring & Live Ranking`, `M3 Recruiter Experience`, `M4 Hardening & Delivery`.

### M0 — Foundation (#1-#5)

**Goal:** a reproducible local stack and a running API shell.

| Issue | Deliverable | Owner |
|---|---|---|
| #1 | Go API bootstrap: config, router, middleware, `/health`, graceful shutdown | Member 1 |
| #2 | PostgreSQL pool + migration runner (`AUTO_MIGRATE`, `MIGRATIONS_DIR`) | Member 1 |
| #3 | Compose hardening: health checks, volumes, docs | Member 5 |
| #4 | Schema/constraints/indexes finalised, up+down migrations | Member 3 |
| #5 | Seed data + SQL smoke checks | Member 3 |

**Definition of done**

- [ ] Fresh clone → `docker compose up` → migrations → `GET /health` returns `200` in **under 15 minutes**.
- [ ] All four services healthy; named volumes survive restart.
- [ ] `migrate up` / `down 1` works from a clean database.
- [ ] Seed is idempotent and contains `SCORED`, `QUEUED` and knocked-out examples.
- [ ] CI workflow exists and runs (even if it skips missing modules).
- [ ] `.env.example`, `README`, `docs/setup-guide.md` agree.

### M1 — Intake Pipeline (#6-#10, #20-#22)

**Goal:** a candidate can apply from the UI and the event reaches a worker.

| Issue | Deliverable | Owner |
|---|---|---|
| #6 | Jobs create/list/get/public endpoints | Member 1 |
| #7 | Application submission (JSON + multipart, reservation, idempotency) | Member 1 |
| #8 | Candidate status, batch intake, recruiter list/detail | Member 1 |
| #9 | Kafka producer + event contracts + memory fallback | Member 4 |
| #10 | Worker skeleton + consumer group + commits | Member 4 |
| #20 | React/Vite/TS scaffold, router, API client | Member 2 |
| #21 | Recruiter job list + create form | Member 2 |
| #22 | Candidate apply form + CV upload | Member 2 |

**Definition of done**

- [ ] Recruiter creates job 3001; candidate applies with multipart; API returns `202 QUEUED`.
- [ ] Duplicate email returns `409 DUPLICATE_APPLICATION`; same `application_id` replay is `202`.
- [ ] Kafka topic receives `application.submitted` with the documented shape; worker consumes and logs it.
- [ ] Frontend can create a job and submit an application against the real API.
- [ ] Contract tests or curl scripts cover job validation and upload limits.

### M2 — Scoring and Live Ranking (#11-#19)

**Goal:** scores, ranking, decisions, stats and SSE work end to end.

| Issue | Deliverable | Owner |
|---|---|---|
| #11 | Pure scoring engine + unit tests | Member 4 |
| #12 | Knockout + versioned score persistence | Member 4 |
| #13 | Redis ranking via `apply_score.lua` | Member 5 |
| #14 | Redis caches + email reservation integration | Member 5 |
| #15 | Leaderboard endpoint + PostgreSQL fallback | Member 3 |
| #16 | Change feed, SSE stream, dashboard HTML | Member 1 |
| #17 | Job and single-application rescore | Member 5 |
| #18 | Global/job stats, analytics, changes | Member 3 |
| #19 | Decision endpoint + `DECISION_CHANGED` | Member 4 |

**Definition of done**

- [ ] Seed application scores computed and stored; `breakdown.final_score` matches the formula.
- [ ] Knockout excluded by default, included with `include_knocked_out=true`.
- [ ] Redis ZSET order equals PostgreSQL fallback order for the same data.
- [ ] SSE sends `STATS` on connect and events with monotonic `id`; reconnect with `Last-Event-ID` replays.
- [ ] Rescore increments `job_version`; stale results are ignored.
- [ ] Decisions persist and emit `DECISION_CHANGED`; analytics funnel reflects them.

### M3 — Recruiter Experience (#23-#25)

**Goal:** the product is usable without curl.

| Issue | Deliverable | Owner |
|---|---|---|
| #23 | Live leaderboard dashboard + SSE hook/reconnect | Member 2 |
| #24 | Application detail, blind review, decision workflow | Member 2 |
| #25 | Stats/analytics charts and empty/error states | Member 2 |

**Definition of done**

- [ ] Recruiter can go from job list → live board → application → shortlist in the browser.
- [ ] Connection indicator handles disconnect/reconnect; polling fallback works with Redis/SSE down.
- [ ] Blind review never exposes name/email/phone/location in recruiter views.
- [ ] Loading, empty, error and stale-data states are designed and implemented.
- [ ] Keyboard navigation and labels on all form controls; responsive at 1280 px and 768 px.

### M4 — Hardening and Delivery (#26-#29)

**Goal:** a reliable, documented, testable demo.

| Issue | Deliverable | Owner |
|---|---|---|
| #26 | Automated tests + CI matrix + coverage report | Member 6 |
| #27 | Load harness (`scripts/load_test.py`) + results report | Member 6 |
| #28 | Documentation pack + API examples + runbook | Member 6 |
| #29 | Security review, demo rehearsal, v1.0 tag | Member 6 (all review) |

**Definition of done**

- [ ] CI green on `main`; Go tests, cache tests (Redis service) and frontend build run.
- [ ] Load report produced with the documented command; **no fabricated numbers**.
- [ ] All docs links resolve; README quick start verified on a clean machine.
- [ ] Security checklist signed off (uploads, secrets, blind review, PII).
- [ ] Two full 10-minute rehearsals completed; fallback plan tested.
- [ ] Tag `v1.0` and release notes.

---

## 6. Weekly plan

Assumes ~8-10 hours per member per week and a 1-week buffer distributed across M2/M3.

| Week | Milestone | Focus | Issues | Exit artifact |
|---|---|---|---|---|
| 1 | M0 | Repo, API shell, schema, Compose, seed | #1-#5 | `main` boots the stack; `/health` green |
| 2 | M1 | Jobs API, submission, producer, worker skeleton, FE scaffold | #6, #7, #9, #20, #21 | Apply via UI; event consumed |
| 3 | M1 → M2 | Status/batch, apply form, start scoring engine | #8, #10, #22, #11 | `QUEUED → SCORED` on seed text |
| 4 | M2 | Scoring persistence, knockout, Redis ranking, caches | #11-#14 | Ranked ZSET + PG rows |
| 5 | M2 | Leaderboard fallback, SSE, rescore | #15, #16, #17 | Live dashboard updates |
| 6 | M2 → M3 | Decisions, stats/analytics, detail UI, live board | #18, #19, #23, #24 | Full flow in browser |
| 7 | M3 → M4 | Analytics UI, tests/CI, load harness | #25, #26, #27 | CI green; load report draft |
| 8 | M4 | Docs, security, rehearsal, release | #28, #29 | v1.0 tag + demo-ready |

**Weekly cadence**

| Day | Activity |
|---|---|
| Monday | 30-min planning: pick issues, confirm dependencies, update board |
| Daily | Async standup in chat: done / next / blocked |
| Wednesday | Integration checkpoint: merge open PRs, run end-to-end flow |
| Friday | Demo of merged work + retro notes; update roadmap |

**Buffer rule:** if a milestone slips by more than 2 days, cut scope in this order: analytics depth (#25), load targets (#27), non-essential UI polish. Never cut idempotency, contract compliance or the demo path.

---

## 7. Dependency graph

```mermaid
flowchart LR
  I1["#1 API bootstrap"] --> I2["#2 PG layer"]
  I3["#3 Compose"] --> I2
  I2 --> I4["#4 Schema"]
  I4 --> I5["#5 Seed"]
  I1 --> I6["#6 Jobs API"]
  I6 --> I7["#7 Submission"]
  I9["#9 Producer"] --> I7
  I7 --> I8["#8 Status / batch"]
  I9 --> I10["#10 Worker"]
  I2 --> I11["#11 Scoring engine"]
  I10 --> I11
  I11 --> I12["#12 Knockout / versioning"]
  I12 --> I13["#13 Redis ranking"]
  I7 --> I14["#14 Caches / dedup"]
  I13 --> I15["#15 Leaderboard"]
  I14 --> I15
  I15 --> I16["#16 SSE / dashboard"]
  I10 --> I17["#17 Rescore"]
  I13 --> I17
  I15 --> I18["#18 Stats / analytics"]
  I8 --> I19["#19 Decisions"]
  I16 --> I19
  I20["#20 FE scaffold"] --> I21["#21 Job console"]
  I20 --> I22["#22 Apply form"]
  I6 --> I21
  I7 --> I22
  I15 --> I23["#23 Live dashboard"]
  I16 --> I23
  I8 --> I24["#24 Detail / decisions UI"]
  I19 --> I24
  I23 --> I24
  I18 --> I25["#25 Analytics UI"]
  I23 --> I25
  I8 --> I26["#26 Tests / CI"]
  I19 --> I26
  I25 --> I26
  I7 --> I27["#27 Load harness"]
  I23 --> I27
  I26 --> I29["#29 Release"]
  I27 --> I29
  I28["#28 Docs"] --> I29
```

**Critical path:** #1 → #2 → #4/#5 → #6 → #7 → #9/#10 → #11/#12 → #13/#14 → #15 → #16 → #23 → #24 → #26 → #29.

Start frontend #20 in week 2 even while backend is in progress by mocking the contract responses; swap to the real API in week 3.

---

## 8. Definition of done

A task is done only when **all** of these are true:

### Code

- [ ] Implements the documented contract and error codes exactly.
- [ ] Handles success, validation failure, dependency failure and retry/duplicate paths.
- [ ] Contexts/timeouts on I/O; no goroutine or connection leaks.
- [ ] No secrets, credentials or PII in code/logs.
- [ ] Follows repository structure and naming (`job_id`, `application_id`, statuses/enums).

### Tests

- [ ] Unit tests for pure logic (scoring, validation, formatting).
- [ ] Integration test or repeatable curl/SQL verification for DB/Redis/Kafka paths.
- [ ] Tests are deterministic and skip cleanly when an optional service is absent.
- [ ] CI passes; failure output is actionable.

### Documentation

- [ ] README/docs updated for user-visible behaviour.
- [ ] New env vars added to the environment table and `.env.example` proposal.
- [ ] API changes go through `docs/api-contract.md` review.
- [ ] Screenshots or short recording for UI work.

### Review

- [ ] PR linked to the issue, description complete.
- [ ] One approval from the area owner; CI green.
- [ ] No unresolved review threads.
- [ ] Merged with squash; branch deleted; issue closed.

### Demo

- [ ] The behaviour can be shown in the 10-minute demo without manual database edits.
- [ ] There is a fallback if the dependency is unavailable.

---

## 9. Working agreement and risks

### Working agreement

- **Contract first.** Route names, payload fields, statuses and event names come from `docs/api-contract.md`; never "fix" them in code.
- **Small PRs.** A reviewable PR is better than a perfect one next week.
- **Unblock loudly.** If blocked > 4 hours, post in the team chat with the error and what you tried.
- **No mystery numbers.** Benchmarks and test results must include the command and environment; never invent metrics.
- **Demo path protected.** From week 5, `main` must keep the end-to-end flow working. Breakages are fixed before new features.
- **Shared ownership of quality.** Anyone can review anyone; the owner has the final call in their area.

### Risk register

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Kafka setup consumes week 1-2 | Medium | High | Compose stack owns it; use `QUEUE_DRIVER=memory` as the demo fallback; pair Member 4 + 5. |
| Redis ranking/PostgreSQL divergence | Medium | High | Version checks + fallback query + parity test in #15. |
| SSE reconnection bugs | Medium | Medium | `Last-Event-ID` test in #16/#23; polling fallback. |
| Frontend waits on backend | High | Medium | Mock contract in #20; API client typed from the contract. |
| CV extraction quality | Medium | Medium | Accept + mark `FAILED`; use text-based samples in the demo. |
| Scope creep (job editing, auth UI) | High | Medium | Not in v1 contract; park in a "post-v1" list. |
| Merge conflicts in shared files | Medium | Low | Small branches, daily rebase, one owner per file. |
| Demo machine failure | Low | High | Rehearse on the demo laptop; pre-pull images; seed data; backup video/screenshots. |
