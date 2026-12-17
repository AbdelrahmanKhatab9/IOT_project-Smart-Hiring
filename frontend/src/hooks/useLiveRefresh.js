import { useEffect, useState } from 'react';

/**
 * Turns relevant live events into a debounced revision counter,
 * so pages can simply include `revision` in their fetch dependencies.
 */
export function useLiveRefresh(event, types, { delay = 600 } = {}) {
  const [revision, setRevision] = useState(0);
  const typesKey = types.join('|');

  useEffect(() => {
    if (!event || !typesKey.split('|').includes(event.type)) return undefined;
    const timer = window.setTimeout(() => {
      setRevision((value) => value + 1);
    }, delay);
    return () => window.clearTimeout(timer);
  }, [event, typesKey, delay]);

  return revision;
}
