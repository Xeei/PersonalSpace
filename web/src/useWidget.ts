import { useEffect, useState } from 'react';
import type { Envelope } from './api';

export type WidgetResult<T> = { status: 'loading' } | { status: 'done'; envelope: Envelope<T> };

/**
 * Fetches one Widget's endpoint. Each Widget fetches its own, so a slow or
 * failing Source never holds up another Widget. When the Dashboard's own server
 * can't be reached, the Widget counts as unavailable.
 */
export function useWidget<T>(path: string): WidgetResult<T> {
  const [result, setResult] = useState<WidgetResult<T>>({ status: 'loading' });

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
  }, [path]);

  return result;
}
