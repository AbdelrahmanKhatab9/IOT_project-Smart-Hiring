import { apiRequest } from './api';
import { STORAGE_KEYS } from '../utils/constants';

export function getStoredAdmin() {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEYS.adminSession);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    return parsed && parsed.username ? parsed : null;
  } catch {
    return null;
  }
}

export function persistAdminSession(session) {
  try {
    if (!session) {
      window.localStorage.removeItem(STORAGE_KEYS.adminSession);
    } else {
      window.localStorage.setItem(STORAGE_KEYS.adminSession, JSON.stringify(session));
    }
  } catch {
    // Ignore storage quota / privacy mode errors.
  }
}

export async function loginAdminRequest({ username, password, apiKey }, { signal } = {}) {
  return apiRequest('/auth/login', {
    method: 'POST',
    signal,
    body: apiKey ? { api_key: apiKey } : { username, password },
  });
}
