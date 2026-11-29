<template>
  <section class="dash-tt" data-testid="token-trend-card">
    <header class="dash-tt-head">
      <div class="min-w-0">
        <h2 class="dash-tt-title">{{ t('dashboard.tokenTrend.title') }}</h2>
        <p class="dash-tt-subtitle">{{ t('dashboard.tokenTrend.subtitle') }}</p>
      </div>
      <div class="dash-tt-controls">
        <div class="segment-group" role="radiogroup" :aria-label="t('dashboard.tokenTrend.range')">
          <button
            v-for="option in rangeOptions"
            :key="option.value"
            type="button"
            role="radio"
            class="dash-tt-segment"
            :class="range === option.value ? 'segment-active' : 'segment-idle'"
            :aria-checked="range === option.value"
            :data-testid="`token-trend-range-${option.value}`"
            @click="selectRange(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
        <button
          type="button"
          class="dash-tt-view"
          :class="{ 'is-active': showTable }"
          :aria-pressed="showTable"
          :title="showTable ? t('dashboard.tokenTrend.showChart') : t('dashboard.tokenTrend.showTable')"
          :aria-label="showTable ? t('dashboard.tokenTrend.showChart') : t('dashboard.tokenTrend.showTable')"
          data-testid="token-trend-view-toggle"
          @click="showTable = !showTable"
        >
          <Icon :name="showTable ? 'trendingUp' : 'grid'" size="sm" />
        </button>
      </div>
    </header>

    <div v-if="error" role="alert" class="dash-tt-alert">
      <Icon name="exclamationCircle" size="sm" />
      <span>{{ t('dashboard.tokenTrend.loadFailed') }}</span>
      <button type="button" class="dash-tt-retry" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="emit('retry')">
        <Icon name="refresh" size="sm" />
      </button>
    </div>

    <ul class="dash-tt-kpis" :class="{ 'is-refreshing': loading && hasData }">
      <li v-for="series in seriesTiles" :key="series.key" class="dash-tt-kpi-wrap">
        <button
          type="button"
          class="dash-tt-kpi"
          :class="{ 'is-hidden': hiddenSeries.has(series.key) }"
          :aria-pressed="!hiddenSeries.has(series.key)"
          :title="t('dashboard.tokenTrend.seriesToggle', { name: series.label })"
          :data-testid="`token-trend-kpi-${series.key}`"
          @click="toggleSeries(series.key)"
        >
          <span class="dash-tt-kpi-label">
            <span class="dash-tt-key" :style="{ background: series.color }" aria-hidden="true"></span>
            {{ series.label }}
          </span>
          <span class="dash-tt-kpi-value">{{ formatTokens(series.sum) }}</span>
          <span class="dash-tt-kpi-sub">{{ series.hint }}</span>
        </button>
      </li>
      <li class="dash-tt-kpi-wrap">
        <div class="dash-tt-kpi is-static" data-testid="token-trend-kpi-rate">
          <span class="dash-tt-kpi-label">{{ t('dashboard.tokenTrend.hitRate') }}</span>
          <span class="dash-tt-kpi-value">{{ hitRate === null ? '—' : `${hitRate.toFixed(1)}%` }}</span>
          <span class="dash-tt-meter" aria-hidden="true">
            <span class="dash-tt-meter-fill" :style="{ width: (hitRate ?? 0) + '%' }"></span>
          </span>
          <span class="dash-tt-kpi-sub">{{ t('dashboard.tokenTrend.hitRateHint') }}</span>
        </div>
      </li>
    </ul>
    <div v-if="loading && !hasData" class="dash-tt-skeleton" aria-busy="true">
      <span class="dash-tt-skeleton-plot"></span>
      <span class="dash-tt-skeleton-line"></span>
    </div>
    <template v-else>
      <div v-if="!showTable" class="dash-tt-plot-wrap" :class="{ 'is-refreshing': loading }">
        <div ref="plotBox" class="dash-tt-plot" data-testid="token-trend-chart" :data-series="seriesSnapshot">
          <svg
            class="dash-tt-svg"
            :viewBox="`0 0 ${chartWidth} ${chartHeight}`"
            role="img"
            :aria-label="chartAriaLabel"
            @pointermove="onPointerMove"
            @pointerleave="hoverIndex = null"
          >
            <title>{{ chartAriaLabel }}</title>
            <defs>
              <linearGradient id="token-trend-area" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stop-color="#7e5600" stop-opacity="0.18" />
                <stop offset="100%" stop-color="#7e5600" stop-opacity="0.01" />
              </linearGradient>
            </defs>

            <g aria-hidden="true">
              <line
                v-for="tick in yTicks"
                :key="`grid-${tick.value}`"
                :x1="padLeft"
                :x2="chartWidth - padRight"
                :y1="yFor(tick.value)"
                :y2="yFor(tick.value)"
                class="dash-tt-grid"
              />
              <text
                v-for="tick in yTicks"
                :key="`label-${tick.value}`"
                :x="padLeft - 8"
                :y="yFor(tick.value) + 3"
                class="dash-tt-y-label"
                text-anchor="end"
              >{{ tick.label }}</text>
            </g>

            <g aria-hidden="true">
              <text
                v-for="index in xTickIndices"
                :key="`x-${index}`"
                :x="xFor(index)"
                :y="chartHeight - 6"
                class="dash-tt-x-label"
                :text-anchor="xLabelAnchor(index)"
              >{{ xLabel(index) }}</text>
            </g>

            <g v-if="visiblePaths.length > 0" aria-hidden="true">
              <path v-if="!hiddenSeries.has('total')" :d="areaPath" fill="url(#token-trend-area)" />
              <path
                v-for="series in visiblePaths"
                :key="series.key"
                :d="series.path"
                class="dash-tt-line"
                :stroke="series.color"
              />
              <template v-if="range === 7">
                <template v-for="series in visiblePaths" :key="`dots-${series.key}`">
                  <circle
                    v-for="point in series.points"
                    :key="`${series.key}-${point.index}`"
                    :cx="point.x"
                    :cy="point.y"
                    r="3"
                    :fill="series.color"
                    stroke="#fffef8"
                    stroke-width="1.5"
                  />
                </template>
              </template>
            </g>

            <g v-if="hoverIndex !== null" aria-hidden="true">
              <line
                :x1="xFor(hoverIndex)"
                :x2="xFor(hoverIndex)"
                :y1="padTop"
                :y2="chartHeight - padBottom"
                class="dash-tt-crosshair"
              />
              <circle
                v-for="series in visiblePaths"
                :key="`hover-${series.key}`"
                :cx="xFor(hoverIndex)"
                :cy="yFor(dayValue(days[hoverIndex], series.key))"
                r="4"
                :fill="series.color"
                stroke="#fffef8"
                stroke-width="2"
              />
            </g>
          </svg>
          <div v-if="hoverDay" class="dash-tt-tooltip" :style="tooltipStyle" role="status">
            <p class="dash-tt-tooltip-date">{{ hoverDay.date }}</p>
            <p v-for="series in visibleSeries" :key="series.key" class="dash-tt-tooltip-row">
              <span class="dash-tt-tooltip-key" :style="{ background: series.color }" aria-hidden="true"></span>
              <span>{{ series.label }}</span>
              <strong>{{ formatTokens(dayValue(hoverDay, series.key)) }}</strong>
            </p>
            <p v-if="hoverDay.rate !== null" class="dash-tt-tooltip-rate">
              {{ t('dashboard.tokenTrend.hitRate') }} {{ hoverDay.rate.toFixed(1) }}%
            </p>
          </div>
        </div>
        <p v-if="totals.total === 0" class="dash-tt-empty">{{ t('dashboard.tokenTrend.empty') }}</p>
      </div>
      <div v-else class="dash-tt-table-wrap" :class="{ 'is-refreshing': loading }">
        <table class="dash-tt-table">
          <thead>
            <tr>
              <th scope="col">{{ t('dashboard.tokenTrend.date') }}</th>
              <th scope="col">{{ t('dashboard.tokenTrend.total') }}</th>
              <th scope="col">{{ t('dashboard.tokenTrend.hit') }}</th>
              <th scope="col">{{ t('dashboard.tokenTrend.miss') }}</th>
              <th scope="col">{{ t('dashboard.tokenTrend.hitRate') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="day in tableRows" :key="day.date">
              <th scope="row">{{ day.date }}</th>
              <td>{{ formatTokens(day.total) }}</td>
              <td>{{ formatTokens(day.hit) }}</td>
              <td>{{ formatTokens(day.miss) }}</td>
              <td>{{ day.rate === null ? '—' : `${day.rate.toFixed(1)}%` }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { TrendDataPoint } from '@/types'
import { formatCompactNumber } from '@/utils/format'
import { shortenTrendLabel } from '@/utils/chartLabels'

type SeriesKey = 'total' | 'hit' | 'miss'
export type TokenTrendRange = 7 | 30

const props = withDefaults(defineProps<{
  trend: TrendDataPoint[]
  range: TokenTrendRange
  startDate: string
  endDate: string
  loading?: boolean
  error?: boolean
}>(), {
  loading: false,
  error: false,
})

const emit = defineEmits<{
  'update:range': [value: TokenTrendRange]
  retry: []
}>()

const { t } = useI18n()

// Validated as a set on the card surface (#fffef8): all pairs clear the CVD and
// normal-vision floors and every line holds >= 3:1 contrast. Cache hits keep the
// cyan family the page already uses for cache reads.
const SERIES_COLORS: Record<SeriesKey, string> = {
  total: '#7e5600',
  hit: '#0891b2',
  miss: '#ea580c',
}

const rangeOptions = computed(() => [
  { value: 7 as const, label: t('dashboard.tokenTrend.last7') },
  { value: 30 as const, label: t('dashboard.tokenTrend.last30') },
])

const showTable = ref(false)
const hiddenSeries = ref(new Set<SeriesKey>())
const hoverIndex = ref<number | null>(null)
const plotBox = ref<HTMLElement | null>(null)
const chartWidth = ref(720)
const chartHeight = 240
const padTop = 14
const padBottom = 26
const padRight = 12
const padLeft = computed(() => (chartWidth.value < 480 ? 34 : 44))
const plotWidth = computed(() => Math.max(10, chartWidth.value - padLeft.value - padRight))
const plotHeight = chartHeight - padTop - padBottom

const selectRange = (value: TokenTrendRange) => {
  if (value !== props.range) emit('update:range', value)
}

const toggleSeries = (key: SeriesKey) => {
  const next = new Set(hiddenSeries.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  hiddenSeries.value = next
}

const safe = (value: number | null | undefined) => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) && numberValue > 0 ? numberValue : 0
}

const pad = (value: number) => String(value).padStart(2, '0')
const toLocalDate = (date: Date) => `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`

// Every calendar day in the range gets a point, so quiet days read as zero instead of being skipped.
const days = computed(() => {
  const start = new Date(`${props.startDate}T00:00:00`)
  const end = new Date(`${props.endDate}T00:00:00`)
  if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime()) || start > end) return []
  const byDate = new Map<string, TrendDataPoint>()
  for (const point of props.trend ?? []) byDate.set(String(point.date).slice(0, 10), point)
  const result: Array<{ date: string; total: number; hit: number; miss: number; rate: number | null }> = []
  for (const cursor = new Date(start); cursor <= end && result.length < 366; cursor.setDate(cursor.getDate() + 1)) {
    const date = toLocalDate(cursor)
    const point = byDate.get(date)
    const input = safe(point?.input_tokens)
    const output = safe(point?.output_tokens)
    const cacheWrite = safe(point?.cache_creation_tokens)
    const hit = safe(point?.cache_read_tokens)
    const miss = input + cacheWrite
    const total = Math.max(safe(point?.total_tokens), input + output + cacheWrite + hit)
    result.push({ date, total, hit, miss, rate: hit + miss > 0 ? (hit / (hit + miss)) * 100 : null })
  }
  return result
})

const hasData = computed(() => (props.trend?.length ?? 0) > 0)
const totals = computed(() => days.value.reduce(
  (acc, day) => ({ total: acc.total + day.total, hit: acc.hit + day.hit, miss: acc.miss + day.miss }),
  { total: 0, hit: 0, miss: 0 },
))
const hitRate = computed<number | null>(() => {
  const prompt = totals.value.hit + totals.value.miss
  return prompt > 0 ? (totals.value.hit / prompt) * 100 : null
})
const seriesTiles = computed(() => [
  {
    key: 'total' as const,
    label: t('dashboard.tokenTrend.total'),
    color: SERIES_COLORS.total,
    sum: totals.value.total,
    hint: t('dashboard.tokenTrend.dailyAverage', { value: formatTokens(days.value.length ? totals.value.total / days.value.length : 0) }),
  },
  { key: 'hit' as const, label: t('dashboard.tokenTrend.hit'), color: SERIES_COLORS.hit, sum: totals.value.hit, hint: t('dashboard.tokenTrend.hitHint') },
  { key: 'miss' as const, label: t('dashboard.tokenTrend.miss'), color: SERIES_COLORS.miss, sum: totals.value.miss, hint: t('dashboard.tokenTrend.missHint') },
])
const visibleSeries = computed(() => seriesTiles.value.filter((series) => !hiddenSeries.value.has(series.key)))
const tableRows = computed(() => [...days.value].reverse())
function niceMax(value: number): number {
  if (!Number.isFinite(value) || value <= 0) return 10
  const padded = value * 1.08
  const exponent = Math.floor(Math.log10(padded))
  const base = 10 ** exponent
  const normalized = padded / base
  const step = normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10
  return step * base
}

const yMax = computed(() => niceMax(Math.max(
  0,
  ...visibleSeries.value.flatMap((series) => days.value.map((day) => day[series.key])),
)))

const yTicks = computed(() => Array.from({ length: 5 }, (_, index) => {
  const value = (yMax.value / 4) * index
  return { value, label: formatTokens(value) }
}))

const xFor = (index: number): number => {
  if (days.value.length <= 1) return padLeft.value + plotWidth.value / 2
  return padLeft.value + (plotWidth.value * index) / (days.value.length - 1)
}
const yFor = (value: number): number => {
  const ratio = yMax.value > 0 ? value / yMax.value : 0
  return padTop + plotHeight * (1 - Math.min(1, Math.max(0, ratio)))
}

const visiblePaths = computed(() => visibleSeries.value.map((series) => {
  const points = days.value.map((day, index) => ({ index, x: xFor(index), y: yFor(day[series.key]) }))
  const path = points.map((point, index) => `${index === 0 ? 'M' : 'L'}${point.x.toFixed(1)} ${point.y.toFixed(1)}`).join(' ')
  return { ...series, points, path }
}))

const areaPath = computed(() => {
  const total = visiblePaths.value.find((series) => series.key === 'total')
  if (!total || total.points.length === 0) return ''
  const baseline = yFor(0)
  const first = total.points[0]
  const last = total.points[total.points.length - 1]
  return `${total.path} L${last.x.toFixed(1)} ${baseline.toFixed(1)} L${first.x.toFixed(1)} ${baseline.toFixed(1)} Z`
})

const xTickIndices = computed(() => {
  const count = days.value.length
  if (count === 0) return []
  if (count <= 8) return days.value.map((_, index) => index)
  const ticks = new Set<number>()
  for (let step = 0; step <= 4; step++) ticks.add(Math.round(((count - 1) * step) / 4))
  return [...ticks]
})

const xLabel = (index: number): string => shortenTrendLabel(days.value[index]?.date ?? '')
const xLabelAnchor = (index: number): 'start' | 'middle' | 'end' => {
  if (index === 0) return 'start'
  if (index === days.value.length - 1) return 'end'
  return 'middle'
}

const dayValue = (day: { total: number; hit: number; miss: number } | undefined, key: SeriesKey): number => day?.[key] ?? 0

const hoverDay = computed(() => {
  if (hoverIndex.value === null) return null
  return days.value[hoverIndex.value] ?? null
})

const tooltipStyle = computed(() => {
  if (hoverIndex.value === null) return { left: '50%' }
  const ratio = xFor(hoverIndex.value) / Math.max(chartWidth.value, 1)
  const clamped = Math.min(0.84, Math.max(0.16, ratio))
  return { left: `${(clamped * 100).toFixed(2)}%` }
})

const seriesSnapshot = computed(() => JSON.stringify(days.value))
const chartAriaLabel = computed(() => days.value.map((day) => (
  `${day.date}: ${t('dashboard.tokenTrend.total')} ${formatTokens(day.total)}, ${t('dashboard.tokenTrend.hit')} ${formatTokens(day.hit)}, ${t('dashboard.tokenTrend.miss')} ${formatTokens(day.miss)}`
)).join('; '))

function onPointerMove(event: PointerEvent) {
  const element = event.currentTarget as SVGSVGElement
  const rect = element.getBoundingClientRect()
  if (!rect.width || days.value.length === 0) return
  const svgX = ((event.clientX - rect.left) / rect.width) * chartWidth.value
  const ratio = (svgX - padLeft.value) / plotWidth.value
  const index = Math.round(ratio * (days.value.length - 1))
  hoverIndex.value = Math.min(days.value.length - 1, Math.max(0, index))
}

let observer: ResizeObserver | null = null
function measurePlot() {
  const element = plotBox.value
  if (!element) return
  const width = element.clientWidth || chartWidth.value
  chartWidth.value = Math.min(1000, Math.max(300, width))
}

watch(plotBox, (element) => {
  observer?.disconnect()
  observer = null
  if (!element) return
  measurePlot()
  if (typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver(measurePlot)
    observer.observe(element)
  }
}, { immediate: true })

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = null
})

function formatTokens(value: number): string {
  return formatCompactNumber(Math.round(value))
}
</script>
<style scoped>
.dash-tt {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 1rem;
  padding: 1.25rem;
  border-radius: 1.5rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.dash-tt-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
}

.dash-tt-title {
  font-size: 0.9375rem;
  font-weight: 750;
  color: var(--md-sys-color-on-surface);
}

.dash-tt-subtitle {
  margin-top: 0.125rem;
  font-size: 0.75rem;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-tt-controls {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.dash-tt-segment {
  padding: 0.375rem 0.875rem;
  border-radius: 999px;
  font-size: 0.8125rem;
  transition: background-color 160ms ease, color 160ms ease, box-shadow 160ms ease;
}

.dash-tt-view {
  display: inline-flex;
  width: 2.25rem;
  height: 2.25rem;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 160ms ease, color 160ms ease;
}

.dash-tt-view:hover,
.dash-tt-view.is-active {
  background: #ffe78a;
  color: #65460b;
}

.dash-tt-alert {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0.625rem 0.5rem 0.875rem;
  border-radius: 0.875rem;
  background: #fef2f2;
  font-size: 0.8125rem;
  color: #b02a20;
}

.dash-tt-retry {
  display: inline-flex;
  margin-left: auto;
  padding: 0.375rem;
  border-radius: 0.625rem;
  color: #b02a20;
}

.dash-tt-retry:hover {
  background: rgb(199 53 69 / 0.1);
}

.dash-tt-kpis {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
  transition: opacity 200ms ease;
}

.dash-tt-kpi-wrap {
  min-width: 0;
}

.dash-tt-kpi {
  display: flex;
  width: 100%;
  height: 100%;
  min-width: 0;
  flex-direction: column;
  align-items: flex-start;
  gap: 0.1875rem;
  padding: 0.75rem 0.875rem;
  border-radius: 1rem;
  background: #fffbe8;
  text-align: left;
  transition: background-color 160ms ease, opacity 160ms ease;
}

button.dash-tt-kpi:hover {
  background: #fff3bd;
}

.dash-tt-kpi.is-hidden {
  opacity: 0.5;
}

.dash-tt-kpi.is-hidden .dash-tt-kpi-label {
  text-decoration: line-through;
}

.dash-tt-kpi-label {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  gap: 0.375rem;
  overflow: hidden;
  white-space: nowrap;
  font-size: 0.75rem;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-tt-key {
  width: 0.875rem;
  height: 0.1875rem;
  flex-shrink: 0;
  border-radius: 999px;
}

.dash-tt-kpi-value {
  display: block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1.25rem;
  font-weight: 750;
  line-height: 1.75rem;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.dash-tt-kpi-sub {
  display: -webkit-box;
  max-width: 100%;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  font-size: 0.6875rem;
  line-height: 1rem;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-tt-meter {
  display: block;
  width: 100%;
  height: 0.3125rem;
  overflow: hidden;
  border-radius: 999px;
  background: #d9f0f5;
}

.dash-tt-meter-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #0891b2;
  transition: width 300ms ease;
}
.dash-tt-skeleton {
  display: flex;
  height: 15rem;
  flex-direction: column;
  justify-content: flex-end;
  gap: 0.75rem;
  padding: 1rem;
  border-radius: 1rem;
  background: #fffbe8;
}

.dash-tt-skeleton-plot {
  width: 100%;
  height: 10rem;
  border-radius: 0.75rem;
  background: var(--md-sys-color-surface-container);
  animation: dash-tt-pulse 1.4s ease-in-out infinite;
}

.dash-tt-skeleton-line {
  width: 55%;
  height: 0.625rem;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  animation: dash-tt-pulse 1.4s ease-in-out infinite;
}

.dash-tt-plot-wrap {
  position: relative;
  transition: opacity 200ms ease;
}

.dash-tt-plot {
  position: relative;
  min-width: 0;
}

.dash-tt-svg {
  display: block;
  width: 100%;
  height: auto;
  overflow: visible;
}

.dash-tt-grid {
  stroke: #eee5c9;
  stroke-width: 1;
}

.dash-tt-y-label,
.dash-tt-x-label {
  fill: #6b6045;
  font-size: 10px;
  font-variant-numeric: tabular-nums;
}

.dash-tt-line {
  fill: none;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
  vector-effect: non-scaling-stroke;
}

.dash-tt-crosshair {
  stroke: rgb(63 52 32 / 0.28);
  stroke-width: 1;
  stroke-dasharray: 3 3;
}

.dash-tt-tooltip {
  position: absolute;
  top: 0.25rem;
  z-index: 2;
  min-width: 9rem;
  max-width: 15rem;
  padding: 0.625rem 0.75rem;
  border-radius: 0.75rem;
  background: #3f3420;
  color: #fffef8;
  box-shadow: 0 12px 24px -12px rgb(63 52 32 / 0.6);
  pointer-events: none;
  transform: translateX(-50%);
}

.dash-tt-tooltip-date {
  font-size: 0.6875rem;
  font-weight: 700;
  color: #ffe78a;
}

.dash-tt-tooltip-row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  margin-top: 0.25rem;
  font-size: 0.6875rem;
}

.dash-tt-tooltip-row strong {
  margin-left: auto;
  font-variant-numeric: tabular-nums;
  color: #fffef8;
}

.dash-tt-tooltip-key {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 999px;
}

.dash-tt-tooltip-rate {
  margin-top: 0.3125rem;
  padding-top: 0.3125rem;
  border-top: 1px solid rgb(255 231 138 / 0.25);
  font-size: 0.625rem;
  color: #ffe78a;
}

.dash-tt-empty {
  position: absolute;
  inset: 0 0 1.5rem;
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface-variant);
}

.is-refreshing {
  opacity: 0.55;
}

.dash-tt-table-wrap {
  max-height: 18rem;
  overflow: auto;
  border-radius: 1rem;
  background: #fffbe8;
  transition: opacity 200ms ease;
}

.dash-tt-table {
  width: 100%;
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
}

.dash-tt-table th,
.dash-tt-table td {
  padding: 0.5rem 0.75rem;
  text-align: right;
  white-space: nowrap;
}

.dash-tt-table thead th {
  position: sticky;
  top: 0;
  background: #fff3bd;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-tt-table th:first-child {
  text-align: left;
}

.dash-tt-table tbody th {
  font-weight: 500;
  color: var(--md-sys-color-on-surface);
}

.dash-tt-table tbody tr + tr {
  box-shadow: inset 0 1px 0 rgb(215 193 106 / 0.25);
}

.dash-tt-table td {
  color: var(--md-sys-color-on-surface);
}

@keyframes dash-tt-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.55; }
}

@media (min-width: 768px) {
  .dash-tt {
    padding: 1.5rem;
  }

  .dash-tt-kpis {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .dash-tt-skeleton {
    height: 17rem;
  }

  .dash-tt-skeleton-plot {
    height: 12rem;
  }
}

@media (max-width: 639px) {
  .dash-tt-controls {
    width: 100%;
    justify-content: space-between;
  }

  .dash-tt-tooltip {
    min-width: 8rem;
    max-width: 11rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dash-tt-meter-fill,
  .dash-tt-kpis,
  .dash-tt-plot-wrap,
  .dash-tt-table-wrap {
    transition: none;
  }

  .dash-tt-skeleton-plot,
  .dash-tt-skeleton-line {
    animation: none;
  }
}
</style>
