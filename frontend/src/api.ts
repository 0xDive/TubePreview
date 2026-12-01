// Generated schema types are the only frontend wire definitions.
import type { components } from './api.generated'

export type ScanState = components['schemas']['ScanState']
export type Mode = components['schemas']['Mode']
export type Asset = components['schemas']['Asset']
export type Probe = components['schemas']['Probe']
export type Translation = components['schemas']['Translation']
export type Metadata = components['schemas']['Metadata']
export type Scan = components['schemas']['Scan']
export type Config = components['schemas']['Config']
type ScanRequest = components['schemas']['ScanRequest']
type CancelResponse = components['schemas']['CancelResponse']
type APIError = components['schemas']['Error']

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch('/api/v1' + path, init)
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as Partial<APIError>
    throw new Error(body.error ?? `HTTP ${response.status}`)
  }
  return response.json() as Promise<T>
}
export const api = {
  config: () => request<Config>('/config'),
  history: () => request<Scan[]>('/scans'),
  get: (id: string) => request<Scan>(`/scans/${encodeURIComponent(id)}`),
  start: (input: string, mode: Mode, locales: string[]) =>
    request<Scan>('/scans', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ input, mode, locales } satisfies ScanRequest),
    }),
  cancel: (id: string) => request<CancelResponse>(`/scans/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  events: (id: string) => new EventSource(`/api/v1/scans/${encodeURIComponent(id)}/events`),
  asset: (sha: string) => `/api/v1/assets/${encodeURIComponent(sha)}`,
}
export function terminal(state: ScanState): boolean {
  return state !== 'queued' && state !== 'running'
}
