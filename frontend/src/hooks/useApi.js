import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError } from '../services/api';

/**
 * Small data-fetching hook with abort handling and silent refreshes.
 * The fetcher receives `{ signal }` so services can forward it to fetch.
 */
export function useApi(fetcher, deps = [], options = {}) {
  const { enabled = true, initialData = null, keepPreviousData = false } = options;
  const fetcherRef = useRef(fetcher);
  fetcherRef.current = fetcher;

  const [data, setData] = useState(initialData);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(Boolean(enabled));
  const [refreshing, setRefreshing] = useState(false);

  const requestId = useRef(0);
  const controllerRef = useRef(null);
  const hasLoadedRef = useRef(initialData != null);

  const execute = useCallback(async (refreshOptions = {}) => {
    const { silent = false } = refreshOptions;
    controllerRef.current?.abort();
    const controller = new AbortController();
    controllerRef.current = controller;
    const id = ++requestId.current;

    setError(null);
    if (silent || (keepPreviousData && hasLoadedRef.current)) {
      setRefreshing(true);
    } else {
      setLoading(true);
    }

    try {
      const result = await fetcherRef.current({ signal: controller.signal });
      if (id === requestId.current) {
        hasLoadedRef.current = true;
        setData(result);
        setError(null);
      }
      return result;
    } catch (caught) {
      if (caught?.name === 'AbortError') return null;
      if (id === requestId.current) {
        setError(
          caught instanceof ApiError
            ? caught
            : new ApiError(caught?.message || 'Unable to load data.', { code: 'UNKNOWN' }),
        );
      }
      return null;
    } finally {
      if (id === requestId.current) {
        setLoading(false);
        setRefreshing(false);
      }
    }
  }, []);

  useEffect(() => {
    if (!enabled) {
      setLoading(false);
      setRefreshing(false);
      return undefined;
    }
    execute();
    return () => {
      controllerRef.current?.abort();
    };
    // Page-level deps intentionally drive refetching; fetcher is kept fresh through a ref.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, ...deps]);

  const updateData = useCallback((next) => {
    setData((previous) => (typeof next === 'function' ? next(previous) : next));
  }, []);

  return { data, error, loading, refreshing, refresh: execute, setData: updateData };
}
