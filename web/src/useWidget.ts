import { useEffect, useState } from 'react';
import type { Envelope } from './api';
import { useRefresh } from './refresh';

export type WidgetResult<T> = { status: 'loading' } | { status: 'done'; envelope: Envelope<T> };

/**
 * Fetches one Widget's endpoint, again on every Dashboard refresh. Each Widget
 * fetches its own, so a slow or failing Source never holds up another Widget.
 * While a refresh is in flight the Widget keeps showing what it has. When the
 * Dashboard's own server can't be reached, the Widget counts as unavailable.
 * After a failure the server names a retry time, and the Widget asks again
 * then rather than waiting for the next refresh. A Widget that changes its own
 * information passes a new version to fetch it again.
 */
export function useWidget<T>(path: string, version = 0): WidgetResult<T> {
  const { tick } = useRefresh();
  const [result, setResult] = useState<WidgetResult<T>>({ status: 'loading' });
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    let current = true;
    fetch(path)
      .then((res) => {
        if (!res.ok) throw new Error(`${path} answered ${res.status}`);
        return res.json() as Promise<Envelope<T>>;
      })
      .catch((): Envelope<T> => ({ state: 'unavailable' }))
      .then((envelope) => {
        if (current) setResult({ status: 'done', envelope });
      });
    return () => {
      current = false;
    };
  }, [path, version, tick, retry]);

  const nextRetryAt = result.status === 'done' ? result.envelope.nextRetryAt : undefined;
  useEffect(() => {
    if (!nextRetryAt) return;
    const id = setTimeout(() => setRetry((n) => n + 1), Math.max(0, Date.parse(nextRetryAt) - Date.now()));
    return () => clearTimeout(id);
  }, [nextRetryAt]);

  return result;
}
