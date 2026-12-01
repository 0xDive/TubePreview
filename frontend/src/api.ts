// Wire types mirror the Go domain model. All scan decisions are server-owned.
export type ScanState = 'queued' | 'running' | 'completed' | 'partial' | 'failed' | 'canceled'
export type Mode = 'quick' | 'deep'
export interface Asset {
  sha256: string
  pixelSha256: string
  width: number
  height: number
  mime: string
  bytes: number
}
export interface Probe {
  provider: string
  url: string
  requestedLocale?: string
  observedLocale?: string
  requestedRegion?: string
  kind?: string
  variant?: number
  outcome: string
  httpStatus?: number
  elapsedMs: number
  note?: string
  asset?: Asset
}
export interface Translation { title: string; description: string }
export interface Metadata {
  provider: string
  requestedLocale?: string
  requestedRegion?: string
  title?: string
  description?: string
  channelId?: string
  channelTitle?: string
  publishedAt?: string
  duration?: string
  tags: string[] | null
  translations?: Record<string, Translation>
  thumbnailUrls?: string[]
}
export interface Scan {
  id: string
  videoId: string
  mode: Mode
  state: ScanState
  createdAt: string
  updatedAt: string
  budget: number
  attempted: number
  planned: number
  probes: Probe[]
  metadata: Metadata[]
  warnings: string[]
}
export interface Config { locales: string[]; experimental: boolean; hasAPIKey: boolean }

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch('/api/v1' + path, init)
  if (!response.ok) {
    const body = await response.json().catch(() => ({})) as { error?: string }
    throw new Error(body.error ?? `HTTP ${{response.status}`)
  }
  return response.json() as Promise<T>
}
export const api = {
  config: () => request<Config>('/config'),
  history: () => request<Scan[]>('/scans'),
  get: (id: string) => request<Scan>(`/scans/${{encodeURIComponent(id)}`),
  start: (input: string, mode: Mode, locales: string[]) =>
    request<Scan>('/scans', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ input, mode, locales }),
    }),
  cancel: (id: string) => request<{ status: string }>(`/scans/${{encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  events: (id: string) => new EventSource(`/api/v1/scans/${{encodeURIComponent(id)}/events`),
  asset: (sha: string) => `/api/v1/assets/${{encodeURIComponent(sha)}`,
}
export function terminal(state: ScanState): boolean {
  return state !== 'queued' && state !== 'running'
}
