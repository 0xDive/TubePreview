import type { Scan } from './api'
import previewSize from '../../internal/domain/preview.json'

export const previewLabel = `${previewSize.width} × ${previewSize.height}`

export type Group = Scan['covers'][number]
