-- Jobs table (authoritative). Matches Smart Hiring API v1 spec.
CREATE TABLE IF NOT EXISTS jobs (
    job_id        BIGINT PRIMARY KEY,
    title         VARCHAR(200) NOT NULL,
    description   TEXT         NOT NULL,
    location      VARCHAR(120) NULL,
    remote        BOOLEAN      NOT NULL DEFAULT FALSE,
    requirements  JSONB        NOT NULL, -- required_skills, nice_to_have_skills, min_years_experience, min_education
    weights       JSONB        NOT NULL,
    top_n         SMALLINT     NOT NULL DEFAULT 10,
    blind_review  BOOLEAN      NOT NULL DEFAULT FALSE,
    status        VARCHAR(10)  NOT NULL DEFAULT 'OPEN', -- OPEN | CLOSED
    version       INT          NOT NULL DEFAULT 1,
    closes_at     TIMESTAMPTZ  NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT jobs_status_check CHECK (status IN ('OPEN', 'CLOSED')),
    CONSTRAINT jobs_version_check CHECK (version >= 1),
    CONSTRAINT jobs_top_n_check CHECK (top_n BETWEEN 1 AND 100),
    CONSTRAINT jobs_title_not_empty CHECK (char_length(trim(title)) > 0)
);
