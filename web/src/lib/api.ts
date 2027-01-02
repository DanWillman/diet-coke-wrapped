// Fetch wrapper for the API. Every call sends X-Requested-With so Cloudflare
// Access answers an expired session with 401 instead of a login redirect.

export type ApiResult<T> =
  | { kind: 'ok'; status: number; data: T }
  | { kind: 'auth' }                        // session expired: needs sign-in
  | { kind: 'retry'; reason: string }       // network or server trouble: try later
  | { kind: 'rejected'; status: number; message: string }; // permanent: needs correction

export type Fetch = typeof fetch;

export async function api<T>(path: string, init: RequestInit = {}, f: Fetch = fetch): Promise<ApiResult<T>> {
  const headers = new Headers(init.headers);
  headers.set('X-Requested-With', 'XMLHttpRequest');
  headers.set('Accept', 'application/json');
  if (init.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');
  let res: Response;
  try {
    res = await f(path, { ...init, headers, credentials: 'same-origin', redirect: 'manual', cache: 'no-store' });
  } catch (e) {
    return { kind: 'retry', reason: 'offline' };
  }
  // Fallbacks for an expired session: a redirect, or an HTML login page.
  if (res.type === 'opaqueredirect' || res.redirected || (res.status >= 300 && res.status < 400)) return { kind: 'auth' };
  if (res.status === 401 || res.status === 403) return { kind: 'auth' };
  const ct = res.headers.get('Content-Type') || '';
  if (res.ok) {
    if (res.status === 204) return { kind: 'ok', status: 204, data: undefined as T };
    if (!ct.includes('application/json')) return { kind: 'auth' };
    try {
      return { kind: 'ok', status: res.status, data: (await res.json()) as T };
    } catch {
      return { kind: 'retry', reason: 'bad response' };
    }
  }
  if (res.status >= 500 || res.status === 408 || res.status === 429) return { kind: 'retry', reason: `HTTP ${res.status}` };
  if (!ct.includes('application/json')) return { kind: 'auth' }; // e.g. an HTML error page from the proxy
  let message = `HTTP ${res.status}`;
  try {
    message = ((await res.json()) as { error?: string }).error || message;
  } catch { /* keep default */ }
  return { kind: 'rejected', status: res.status, message };
}
