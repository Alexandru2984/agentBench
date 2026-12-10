import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError, setCSRFToken } from './api'

describe('API client', () => {
  afterEach(() => { vi.unstubAllGlobals(); setCSRFToken('') })
  it('sends cookies and CSRF for mutations', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }))
    vi.stubGlobal('fetch', fetchMock)
    setCSRFToken('synthetic-csrf')
    await api('/projects', { method: 'POST', body: '{}' })
    const [, options] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect((options.headers as Headers).get('X-CSRF-Token')).toBe('synthetic-csrf')
    expect(options.credentials).toBe('same-origin')
  })
  it('surfaces consistent API errors', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: { code: 'csrf_rejected', message: 'Rejected' } }), { status: 403, headers: { 'Content-Type': 'application/json' } })))
    const promise = api('/projects', { method: 'POST', body: '{}' })
    await expect(promise).rejects.toBeInstanceOf(ApiError)
    await expect(promise).rejects.toMatchObject({ status: 403, code: 'csrf_rejected' })
  })
})
