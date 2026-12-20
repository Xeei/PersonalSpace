import { vi } from 'vitest';

/**
 * Replaces the Dashboard's API with canned responses, keyed by path. A path
 * with no canned response never answers, so its Widget stays Loading.
 */
export function stubApi(routes: Record<string, unknown> = {}) {
  const fetchMock = vi.fn((input: RequestInfo | URL) => {
    const path = typeof input === 'string' ? input : input instanceof URL ? input.pathname : input.url;
    if (!(path in routes)) return new Promise<Response>(() => {});
    return Promise.resolve(
      new Response(JSON.stringify(routes[path]), { status: 200, headers: { 'Content-Type': 'application/json' } }),
    );
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}
