-- Additional indexes to keep paginated queries and dashboards fast at 500+ applications per job.
CREATE INDEX IF NOT EXISTS idx_app_applied_desc
    ON applications (applied_at DESC, application_id ASC);

CREATE INDEX IF NOT EXISTS idx_app_score_desc
    ON applications (score DESC NULLS LAST, applied_at ASC, application_id ASC);

CREATE INDEX IF NOT EXISTS idx_app_job_score_all
    ON applications (job_id, score DESC NULLS LAST, applied_at ASC, application_id ASC);

CREATE INDEX IF NOT EXISTS idx_jobs_status_updated
    ON jobs (status, updated_at DESC);
