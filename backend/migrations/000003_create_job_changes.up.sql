-- Durable job change feed (per-job cursor). Matches Smart Hiring API v1 spec.
-- IMPORTANT: APPLICATION_SCORED events are NOT persisted here (too many). Only:
-- TOP_CHANGED, DECISION_CHANGED, JOB_UPDATED, RESCORE_COMPLETED, JOB_CLOSED.
CREATE TABLE IF NOT EXISTS job_changes (
    job_id  BIGINT      NOT NULL REFERENCES jobs(job_id) ON DELETE CASCADE,
    seq     BIGINT      NOT NULL,
    type    VARCHAR(24) NOT NULL,
    payload JSONB       NOT NULL,
    ts      TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (job_id, seq),
    CONSTRAINT job_changes_type_check CHECK (
        type IN ('TOP_CHANGED', 'DECISION_CHANGED', 'JOB_UPDATED', 'RESCORE_COMPLETED', 'JOB_CLOSED')
    ),
    CONSTRAINT job_changes_seq_check CHECK (seq >= 1)
);

-- Supports polling: GET /jobs/{job_id}/changes?after_seq=...
CREATE INDEX IF NOT EXISTS idx_job_changes_lookup
    ON job_changes (job_id, seq);
