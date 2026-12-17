-- Dev seed data (safe to run after migrations on a fresh DB).
-- Uses deterministic IDs so the team can test quickly.

INSERT INTO jobs (
    job_id, title, description, location, remote,
    requirements, weights, top_n, blind_review, status, version, closes_at
) VALUES (
    2001,
    'Senior Backend Engineer',
    'Build high-throughput event pipelines with Kafka and Redis.',
    'Cairo',
    true,
    '{
      "required_skills": [
        {"name": "python", "weight": 5, "must_have": true},
        {"name": "kafka",  "weight": 3, "must_have": false},
        {"name": "redis",  "weight": 2, "must_have": false}
      ],
      "nice_to_have_skills": ["docker", "kubernetes"],
      "min_years_experience": 3,
      "min_education": "BACHELOR"
    }'::jsonb,
    '{"skills":0.50,"experience":0.20,"education":0.10,"text_similarity":0.20}'::jsonb,
    10,
    false,
    'OPEN',
    1,
    NULL
)
ON CONFLICT (job_id) DO NOTHING;

-- Sample applications (includes QUEUED, SCORED, knocked_out, tie case).
INSERT INTO applications (
    application_id, job_id, name, email, phone, location, cv_text, cv_sha256,
    skills, years_experience, education, processing_status, score, breakdown,
    matched_skills, missing_skills, knocked_out, decision, decision_note,
    scored_version, applied_at, scored_at
) VALUES
(
    'seed-2001-000001', 2001, 'Sara Ali', 'sara.ali@example.com', '+20100000000', 'Cairo',
    'Backend engineer, 5 years. Python, Redis, Docker. MSc Computer Science.',
    'seedsha256_000001_seedsha256_000001_seedsha256_000001_seedsha',
    ARRAY['python','redis','docker'], 5.0, 'MASTER', 'SCORED', 71.50,
    '{"skills":0.67,"experience":1.0,"education":1.0,"text_similarity":0.4}'::jsonb,
    ARRAY['python','redis','docker'], ARRAY['kafka','kubernetes'],
    false, 'NEW', NULL, 1,
    '2025-02-01T09:12:05Z', '2025-02-01T09:12:05Z'
),
(
    'seed-2001-000002', 2001, 'Mona Fathy', 'mona.fathy@example.com', NULL, 'Cairo',
    'Python Kafka Redis engineer, 6 years, BSc.',
    'seedsha256_000002_seedsha256_000002_seedsha256_000002_seedsha',
    ARRAY['python','kafka','redis'], 6.0, 'BACHELOR', 'SCORED', 96.00,
    '{"skills":1.0,"experience":1.0,"education":1.0,"text_similarity":0.8}'::jsonb,
    ARRAY['python','kafka','redis','docker','kubernetes'], ARRAY[]::text[],
    false, 'SHORTLISTED', 'Strong match', 1,
    '2025-02-01T09:10:00Z', '2025-02-01T09:10:01Z'
),
(
    'seed-2001-000003', 2001, 'Omar Hassan', 'omar.hassan@example.com', NULL, 'Giza',
    'Kafka and Redis developer, missing required python.',
    'seedsha256_000003_seedsha256_000003_seedsha256_000003_seedsha',
    ARRAY['kafka','redis'], 4.0, 'BACHELOR', 'SCORED', 35.00,
    '{"skills":0.2,"experience":1.0,"education":1.0,"text_similarity":0.2}'::jsonb,
    ARRAY['kafka','redis'], ARRAY['python','docker','kubernetes'],
    true, 'NEW', NULL, 1,
    '2025-02-01T09:11:00Z', '2025-02-01T09:11:01Z'
),
(
    'seed-2001-000004', 2001, 'Lina Samir', 'lina.samir@example.com', NULL, 'Alexandria',
    'Python Redis developer, 3 years, BSc. Applying now (queued).',
    'seedsha256_000004_seedsha256_000004_seedsha256_000004_seedsha',
    ARRAY['python','redis'], 3.0, 'BACHELOR', 'QUEUED', NULL,
    NULL, NULL, NULL, false, 'NEW', NULL, NULL,
    '2025-02-01T09:15:00Z', NULL
)
ON CONFLICT (application_id) DO NOTHING;
