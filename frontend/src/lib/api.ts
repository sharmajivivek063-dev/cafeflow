import type { ZodType } from 'zod'

const base = import.meta.env.MODE === 'mock' ? '/api/v1' : (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080/api/v1')

export class ApiError extends Error {
  constructor(readonly status: number, readonly retryAfter: string | null = null) {
    super('CafeFlow request failed')
  }
}

export async function getJson<T>(path: string, schema: ZodType<T>, signal?: AbortSignal): Promise<T> {
  const timeout = AbortSignal.timeout(10_000)
  const response = await fetch(base.replace(/\/+$/, '') + path, {
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
    headers: { Accept: 'application/json' },
    credentials: 'include',
  })
  if (!response.ok) throw new ApiError(response.status, response.headers.get('Retry-After'))
  return schema.parse(await response.json())
}

export function catalogError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 404) return 'This item is no longer available on the menu.'
    if (error.status === 429) {
      const seconds = Number(error.retryAfter)
      return seconds > 0 && Number.isFinite(seconds)
        ? `Too many requests. Try again in ${seconds} seconds.`
        : 'Too many requests. Wait a moment before trying again.'
    }
    if (error.status === 401 || error.status === 403) return 'The café API denied access to this menu.'
  }
  return 'We couldn’t load the menu. Check your connection and try again.'
}
