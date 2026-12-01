import { locale } from './i18n'
// Generated schema types are the only frontend wire definitions.
import type { components } from './api.generated'

export type ScanState = components['schemas']['ScanState']
export type Asset = components['schemas']['Asset']
export type Probe = components['schemas']['Probe']
export type Scan = components['schemas']['DisplayScan']
type ScanRequest = components['schemas']['ScanRequest']
type CancelResponse = components['schemas']['CancelResponse']
type APIError = components['schemas']['Error']

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  headers.set('Accept-Language', locale.value)
  const response = await fetch('/api/v1' + path, { ...init, headers })
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as Partial<APIError>
    throw new Error(body.error ?? `HTTP ${response.status}`)
  }
  return response.json() as Promise<T>
}
export const api = {
  history: (signal: AbortSignal) => request<Scan[]>('/scans?view=display', { signal }),
  get: (id: string, signal: AbortSignal) => request<Scan>(`/scans/${encodeURIComponent(id)}?view=display`, { signal }),
  config: (signal: AbortSignal) => request<components['schemas']['Config']>('/config', { signal }),
  start: (input: string, locales: string[] | undefined, signal: AbortSignal) =>
    request<Scan>('/scans?view=display', {
      method: 'POST', signal, headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ input, mode: 'quick', refresh: false, locales } satisfies ScanRequest),
    }),
  cancel: (id: string, signal: AbortSignal) => request<CancelResponse>(`/scans/${encodeURIComponent(id)}/cancel`, { method: 'POST', signal }),
  events: (id: string) => new EventSource(`/api/v1/scans/${encodeURIComponent(id)}/events?view=display`),
  asset: (sha: string) => `/api/v1/assets/${encodeURIComponent(sha)}`,
}
export function terminal(state: ScanState): boolean {
  return state !== 'queued' && state !== 'running'
}
