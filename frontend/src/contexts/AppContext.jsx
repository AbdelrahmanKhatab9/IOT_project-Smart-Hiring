import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import {
  getApiBase,
  getApiKey,
  persistApiBase,
  persistApiKey,
} from '../services/api';
import { getHealth } from '../services/analytics';
import { getStoredAdmin, loginAdminRequest, persistAdminSession } from '../services/auth';
import { EVENTS } from '../utils/events';

const AppContext = createContext(null);

function createToastId() {
  if (typeof crypto !== 'undefined' && crypto.randomUUID) return crypto.randomUUID();
  return `toast_${Date.now()}_${Math.random().toString(16).slice(2)}`;
}

function evaluateHealth(health) {
  if (!health) return 'offline';
  const dependencies = Object.values(health.dependencies || {});
  if (health.status !== 'ok') return 'degraded';
  if (dependencies.length > 0 && dependencies.some((value) => String(value).toLowerCase() !== 'ok')) {
    return 'degraded';
  }
  return 'online';
}

export function AppProvider({ children }) {
  const [apiKey, setApiKeyState] = useState(() => getApiKey());
  const [apiBase, setApiBaseState] = useState(() => getApiBase());
  const [adminUser, setAdminUser] = useState(() => getStoredAdmin());
  const [health, setHealth] = useState(null);
  const [healthLoading, setHealthLoading] = useState(false);
  const [backendState, setBackendState] = useState('unknown');
  const [toasts, setToasts] = useState([]);
  const [activeJob, setActiveJob] = useState(null);
  const [streamStatus, setStreamStatus] = useState('idle');

  const timers = useRef(new Map());
  const healthRequest = useRef(0);

  const dismiss = useCallback((id) => {
    const timer = timers.current.get(id);
    if (timer) {
      window.clearTimeout(timer);
      timers.current.delete(id);
    }
    setToasts((current) => current.filter((toast) => toast.id !== id));
  }, []);

  const push = useCallback(
    (input) => {
      const id = createToastId();
      const entry = {
        id,
        type: input.type || 'info',
        title: input.title || '',
        message: input.message || '',
        duration: input.duration ?? 5000,
      };
      setToasts((current) => [...current.slice(-3), entry]);
      if (entry.duration > 0) {
        const timer = window.setTimeout(() => {
          timers.current.delete(id);
          setToasts((current) => current.filter((toast) => toast.id !== id));
        }, entry.duration);
        timers.current.set(id, timer);
      }
      return id;
    },
    [],
  );

  const toast = useMemo(
    () => ({
      push,
      dismiss,
      success: (title, message, options = {}) =>
        push({ ...options, type: 'success', title, message }),
      error: (title, message, options = {}) =>
        push({ ...options, type: 'error', title, message }),
      info: (title, message, options = {}) =>
        push({ ...options, type: 'info', title, message }),
      warning: (title, message, options = {}) =>
        push({ ...options, type: 'warning', title, message }),
    }),
    [push, dismiss],
  );

  const checkBackend = useCallback(async () => {
    const requestId = ++healthRequest.current;
    setHealthLoading(true);
    try {
      const data = await getHealth();
      if (requestId !== healthRequest.current) return null;
      setHealth(data);
      setBackendState(evaluateHealth(data));
      return data;
    } catch {
      if (requestId !== healthRequest.current) return null;
      setHealth(null);
      setBackendState('offline');
      return null;
    } finally {
      if (requestId === healthRequest.current) setHealthLoading(false);
    }
  }, []);

  useEffect(() => {
    checkBackend();
    const interval = window.setInterval(() => {
      if (document.visibilityState === 'visible') checkBackend();
    }, 30000);
    const onVisible = () => {
      if (document.visibilityState === 'visible') checkBackend();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', onVisible);
      healthRequest.current += 1;
    };
  }, [checkBackend]);

  useEffect(() => {
    let lastNotice = 0;
    const onUnauthorized = () => {
      persistAdminSession(null);
      setAdminUser(null);
      if (Date.now() - lastNotice < 6000) return;
      lastNotice = Date.now();
      toast.warning(
        'Admin session required',
        'Please sign in with valid admin credentials.',
      );
    };
    window.addEventListener(EVENTS.unauthorized, onUnauthorized);
    return () => window.removeEventListener(EVENTS.unauthorized, onUnauthorized);
  }, [toast]);

  useEffect(
    () => () => {
      timers.current.forEach((timer) => window.clearTimeout(timer));
      timers.current.clear();
    },
    [],
  );

  const saveApiKey = useCallback((value) => {
    persistApiKey(value);
    setApiKeyState(String(value || '').trim());
  }, []);

  const saveApiBase = useCallback((value) => {
    persistApiBase(value);
    const resolved = getApiBase();
    setApiBaseState(resolved);
    return resolved;
  }, []);

  const loginAdmin = useCallback(async (credentials) => {
    const res = await loginAdminRequest(credentials);
    const key = String(res?.api_key || '').trim();
    if (key) {
      persistApiKey(key);
      setApiKeyState(key);
    }
    const session = { username: res?.username || 'admin', role: res?.role || 'admin' };
    persistAdminSession(session);
    setAdminUser(session);
    return session;
  }, []);

  const logoutAdmin = useCallback(() => {
    persistAdminSession(null);
    setAdminUser(null);
    persistApiKey('');
    setApiKeyState('');
  }, []);

  const isAdmin = Boolean(adminUser);

  const value = useMemo(
    () => ({
      apiKey,
      apiBase,
      saveApiKey,
      saveApiBase,
      adminUser,
      isAdmin,
      loginAdmin,
      logoutAdmin,
      health,
      healthLoading,
      backendState,
      checkBackend,
      toasts,
      toast,
      dismissToast: dismiss,
      activeJob,
      setActiveJob,
      streamStatus,
      setStreamStatus,
    }),
    [
      apiKey,
      apiBase,
      saveApiKey,
      saveApiBase,
      adminUser,
      isAdmin,
      loginAdmin,
      logoutAdmin,
      health,
      healthLoading,
      backendState,
      checkBackend,
      toasts,
      toast,
      dismiss,
      activeJob,
      streamStatus,
    ],
  );

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useApp() {
  const context = useContext(AppContext);
  if (!context) throw new Error('useApp must be used inside AppProvider');
  return context;
}
