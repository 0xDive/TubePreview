import type { Asset, Probe } from './api'

export interface Group { asset: Asset; observations: Probe[] }

// Group exact decoded pixels only. Never merge translated text by similarity.
export function groupImages(probes: Probe[]): Group[] {
  const groups = new Map<string, Group>()
  for (const probe of probes) {
    if (!probe.asset) continue
    const key = probe.asset.pixelSha256
    const previous = groups.get(key)
    if (previous) previous.observations.push(probe)
    else groups.set(key, { asset: probe.asset, observations: [probe] })
  }
  return [...groups.values()].sort((a, b) => b.asset.width * b.asset.height - a.asset.width * a.asset.height)
}
