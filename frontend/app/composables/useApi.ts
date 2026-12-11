import type { ApiError } from '~/types'

/** Thrown for any failed API call. message is safe to show to the user. */
export class ApiFailure extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public fields: Record<string, string> = {},
    public requestId = '',
  ) {
    super(message)
  }
}

type Query = Record<string, string | number | boolean | null | undefined>

/** Typed client for the Go API. Cookies ride along; writes are JSON so the
 * backend's CSRF check passes. Network failures flip the offline banner. */
// Requests the browser cancels while leaving the page are not errors.
let unloading = false
if (import.meta.client) {
  for (const ev of ['beforeunload', 'pagehide']) window.addEventListener(ev, () => { unloading = true })
  window.addEventListener('pageshow', () => { unloading = false })
}

export function useApi() {
  const base = useRuntimeConfig().public.apiBase
  const conn = useConnection()

  async function request<T>(method: string, path: string, opts: { query?: Query; body?: unknown } = {}): Promise<T> {
    const query = Object.fromEntries(Object.entries(opts.query ?? {}).filter(([, v]) => v !== undefined && v !== null && v !== ''))
    const write = method !== 'GET'
    let res: Response
    try {
      res = await $fetch.raw<T>(path, {
        baseURL: base,
        method: method as 'GET',
        query,
        body: write ? (opts.body ?? {}) as Record<string, unknown> : undefined,
        headers: write ? { 'Content-Type': 'application/json' } : undefined,
        credentials: 'include',
        ignoreResponseError: true,
        retry: 0,
      }) as unknown as Response
    } catch (e) {
      if (unloading) throw new ApiFailure(0, 'network', 'Page is closing.') // the browser cancelled it
      conn.markOffline()
      console.error(`[api] ${method} ${path} failed to reach the server`, e)
      throw new ApiFailure(0, 'network', "Can't reach the server.")
    }
    conn.markOnline()
    const requestId = res.headers.get('X-Request-ID') ?? ''
    const data = (res as unknown as { _data?: unknown })._data
    if (res.status === 401 && path !== '/api/me') {
      await navigateTo('/sign-in')
    }
    if (res.status >= 400) {
      const err = (data as { error?: ApiError } | undefined)?.error
      if (res.status !== 401) console.error(`[api] ${method} ${path} -> ${res.status} (request ${requestId})`, err)
      throw new ApiFailure(res.status, err?.code ?? 'error', err?.message ?? 'Something went wrong. Try again.', err?.fields ?? {}, requestId)
    }
    return data as T
  }

  return {
    base,
    get: <T>(path: string, query?: Query) => request<T>('GET', path, { query }),
    post: <T>(path: string, body?: unknown, query?: Query) => request<T>('POST', path, { body, query }),
    patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, { body }),
    del: <T = void>(path: string, body?: unknown) => request<T>('DELETE', path, { body }),
  }
}
