export interface MediaLimits {
  max_images?: number | null
  max_audios?: number | null
  max_seconds?: number | null
  ratios?: string[] | null
}
export interface MediaCapabilities extends MediaLimits {
  resolutions?: string[] | null
  duration_tiers?: { resolution: string; start?: number; end?: number }[]
}
export function ratioKey(value: string): string {
  if (!/^[1-9]\d*:[1-9]\d*$/.test(value)) return ''
  const [w, h] = value.split(':').map(Number) as [number, number]
  if (w > 10000 || h > 10000) return ''
  let a = w, b = h
  while (b) [a, b] = [b, a % b]
  return (w/a) + ':' + (h/a)
}
