-- Applications table (authoritative). Matches Smart Hiring API v1 spec.
-- email is stored lower-case; application_id is the idempotency key.
CREATE TABLE IF NOT EXISTS applications (
    application_id    VARCHAR(64)  PRIMARY KEY,
    job_id            BIGINT       NOT NULL REFERENCES jobs(job_id) ON DELETE CASCADE,
    name              VARCHAR(120) NOT NULL,
    email             VARCHAR(254) NOT NULL, -- stored lower-case
    phone             VARCHAR(40)  NULL,
    location          VARCHAR(120) NULL,
    cv_text           TEXT         NOT NULL,
    cv_sha256         CHAR(64)     NOT NULL, -- detects identical CVs sent under different e-mails
    skills            TEXT[]       NOT NULL DEFAULT '{}',
    years_experience  NUMERIC(4,1) NOT NULL DEFAULT 0,
    education         VARCHAR(12)  NOT NULL DEFAULT 'NONE',
    processing_status VARCHAR(8)   NOT NULL DEFAULT 'QUEUED', -- QUEUED | SCORED | FAILED
    score             NUMERIC(5,2) NULL,
    breakdown         JSONB        NULL,
    matched_skills    TEXT[]       NULL,
    missing_skills    TEXT[]       NULL,
    knocked_out       BOOLEAN      NOT NULL DEFAULT FALSE,
    decision          VARCHAR(12)  NOT NULL DEFAULT 'NEW',
    decision_note     TEXT         NULL,
    scored_version    INT          NULL,
    applied_at        TIMESTAMPTZ  NOT NULL,
    scored_at         TIMESTAMPTZ  NULL,

    CONSTRAINT applications_email_lowercase CHECK (email = lower(email)),
    CONSTRAINT applications_processing_status_check CHECK (processing_status IN ('QUEUED', 'SCORED', 'FAILED')),
    CONSTRAINT applications_decision_check CHECK (decision IN ('NEW', 'SHORTLISTED', 'REJECTED', 'HIRED')),
    CONSTRAINT applications_education_check CHECK (education IN ('NONE', 'HIGH_SCHOOL', 'BACHELOR', 'MASTER', 'PHD')),
    CONSTRAINT applications_years_experience_check CHECK (years_experience >= 0 AND years_experience <= 60),
    CONSTRAINT applications_score_check CHECK (score IS NULL OR (score >= 0 AND score <= 100)),
    CONSTRAINT applications_scored_version_check CHECK (scored_version IS NULL OR scored_version >= 1),
    -- Last line of defense for rule 2: one application per e-mail per job (case-insensitive via lower-case storage).
    CONSTRAINT applications_job_email_unique UNIQUE (job_id, email)
);

-- Ranking order for leaderboard/search (spec): score desc, applied_at asc, application_id asc; exclude knocked_out.
CREATE INDEX IF NOT EXISTS idx_app_rank
    ON applications (job_id, score DESC, applied_at ASC, application_id ASC)
    WHERE knocked_out = FALSE;

-- Decision filtering.
CREATE INDEX IF NOT EXISTS idx_app_decision
    ON applications (job_id, decision);

-- Common filters / lookups.
CREATE INDEX IF NOT EXISTS idx_app_job_status
    ON applications (job_id, processing_status);

CREATE INDEX IF NOT EXISTS idx_app_job_applied
    ON applications (job_id, applied_at DESC);
