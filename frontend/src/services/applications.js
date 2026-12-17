import { ApiError, apiRequest, buildApiUrl, getApiKey } from './api';
import { safeArray, toNumber } from '../utils/format';

function parseMaybeJson(value) {
  if (typeof value !== 'string') return value;
  try {
    return JSON.parse(value);
  } catch {
    return value;
  }
}

function nullableNumber(value) {
  if (value === null || value === undefined || value === '') return null;
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function normalizeBreakdown(raw) {
  const breakdown = parseMaybeJson(raw);
  if (!breakdown || typeof breakdown !== 'object') return null;
  return {
    ...breakdown,
    skills: toNumber(breakdown.skills, 0),
    experience: toNumber(breakdown.experience, 0),
    education: toNumber(breakdown.education, 0),
    text_similarity: toNumber(breakdown.text_similarity, 0),
    final_score: toNumber(breakdown.final_score, 0),
    weights: breakdown.weights || null,
  };
}

function normalizeCv(raw) {
  if (!raw || typeof raw !== 'object') return null;
  return {
    original_filename: raw.original_filename || raw.filename || 'CV',
    file_type: raw.file_type || raw.content_type || '',
    size_bytes: nullableNumber(raw.size_bytes ?? raw.size),
    pages: nullableNumber(raw.pages),
    extraction_status: String(raw.extraction_status || '').toUpperCase() || null,
    full_text: raw.full_text || '',
    excerpt: raw.excerpt || '',
    downloadable: Boolean(raw.downloadable || raw.full_text || raw.excerpt),
  };
}

export function normalizeApplication(raw = {}) {
  if (!raw || typeof raw !== 'object') return null;
  const decision = String(raw.decision || 'NEW').toUpperCase();
  const processingStatus = String(raw.processing_status || 'QUEUED').toUpperCase();
  const cv = normalizeCv(raw.cv);
  return {
    ...raw,
    application_id: raw.application_id || raw.id,
    job_id: raw.job_id,
    name: raw.name || null,
    email: raw.email || null,
    phone: raw.phone || null,
    location: raw.location || null,
    cv_text: raw.cv_text || cv?.full_text || '',
    skills: safeArray(raw.skills),
    years_experience: toNumber(raw.years_experience, 0),
    education: String(raw.education || 'NONE').toUpperCase(),
    processing_status: processingStatus,
    score: nullableNumber(raw.score),
    breakdown: normalizeBreakdown(raw.breakdown),
    matched_skills: raw.matched_skills == null ? null : safeArray(raw.matched_skills),
    missing_skills: raw.missing_skills == null ? null : safeArray(raw.missing_skills),
    knocked_out: Boolean(raw.knocked_out),
    decision,
    decision_note: raw.decision_note || '',
    scored_version: nullableNumber(raw.scored_version),
    applied_at: raw.applied_at || null,
    scored_at: raw.scored_at || null,
    cv,
  };
}

export async function listApplications(jobId, params = {}, { signal } = {}) {
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}/applications`, {
    signal,
    query: {
      search: params.search,
      decision: params.decision,
      processing_status: params.processing_status,
      min_score: params.min_score,
      max_score: params.max_score,
      include_knocked_out: params.include_knocked_out === undefined ? undefined : Boolean(params.include_knocked_out),
      sort: params.sort,
      order: params.order,
      limit: params.limit,
      offset: params.offset,
    },
  });

  const items = payload?.items || payload?.applications || (Array.isArray(payload) ? payload : []);
  return {
    items: Array.isArray(items) ? items.map(normalizeApplication).filter(Boolean) : [],
    total: toNumber(payload?.total, items.length),
    limit: toNumber(payload?.limit, params.limit || items.length),
    offset: toNumber(payload?.offset, params.offset || 0),
  };
}

export async function listAllApplications(params = {}, { signal } = {}) {
  const payload = await apiRequest('/applications', {
    signal,
    query: {
      search: params.search,
      decision: params.decision,
      processing_status: params.processing_status,
      min_score: params.min_score,
      max_score: params.max_score,
      include_knocked_out: params.include_knocked_out === undefined ? undefined : Boolean(params.include_knocked_out),
      sort: params.sort,
      order: params.order,
      limit: params.limit,
      offset: params.offset,
    },
  });

  const items = payload?.items || payload?.applications || (Array.isArray(payload) ? payload : []);
  return {
    items: Array.isArray(items) ? items.map(normalizeApplication).filter(Boolean) : [],
    total: toNumber(payload?.total, items.length),
    limit: toNumber(payload?.limit, params.limit || items.length),
    offset: toNumber(payload?.offset, params.offset || 0),
  };
}

export async function getApplication(jobId, applicationId, { signal } = {}) {
  const payload = await apiRequest(
    `/jobs/${encodeURIComponent(jobId)}/applications/${encodeURIComponent(applicationId)}`,
    { signal },
  );
  return normalizeApplication(payload);
}

function parseContentDispositionFilename(headerValue) {
  if (!headerValue) return '';
  const utfMatch = /filename\*=UTF-8''([^;]+)/i.exec(headerValue);
  if (utfMatch?.[1]) {
    try {
      return decodeURIComponent(utfMatch[1].trim().replace(/^"|"$/g, ''));
    } catch {
      return utfMatch[1].trim();
    }
  }
  const plainMatch = /filename="?([^";]+)"?/i.exec(headerValue);
  return plainMatch?.[1]?.trim() || '';
}

export async function fetchApplicationCvBlob(jobId, applicationId, { inline = false, signal } = {}) {
  const url = buildApiUrl(
    `/jobs/${encodeURIComponent(jobId)}/applications/${encodeURIComponent(applicationId)}/cv`,
    inline ? { inline: 1 } : undefined,
  );
  const headers = {};
  const apiKey = getApiKey();
  if (apiKey) headers['X-API-Key'] = apiKey;

  const response = await fetch(url, { headers, signal, credentials: 'same-origin' });
  if (!response.ok) {
    let message = `Unable to load CV (${response.status}).`;
    try {
      const errJson = await response.json();
      if (errJson?.error?.message) message = errJson.error.message;
    } catch {
      // Ignore non-JSON error body.
    }
    throw new ApiError(message, { status: response.status, code: `HTTP_${response.status}` });
  }
  const blob = await response.blob();
  const filename =
    parseContentDispositionFilename(response.headers.get('content-disposition')) ||
    `${applicationId}_cv`;
  const contentType = response.headers.get('content-type') || blob.type || 'application/octet-stream';
  return { blob, filename, contentType };
}

export async function submitApplication(jobId, body, { signal } = {}) {
  return apiRequest(`/jobs/${encodeURIComponent(jobId)}/applications`, {
    method: 'POST',
    body,
    signal,
  });
}

export async function scoreApplication(jobId, applicationId, { signal } = {}) {
  return apiRequest(
    `/jobs/${encodeURIComponent(jobId)}/applications/${encodeURIComponent(applicationId)}/score`,
    { method: 'POST', signal },
  );
}

export async function setDecision(jobId, applicationId, decision, note, { actor, signal } = {}) {
  return apiRequest(
    `/jobs/${encodeURIComponent(jobId)}/applications/${encodeURIComponent(applicationId)}/decision`,
    {
      method: 'POST',
      signal,
      body: {
        decision,
        ...(note ? { note } : {}),
        ...(actor ? { actor } : {}),
      },
    },
  );
}

export async function getApplicationNotes(jobId, applicationId, { signal } = {}) {
  const payload = await apiRequest(
    `/jobs/${encodeURIComponent(jobId)}/applications/${encodeURIComponent(applicationId)}/notes`,
    { signal },
  );
  return {
    application_id: payload?.application_id || applicationId,
    job_id: payload?.job_id ?? Number(jobId),
    notes: safeArray(payload?.notes),
    activities: safeArray(payload?.activities),
  };
}

export async function addApplicationNote(jobId, applicationId, content, author, { signal } = {}) {
  return apiRequest(
    `/jobs/${encodeURIComponent(jobId)}/applications/${encodeURIComponent(applicationId)}/notes`,
    {
      method: 'POST',
      signal,
      body: {
        content,
        ...(author ? { author } : {}),
      },
    },
  );
}

export async function compareApplications(jobId, ids, { signal } = {}) {
  const list = safeArray(ids).map((id) => String(id).trim()).filter(Boolean);
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}/compare`, {
    signal,
    query: { ids: list.join(',') },
  });
  return {
    job_id: payload?.job_id ?? Number(jobId),
    job_title: payload?.job_title || '',
    blind_review: Boolean(payload?.blind_review),
    min_years_experience: toNumber(payload?.min_years_experience, 0),
    min_education: String(payload?.min_education || 'NONE').toUpperCase(),
    required_skills: safeArray(payload?.required_skills),
    nice_to_have_skills: safeArray(payload?.nice_to_have_skills),
    candidates: safeArray(payload?.candidates).map(normalizeApplication),
  };
}

function normalizeLeaderboardItem(raw) {
  return {
    ...raw,
    rank: toNumber(raw?.rank, 0),
    application_id: raw?.application_id || raw?.id,
    name: raw?.name || null,
    score: nullableNumber(raw?.score),
    matched_skills: safeArray(raw?.matched_skills),
    missing_skills: safeArray(raw?.missing_skills),
    years_experience: toNumber(raw?.years_experience, 0),
    education: String(raw?.education || 'NONE').toUpperCase(),
    decision: String(raw?.decision || 'NEW').toUpperCase(),
    knocked_out: Boolean(raw?.knocked_out),
    applied_at: raw?.applied_at || null,
  };
}

export async function getLeaderboard(jobId, params = {}, { signal } = {}) {
  const payload = await apiRequest(`/jobs/${encodeURIComponent(jobId)}/leaderboard`, {
    signal,
    query: {
      search: params.search,
      limit: params.limit,
      offset: params.offset,
      include_knocked_out:
        params.include_knocked_out === undefined ? undefined : Boolean(params.include_knocked_out),
      decision: params.decision,
      min_score: params.min_score,
    },
  });

  const items = payload?.items || payload?.leaderboard || (Array.isArray(payload) ? payload : []);
  return {
    job_id: payload?.job_id ?? jobId,
    blind_review: Boolean(payload?.blind_review),
    items: Array.isArray(items) ? items.map(normalizeLeaderboardItem).filter((item) => item.application_id) : [],
    total: toNumber(payload?.total, items.length),
    updated_at: payload?.updated_at || null,
  };
}

function normalizeCandidateStatus(payload, fallbackId = '') {
  if (!payload || typeof payload !== 'object') return null;
  return {
    ...payload,
    application_id: payload.application_id || fallbackId,
    job_title: payload.job_title || '',
    processing_status: String(payload.processing_status || 'QUEUED').toUpperCase(),
    score: nullableNumber(payload.score),
    breakdown: normalizeBreakdown(payload.breakdown),
    decision: String(payload.decision || 'NEW').toUpperCase(),
    decision_note: payload.decision_note || '',
    applied_at: payload.applied_at || null,
    scored_at: payload.scored_at || null,
  };
}

export async function getApplicationStatus(applicationId, { signal } = {}) {
  const payload = await apiRequest(`/applications/${encodeURIComponent(applicationId)}`, { signal });
  return normalizeCandidateStatus(payload, applicationId);
}

export async function lookupApplicationsByEmail(email, { signal } = {}) {
  const cleanEmail = String(email || '').trim();
  const payload = await apiRequest(`/applications/lookup?email=${encodeURIComponent(cleanEmail)}`, { signal });
  const list = Array.isArray(payload?.applications) ? payload.applications : [];
  return {
    email: payload?.email || cleanEmail.toLowerCase(),
    applications: list.map((item) => normalizeCandidateStatus(item)).filter(Boolean),
  };
}

const RECENT_APPS_STORAGE_KEY = 'smart-hiring.recent-applications';
const CANDIDATE_PROFILE_STORAGE_KEY = 'smart-hiring.candidate-profile';

function readStorageJson(key, fallback) {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return fallback;
    const raw = window.localStorage.getItem(key);
    if (!raw) return fallback;
    return JSON.parse(raw);
  } catch {
    return fallback;
  }
}

function writeStorageJson(key, value) {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return;
    window.localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Ignore storage quota or private-mode errors.
  }
}

export function getRecentApplications() {
  const parsed = readStorageJson(RECENT_APPS_STORAGE_KEY, []);
  return Array.isArray(parsed) ? parsed.filter((item) => item && item.application_id) : [];
}

export function saveRecentApplication(entry) {
  if (!entry || !entry.application_id) return;
  const prev = getRecentApplications().filter(
    (item) => item.application_id !== entry.application_id,
  );
  const next = [
    {
      application_id: entry.application_id,
      job_id: entry.job_id ?? null,
      job_title: entry.job_title || '',
      name: entry.name || '',
      email: entry.email || '',
      applied_at: entry.applied_at || new Date().toISOString(),
    },
    ...prev,
  ].slice(0, 8);
  writeStorageJson(RECENT_APPS_STORAGE_KEY, next);
}

export function getSavedCandidateProfile() {
  const saved = readStorageJson(CANDIDATE_PROFILE_STORAGE_KEY, null);
  if (!saved || typeof saved !== 'object') return null;
  return {
    name: saved.name || '',
    email: saved.email || '',
    phone: saved.phone || '',
    location: saved.location || '',
    years_experience: saved.years_experience ?? '',
    education: saved.education || 'BACHELOR',
    skills: saved.skills || '',
  };
}

export function saveCandidateProfile(profile) {
  if (!profile || (!profile.name && !profile.email)) return;
  writeStorageJson(CANDIDATE_PROFILE_STORAGE_KEY, {
    name: String(profile.name || '').trim(),
    email: String(profile.email || '').trim(),
    phone: String(profile.phone || '').trim(),
    location: String(profile.location || '').trim(),
    years_experience: profile.years_experience ?? '',
    education: profile.education || 'BACHELOR',
    skills: String(profile.skills || '').trim(),
  });
}

export function clearSavedCandidateProfile() {
  try {
    if (typeof window === 'undefined' || !window.localStorage) return;
    window.localStorage.removeItem(CANDIDATE_PROFILE_STORAGE_KEY);
  } catch {
    // Ignore storage errors.
  }
}
