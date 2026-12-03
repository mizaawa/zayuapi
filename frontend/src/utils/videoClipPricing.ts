/** Duration of one video, in whole seconds. Both bounds are inclusive. */
export interface VideoClipDuration {
  start_seconds?: number | null
  end_seconds?: number | null
}

// The pricing API persists both bounds as signed 32-bit integers.
export const MAX_CLIP_SECONDS = 2_147_483_647

export function clipDurationKind({ start_seconds: start, end_seconds: end }: VideoClipDuration): 'any' | 'range' | 'invalid' {
  if (start == null && end == null) return 'any'
  if (start == null || end == null || !Number.isInteger(start) || !Number.isInteger(end)) return 'invalid'
  return start > 0 && end >= start && end <= MAX_CLIP_SECONDS ? 'range' : 'invalid'
}
