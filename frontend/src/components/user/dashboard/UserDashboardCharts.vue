<template>
  <section class="dash-models-panel">
    <header class="dash-models-head">
      <div class="min-w-0">
        <h2 class="dash-models-title">{{ t('dashboard.modelDistribution') }}</h2>
        <p class="dash-models-subtitle">{{ t('dashboard.byTokens') }}</p>
      </div>
      <div class="dash-models-controls">
        <DateRangePicker
          :start-date="startDate"
          :end-date="endDate"
          @update:startDate="$emit('update:startDate', $event)"
          @update:endDate="$emit('update:endDate', $event)"
          @change="$emit('dateRangeChange', $event)"
        />
        <div class="segment-group" role="radiogroup" :aria-label="t('dashboard.granularity')">
          <button
            v-for="option in granularityOptions"
            :key="option.value"
            type="button"
            role="radio"
            class="dash-models-segment"
            :class="granularity === option.value ? 'segment-active' : 'segment-idle'"
            :aria-checked="granularity === option.value"
            @click="selectGranularity(option.value)"
          >
            {{ option.label }}
          </button>
        </div>
        <button
          type="button"
          class="dash-models-refresh"
          :disabled="loading"
          :title="t('common.refresh')"
          :aria-label="t('common.refresh')"
          @click="$emit('refresh')"
        >
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
        </button>
      </div>
    </header>

    <dl class="dash-models-summary">
      <div class="dash-models-stat">
        <dt>{{ t('dashboard.tokens') }}</dt>
        <dd>{{ formatTokens(summary.tokens) }}</dd>
      </div>
      <div class="dash-models-stat">
        <dt>{{ t('dashboard.requests') }}</dt>
        <dd>{{ formatNumber(summary.requests) }}</dd>
      </div>
      <div class="dash-models-stat">
        <dt>{{ t('dashboard.actual') }}</dt>
        <dd>${{ formatCost(summary.actualCost) }}</dd>
      </div>
      <div class="dash-models-stat is-quiet">
        <dt>{{ t('dashboard.standard') }}</dt>
        <dd>${{ formatCost(summary.cost) }}</dd>
      </div>
    </dl>

    <div class="dash-models-body">
      <div v-if="loading && rankedModels.length === 0" class="dash-models-skeleton" aria-busy="true">
        <div v-for="index in 5" :key="index" class="dash-models-skeleton-row">
          <span class="dash-models-skeleton-name"></span>
          <span class="dash-models-skeleton-bar"></span>
        </div>
      </div>

      <ol v-else-if="rankedModels.length > 0" class="dash-model-list" :class="{ 'is-refreshing': loading }">
        <li v-for="(item, index) in rankedModels" :key="item.model" class="dash-model-row">
          <div class="dash-model-row-head">
            <span class="dash-model-rank">{{ index + 1 }}</span>
            <span class="dash-model-name">
              <ModelIcon :model="item.model" size="16px" />
              <span class="truncate" :title="item.model">{{ item.model }}</span>
            </span>
            <span class="dash-model-tokens">{{ formatTokens(item.total_tokens) }}</span>
          </div>
          <div class="dash-model-bar" aria-hidden="true">
            <span class="dash-model-bar-fill" :style="{ width: item.share + '%' }"></span>
          </div>
          <div class="dash-model-meta">
            <span>{{ t('dashboard.requestCount', { count: formatNumber(item.requests) }) }}</span>
            <span class="dash-model-share">{{ item.share.toFixed(1) }}%</span>
            <span class="dash-model-cost">
              <span :title="t('dashboard.actual')">${{ formatCost(item.actual_cost) }}</span>
              <span v-if="item.cost > item.actual_cost" class="dash-model-list-price" :title="t('dashboard.standard')">${{ formatCost(item.cost) }}</span>
            </span>
          </div>
        </li>
      </ol>

      <p v-else class="dash-models-empty">{{ t('dashboard.noDataAvailable') }}</p>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import type { TrendDataPoint, ModelStat } from '@/types'
import { formatCostFixed as formatCost, formatNumberLocaleString as formatNumber, formatTokensK as formatTokens } from '@/utils/format'

const props = defineProps<{
  loading: boolean
  startDate: string
  endDate: string
  granularity: string
  trend: TrendDataPoint[]
  models: ModelStat[]
}>()
const emit = defineEmits(['update:startDate', 'update:endDate', 'update:granularity', 'dateRangeChange', 'granularityChange', 'refresh'])
const { t } = useI18n()

const granularityOptions = computed(() => [
  { value: 'day', label: t('dashboard.day') },
  { value: 'hour', label: t('dashboard.hour') },
])

function selectGranularity(value: string) {
  if (value === props.granularity) return
  emit('update:granularity', value)
  emit('granularityChange')
}

const rankedModels = computed(() => {
  const models = [...(props.models ?? [])].sort((a, b) => b.total_tokens - a.total_tokens)
  const total = models.reduce((sum, item) => sum + Math.max(item.total_tokens, 0), 0)
  return models.map((item) => ({
    ...item,
    share: total > 0 ? (Math.max(item.total_tokens, 0) / total) * 100 : 0,
  }))
})

// The range summary mirrors the table below: tokens, requests and both prices.
const summary = computed(() => {
  const fromTrend = (props.trend ?? []).reduce(
    (acc, point) => ({
      tokens: acc.tokens + (point.total_tokens || 0),
      requests: acc.requests + (point.requests || 0),
      actualCost: acc.actualCost + (point.actual_cost || 0),
      cost: acc.cost + (point.cost || 0),
    }),
    { tokens: 0, requests: 0, actualCost: 0, cost: 0 },
  )
  if (fromTrend.tokens > 0 || fromTrend.requests > 0) return fromTrend
  return {
    tokens: rankedModels.value.reduce((sum, item) => sum + (item.total_tokens || 0), 0),
    requests: rankedModels.value.reduce((sum, item) => sum + (item.requests || 0), 0),
    actualCost: rankedModels.value.reduce((sum, item) => sum + (item.actual_cost || 0), 0),
    cost: rankedModels.value.reduce((sum, item) => sum + (item.cost || 0), 0),
  }
})
</script>
<style scoped>
.dash-models-panel {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 1rem;
  padding: 1.25rem;
  border-radius: 1.5rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.dash-models-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
}

.dash-models-title {
  font-size: 0.9375rem;
  font-weight: 750;
  color: var(--md-sys-color-on-surface);
}

.dash-models-subtitle {
  margin-top: 0.125rem;
  font-size: 0.75rem;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-models-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.dash-models-segment {
  padding: 0.375rem 0.875rem;
  border-radius: 999px;
  font-size: 0.8125rem;
  transition: background-color 160ms ease, color 160ms ease, box-shadow 160ms ease;
}

.dash-models-refresh {
  display: inline-flex;
  width: 2.25rem;
  height: 2.25rem;
  align-items: center;
  justify-content: center;
  border-radius: 0.875rem;
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 160ms ease, color 160ms ease;
}

.dash-models-refresh:hover {
  background: #fff3bd;
  color: #7e5600;
}

.dash-models-summary {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}

.dash-models-stat {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  padding: 0.625rem 0.75rem;
  border-radius: 0.875rem;
  background: #fffbe8;
}

.dash-models-stat dt {
  font-size: 0.6875rem;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-models-stat dd {
  font-size: 1.0625rem;
  font-weight: 750;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.dash-models-stat.is-quiet dd {
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-models-body {
  min-height: 10rem;
}

.dash-models-skeleton {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.dash-models-skeleton-row {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
}

.dash-models-skeleton-name,
.dash-models-skeleton-bar {
  display: block;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  animation: dash-models-pulse 1.4s ease-in-out infinite;
}

.dash-models-skeleton-name {
  width: 45%;
  height: 0.75rem;
}

.dash-models-skeleton-bar {
  width: 100%;
  height: 0.375rem;
}

.dash-model-list {
  display: flex;
  max-height: 20rem;
  flex-direction: column;
  gap: 0.875rem;
  overflow-y: auto;
  padding-right: 0.25rem;
  transition: opacity 200ms ease;
}

.dash-model-list.is-refreshing {
  opacity: 0.55;
}

.dash-model-row {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
}

.dash-model-row + .dash-model-row {
  padding-top: 0.75rem;
  box-shadow: inset 0 1px 0 rgb(215 193 106 / 0.24);
}

.dash-model-row-head {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.dash-model-rank {
  display: inline-flex;
  width: 1.25rem;
  height: 1.25rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  font-size: 0.625rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-model-row:first-child .dash-model-rank {
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.dash-model-name {
  display: inline-flex;
  min-width: 0;
  flex: 1;
  align-items: center;
  gap: 0.5rem;
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
}

.dash-model-tokens {
  flex-shrink: 0;
  font-size: 0.8125rem;
  font-weight: 750;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}
.dash-model-bar {
  height: 0.375rem;
  overflow: hidden;
  border-radius: 999px;
  background: #e4f0df;
}

.dash-model-bar-fill {
  display: block;
  min-width: 2px;
  height: 100%;
  border-radius: inherit;
  background: #5c9865;
  transition: width 300ms ease;
}

.dash-model-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0.75rem;
  font-size: 0.6875rem;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-model-share {
  font-weight: 650;
  color: #386344;
}

.dash-model-cost {
  display: inline-flex;
  gap: 0.375rem;
  margin-left: auto;
}

.dash-model-list-price {
  text-decoration: line-through;
  opacity: 0.7;
}

.dash-models-empty {
  display: flex;
  min-height: 10rem;
  align-items: center;
  justify-content: center;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface-variant);
}

@keyframes dash-models-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.55; }
}

@media (min-width: 640px) {
  .dash-models-summary {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

@media (min-width: 768px) {
  .dash-models-panel {
    padding: 1.5rem;
  }
}

@media (max-width: 639px) {
  .dash-models-controls {
    width: 100%;
  }

  .dash-models-controls :deep(> *) {
    min-width: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dash-model-bar-fill,
  .dash-model-list {
    transition: none;
  }

  .dash-models-skeleton-name,
  .dash-models-skeleton-bar {
    animation: none;
  }
}
</style>
