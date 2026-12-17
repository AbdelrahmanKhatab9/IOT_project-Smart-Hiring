-- Index to keep public email status lookups fast as applications scale.
CREATE INDEX IF NOT EXISTS idx_app_email_applied
    ON applications (email, applied_at DESC);
