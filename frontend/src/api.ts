import { language } from './pageLanguage'
// Generated schema types are the only frontend wire definitions.
import type { CancelResponse, Config, DisplayScan as Scan, Error as APIError, ScanRequest, ScanState, ValidatedVideo, VideoInput } from './generated'
export type { DisplayScan as Scan } from './generated'

export class RequestError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  headers.set('Accept-Language', language)
  const response = await fetch('/api/v1' + path, { ...init, headers })
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as Partial<APIError>
    throw new RequestError(response.status, body.error ?? `HTTP ${response.status}`)
  }
  return response.json() as Promise<T>
}
export const api = {
  validateVideo: (input: string, signal: AbortSignal) => request<ValidatedVideo>('/video/validate', {
    method: 'POST', signal, headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ input } satisfies VideoInput),
  }),
  history: (signal: AbortSignal) => request<Scan[]>('/scans?view=display', { signal }),
  get: (id: string, signal: AbortSignal) => request<Scan>(`/scans/${encodeURIComponent(id)}?view=display`, { signal }),
  config: (signal: AbortSignal) => request<Config>('/config', { signal }),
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
