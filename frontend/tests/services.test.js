import test from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, apiRequest, buildApiUrl, buildStreamUrl, errorMessage } from '../src/services/api.js';
import { getJobAnalytics, getJobStats } from '../src/services/analytics.js';
import {
  clearSavedCandidateProfile,
  getLeaderboard,
  getRecentApplications,
  getSavedCandidateProfile,
  lookupApplicationsByEmail,
  normalizeApplication,
  saveCandidateProfile,
  saveRecentApplication,
} from '../src/services/applications.js';
import { buildJobPayload, normalizeJob } from '../src/services/jobs.js';
import { candidateName, formatBytes, formatDuration, formatScore, safeArray, scoreTone } from '../src/utils/format.js';

test('format utilities handle edge cases cleanly', () => {
  assert.equal(formatScore(91.54), '91.5');
  assert.equal(formatScore(null), '—');
  assert.equal(formatBytes(2048), '2.0 KB');
  assert.equal(formatDuration(3660), '1h 1m');
  assert.deepEqual(safeArray('go, kafka, redis'), ['go', 'kafka', 'redis']);
  assert.equal(scoreTone(90), 'excellent');
  assert.equal(scoreTone(42), 'weak');
  assert.equal(candidateName({ name: 'Sara Ali' }, false), 'Sara Ali');
  assert.equal(candidateName({ name: 'Sara Ali' }, true), 'Hidden candidate');
  assert.equal(candidateName({ name: null }, false), 'Hidden candidate');
});

test('api URL builders and error formatting match contract', () => {
  assert.equal(buildApiUrl('/jobs/2001/applications', { limit: 25, search: '' }), '/api/v1/jobs/2001/applications?limit=25');
  assert.equal(buildStreamUrl(2001, { afterSeq: 12 }), '/api/v1/jobs/2001/stream?after_seq=12');

  const err = new ApiError('weights must sum to 1.0', {
    code: 'VALIDATION_ERROR',
    status: 400,
    details: ['got 0.90'],
  });
  assert.equal(errorMessage(err), 'weights must sum to 1.0 (got 0.90)');
  assert.equal(new ApiError('closed', { status: 403 }).isClosed, true);
});

test('normalizeJob and buildJobPayload handle nested and flat shapes', () => {
  const job = normalizeJob({
    job_id: 2001,
    title: 'Backend Engineer',
    requirements: {
      required_skills: [{ name: 'go', weight: 5, must_have: true }],
      nice_to_have_skills: ['docker'],
      min_years_experience: 3,
      min_education: 'bachelor',
    },
    blind_review: true,
  });
  assert.equal(job.job_id, 2001);
  assert.equal(job.min_education, 'BACHELOR');
  assert.equal(job.blind_review, true);
  assert.equal(job.required_skills[0].must_have, true);

  const payload = buildJobPayload({
    title: '  Platform Engineer ',
    description: 'Build Kafka services',
    required_skills: ['go', { name: 'kafka', weight: 3, must_have: true }],
    nice_to_have_skills: ['redis'],
    top_n: 200,
  });
  assert.equal(payload.title, 'Platform Engineer');
  assert.equal(payload.top_n, 100);
  assert.equal(payload.required_skills.length, 2);
});

test('normalizeApplication parses breakdown JSON and preserves blind null identity', () => {
  const app = normalizeApplication({
    application_id: 'app_1',
    job_id: 2001,
    name: null,
    email: null,
    processing_status: 'scored',
    score: '91.5',
    breakdown: JSON.stringify({ skills: 1, experience: 1, education: 1, text_similarity: 0.575, final_score: 91.5 }),
    matched_skills: ['go'],
    missing_skills: [],
    decision: 'shortlisted',
    decision_note: 'Strong distributed backend profile.',
    cv_text: 'Full resume text here',
    cv: { original_filename: 'cv.pdf', downloadable: true, full_text: 'Full resume text here' },
  });
  assert.equal(app.name, null);
  assert.equal(app.email, null);
  assert.equal(app.processing_status, 'SCORED');
  assert.equal(app.decision, 'SHORTLISTED');
  assert.equal(app.decision_note, 'Strong distributed backend profile.');
  assert.equal(app.cv_text, 'Full resume text here');
  assert.equal(app.cv.downloadable, true);
  assert.equal(app.score, 91.5);
  assert.equal(app.breakdown.final_score, 91.5);
});

test('apiRequest handles JSON responses, error envelopes, and service normalization', async (t) => {
  const originalFetch = globalThis.fetch;
  t.after(() => {
    globalThis.fetch = originalFetch;
  });

  globalThis.fetch = async (url) => {
    if (String(url).includes('/leaderboard')) {
      return new Response(
        JSON.stringify({
          job_id: 2001,
          blind_review: true,
          items: [{ rank: 1, application_id: 'a1', name: null, score: 92.5, matched_skills: ['go'], missing_skills: [] }],
          total: 1,
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      );
    }
    if (String(url).includes('/analytics')) {
      return new Response(
        JSON.stringify({
          job_id: 2001,
          funnel: { applied: 10, scored: 9, shortlisted: 2, hired: 1 },
          score_histogram: { '9': 3 },
          skills: { go: 8 },
          average_score: 78.4,
          median_score: 80.0,
          education_mix: { BACHELOR: 6 },
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      );
    }
    return new Response(
      JSON.stringify({ error: { code: 'JOB_CLOSED', message: 'job is closed' } }),
      { status: 403, headers: { 'content-type': 'application/json' } },
    );
  };

  const board = await getLeaderboard(2001, { limit: 10 });
  assert.equal(board.blind_review, true);
  assert.equal(board.items[0].name, null);
  assert.equal(board.items[0].score, 92.5);

  const analytics = await getJobAnalytics(2001);
  assert.equal(analytics.funnel.hired, 1);
  assert.equal(analytics.median_score, 80);

  await assert.rejects(
    () => apiRequest('/jobs/2001/applications', { method: 'POST', body: {} }),
    (err) => err instanceof ApiError && err.isClosed && err.code === 'JOB_CLOSED',
  );
  assert.equal(typeof getJobStats, 'function');
});

test('lookupApplicationsByEmail normalizes status rows and recent-application storage roundtrips', async (t) => {
  const originalFetch = globalThis.fetch;
  const originalWindow = globalThis.window;
  const store = new Map();
  globalThis.window = {
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
      removeItem: (k) => store.delete(k),
    },
  };
  t.after(() => {
    globalThis.fetch = originalFetch;
    globalThis.window = originalWindow;
  });

  globalThis.fetch = async (url) => {
    assert.ok(String(url).includes('/applications/lookup?email=alex%40example.com'));
    return new Response(
      JSON.stringify({
        email: 'alex@example.com',
        applications: [
          {
            application_id: 'APP-7K4M9P2X',
            job_id: 2001,
            job_title: 'Backend Engineer',
            processing_status: 'scored',
            score: 88.4,
            decision: 'shortlisted',
            decision_note: 'Invited to technical interview.',
          },
        ],
      }),
      { status: 200, headers: { 'content-type': 'application/json' } },
    );
  };

  const result = await lookupApplicationsByEmail('alex@example.com');
  assert.equal(result.email, 'alex@example.com');
  assert.equal(result.applications.length, 1);
  assert.equal(result.applications[0].application_id, 'APP-7K4M9P2X');
  assert.equal(result.applications[0].job_title, 'Backend Engineer');
  assert.equal(result.applications[0].processing_status, 'SCORED');
  assert.equal(result.applications[0].score, 88.4);
  assert.equal(result.applications[0].decision_note, 'Invited to technical interview.');

  saveRecentApplication({
    application_id: 'APP-7K4M9P2X',
    job_id: 2001,
    job_title: 'Backend Engineer',
    name: 'Alex',
    email: 'alex@example.com',
  });
  saveRecentApplication({
    application_id: 'APP-9M2P4K7X',
    job_id: 2002,
    job_title: 'Platform Engineer',
  });
  saveRecentApplication({
    application_id: 'APP-7K4M9P2X',
    job_id: 2001,
    job_title: 'Backend Engineer',
  });

  const recent = getRecentApplications();
  assert.equal(recent.length, 2);
  assert.equal(recent[0].application_id, 'APP-7K4M9P2X');
  assert.equal(recent[1].application_id, 'APP-9M2P4K7X');

  saveCandidateProfile({
    name: 'Alex Morgan',
    email: 'alex@example.com',
    skills: 'Go, PostgreSQL',
    education: 'MASTER',
  });
  const savedProfile = getSavedCandidateProfile();
  assert.equal(savedProfile.name, 'Alex Morgan');
  assert.equal(savedProfile.skills, 'Go, PostgreSQL');
  clearSavedCandidateProfile();
  assert.equal(getSavedCandidateProfile(), null);
});
