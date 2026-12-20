import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';

/** How often the whole Dashboard refetches, so a tab left open stays current. */
export const REFRESH_INTERVAL_MS = 5 * 60 * 1000;

type Refresh = {
  /** Goes up by one on every refresh; Widgets refetch when it changes. */
  tick: number;
  /** When the Dashboard last refreshed. */
  refreshedAt: Date;
};

const RefreshContext = createContext<Refresh>({ tick: 0, refreshedAt: new Date(0) });

/** Refreshes everything inside it every 5 minutes. */
export function AutoRefresh({ children }: { children: ReactNode }) {
  const [refresh, setRefresh] = useState<Refresh>(() => ({ tick: 0, refreshedAt: new Date() }));

  useEffect(() => {
    const id = setInterval(() => {
      setRefresh((r) => ({ tick: r.tick + 1, refreshedAt: new Date() }));
    }, REFRESH_INTERVAL_MS);
    return () => clearInterval(id);
  }, []);

  return <RefreshContext.Provider value={refresh}>{children}</RefreshContext.Provider>;
}

export function useRefresh(): Refresh {
  return useContext(RefreshContext);
}
