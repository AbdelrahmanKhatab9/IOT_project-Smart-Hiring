import { useEffect, useRef, useState } from 'react';
import { buildStreamUrl } from '../services/api';

const EVENT_TYPES = [
  'TOP_CHANGED',
  'APPLICATION_SCORED',
  'DECISION_CHANGED',
  'JOB_UPDATED',
  'RESCORE_COMPLETED',
  'JOB_CLOSED',
  'STATS',
];

/**
 * Subscribes to a job's SSE stream. EventSource cannot send headers, which is fine:
 * the stream is public even when AUTH=1. Reconnects with capped exponential backoff.
 */
export function useSSE(jobId, { enabled = true, onEvent } = {}) {
  const [status, setStatus] = useState('idle');
  const [lastEvent, setLastEvent] = useState(null);
  const handlerRef = useRef(onEvent);
  handlerRef.current = onEvent;

  useEffect(() => {
    if (!enabled || !jobId) {
      setStatus('idle');
      return undefined;
    }

    let source = null;
    let retryTimer = null;
    let retryCount = 0;
    let disposed = false;

    const scheduleReconnect = () => {
      if (disposed) return;
      const delay = Math.min(15000, 1000 * 2 ** retryCount);
      retryCount += 1;
      retryTimer = window.setTimeout(connect, delay);
    };

    const dispatch = (fallbackType, message) => {
      let payload = null;
      try {
        payload = message.data ? JSON.parse(message.data) : null;
      } catch {
        payload = null;
      }
      const event = {
        type: payload?.type || fallbackType || 'message',
        data: payload,
        id: message.lastEventId || null,
        receivedAt: Date.now(),
      };
      setLastEvent(event);
      handlerRef.current?.(event);
    };

    const connect = () => {
      if (disposed) return;
      setStatus(retryCount === 0 ? 'connecting' : 'reconnecting');
      try {
        source = new EventSource(buildStreamUrl(jobId));
      } catch {
        scheduleReconnect();
        return;
      }

      source.onopen = () => {
        retryCount = 0;
        setStatus('live');
      };

      source.onerror = () => {
        if (disposed) return;
        setStatus('reconnecting');
        source?.close();
        source = null;
        scheduleReconnect();
      };

      source.onmessage = (message) => dispatch('message', message);
      EVENT_TYPES.forEach((type) => {
        source.addEventListener(type, (message) => dispatch(type, message));
      });
    };

    connect();

    return () => {
      disposed = true;
      if (retryTimer) window.clearTimeout(retryTimer);
      source?.close();
    };
  }, [jobId, enabled]);

  return { status, lastEvent };
}
