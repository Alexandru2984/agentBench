import { trServer } from './translate'

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) { super(message); this.name = 'ApiError' }
}

let csrfToken = ''
type Transport = (path: string, options: RequestInit) => Promise<Response>
let transport: Transport = (path, options) => fetch(path, options)
// The public demo answers requests in the browser instead of the server.
export const isDemo = /^\/demo(\/|$)/.test(location.pathname)
export const setTransport = (next: Transport) => { transport = next }
export const setCSRFToken = (token: string) => { csrfToken = token }

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body && !(options.body instanceof FormData) && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  if (options.method && !['GET', 'HEAD', 'OPTIONS'].includes(options.method.toUpperCase()) && csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const response = await transport(`/api/v1${path}`, { ...options, headers, credentials: 'same-origin' })
  if (response.status === 204) return undefined as T
  const contentType = response.headers.get('content-type') ?? ''
  const body: unknown = contentType.includes('json') ? await response.json() : await response.text()
  if (!response.ok) {
    const message = typeof body === 'object' && body && 'error' in body ? (body.error as { message?: string }).message : 'Request failed'
    const code = typeof body === 'object' && body && 'error' in body ? (body.error as { code?: string }).code : 'request_failed'
    if (response.status === 401 && !path.startsWith('/auth/')) window.dispatchEvent(new Event('agentbench:unauthorized'))
    throw new ApiError(response.status, code ?? 'request_failed', trServer(message ?? 'Request failed'))
  }
  return body as T
}

export const exportURL = (file: 'usage.csv' | 'report.json', query: string) => `/api/v1/export/${file}?${query}`
export const jsonBody = (value: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(value) })
export const patchBody = (value: unknown): RequestInit => ({ method: 'PATCH', body: JSON.stringify(value) })
export const deleteRequest: RequestInit = { method: 'DELETE' }
