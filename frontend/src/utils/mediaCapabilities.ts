export interface MediaLimits {
  max_images?: number | null
  max_audios?: number | null
  max_videos?: number | null
  max_seconds?: number | null
  ratios?: string[] | null
}
export interface MediaCapabilities extends MediaLimits {
  resolutions?: string[] | null
  duration_tiers?: { resolution: string; start?: number; end?: number }[]
}
export type VideoReferenceKind = 'images' | 'audios' | 'videos'

// A price card can narrow a model's native limits, but cannot extend them.
export function videoReferenceLimit(kind: VideoReferenceKind, limits: MediaLimits | undefined, native: Record<VideoReferenceKind, number> | null): number {
  return Math.min(limits?.[`max_${kind}`] ?? Infinity, native?.[kind] ?? Infinity)
}

export function miniMaxVideoModelLimits(model: string) {
  const id = model.trim().toLowerCase()
  if (id === 'minimax-h3' || id.startsWith('minimax-h3-')) {
    return {
      durations: [5, 10, 12, 15], defaultDuration: 5, minDuration: 4, maxDuration: 15,
      fixedDurations: false, images: 9, videos: 3, audios: 3, requiresImage: false,
      ratios: ['21:9', '16:9', '4:3', '1:1', '3:4', '9:16']
    }
  }
  if (['minimax-hailuo-2.3', 'minimax-hailuo-2.3-fast', 'minimax-hailuo-02'].includes(id)) {
    return {
      durations: [6, 10], defaultDuration: 6, minDuration: 6, maxDuration: 10,
      fixedDurations: true, images: 2, videos: 0, audios: 0,
      requiresImage: id === 'minimax-hailuo-2.3-fast', ratios: null
    }
  }
  return null
}

export function ratioKey(value: string): string {
  if (!/^[1-9]\d*:[1-9]\d*$/.test(value)) return ''
  const [w, h] = value.split(':').map(Number) as [number, number]
  if (w > 10000 || h > 10000) return ''
  let a = w, b = h
  while (b) [a, b] = [b, a % b]
  return (w/a) + ':' + (h/a)
}
