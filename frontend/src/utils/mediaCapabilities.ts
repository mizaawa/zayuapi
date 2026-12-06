export interface MediaLimits {
  max_images?: number | null
  max_audios?: number | null
  max_videos?: number | null
  min_seconds?: number | null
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

type DurationRange = { min: number; max: number }

// Without a selected resolution the plaza shows the union, not an envelope over tier gaps.
export function videoDurationRanges(
  caps: MediaCapabilities | undefined, native: ReturnType<typeof miniMaxVideoModelLimits>,
  resolution?: string, maxSeconds = Infinity,
): DurationRange[] {
  if (caps?.resolutions && (!caps.resolutions.length || (resolution != null && !caps.resolutions.includes(resolution)))) return []
  const min = Math.max(1, caps?.min_seconds ?? 1, native?.minDuration ?? 1)
  const max = Math.min(maxSeconds, caps?.max_seconds ?? Infinity, native?.maxDuration ?? Infinity)
  const tiers = caps?.duration_tiers
  const ranges = tiers?.length
    ? tiers.filter(t => resolution == null || t.resolution === resolution)
        .map(t => ({ min: Math.max(min, t.start ?? min), max: Math.min(max, t.end ?? max) }))
    : [{ min, max }]
  if (native?.fixedDurations) {
    return native.durations.filter(n => ranges.some(r => r.min <= n && n <= r.max)).map(n => ({ min: n, max: n }))
  }
  const merged: DurationRange[] = []
  for (const r of ranges.filter(r => r.min <= r.max).sort((a, b) => a.min - b.min)) {
    const previous = merged.at(-1)
    // Merge overlapping options, not adjacent tiers: [5,5] and [6,6] are distinct fixed choices.
    if (previous && r.min <= previous.max) previous.max = Math.max(previous.max, r.max)
    else merged.push(r)
  }
  return merged
}

export function formatVideoDurationRanges(ranges: DurationRange[], t: (key: string, params?: Record<string, number>) => string, showMinimum = false) {
  if (!ranges.length) return t('videoWorkbench.notSupported')
  return ranges.map(({ min, max }) => {
    if (min === max) return t('videoWorkbench.seconds', { count: min })
    if (max === Infinity) return min === 1 && !showMinimum ? t('admin.channels.form.unlimited') : t('videoWorkbench.minSeconds', { count: min })
    if (min === 1 && !showMinimum) return t('videoWorkbench.maxSeconds', { count: max })
    return t('videoClipPricing.secondsRange', { start: min, end: max })
  }).join(' / ')
}

export function ratioKey(value: string): string {
  if (!/^[1-9]\d*:[1-9]\d*$/.test(value)) return ''
  const [w, h] = value.split(':').map(Number) as [number, number]
  if (w > 10000 || h > 10000) return ''
  let a = w, b = h
  while (b) [a, b] = [b, a % b]
  return (w/a) + ':' + (h/a)
}
