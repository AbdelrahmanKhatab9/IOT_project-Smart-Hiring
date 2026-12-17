import { apiRequest } from './api';
import { DEFAULT_WEIGHTS } from '../utils/constants';
import { safeArray, toNumber } from '../utils/format';

function normalizeSkill(skill) {
  if (typeof skill === 'string') {
    return { name: skill.trim(), weight: 1, must_have: false };
  }
  return {
    ...skill,
    name: String(skill?.name || '').trim(),
    weight: toNumber(skill?.weight, 1),
    must_have: Boolean(skill?.must_have),
  };
}

function normalizeWeights(weights) {
  if (!weights || typeof weights !== 'object') return DEFAULT_WEIGHTS;
  return {
    skills: toNumber(weights.skills, DEFAULT_WEIGHTS.skills),
    experience: toNumber(weights.experience, DEFAULT_WEIGHTS.experience),
    education: toNumber(weights.education, DEFAULT_WEIGHTS.education),
    text_similarity: toNumber(weights.text_similarity, DEFAULT_WEIGHTS.text_similarity),
  };
}

export function normalizeJob(raw = {}) {
  if (!raw || typeof raw !== 'object') return null;
  const requirements = raw.requirements || {};
  const required = requirements.required_skills ?? raw.required_skills ?? [];
  const nice = requirements.nice_to_have_skills ?? raw.nice_to_have_skills ?? [];
  const minYears =
    requirements.min_years_experience ?? raw.min_years_experience ?? raw.min_experience ?? 0;
  const minEducation = requirements.min_education ?? raw.min_education ?? 'NONE';

  return {
    ...raw,
    job_id: raw.job_id ?? raw.id,
    title: raw.title || 'Untitled role',
    description: raw.description || '',
    location: raw.location || '',
    remote: Boolean(raw.remote),
    status: String(raw.status || 'OPEN').toUpperCase(),
    required_skills: safeArray(required).map(normalizeSkill).filter((skill) => skill.name),
    nice_to_have_skills: safeArray(nice).map((skill) =>
      typeof skill === 'string' ? skill.trim() : String(skill?.name || '').trim(),
    ).filter(Boolean),
    min_years_experience: toNumber(minYears, 0),
    min_education: String(minEducation || 'NONE').toUpperCase(),
    weights: normalizeWeights(raw.weights),
    top_n: toNumber(raw.top_n, 10),
    blind_review: Boolean(raw.blind_review),
    applications_count: toNumber(raw.applications_count ?? raw.applications?.total, 0),
    version: toNumber(raw.version, 1),
    closes_at: raw.closes_at || null,
    created_at: raw.created_at || null,
    updated_at: raw.updated_at || null,
  };
}

function unwrapJobs(payload) {
  if (Array.isArray(payload)) {
    return { jobs: payload, count: payload.length, total: payload.length, limit: payload.length, offset: 0 };
  }
  const jobs = payload?.jobs || payload?.items || [];
  return {
    jobs: Array.isArray(jobs) ? jobs.map(normalizeJob).filter(Boolean) : [],
    count: toNumber(payload?.count, jobs.length),
    total: toNumber(payload?.total, jobs.length),
    limit: toNumber(payload?.limit, jobs.length),
    offset: toNumber(payload?.offset, 0),
  };
}

export async function listPublicJobs(params = {}, { signal } = {}) {
  const payload = await apiRequest('/public/jobs', {
    signal,
    query: {
      search: params.search,
      limit: params.limit,
      offset: params.offset,
    },
  });
  return unwrapJobs(payload);
}

export async function listJobs(params = {}, { signal } = {}) {
  const payload = await apiRequest('/jobs', {
    signal,
    query: {
      status: params.status,
      search: params.search,
      limit: params.limit,
      offset: params.offset,
    },
  });
  return unwrapJobs(payload);
}

export async function getJob(jobId, { signal } = {}) {
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}`, { signal });
  return normalizeJob(payload);
}

export async function getPublicJob(jobId, { signal } = {}) {
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}/public`, { signal });
  const job = normalizeJob(payload);
  if (!job) return null;
  // Public payloads may omit the scoring weights; keep display-safe defaults.
  return job;
}

export function buildJobPayload(input) {
  const requiredSkills = safeArray(input.required_skills)
    .map((skill) =>
      normalizeSkill(
        typeof skill === 'string' ? { name: skill, weight: 1 } : skill,
      ),
    )
    .filter((skill) => skill.name && skill.weight > 0);

  const payload = {
    title: String(input.title || '').trim(),
    description: String(input.description || '').trim(),
    location: String(input.location || '').trim(),
    remote: Boolean(input.remote),
    required_skills: requiredSkills,
    nice_to_have_skills: safeArray(input.nice_to_have_skills)
      .map((skill) => (typeof skill === 'string' ? skill.trim() : String(skill?.name || '').trim()))
      .filter(Boolean),
    min_years_experience: Math.max(0, toNumber(input.min_years_experience, 0)),
    min_education: String(input.min_education || 'NONE').toUpperCase(),
    weights: normalizeWeights(input.weights),
    top_n: Math.min(100, Math.max(1, toNumber(input.top_n, 10))),
    blind_review: Boolean(input.blind_review),
    closes_at: input.closes_at || null,
  };

  if (input.job_id !== undefined && input.job_id !== null && input.job_id !== '') {
    payload.job_id = toNumber(input.job_id, input.job_id);
  }

  return payload;
}

export async function createJob(input, { signal } = {}) {
  return apiRequest('/jobs', {
    method: 'POST',
    body: buildJobPayload(input),
    signal,
  });
}

/**
 * Job updates are not part of the original 19-route contract, but the recruiter UI needs
 * edit/close actions. PATCH is attempted first, then PUT for backends that prefer it.
 */
export async function updateJob(jobId, input, { signal } = {}) {
  const body = buildJobPayload(input);
  try {
    return await apiRequest(`/jobs/${encodeURIComponent(jobId)}`, {
      method: 'PATCH',
      body,
      signal,
    });
  } catch (error) {
    if (error?.status === 405 || error?.status === 404) {
      return apiRequest(`/jobs/${encodeURIComponent(jobId)}`, {
        method: 'PUT',
        body,
        signal,
      });
    }
    throw error;
  }
}

export async function setJobStatus(jobId, status, { signal } = {}) {
  const normalized = String(status || '').toUpperCase();
  const action = normalized === 'CLOSED' ? 'close' : normalized === 'OPEN' ? 'reopen' : '';
  if (!action) {
    throw new Error(`Unsupported job status: ${status}`);
  }
  return apiRequest(`/jobs/${encodeURIComponent(jobId)}/${action}`, {
    method: 'POST',
    signal,
  });
}

export function closeJob(jobId, { signal } = {}) {
  return setJobStatus(jobId, 'CLOSED', { signal });
}

export function reopenJob(jobId, { signal } = {}) {
  return setJobStatus(jobId, 'OPEN', { signal });
}

export async function rescoreJob(jobId, { signal } = {}) {
  return apiRequest(`/jobs/${encodeURIComponent(jobId)}/rescore`, {
    method: 'POST',
    signal,
  });
}

export async function deleteJob(jobId, { signal } = {}) {
  return apiRequest(`/jobs/${encodeURIComponent(jobId)}`, {
    method: 'DELETE',
    signal,
  });
}
