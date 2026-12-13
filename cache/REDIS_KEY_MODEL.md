# Redis Key Model & Atomic Email Reservation Contract

## 1. Key Schema & TTL Policy

| Entity / Purpose | Key Pattern | Data Type | Value Format | TTL | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Job Details Cache** | `job:{job_id}` | `STRING` (JSON) | Serialized Job object | `3600s` (1 hour) | Invalidated on job update/close |
| **Application Cache** | `app:{application_id}` | `STRING` (JSON) | Serialized Application status | `1800s` (30 mins) | Updated on status transition |
| **Email Deduplication** | `dedup:job:{job_id}:email:{normalized_email}` | `STRING` | `PENDING:{token}` or `CONFIRMED:{app_id}` | `300s` (Pending) / `None` (Confirmed) | Atomic reservation via `SET NX EX` |

> **Email Normalization Rule:** Always `strings.ToLower(strings.TrimSpace(email))` before building the key.

---

## 2. Atomic Email Reservation Lifecycle

1. **Reserve (`PENDING`):**
   - Command: `SET dedup:job:{job_id}:email:{email} "PENDING:{request_token}" NX EX 300`
   - If `nil` (key exists): Reject immediately with `409 Conflict` (Duplicate Application).
   - If `OK`: Proceed to persist application in PostgreSQL/MongoDB.
2. **Confirm (`CONFIRMED`):**
   - Once DB transaction succeeds, atomically verify `{request_token}` via Lua script (`confirm_email.lua`), set value to `CONFIRMED:{application_id}`, and remove TTL (`PERSIST`).
3. **Rollback (`RELEASE`):**
   - If DB persistence fails, atomically verify `{request_token}` via Lua script (`release_email.lua`) and `DEL` the key so the applicant can retry immediately without waiting 300s.

---

## 3. Ranking Keys (no TTL)

| Key Pattern | Type | Content |
| :--- | :--- | :--- |
| `app:{application_id}:score` | `HASH` | `score`, `score_version`, `knocked_out`, `breakdown` |
| `job:{job_id}:leaderboard` | `ZSET` | member `{applied_at_ms}:{app_id}`, score `-round(score*100)` |
| `job:{job_id}:knocked_out` | `ZSET` | same format, knocked-out candidates only |
| `job:{job_id}:counters` | `HASH` | `scored`, `knocked_out` |
| `job:{job_id}:histogram` | `HASH` | buckets `0`-`9` |
| `job:{job_id}:seq` | `STRING` | last change sequence |
| `job:{job_id}:changes` | `STREAM` | change feed, entry ID `{seq}-0` |

Read the leaderboard with `ZRANGE` (ascending): score desc, then applied time, then application ID.
All updates go through `scripts/apply_score.lua`, which also deletes the `app:{application_id}` cache.