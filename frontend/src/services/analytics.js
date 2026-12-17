import { apiRequest } from './api';
import { toNumber } from '../utils/format';

function nullableNumber(value) {
  if (value === null || value === undefined || value === '') return null;
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function normalizeCountMap(map) {
  if (!map || typeof map !== 'object') return {};
  return Object.entries(map).reduce((acc, [key, value]) => {
    acc[key] = toNumber(value, 0);
    return acc;
  }, {});
}

export async function getHealth({ signal } = {}) {
  const payload = await apiRequest('/health', { signal });
  return {
    status: payload?.status || 'unknown',
    dependencies:
      payload?.dependencies && typeof payload.dependencies === 'object'
        ? payload.dependencies
        : {},
    version: payload?.version || null,
  };
}

export async function getGlobalStats({ signal } = {}) {
  const payload = await apiRequest('/stats', { signal });
  return {
    jobs: toNumber(payload?.jobs, 0),
    open_jobs: toNumber(payload?.open_jobs, 0),
    applications: toNumber(payload?.applications, 0),
    queued: toNumber(payload?.queued, 0),
    scored: toNumber(payload?.scored, 0),
    failed: toNumber(payload?.failed, 0),
    uptime_seconds: toNumber(payload?.uptime_seconds, 0),
  };
}

export async function getJobStats(jobId, { signal } = {}) {
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}/stats`, { signal });
  const applications = payload?.applications || {};
  const top = payload?.top || payload?.leaderboard || [];
  return {
    job_id: payload?.job_id ?? jobId,
    applications: {
      total: toNumber(applications.total, 0),
      queued: toNumber(applications.queued, 0),
      scored: toNumber(applications.scored, 0),
      failed: toNumber(applications.failed, 0),
    },
    decisions: {
      NEW: 0,
      SHORTLISTED: 0,
      REJECTED: 0,
      HIRED: 0,
      ...normalizeCountMap(payload?.decisions),
    },
    score_histogram: normalizeCountMap(payload?.score_histogram),
    average_score: nullableNumber(payload?.average_score),
    knocked_out: toNumber(payload?.knocked_out, 0),
    top: Array.isArray(top)
      ? top.map((item) => ({
          rank: toNumber(item?.rank, 0),
          application_id: item?.application_id || item?.id,
          score: nullableNumber(item?.score),
        }))
      : [],
    skills: normalizeCountMap(payload?.skills),
    updated_at: payload?.updated_at || null,
  };
}

export async function getJobAnalytics(jobId, { signal } = {}) {
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}/analytics`, { signal });
  const funnel = payload?.funnel || {};
  return {
    job_id: payload?.job_id ?? jobId,
    funnel: {
      applied: toNumber(funnel.applied ?? payload?.applications, 0),
      scored: toNumber(funnel.scored, 0),
      shortlisted: toNumber(funnel.shortlisted, 0),
      hired: toNumber(funnel.hired, 0),
    },
    score_histogram: normalizeCountMap(payload?.score_histogram),
    skills: normalizeCountMap(payload?.skills),
    average_score: nullableNumber(payload?.average_score),
    median_score: nullableNumber(payload?.median_score),
    education_mix: normalizeCountMap(payload?.education_mix),
    updated_at: payload?.updated_at || null,
  };
}
