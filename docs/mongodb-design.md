# MongoDB CV Document Storage Design

MongoDB is the **NoSQL document store** paired with PostgreSQL in the Smart Hiring Platform. It stores flexible CV upload metadata, extracted plain text, and immutable scoring/extraction history **without duplicating PostgreSQL's authoritative job/application status or ranking records**.

## System-of-Record Boundary
- **PostgreSQL owns**: `jobs`, `applications` (`application_id`, `processing_status`, `score`, `decision`, `decision_note`, `cv_text` scoring snapshot), and durable `job_changes`.
- **MongoDB owns**: CV upload metadata, extracted text artifacts, and extraction/scoring audit history keyed by `application_id`.
- **Association**: Every MongoDB record links back to PostgreSQL via `application_id` (`cv_documents._id == applications.application_id`).

## Collections & Indexes

### 1. `cv_documents`
Keyed directly by `application_id` (`_id`), enforcing one CV metadata document per application.

| Field | BSON Type | Notes |
|---|---|---|
| `_id` | `string` | `application_id` (unique primary key) |
| `job_id` | `int64` | Foreign reference to PostgreSQL `jobs.job_id` |
| `original_filename` | `string` | Sanitized uploaded filename (`cv.SafeFilename`) |
| `file_type` | `string` | Detected MIME type (`application/pdf`, DOCX, or `text/plain`) |
| `size_bytes` | `int64` | Uploaded file payload size in bytes |
| `extraction_status` | `string` | `SUCCESS` or `FAILED` |
| `extraction_error` | `string` | Optional error message if PDF/DOCX extraction failed |
| `pages` | `int32` | Page count (for PDFs) |
| `extracted_text` | `string` | Cleaned plain text extracted from the CV |
| `created_at` | `date` | UTC creation timestamp |
| `metadata` | `object` | Safe key-value metadata (e.g. `{"source": "api"}`) |

**Indexes:**
- `_id` (built-in unique index on `application_id`)
- `idx_cv_job_created`: `{ job_id: 1, created_at: -1 }` — lists/audits CV uploads per job chronologically.

### 2. `cv_extraction_history`
Append-only audit trail retained across initial scoring and job rescore versions (`POST /jobs/{job_id}/rescore`).

| Field | BSON Type | Notes |
|---|---|---|
| `_id` | `ObjectId` | Auto-generated immutable event ID |
| `application_id` | `string` | Application identifier |
| `job_id` | `int64` | Job identifier |
| `version` | `int32` | Job scoring version evaluated |
| `status` | `string` | Scoring outcome (`SCORED` / `FAILED`) |
| `extracted_skills` | `string[]` | Normalized skills evaluated for that run |
| `experience` | `double` | Years of experience used |
| `education` | `string` | Canonical education level |
| `score` | `double` | Final weighted score for that version |
| `created_at` | `date` | UTC audit timestamp |

**Indexes:**
- `idx_history_app_version`: `{ application_id: 1, version: -1 }` — retrieves extraction/scoring history newest version first.

## Binary File Storage Decision (Object/File Storage vs. GridFS)
- Original uploaded binary files (`.pdf`, `.docx`, `.txt`) are persisted to **local/object file storage** (`UPLOAD_DIR`, named `<application_id>_<sanitized_name>`) rather than embedded inside `cv_documents` BSON records.
- Keeping file bytes outside `cv_documents` avoids BSON 16 MB limits, keeps metadata reads lightweight, and allows swapping in **MongoDB GridFS** or **S3/object storage** behind the service's `CVStore` / upload abstraction without changing API handlers.

## Retention & Access Rules
- **Write-once lifecycle**: Documents are upserted keyed by `_id = application_id` on ingestion; audit entries in `cv_extraction_history` are append-only.
- **Admin-only access**: Public candidate status endpoints (`GET /api/v1/applications/{id}` and `/lookup`) never read or expose `cv_documents`. Only authenticated admin/recruiter endpoints read full CV text or stream the original file (`GET /api/v1/jobs/{job_id}/applications/{application_id}/cv`).
- **Blind review protection**: When `blind_review = true` on a job, the API redacts `original_filename`, `extracted_text`, `excerpt`, `full_text`, and disables file downloads (`403 BLIND_REVIEW`).
- **Retention**: Candidate documents follow job/application retention policies; optional MongoDB TTL indexes on `created_at` can purge expired recruitment artifacts after archival without affecting PostgreSQL integrity.

## Failure Behavior (Best-Effort Guarantee)
MongoDB is intentionally **non-blocking (best-effort)** so a MongoDB outage never loses or rejects a valid candidate application:
1. Application acceptance writes first to **PostgreSQL** (`applications` table, including normalized `cv_text` for scoring) and **Kafka**.
2. Saving to `cv_documents` runs best-effort (`SaveDocument`); if MongoDB is down or nil (`Enabled() == false`), a warning is logged and the API still returns `202 Accepted`.
3. Worker scoring and rescoring use the PostgreSQL `cv_text` snapshot / Kafka event payload and treat `AppendHistory` failures as non-fatal.
4. Reading an application (`GET /api/v1/jobs/{job_id}/applications/{application_id}`) falls back gracefully (`"cv": null` if Mongo is missing and falls back to PostgreSQL `cv_text` + uploaded disk file when available).

## Setup & Initialization
Initialize collections, validators, and indexes idempotently with `mongosh`:

```bash
mongosh "mongodb://localhost:27017/smart_hiring" backend/migrations/mongo/000001_init_cv_collections.js
```

Go index initialization also runs automatically on startup in `repository.NewMongo` (`backend/internal/repository/mongo.go`).
