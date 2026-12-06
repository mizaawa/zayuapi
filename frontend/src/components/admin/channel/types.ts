import { BILLING_MODE_VIDEO_PER_REQUEST, VIDEO_RESOLUTIONS, isTokenMode } from '@/constants/channel'
import { clipDurationKind, MAX_CLIP_SECONDS, type VideoClipDuration } from '@/utils/videoClipPricing'
import { ratioKey } from '@/utils/mediaCapabilities'
import type { TokenWindowForm } from '@/utils/tokenPriceWindows'
import type { BillingMode, PricingInterval } from '@/api/admin/channels'

type TranslateFn = (key: string, params?: Record<string, unknown>) => string

export interface IntervalFormEntry extends VideoClipDuration {
  min_tokens: number
  max_tokens: number | null
  tier_label: string
  input_price: number | string | null
  output_price: number | string | null
  cache_write_price: number | string | null
  cache_read_price: number | string | null
  per_request_price: number | string | null
  sort_order: number
}

export interface PricingFormEntry {
  media_limits?: import('@/utils/mediaCapabilities').MediaLimits
  time_windows?: TokenWindowForm[]
  models: string[]
  billing_mode: BillingMode
  input_price: number | string | null
  output_price: number | string | null
  cache_write_price: number | string | null
  cache_read_price: number | string | null
  image_input_price: number | string | null
  image_output_price: number | string | null
  per_request_price: number | string | null
  intervals: IntervalFormEntry[]
}

// 价格转换：后端存 per-token，前端显示 per-MTok ($/1M tokens)
const MTOK = 1_000_000

export function toNullableNumber(val: number | string | null | undefined): number | null {
  if (val === null || val === undefined || val === '') return null
  const num = Number(val)
  return isNaN(num) ? null : num
}

/** 前端显示值($/MTok) → 后端存储值(per-token) */
export function mTokToPerToken(val: number | string | null | undefined): number | null {
  const num = toNullableNumber(val)
  return num === null ? null : parseFloat((num / MTOK).toPrecision(10))
}

/** 后端存储值(per-token) → 前端显示值($/MTok) */
export function perTokenToMTok(val: number | null | undefined): number | null {
  if (val === null || val === undefined) return null
  // toPrecision(10) 消除 IEEE 754 浮点乘法精度误差，如 5e-8 * 1e6 = 0.04999...96 → 0.05
  return parseFloat((val * MTOK).toPrecision(10))
}

export function apiIntervalsToForm(intervals: PricingInterval[]): IntervalFormEntry[] {
  return (intervals || []).map(iv => ({
    min_tokens: iv.min_tokens,
    max_tokens: iv.max_tokens,
    tier_label: iv.tier_label || '',
    start_seconds: iv.start_seconds,
    end_seconds: iv.end_seconds,
    input_price: perTokenToMTok(iv.input_price),
    output_price: perTokenToMTok(iv.output_price),
    cache_write_price: perTokenToMTok(iv.cache_write_price),
    cache_read_price: perTokenToMTok(iv.cache_read_price),
    per_request_price: iv.per_request_price,
    sort_order: iv.sort_order
  }))
}

export function formIntervalsToAPI(intervals: IntervalFormEntry[], mode: BillingMode): PricingInterval[] {
  return (intervals || []).map(iv => ({
    min_tokens: iv.min_tokens,
    max_tokens: iv.max_tokens,
    tier_label: iv.tier_label,
    ...(mode === BILLING_MODE_VIDEO_PER_REQUEST && {
      start_seconds: iv.start_seconds ?? undefined,
      end_seconds: iv.end_seconds ?? undefined,
    }),
    input_price: mTokToPerToken(iv.input_price),
    output_price: mTokToPerToken(iv.output_price),
    cache_write_price: mTokToPerToken(iv.cache_write_price),
    cache_read_price: mTokToPerToken(iv.cache_read_price),
    per_request_price: toNullableNumber(iv.per_request_price),
    sort_order: iv.sort_order
  }))
}

// ── 模型模式冲突检测 ──────────────────────────────────────

interface ModelPattern {
  pattern: string
  prefix: string  // 保留模型名大小写, 通配符去掉尾部 *
  wildcard: boolean
}

function toModelPattern(model: string, pricing: boolean): ModelPattern {
  const id = pricing && /^claude-/i.test(model) ? model.replace(/\./g, '-') : model.trim()
  const wildcard = id.endsWith('*')
  return {
    pattern: model,
    prefix: wildcard ? id.slice(0, -1) : id,
    wildcard,
  }
}

function patternsConflict(a: ModelPattern, b: ModelPattern): boolean {
  if (!a.wildcard && !b.wildcard) return a.prefix === b.prefix
  // A wildcard keeps its historical case-insensitive matching range.
  const left = a.prefix.toLowerCase(), right = b.prefix.toLowerCase()
  return (a.wildcard && right.startsWith(left)) || (b.wildcard && left.startsWith(right))
}

/** 检测模型模式列表中的冲突，返回冲突的两个模式名；无冲突返回 null */
export function findModelConflict(models: string[], pricing = true): [string, string] | null {
  const patterns = models.map(model => toModelPattern(model, pricing))
  for (let i = 0; i < patterns.length; i++) {
    for (let j = i + 1; j < patterns.length; j++) {
      if (patternsConflict(patterns[i], patterns[j])) {
        return [patterns[i].pattern, patterns[j].pattern]
      }
    }
  }
  return null
}

// ── 区间校验 ──────────────────────────────────────────────

/** 校验区间列表的合法性，返回错误消息；通过则返回 null
 *
 * mode 决定区间语义：
 * - token：区间是上下文 token 数分段 (min, max]，不能重叠，无上限段必须放最后
 * - per_request / image：区间是按 tier_label 分层（1K/2K/4K 等），后端按 label
 *   匹配，不依赖 min/max，因此跳过重叠 / last-unlimited 校验
 */
export function validateIntervals(
  intervals: IntervalFormEntry[],
  mode: BillingMode,
  t: TranslateFn,
): string | null {
  if (!intervals || intervals.length === 0) return null

  // 按 min_tokens 排序（不修改原数组）
  const sorted = [...intervals].sort((a, b) => a.min_tokens - b.min_tokens)

  for (let i = 0; i < sorted.length; i++) {
    const err = validateSingleInterval(sorted[i], i, t)
    if (err) return err
  }

  if (mode === BILLING_MODE_VIDEO_PER_REQUEST) return validateClipTiers(intervals, t)
  // per_request / image 模式按 tier_label 匹配，不做 token 区间重叠校验
  if (mode !== 'token') return null
  return checkIntervalOverlap(sorted, t)
}

function validateClipTiers(intervals: IntervalFormEntry[], t: TranslateFn): string | null {
  const byResolution = new Map<string, { start: number; end: number; index: number }[]>()
  for (const [i, tier] of intervals.entries()) {
    const index = i + 1
    const resolution = tier.tier_label.trim().toLowerCase()
    if (!VIDEO_RESOLUTIONS.some(value => value === resolution)) {
      return intervalValidationMessage(t, 'videoResolution', { index })
    }
    if (clipDurationKind(tier) === 'invalid') {
      return intervalValidationMessage(t, 'videoDuration', { index, max: MAX_CLIP_SECONDS })
    }
    if (tier.per_request_price == null || tier.per_request_price === '' || !Number.isFinite(Number(tier.per_request_price))) {
      return intervalValidationMessage(t, 'videoPriceRequired', { index })
    }
    const ranges = byResolution.get(resolution) ?? []
    // An all-duration tier covers every positive second and conflicts with any sibling.
    ranges.push({ start: tier.start_seconds ?? 1, end: tier.end_seconds ?? Infinity, index })
    byResolution.set(resolution, ranges)
  }
  for (const [resolution, ranges] of byResolution) {
    ranges.sort((a, b) => a.start - b.start)
    for (let i = 1; i < ranges.length; i++) {
      if (ranges[i].start <= ranges[i - 1].end) {
        return intervalValidationMessage(t, 'videoDurationConflict', {
          resolution, first: ranges[i - 1].index, second: ranges[i].index,
        })
      }
    }
  }
  return null
}

export function validatePricingTiers(entry: PricingFormEntry, t: TranslateFn): string | null {
  const { billing_mode: mode, intervals, per_request_price: price } = entry
  if (entry.media_limits) {
    const m = entry.media_limits
    if ([m.max_images, m.max_audios, m.max_videos, m.min_seconds, m.max_seconds].some(n => n != null && (!Number.isSafeInteger(n) || n < 0 || n > 2147483647))) return t('admin.channels.form.invalidMediaLimit')
    if (m.min_seconds != null && m.max_seconds != null && m.min_seconds > m.max_seconds) return t('admin.channels.form.invalidDurationBounds')
    const ratios = (m.ratios ?? []).map(ratioKey)
    if (ratios.includes('') || new Set(ratios).size !== ratios.length) return t('admin.channels.form.invalidMediaRatio')
  }
  if (!isTokenMode(mode) && (price == null || price === '') &&
      !intervals.some(tier => tier.per_request_price != null && tier.per_request_price !== '')) {
    return t('admin.channels.form.perRequestPriceRequired')
  }
  return validateIntervals(intervals, mode, t)
}

function intervalValidationMessage(
  t: TranslateFn,
  key: string,
  params: Record<string, unknown>,
): string {
  return t(`admin.channels.intervalValidation.${key}`, params)
}

function intervalPriceLabel(t: TranslateFn, key: string): string {
  return t(`admin.channels.intervalValidation.price.${key}`)
}

function validateSingleInterval(iv: IntervalFormEntry, idx: number, t: TranslateFn): string | null {
  const index = idx + 1
  if (iv.min_tokens < 0) {
    return intervalValidationMessage(
      t,
      'negativeMin',
      { index, value: iv.min_tokens },
    )
  }
  if (iv.max_tokens != null) {
    if (iv.max_tokens <= 0) {
      return intervalValidationMessage(
        t,
        'maxPositive',
        { index, value: iv.max_tokens },
      )
    }
    if (iv.max_tokens <= iv.min_tokens) {
      return intervalValidationMessage(
        t,
        'maxGreaterThanMin',
        { index, max: iv.max_tokens, min: iv.min_tokens },
      )
    }
  }
  return validateIntervalPrices(iv, idx, t)
}

function validateIntervalPrices(iv: IntervalFormEntry, idx: number, t: TranslateFn): string | null {
  const index = idx + 1
  const prices: [string, number | string | null][] = [
    ['inputPrice', iv.input_price],
    ['outputPrice', iv.output_price],
    ['cacheWritePrice', iv.cache_write_price],
    ['cacheReadPrice', iv.cache_read_price],
    ['perRequestPrice', iv.per_request_price],
  ]
  for (const [key, val] of prices) {
    if (val != null && val !== '' && Number(val) < 0) {
      const field = intervalPriceLabel(t, key)
      return intervalValidationMessage(
        t,
        'negativePrice',
        { index, field },
      )
    }
  }
  return null
}

function checkIntervalOverlap(sorted: IntervalFormEntry[], t: TranslateFn): string | null {
  for (let i = 0; i < sorted.length; i++) {
    // 无上限区间必须是最后一个
    if (sorted[i].max_tokens == null && i < sorted.length - 1) {
      return intervalValidationMessage(
        t,
        'unboundedLast',
        { index: i + 1 },
      )
    }
    if (i === 0) continue
    const prev = sorted[i - 1]
    // (min, max] 语义：前一个区间上界 > 当前区间下界则重叠
    if (prev.max_tokens == null || prev.max_tokens > sorted[i].min_tokens) {
      const prevMax = prev.max_tokens == null ? '∞' : String(prev.max_tokens)
      return intervalValidationMessage(
        t,
        'overlap',
        { previousIndex: i, currentIndex: i + 1, previousMax: prevMax, currentMin: sorted[i].min_tokens },
      )
    }
  }
  return null
}

/** 平台对应的模型 tag 样式（背景+文字） */
export function getPlatformTagClass(platform: string): string {
  switch (platform) {
    case 'anthropic': return 'bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400'
    case 'openai': return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400'
    case 'gemini': return 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-400'
    case 'antigravity': return 'bg-purple-100 text-purple-700 dark:bg-purple-900/30 dark:text-purple-400'
    case 'grok': return 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300'
    case 'custom':
    case 'composite': return 'bg-pink-100 text-pink-700 dark:bg-pink-900/30 dark:text-pink-400'
    default: return 'bg-gray-100 text-gray-700 dark:bg-gray-900/30 dark:text-gray-400'
  }
}

/** 平台对应的模型文字色（仅 text-*，用于 input/text 场景）— 与 getPlatformTagClass 同色系 */
export function getPlatformTextClass(platform: string): string {
  switch (platform) {
    case 'anthropic': return 'text-orange-700 dark:text-orange-400'
    case 'openai': return 'text-emerald-700 dark:text-emerald-400'
    case 'gemini': return 'text-blue-700 dark:text-blue-400'
    case 'antigravity': return 'text-purple-700 dark:text-purple-400'
    case 'grok': return 'text-slate-700 dark:text-slate-300'
    case 'custom':
    case 'composite': return 'text-pink-700 dark:text-pink-400'
    default: return ''
  }
}
