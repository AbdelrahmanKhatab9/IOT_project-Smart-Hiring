-- Private recruiter notes and candidate status/activity history (Issue #17 / #24)

CREATE TABLE IF NOT EXISTS application_notes (
    id             BIGSERIAL PRIMARY KEY,
    application_id TEXT NOT NULL REFERENCES applications(application_id) ON DELETE CASCADE,
    job_id         BIGINT NOT NULL REFERENCES jobs(job_id) ON DELETE CASCADE,
    author         TEXT NOT NULL DEFAULT 'Recruiter',
    content        TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_application_notes_app_created
    ON application_notes (application_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS application_activities (
    id             BIGSERIAL PRIMARY KEY,
    application_id TEXT NOT NULL REFERENCES applications(application_id) ON DELETE CASCADE,
    job_id         BIGINT NOT NULL REFERENCES jobs(job_id) ON DELETE CASCADE,
    actor          TEXT NOT NULL DEFAULT 'Recruiter',
    action         TEXT NOT NULL,
    old_value      TEXT NOT NULL DEFAULT '',
    new_value      TEXT NOT NULL DEFAULT '',
    details        TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_application_activities_app_created
    ON application_activities (application_id, created_at DESC, id DESC);
