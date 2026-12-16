import { STORAGE_KEYS } from '../utils/constants';
import { emitUnauthorized } from '../utils/events';

export const DEFAULT_API_BASE = (import.meta.env?.VITE_API_BASE || '/api/v1').trim();

function readStorage(key) {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(key, value) {
  try {
    if (value === null || value === undefined || value === '') {
      window.localStorage.removeItem(key);
    } else {
      window.localStorage.setItem(key, value);
    }
  } catch {
    // Storage can be unavailable in private browsing; the app keeps working in memory.
  }
}

export function normalizeApiBase(value) {
  const trimmed = String(value || '').trim();
  if (!trimmed) return DEFAULT_API_BASE;
  return trimmed.replace(/\/+$/, '');
}

export function getApiBase() {
  return normalizeApiBase(readStorage(STORAGE_KEYS.apiBase) || DEFAULT_API_BASE);
}

export function persistApiBase(value) {
  writeStorage(STORAGE_KEYS.apiBase, normalizeApiBase(value));
}

export function getApiKey() {
  return (readStorage(STORAGE_KEYS.apiKey) || '').trim();
}

export function persistApiKey(value) {
  writeStorage(STORAGE_KEYS.apiKey, String(value || '').trim());
}

export class ApiError extends Error {
  constructor(message, { code = 'UNKNOWN', status = 0, details = null, payload = null, cause = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.details = details;
    this.payload = payload;
    if (cause) this.cause = cause;
  }

  get isNetworkError() {
    return this.code === 'NETWORK';
  }

  get isUnauthorized() {
    return this.status === 401 || this.code === 'UNAUTHORIZED';
  }

  get isNotFound() {
    return this.status === 404 || this.code === 'NOT_FOUND';
  }

  get isClosed() {
    return this.status === 403 || this.code === 'JOB_CLOSED';
  }
}

function buildQuery(query) {
  if (!query) return '';
  const search = new URLSearchParams();
  Object.entries(query).forEach(([key, value]) => {
    if (value === undefined || value === null || value === '') return;
    if (Array.isArray(value)) {
      value.filter((item) => item !== '').forEach((item) => search.append(key, String(item)));
      return;
    }
    search.append(key, value instanceof Date ? value.toISOString() : String(value));
  });
  const serialized = search.toString();
  return serialized ? `?${serialized}` : '';
}

export function buildApiUrl(path, query) {
  const base = getApiBase();
  const suffix = path.startsWith('/') ? path : `/${path}`;
  return `${base}${suffix}${buildQuery(query)}`;
}

export function absoluteApiUrl(path, query) {
  const url = buildApiUrl(path, query);
  try {
    return new URL(url, window.location.origin).toString();
  } catch {
    return url;
  }
}

export function buildStreamUrl(jobId, { afterSeq } = {}) {
  return absoluteApiUrl(`/jobs/${encodeURIComponent(jobId)}/stream`, {
    after_seq: afterSeq || undefined,
  });
}

function messageFromPayload(payload, status) {
  if (!payload) return `Request failed with status ${status}.`;
  if (typeof payload === 'string') return payload;
  if (payload.error?.message) return payload.error.message;
  if (payload.message) return payload.message;
  return `Request failed with status ${status}.`;
}

export async function apiRequest(path, options = {}) {
  const {
    method = 'GET',
    body,
    query,
    signal,
    headers = {},
    credentials = 'same-origin',
  } = options;

  const requestHeaders = { Accept: 'application/json', ...headers };
  const apiKey = getApiKey();
  if (apiKey) requestHeaders['X-API-Key'] = apiKey;

  const init = { method, headers: requestHeaders, signal, credentials };

  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    requestHeaders['Content-Type'] = 'application/json';
    init.body = JSON.stringify(body);
  }

  let response;
  try {
    response = await fetch(buildApiUrl(path, query), init);
  } catch (error) {
    if (error?.name === 'AbortError') throw error;
    throw new ApiError(
      'The hiring API could not be reached. Check that the backend is running and verify the API URL in Settings.',
      { code: 'NETWORK', status: 0, cause: error },
    );
  }

  if (response.status === 204) return null;

  const contentType = response.headers.get('content-type') || '';
  let payload = null;

  if (contentType.includes('application/json')) {
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
  } else {
    const text = await response.text().catch(() => '');
    payload = text || null;
  }

  if (!response.ok) {
    if (response.status === 401) emitUnauthorized();
    const errorBody = payload?.error;
    const details = Array.isArray(errorBody?.details)
      ? errorBody.details
      : errorBody?.details
        ? [errorBody.details]
        : null;
    throw new ApiError(messageFromPayload(payload, response.status), {
      code: errorBody?.code || `HTTP_${response.status}`,
      status: response.status,
      details,
      payload,
    });
  }

  return payload;
}

export function errorMessage(error, fallback = 'Something went wrong. Please try again.') {
  if (!error) return fallback;
  if (error instanceof ApiError) {
    if (error.details?.length) return `${error.message} (${error.details.join('; ')})`;
    return error.message || fallback;
  }
  return error.message || fallback;
}
