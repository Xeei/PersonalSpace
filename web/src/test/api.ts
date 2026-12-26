import { vi } from 'vitest';

/**
 * Replaces the Dashboard's API with canned responses, keyed by path, or by
 * method and path ("POST /api/homework") for changes. A function is called
 * with the request's body for its response. A path with no canned response
 * never answers, so its Widget stays Loading.
 */
export function stubApi(routes: Record<string, unknown> = {}) {
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const path = typeof input === 'string' ? input : input instanceof URL ? input.pathname : input.url;
    const key = init?.method ? `${init.method} ${path}` : path;
    if (!(key in routes)) {
      // Like a real request, it fails when it's cancelled.
      return new Promise<Response>((_, reject) => {
        init?.signal?.addEventListener('abort', () => reject(init.signal?.reason));
      });
    }
    const route = routes[key];
    const answer = typeof route === 'function' ? route(init?.body ? JSON.parse(String(init.body)) : undefined) : route;
    return Promise.resolve(answer instanceof Response ? answer : jsonResponse(answer));
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

export function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}
