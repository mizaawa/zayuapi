<template>
  <AppLayout class="dashboard-layout">
    <div class="ov-page">
      <div v-if="!stats && statsError" class="ov-alert" role="alert" data-testid="dashboard-error">
        <Icon name="exclamationCircle" size="md" />
        <p>{{ t('admin.dashboard.failedToLoad') }}</p>
        <button type="button" class="btn btn-secondary" @click="loadDashboardStats">
          {{ t('common.refresh') }}
        </button>
      </div>

      <div v-else-if="!stats" class="ov-skeleton" data-testid="dashboard-skeleton" aria-busy="true">
        <section class="ov-panel">
          <span class="ov-skel-line is-title"></span>
          <div class="ov-metric-grid">
            <article v-for="index in 8" :key="index" class="ov-skel-metric">
              <span class="ov-skel-line is-label"></span>
              <span class="ov-skel-line is-value"></span>
              <span class="ov-skel-line"></span>
            </article>
          </div>
        </section>
        <section class="ov-panel">
          <span class="ov-skel-block"></span>
        </section>
        <div class="ov-resource-grid">
          <span v-for="index in 4" :key="index" class="ov-skel-block is-tall"></span>
        </div>
        <section class="ov-panel">
          <span class="ov-skel-block is-chart"></span>
        </section>
      </div>

      <template v-else-if="stats">
        <!-- Overview: exact figures with the same card language as the rest of the page. -->
        <section class="ov-panel" data-testid="dashboard-overview">
          <header class="ov-panel-head">
            <div class="ov-panel-copy">
              <h2 class="ov-panel-title">{{ t('admin.dashboard.overviewTitle') }}</h2>
              <p class="ov-panel-hint">{{ t('admin.dashboard.overviewHint') }}</p>
            </div>
            <span
              v-if="statsUpdatedTime"
              class="ov-updated"
              :class="{ 'is-stale': stats.stats_stale }"
              data-testid="dashboard-stats-updated"
            >
              <Icon name="clock" size="xs" />
              {{ stats.stats_stale
                ? t('admin.dashboard.statsStale', { time: statsUpdatedTime })
                : t('admin.dashboard.statsUpdatedAt', { time: statsUpdatedTime }) }}
            </span>
          </header>

          <dl class="ov-metric-grid">
            <div
              v-for="metric in metricCards"
              :key="metric.key"
              class="ov-metric"
              :data-metric="metric.key"
            >
              <dt class="ov-metric-label">
                <span class="ov-metric-dot" :class="`is-${metric.tone}`" aria-hidden="true"></span>
                {{ metric.label }}
              </dt>
              <dd class="ov-metric-value" :title="metric.title">{{ metric.value }}</dd>
              <dd class="ov-metric-hint">{{ metric.hint }}</dd>
            </div>
          </dl>
        </section>

        <!-- Live throughput: the four numbers an operator watches first. -->
        <section class="ov-panel">
          <header class="ov-panel-head">
            <div class="ov-panel-copy">
              <h2 class="ov-panel-title">
                <span class="ov-live-dot" :class="{ 'is-active': (stats.rpm || 0) > 0 }" aria-hidden="true"></span>
                {{ t('admin.dashboard.liveNow') }}
              </h2>
              <p class="ov-panel-hint">{{ t('admin.dashboard.liveWindow') }}</p>
            </div>
            <button
              type="button"
              class="ov-icon-button"
              :class="{ 'is-busy': chartsLoading }"
              :disabled="chartsLoading"
              :title="t('common.refresh')"
              :aria-label="t('common.refresh')"
              @click="loadDashboardStats"
            >
              <Icon name="refresh" size="sm" />
            </button>
          </header>

          <div class="ov-live-grid">
            <div class="ov-live-figure" data-testid="dashboard-rpm">
              <span class="ov-live-label">RPM</span>
              <strong class="ov-live-value" :title="formatNumber(stats.rpm)">{{ formatHeroNumber(stats.rpm) }}</strong>
              <span class="ov-live-caption">{{ t('admin.dashboard.rpmCaption') }}</span>
            </div>
            <div class="ov-live-figure" data-testid="dashboard-tpm">
              <span class="ov-live-label">TPM</span>
              <strong class="ov-live-value" :title="formatNumber(stats.tpm)">{{ formatHeroNumber(stats.tpm) }}</strong>
              <span class="ov-live-caption">{{ t('admin.dashboard.tpmCaption') }}</span>
            </div>
            <div class="ov-live-figure" data-testid="dashboard-today-tokens">
              <span class="ov-live-label">{{ t('admin.dashboard.todayTokens') }}</span>
              <strong class="ov-live-value" :title="formatNumber(stats.today_tokens)">{{ formatHeroNumber(stats.today_tokens) }}</strong>
              <span class="ov-live-caption">{{ t('admin.dashboard.lifetime') }} {{ formatHeroNumber(stats.total_tokens) }}</span>
            </div>
            <div class="ov-live-figure" data-testid="dashboard-total-tokens">
              <span class="ov-live-label">{{ t('admin.dashboard.cumulativeTokens') }}</span>
              <strong class="ov-live-value" :title="formatNumber(stats.total_tokens)">{{ formatHeroNumber(stats.total_tokens) }}</strong>
              <span class="ov-live-caption">{{ t('admin.dashboard.todayTokens') }} {{ formatHeroNumber(stats.today_tokens) }}</span>
            </div>
          </div>

          <div class="ov-mix">
            <div class="ov-mix-head">
              <span>{{ t('admin.dashboard.tokenMix') }}</span>
              <span v-if="tokenMix.total === 0" class="ov-mix-empty">{{ t('admin.dashboard.noTokensToday') }}</span>
            </div>
            <div class="ov-mix-bar" role="img" :aria-label="tokenMixLabel">
              <span
                v-for="part in visibleTokenParts"
                :key="part.key"
                class="ov-mix-segment"
                :style="{ width: part.percent + '%', background: part.color }"
                :title="part.label + ' ' + formatTokens(part.value)"
              ></span>
            </div>
            <ul class="ov-mix-legend">
              <li v-for="part in tokenMix.parts" :key="part.key" :class="{ 'is-zero': part.value === 0 }">
                <span class="ov-mix-swatch" :style="{ background: part.color }" aria-hidden="true"></span>
                <span>{{ part.label }}</span>
                <span class="ov-mix-value">{{ formatTokens(part.value) }}</span>
              </li>
            </ul>
          </div>
        </section>

        <!-- Today's spend, upstream cost, latency and request volume. -->
        <dl class="ov-kpi-grid">
          <div class="ov-kpi">
            <dt>{{ t('admin.dashboard.todayActualCost') }}</dt>
            <dd class="ov-kpi-value" :title="t('admin.dashboard.actual')">${{ formatCost(stats.today_actual_cost) }}</dd>
            <dd class="ov-kpi-sub">
              <span v-if="(stats.today_cost || 0) > (stats.today_actual_cost || 0)" class="ov-list-price" :title="t('admin.dashboard.standard')">${{ formatCost(stats.today_cost) }}</span>
              <span>{{ t('common.total') }} ${{ formatCost(stats.total_actual_cost) }}</span>
            </dd>
          </div>
          <div class="ov-kpi">
            <dt>{{ t('admin.dashboard.todayAccountCost') }}</dt>
            <dd class="ov-kpi-value">${{ formatCost(stats.today_account_cost) }}</dd>
            <dd class="ov-kpi-sub">{{ t('common.total') }} ${{ formatCost(stats.total_account_cost) }}</dd>
          </div>
          <div class="ov-kpi">
            <dt>{{ t('admin.dashboard.avgResponse') }}</dt>
            <dd class="ov-kpi-value">{{ formatDuration(stats.average_duration_ms) }}</dd>
            <dd class="ov-kpi-sub">{{ formatNumber(stats.active_users) }} {{ t('admin.dashboard.activeUsers') }}</dd>
          </div>
          <div class="ov-kpi">
            <dt>{{ t('admin.dashboard.todayRequests') }}</dt>
            <dd class="ov-kpi-value">{{ formatNumber(stats.today_requests) }}</dd>
            <dd class="ov-kpi-sub">{{ t('common.total') }} {{ formatNumber(stats.total_requests) }}</dd>
          </div>
        </dl>

        <!-- Who and what is behind the traffic. -->
        <div class="ov-resource-grid">
          <button type="button" class="ov-resource" @click="router.push('/admin/users')">
            <span class="ov-resource-head">
              <span class="ov-resource-icon is-users" aria-hidden="true"><Icon name="users" size="md" /></span>
              <span class="ov-resource-label">{{ t('admin.dashboard.users') }}</span>
              <Icon name="chevronRight" size="sm" class="ov-resource-chevron" />
            </span>
            <span class="ov-resource-value">{{ formatNumber(stats.total_users) }}</span>
            <span class="ov-resource-facts">
              <span><strong>+{{ formatNumber(stats.today_new_users) }}</strong> {{ t('admin.dashboard.newToday') }}</span>
              <span><strong>{{ formatNumber(stats.active_users) }}</strong> {{ t('admin.dashboard.activeToday') }}</span>
              <span><strong>{{ formatNumber(stats.hourly_active_users) }}</strong> {{ t('admin.dashboard.activeThisHour') }}</span>
            </span>
          </button>

          <button type="button" class="ov-resource" @click="router.push('/admin/accounts')">
            <span class="ov-resource-head">
              <span class="ov-resource-icon is-accounts" aria-hidden="true"><Icon name="server" size="md" /></span>
              <span class="ov-resource-label">{{ t('admin.dashboard.accounts') }}</span>
              <Icon name="chevronRight" size="sm" class="ov-resource-chevron" />
            </span>
            <span class="ov-resource-value">{{ formatNumber(stats.total_accounts) }}</span>
            <span class="ov-meter" aria-hidden="true">
              <span class="ov-meter-fill" :style="{ width: sharePercent(stats.normal_accounts, stats.total_accounts) + '%' }"></span>
            </span>
            <span class="ov-resource-facts">
              <span><strong>{{ formatNumber(stats.normal_accounts) }}</strong> {{ t('admin.dashboard.schedulableAccounts') }}</span>
              <span v-for="flag in accountFlags" :key="flag.key" class="ov-flag" :class="'is-' + flag.tone">
                <Icon :name="flag.icon" size="xs" />
                {{ flag.label }} {{ flag.count }}
              </span>
              <span v-if="accountFlags.length === 0" class="ov-flag is-good">
                <Icon name="checkCircle" size="xs" />
                {{ t('admin.dashboard.accountsHealthy') }}
              </span>
            </span>
          </button>

          <div class="ov-resource">
            <span class="ov-resource-head">
              <span class="ov-resource-icon is-keys" aria-hidden="true"><Icon name="key" size="md" /></span>
              <span class="ov-resource-label">{{ t('admin.dashboard.apiKeys') }}</span>
            </span>
            <span class="ov-resource-value">{{ formatNumber(stats.total_api_keys) }}</span>
            <span class="ov-meter" aria-hidden="true">
              <span class="ov-meter-fill is-keys" :style="{ width: sharePercent(stats.active_api_keys, stats.total_api_keys) + '%' }"></span>
            </span>
            <span class="ov-resource-facts">
              <span><strong>{{ formatNumber(stats.active_api_keys) }}</strong> {{ t('admin.dashboard.activeKeys') }}</span>
            </span>
          </div>

          <div class="ov-resource">
            <p class="ov-resource-label ov-resource-label-plain">{{ t('admin.dashboard.quickActions') }}</p>
            <div class="ov-shortcuts">
              <button v-if="canUseBatchImage" type="button" class="ov-shortcut" @click="router.push('/batch-image')">
                <span class="ov-shortcut-icon is-image" aria-hidden="true"><Icon name="sparkles" size="sm" /></span>
                <span class="ov-shortcut-copy">
                  <span class="ov-shortcut-label">{{ t('admin.dashboard.batchImage') }}</span>
                  <span class="ov-shortcut-desc">{{ t('admin.dashboard.batchImageDesc') }}</span>
                </span>
              </button>
              <button type="button" class="ov-shortcut" @click="router.push('/admin/groups')">
                <span class="ov-shortcut-icon" aria-hidden="true"><Icon name="grid" size="sm" /></span>
                <span class="ov-shortcut-copy">
                  <span class="ov-shortcut-label">{{ t('admin.dashboard.groupPricing') }}</span>
                  <span class="ov-shortcut-desc">{{ t('admin.dashboard.groupPricingDesc') }}</span>
                </span>
              </button>
              <button type="button" class="ov-shortcut" @click="router.push('/admin/announcements')">
                <span class="ov-shortcut-icon is-notice" aria-hidden="true"><Icon name="megaphone" size="sm" /></span>
                <span class="ov-shortcut-copy">
                  <span class="ov-shortcut-label">{{ t('admin.announcements.title') }}</span>
                  <span class="ov-shortcut-desc">{{ t('admin.announcements.description') }}</span>
                </span>
              </button>
            </div>
          </div>
        </div>

        <!-- Exact token counts behind the proportional mix bar above. -->
        <section class="ov-panel" data-testid="dashboard-token-ledger">
          <header class="ov-panel-head">
            <div class="ov-panel-copy">
              <h2 class="ov-panel-title">{{ t('admin.dashboard.tokenLedger') }}</h2>
              <p class="ov-panel-hint">{{ t('admin.dashboard.tokenLedgerHint') }}</p>
            </div>
          </header>
          <div class="ov-ledger" role="table" :aria-label="t('admin.dashboard.tokenLedger')">
            <div class="ov-ledger-row is-head" role="row">
              <span role="columnheader">{{ t('admin.dashboard.tokenKind') }}</span>
              <span role="columnheader">{{ t('admin.dashboard.today') }}</span>
              <span role="columnheader">{{ t('admin.dashboard.lifetime') }}</span>
            </div>
            <div v-for="row in tokenLedgerRows" :key="row.key" class="ov-ledger-row" role="row">
              <span role="cell" class="ov-ledger-kind">
                <span class="ov-ledger-swatch" :style="{ background: row.color }" aria-hidden="true"></span>
                {{ row.label }}
              </span>
              <span role="cell" class="ov-ledger-number" :title="formatNumber(row.today)">{{ formatHeroNumber(row.today) }}</span>
              <span role="cell" class="ov-ledger-number" :title="formatNumber(row.total)">{{ formatHeroNumber(row.total) }}</span>
            </div>
            <div class="ov-ledger-row is-total" role="row">
              <span role="cell" class="ov-ledger-kind">{{ t('admin.dashboard.totalTokens') }}</span>
              <span role="cell" class="ov-ledger-number" :title="formatNumber(stats.today_tokens)">{{ formatHeroNumber(stats.today_tokens) }}</span>
              <span role="cell" class="ov-ledger-number" :title="formatNumber(stats.total_tokens)">{{ formatHeroNumber(stats.total_tokens) }}</span>
            </div>
          </div>
        </section>

        <!-- One usage panel: controls in the header, plots below. -->
        <section class="ov-panel">
          <header class="ov-panel-head">
            <div class="ov-panel-copy">
              <h2 class="ov-panel-title">{{ t('admin.dashboard.usageTrends') }}</h2>
              <p class="ov-panel-hint">{{ t('admin.dashboard.timeRange') }}</p>
            </div>
            <div class="ov-panel-controls">
              <DateRangePicker
                v-model:start-date="startDate"
                v-model:end-date="endDate"
                @change="onDateRangeChange"
              />
              <div class="segment-group" role="radiogroup" :aria-label="t('admin.dashboard.granularity')">
                <button
                  v-for="option in granularityOptions"
                  :key="option.value"
                  type="button"
                  role="radio"
                  class="ov-segment"
                  :class="granularity === option.value ? 'segment-active' : 'segment-idle'"
                  :aria-checked="granularity === option.value"
                  @click="selectGranularity(option.value)"
                >
                  {{ option.label }}
                </button>
              </div>
              <button
                type="button"
                class="ov-icon-button"
                :class="{ 'is-busy': chartsLoading }"
                :disabled="chartsLoading"
                :title="t('common.refresh')"
                :aria-label="t('common.refresh')"
                @click="loadDashboardStats"
              >
                <Icon name="refresh" size="sm" />
              </button>
            </div>
          </header>

          <div class="ov-charts">
            <ModelDistributionChart
              :model-stats="modelStats"
              :enable-ranking-view="true"
              :ranking-items="rankingItems"
              :ranking-total-actual-cost="rankingTotalActualCost"
              :ranking-total-requests="rankingTotalRequests"
              :ranking-total-tokens="rankingTotalTokens"
              :loading="chartsLoading"
              :ranking-loading="rankingLoading"
              :ranking-error="rankingError"
              :start-date="startDate"
              :end-date="endDate"
              @ranking-click="goToUserUsage"
            />
            <TokenUsageTrend :trend-data="trendData" :loading="chartsLoading" />
          </div>

          <div class="ov-user-trend">
            <h3 class="ov-subtitle">{{ t('admin.dashboard.userUsageTrend') }}</h3>
            <div class="ov-user-trend-plot">
              <div v-if="userTrendLoading" class="ov-plot-empty">
                <LoadingSpinner size="md" />
              </div>
              <Line v-else-if="userTrendChartData" :data="userTrendChartData" :options="lineOptions" />
              <div v-else class="ov-plot-empty">{{ t('admin.dashboard.noDataAvailable') }}</div>
            </div>
            <!-- An HTML legend wraps on phones instead of eating the plot; tapping a user hides the line. -->
            <ul v-if="!userTrendLoading && userTrendSeries.length > 0" class="ov-user-legend">
              <li v-for="series in userTrendSeries" :key="series.userId">
                <button
                  type="button"
                  class="ov-legend-item"
                  :class="{ 'is-hidden': hiddenTrendUsers.has(series.userId) }"
                  :aria-pressed="!hiddenTrendUsers.has(series.userId)"
                  :title="series.name"
                  @click="toggleTrendUser(series.userId)"
                >
                  <span class="ov-legend-key" :style="{ background: series.color }" aria-hidden="true"></span>
                  <span class="truncate">{{ series.name }}</span>
                </button>
              </li>
            </ul>
          </div>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
import { adminAPI } from '@/api/admin'
import type {
  DashboardStats,
  TrendDataPoint,
  ModelStat,
  UserUsageTrendPoint,
  UserSpendingRankingItem
} from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
import { trendTickCallback } from '@/utils/chartLabels'

import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
} from 'chart.js'
import { Line } from 'vue-chartjs'

// Register Chart.js components
ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
)

const appStore = useAppStore()
const router = useRouter()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
const stats = ref<DashboardStats | null>(null)
const statsError = ref(false)
const chartsLoading = ref(false)
const userTrendLoading = ref(false)
const rankingLoading = ref(false)
const rankingError = ref(false)

// Chart data
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const userTrend = ref<UserUsageTrendPoint[]>([])
const rankingItems = ref<UserSpendingRankingItem[]>([])
const rankingTotalActualCost = ref(0)
const rankingTotalRequests = ref(0)
const rankingTotalTokens = ref(0)
let chartLoadSeq = 0
let usersTrendLoadSeq = 0
let rankingLoadSeq = 0
const rankingLimit = 12

// Helper function to format date in local timezone
const formatLocalDate = (date: Date): string => {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

const getLast24HoursRangeDates = (): { start: string; end: string } => {
  const end = new Date()
  const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
  return {
    start: formatLocalDate(start),
    end: formatLocalDate(end)
  }
}

// Date range
const granularity = ref<'day' | 'hour'>('hour')
const defaultRange = getLast24HoursRangeDates()
const startDate = ref(defaultRange.start)
const endDate = ref(defaultRange.end)

// Granularity options for the segmented switch
const granularityOptions = computed(() => [
  { value: 'day' as const, label: t('admin.dashboard.day') },
  { value: 'hour' as const, label: t('admin.dashboard.hour') }
])

const selectGranularity = (value: 'day' | 'hour') => {
  if (granularity.value === value) return
  granularity.value = value
  void loadChartData()
}

// Console pages are light-only; chart chrome uses the warm theme inks.
const chartColors = {
  text: '#6b6045',
  grid: '#eee5c9'
}

const statsUpdatedTime = computed(() => {
  const value = stats.value?.stats_updated_at
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', hour12: false })
})

// Entity colours match TokenUsageTrend so input/output/cache read the same on the page.
const TOKEN_MIX_COLORS = {
  input: '#3b82f6',
  output: '#10b981',
  cacheWrite: '#f59e0b',
  cacheRead: '#06b6d4'
} as const

const tokenMix = computed(() => {
  const current = stats.value
  const parts = [
    { key: 'input', label: t('admin.dashboard.input'), value: toFiniteNumber(current?.today_input_tokens), color: TOKEN_MIX_COLORS.input },
    { key: 'output', label: t('admin.dashboard.output'), value: toFiniteNumber(current?.today_output_tokens), color: TOKEN_MIX_COLORS.output },
    { key: 'cacheWrite', label: t('admin.dashboard.cacheWrite'), value: toFiniteNumber(current?.today_cache_creation_tokens), color: TOKEN_MIX_COLORS.cacheWrite },
    { key: 'cacheRead', label: t('admin.dashboard.cacheRead'), value: toFiniteNumber(current?.today_cache_read_tokens), color: TOKEN_MIX_COLORS.cacheRead }
  ]
  const total = parts.reduce((sum, part) => sum + Math.max(part.value, 0), 0)
  return {
    total,
    parts: parts.map((part) => ({ ...part, percent: total > 0 ? (Math.max(part.value, 0) / total) * 100 : 0 }))
  }
})

type DashboardTone = 'good' | 'warn' | 'critical' | 'info' | 'neutral'

const responseTone = (durationMs: number): DashboardTone => {
  if (durationMs <= 0) return 'neutral'
  if (durationMs < 1200) return 'good'
  if (durationMs < 4000) return 'warn'
  return 'critical'
}

// The overview strip: dense, exact values with a tone so severity survives
// colour-blind viewing (the label and dot carry the meaning too).
const metricCards = computed(() => {
  const current = stats.value
  if (!current) return []
  const todayRequests = toFiniteNumber(current.today_requests)
  const todayTokens = toFiniteNumber(current.today_tokens)
  const todayActualCost = toFiniteNumber(current.today_actual_cost)
  const totalRequests = toFiniteNumber(current.total_requests)
  const totalTokens = toFiniteNumber(current.total_tokens)
  const totalActualCost = toFiniteNumber(current.total_actual_cost)
  const totalAccountCost = toFiniteNumber(current.total_account_cost)
  const duration = toFiniteNumber(current.average_duration_ms)
  return [
    {
      key: 'today_requests',
      label: t('admin.dashboard.todayRequests'),
      value: formatNumber(todayRequests),
      hint: `${t('common.total')} ${formatNumber(totalRequests)}`,
      title: formatNumber(todayRequests),
      tone: 'info' as DashboardTone,
    },
    {
      key: 'today_tokens',
      label: t('admin.dashboard.todayTokens'),
      value: formatHeroNumber(todayTokens),
      hint: `${t('common.total')} ${formatHeroNumber(totalTokens)}`,
      title: formatNumber(todayTokens),
      tone: 'good' as DashboardTone,
    },
    {
      key: 'today_actual_cost',
      label: t('admin.dashboard.todayActualCost'),
      value: `$${formatCost(todayActualCost)}`,
      hint: `${t('admin.dashboard.lifetime')} $${formatCost(totalActualCost)}`,
      title: `$${formatCost(todayActualCost)}`,
      tone: todayActualCost > 0 ? 'warn' : 'neutral',
    },
    {
      key: 'average_duration_ms',
      label: t('admin.dashboard.avgResponse'),
      value: formatDuration(duration),
      hint: `${formatNumber(current.active_users)} ${t('admin.dashboard.activeUsers')}`,
      title: formatDuration(duration),
      tone: responseTone(duration),
    },
    {
      key: 'total_requests',
      label: t('admin.dashboard.totalRequests'),
      value: formatNumber(totalRequests),
      hint: t('admin.dashboard.lifetimeHint'),
      title: formatNumber(totalRequests),
      tone: 'info' as DashboardTone,
    },
    {
      key: 'total_tokens',
      label: t('admin.dashboard.totalTokens'),
      value: formatHeroNumber(totalTokens),
      hint: t('admin.dashboard.lifetimeHint'),
      title: formatNumber(totalTokens),
      tone: 'good' as DashboardTone,
    },
    {
      key: 'total_actual_cost',
      label: t('admin.dashboard.totalActualCost'),
      value: `$${formatCost(totalActualCost)}`,
      hint: `${t('admin.dashboard.standard')} $${formatCost(current.total_cost)}`,
      title: `$${formatCost(totalActualCost)}`,
      tone: 'warn' as DashboardTone,
    },
    {
      key: 'total_account_cost',
      label: t('admin.dashboard.accountCost'),
      value: `$${formatCost(totalAccountCost)}`,
      hint: t('admin.dashboard.costHint'),
      title: `$${formatCost(totalAccountCost)}`,
      tone: 'neutral' as DashboardTone,
    },
  ]
})

// Exact token counts behind the proportional mix bar.
const tokenLedgerRows = computed(() => {
  const current = stats.value
  if (!current) return []
  return [
    { key: 'input', label: t('admin.dashboard.input'), color: TOKEN_MIX_COLORS.input, today: toFiniteNumber(current.today_input_tokens), total: toFiniteNumber(current.total_input_tokens) },
    { key: 'output', label: t('admin.dashboard.output'), color: TOKEN_MIX_COLORS.output, today: toFiniteNumber(current.today_output_tokens), total: toFiniteNumber(current.total_output_tokens) },
    { key: 'cacheWrite', label: t('admin.dashboard.cacheWrite'), color: TOKEN_MIX_COLORS.cacheWrite, today: toFiniteNumber(current.today_cache_creation_tokens), total: toFiniteNumber(current.total_cache_creation_tokens) },
    { key: 'cacheRead', label: t('admin.dashboard.cacheRead'), color: TOKEN_MIX_COLORS.cacheRead, today: toFiniteNumber(current.today_cache_read_tokens), total: toFiniteNumber(current.total_cache_read_tokens) },
  ]
})

const visibleTokenParts = computed(() => tokenMix.value.parts.filter((part) => part.value > 0))

const tokenMixLabel = computed(() =>
  tokenMix.value.parts.map((part) => `${part.label} ${formatTokens(part.value)}`).join(', ')
)

const sharePercent = (part: number | null | undefined, total: number | null | undefined): number => {
  const whole = toFiniteNumber(total)
  if (whole <= 0) return 0
  return Math.min(Math.max((toFiniteNumber(part) / whole) * 100, 0), 100)
}

// Counts that need attention; each carries an icon and a label, never colour alone.
const accountFlags = computed(() => {
  const current = stats.value
  if (!current) return []
  const flags: Array<{ key: string; label: string; count: number; tone: 'warning' | 'serious' | 'critical'; icon: 'clock' | 'bolt' | 'exclamationTriangle' }> = [
    { key: 'ratelimit', label: t('admin.dashboard.rateLimitedAccounts'), count: toFiniteNumber(current.ratelimit_accounts), tone: 'warning', icon: 'clock' },
    { key: 'overload', label: t('admin.dashboard.overloadedAccounts'), count: toFiniteNumber(current.overload_accounts), tone: 'serious', icon: 'bolt' },
    { key: 'error', label: t('admin.dashboard.errorAccounts'), count: toFiniteNumber(current.error_accounts), tone: 'critical', icon: 'exclamationTriangle' }
  ]
  return flags.filter((flag) => flag.count > 0)
})

// Line chart options (for user trend chart)
const lineOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    // The legend is rendered as HTML below the plot (see .adm-user-legend).
    legend: {
      display: false
    },
    tooltip: {
      itemSort: (a: any, b: any) => {
        const aValue = typeof a?.raw === 'number' ? a.raw : Number(a?.parsed?.y ?? 0)
        const bValue = typeof b?.raw === 'number' ? b.raw : Number(b?.parsed?.y ?? 0)
        return bValue - aValue
      },
      callbacks: {
        label: (context: any) => {
          return `${context.dataset.label}: ${formatTokens(context.raw)}`
        }
      }
    }
  },
  scales: {
    x: {
      grid: {
        color: chartColors.grid
      },
      ticks: {
        color: chartColors.text,
        maxRotation: 0,
        autoSkip: true,
        maxTicksLimit: 7,
        font: {
          size: 10
        },
        callback: trendTickCallback
      }
    },
    y: {
      grid: {
        color: chartColors.grid
      },
      ticks: {
        color: chartColors.text,
        maxTicksLimit: 6,
        font: {
          size: 10
        },
        callback: (value: string | number) => formatTokens(Number(value))
      }
    }
  }
}))

const USER_TREND_COLORS = [
  '#3b82f6',
  '#10b981',
  '#f59e0b',
  '#ef4444',
  '#8b5cf6',
  '#ec4899',
  '#14b8a6',
  '#f97316',
  '#6366f1',
  '#84cc16',
  '#06b6d4',
  '#a855f7'
]

const hiddenTrendUsers = ref(new Set<number>())

const toggleTrendUser = (userId: number) => {
  const next = new Set(hiddenTrendUsers.value)
  if (next.has(userId)) next.delete(userId)
  else next.add(userId)
  hiddenTrendUsers.value = next
}

const getTrendUserName = (point: UserUsageTrendPoint): string =>
  point.username?.trim() || point.email?.trim() || t('admin.redeem.userPrefix', { id: point.user_id })

// One entry per user in response order; the colour follows the user, so hiding a line never repaints the others.
const userTrendSeries = computed(() => {
  const series: Array<{ userId: number; name: string; color: string }> = []
  const seen = new Set<number>()
  for (const point of userTrend.value ?? []) {
    if (seen.has(point.user_id)) continue
    seen.add(point.user_id)
    series.push({
      userId: point.user_id,
      name: getTrendUserName(point),
      color: USER_TREND_COLORS[series.length % USER_TREND_COLORS.length]
    })
  }
  return series
})

// User trend chart data
const userTrendChartData = computed(() => {
  if (!userTrend.value?.length) return null

  // Group by user_id to avoid merging different users with the same display name
  const tokensByUser = new Map<number, Map<string, number>>()
  const allDates = new Set<string>()

  userTrend.value.forEach((point) => {
    allDates.add(point.date)
    if (!tokensByUser.has(point.user_id)) {
      tokensByUser.set(point.user_id, new Map())
    }
    tokensByUser.get(point.user_id)!.set(point.date, point.tokens)
  })

  const sortedDates = Array.from(allDates).sort()
  const datasets = userTrendSeries.value.map((series) => ({
    label: series.name,
    data: sortedDates.map((date) => tokensByUser.get(series.userId)?.get(date) || 0),
    borderColor: series.color,
    backgroundColor: `${series.color}20`,
    borderWidth: 2,
    pointRadius: 0,
    pointHoverRadius: 4,
    fill: false,
    tension: 0.3,
    hidden: hiddenTrendUsers.value.has(series.userId)
  }))

  return {
    labels: sortedDates,
    datasets
  }
})

// Format helpers
const formatTokens = (value: number | undefined): string => {
  if (value === undefined || value === null) return '0'
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const toFiniteNumber = (value: unknown): number => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatNumber = (value: number | null | undefined): string => {
  return toFiniteNumber(value).toLocaleString()
}

// Hero figures keep three significant digits (214, 98.4K, 1.28M, 23.7B) so
// they stay short enough for a phone tile; the exact value is in the title.
const HERO_UNITS = ['K', 'M', 'B', 'T'] as const
const formatHeroNumber = (value: number | null | undefined): string => {
  const number = toFiniteNumber(value)
  if (Math.abs(number) < 1000) return Math.round(number).toLocaleString()
  let scaled = number / 1000
  let unit = 0
  while (Math.abs(scaled) >= 999.5 && unit < HERO_UNITS.length - 1) {
    scaled /= 1000
    unit++
  }
  const digits = Math.abs(scaled) >= 99.95 ? 0 : Math.abs(scaled) >= 9.995 ? 1 : 2
  return `${scaled.toFixed(digits)}${HERO_UNITS[unit]}`
}

const formatCost = (value: number | null | undefined): string => {
  const safeValue = toFiniteNumber(value)
  if (safeValue >= 1000) {
    return (safeValue / 1000).toFixed(2) + 'K'
  } else if (safeValue >= 1) {
    return safeValue.toFixed(2)
  } else if (safeValue >= 0.01) {
    return safeValue.toFixed(3)
  }
  return safeValue.toFixed(4)
}

const formatDuration = (ms: number): string => {
  if (ms >= 1000) {
    return `${(ms / 1000).toFixed(2)}s`
  }
  return `${Math.round(ms)}ms`
}

const goToUserUsage = (item: UserSpendingRankingItem) => {
  void router.push({
    path: '/admin/usage',
    query: {
      user_id: String(item.user_id),
      start_date: startDate.value,
      end_date: endDate.value
    }
  })
}

// Date range change handler
const onDateRangeChange = (range: {
  startDate: string
  endDate: string
  preset: string | null
}) => {
  // Auto-select granularity based on date range
  const start = new Date(range.startDate)
  const end = new Date(range.endDate)
  const daysDiff = Math.ceil((end.getTime() - start.getTime()) / (1000 * 60 * 60 * 24))

  // If range is 1 day, use hourly granularity
  if (daysDiff <= 1) {
    granularity.value = 'hour'
  } else {
    granularity.value = 'day'
  }

  loadChartData()
}

// Load data
const loadDashboardSnapshot = async (includeStats: boolean) => {
  const currentSeq = ++chartLoadSeq
  chartsLoading.value = true
  if (includeStats) statsError.value = false
  try {
    const response = await adminAPI.dashboard.getSnapshotV2({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      include_stats: includeStats,
      include_trend: true,
      include_model_stats: true,
      include_group_stats: false,
      include_users_trend: false
    })
    if (currentSeq !== chartLoadSeq) return
    if (includeStats && response.stats) {
      stats.value = response.stats
    }
    trendData.value = response.trend || []
    modelStats.value = response.models || []
  } catch (error) {
    if (currentSeq !== chartLoadSeq) return
    if (includeStats && !stats.value) statsError.value = true
    appStore.showError(t('admin.dashboard.failedToLoad'))
    console.error('Error loading dashboard snapshot:', error)
  } finally {
    if (currentSeq === chartLoadSeq) {
      chartsLoading.value = false
    }
  }
}

const loadUsersTrend = async () => {
  const currentSeq = ++usersTrendLoadSeq
  userTrendLoading.value = true
  try {
    const response = await adminAPI.dashboard.getUserUsageTrend({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      limit: 12
    })
    if (currentSeq !== usersTrendLoadSeq) return
    userTrend.value = response.trend || []
  } catch (error) {
    if (currentSeq !== usersTrendLoadSeq) return
    console.error('Error loading users trend:', error)
    userTrend.value = []
  } finally {
    if (currentSeq === usersTrendLoadSeq) {
      userTrendLoading.value = false
    }
  }
}

const loadUserSpendingRanking = async () => {
  const currentSeq = ++rankingLoadSeq
  rankingLoading.value = true
  rankingError.value = false
  try {
    const response = await adminAPI.dashboard.getUserSpendingRanking({
      start_date: startDate.value,
      end_date: endDate.value,
      limit: rankingLimit
    })
    if (currentSeq !== rankingLoadSeq) return
    rankingItems.value = response.ranking || []
    rankingTotalActualCost.value = response.total_actual_cost || 0
    rankingTotalRequests.value = response.total_requests || 0
    rankingTotalTokens.value = response.total_tokens || 0
  } catch (error) {
    if (currentSeq !== rankingLoadSeq) return
    console.error('Error loading user spending ranking:', error)
    rankingItems.value = []
    rankingTotalActualCost.value = 0
    rankingTotalRequests.value = 0
    rankingTotalTokens.value = 0
    rankingError.value = true
  } finally {
    if (currentSeq === rankingLoadSeq) {
      rankingLoading.value = false
    }
  }
}

const loadDashboardStats = async () => {
  await Promise.all([
    loadDashboardSnapshot(true),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

const loadChartData = async () => {
  await Promise.all([
    loadDashboardSnapshot(false),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

onMounted(() => {
  void refreshBatchImageAccess()
  loadDashboardStats()
})
</script>

<style scoped>
/* Every block on this page is the same object: a flat surface with a header
 * and content. No decorative arcs, ribbons or side stripes. */
.ov-page {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.ov-panel,
.ov-resource,
.ov-kpi {
  min-width: 0;
  border-radius: 1.5rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.ov-panel {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  padding: 1.25rem;
}

.ov-panel-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
}

.ov-panel-copy {
  min-width: 0;
}

.ov-panel-title {
  display: inline-flex;
  align-items: center;
  gap: 0.4375rem;
  font-size: 0.9375rem;
  font-weight: 750;
  line-height: 1.4;
  color: var(--md-sys-color-on-surface);
}

.ov-panel-hint {
  margin-top: 0.1875rem;
  font-size: 0.75rem;
  line-height: 1.5;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-panel-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.ov-updated {
  display: inline-flex;
  align-items: center;
  gap: 0.3125rem;
  padding: 0.25rem 0.625rem;
  border-radius: 999px;
  background: #faf6e8;
  font-size: 0.6875rem;
  font-weight: 550;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-updated.is-stale {
  background: #fff3bd;
  color: #7e5600;
}

.ov-icon-button {
  display: inline-flex;
  width: 2.125rem;
  height: 2.125rem;
  align-items: center;
  justify-content: center;
  border-radius: 0.75rem;
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 160ms ease, color 160ms ease;
}

.ov-icon-button:hover:not(:disabled) {
  background: #fff3bd;
  color: #7e5600;
}

.ov-icon-button:disabled {
  cursor: wait;
  opacity: 0.55;
}

.ov-icon-button.is-busy svg {
  animation: ov-spin 900ms linear infinite;
}

/* ---------- Metrics ---------- */
.ov-metric-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}

.ov-metric {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.1875rem;
  padding: 0.75rem 0.875rem;
  border-radius: 1rem;
  background: #fffbe8;
}

.ov-metric-label {
  display: flex;
  align-items: center;
  gap: 0.375rem;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-metric-dot {
  width: 0.375rem;
  height: 0.375rem;
  flex-shrink: 0;
  border-radius: 999px;
  background: #9b8c62;
}

.ov-metric-dot.is-good { background: #249c74; }
.ov-metric-dot.is-warn { background: #c58400; }
.ov-metric-dot.is-critical { background: #cf3328; }
.ov-metric-dot.is-info { background: #0284c7; }
.ov-metric-dot.is-neutral { background: #9b8c62; }

.ov-metric-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1.375rem;
  font-weight: 750;
  line-height: 1.75rem;
  letter-spacing: -0.01em;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.ov-metric-hint {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

/* ---------- Live ---------- */
.ov-live-dot {
  width: 0.4375rem;
  height: 0.4375rem;
  flex-shrink: 0;
  border-radius: 999px;
  background: #9b8c62;
}

.ov-live-dot.is-active {
  background: #249c74;
  box-shadow: 0 0 0 3px rgb(36 156 116 / 0.18);
}

.ov-live-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}

.ov-live-figure {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.125rem;
  padding: 0.75rem 0.875rem;
  border-radius: 1rem;
  background: #fffbe8;
}

.ov-live-label {
  font-size: 0.6875rem;
  font-weight: 600;
  letter-spacing: 0.02em;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-live-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1.375rem;
  font-weight: 750;
  line-height: 1.75rem;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.ov-live-caption {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-mix {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  padding-top: 0.75rem;
  box-shadow: inset 0 1px 0 rgb(215 193 106 / 0.3);
}

.ov-mix-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.6875rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-mix-empty {
  font-weight: 400;
}

.ov-mix-bar {
  display: flex;
  gap: 2px;
  height: 0.5rem;
  overflow: hidden;
  border-radius: 999px;
  background: #eee5c9;
}

.ov-mix-segment {
  min-width: 2px;
  height: 100%;
}

.ov-mix-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.875rem;
  font-size: 0.6875rem;
}

.ov-mix-legend li {
  display: inline-flex;
  align-items: center;
  gap: 0.3125rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-mix-legend li.is-zero {
  opacity: 0.55;
}

.ov-mix-swatch {
  width: 0.4375rem;
  height: 0.4375rem;
  border-radius: 0.125rem;
}

.ov-mix-value {
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

/* ---------- KPI strip ---------- */
.ov-kpi-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}

.ov-kpi {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.1875rem;
  padding: 0.75rem 0.875rem;
  border-radius: 1rem;
  box-shadow: none;
  background: #fffbe8;
  outline: 1px solid rgb(215 193 106 / 0.28);
  outline-offset: -1px;
}

.ov-kpi dt {
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-kpi-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1.25rem;
  font-weight: 750;
  line-height: 1.6rem;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.ov-kpi-sub {
  display: flex;
  flex-wrap: wrap;
  gap: 0 0.5rem;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-list-price {
  text-decoration: line-through;
  opacity: 0.75;
}

/* ---------- Resources ---------- */
.ov-resource-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 0.75rem;
}

.ov-resource {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  padding: 1rem 1.125rem;
  border-radius: 1.25rem;
  text-align: left;
}

button.ov-resource {
  transition: transform 180ms var(--theme-ease-out), box-shadow 180ms ease;
}

button.ov-resource:hover {
  transform: translateY(-1px);
  box-shadow: var(--theme-highlight), var(--theme-elevation-2);
}

.ov-resource-head {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.ov-resource-icon {
  display: inline-flex;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.625rem;
  background: #faf6e8;
  color: #7e5600;
}

.ov-resource-icon.is-accounts {
  background: #e4f0df;
  color: #386344;
}

.ov-resource-icon.is-keys {
  background: #e0f2fe;
  color: #0369a1;
}

.ov-resource-label {
  flex: 1;
  min-width: 0;
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-resource-label-plain {
  flex: none;
}

.ov-resource-chevron {
  flex-shrink: 0;
  color: var(--md-sys-color-on-surface-variant);
  opacity: 0.45;
  transition: opacity 160ms ease, transform 200ms var(--theme-ease-out);
}

button.ov-resource:hover .ov-resource-chevron {
  opacity: 1;
  transform: translateX(2px);
}

.ov-resource-value {
  font-size: 1.5rem;
  font-weight: 750;
  line-height: 1.9rem;
  letter-spacing: -0.01em;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.ov-meter {
  display: block;
  width: 100%;
  height: 0.3125rem;
  overflow: hidden;
  border-radius: 999px;
  background: #eee5c9;
}

.ov-meter-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #5c9865;
}

.ov-meter-fill.is-keys {
  background: #0284c7;
}

.ov-resource-facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0.75rem;
  font-size: 0.6875rem;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-resource-facts strong {
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
}

.ov-flag {
  display: inline-flex;
  align-items: center;
  gap: 0.1875rem;
  padding: 0.0625rem 0.375rem;
  border-radius: 999px;
  background: #faf6e8;
  font-weight: 600;
}

.ov-flag.is-warning { background: #fff3bd; color: #7e5600; }
.ov-flag.is-serious { background: #ffedd5; color: #b34a0d; }
.ov-flag.is-critical { background: #fde8e8; color: #b02a20; }
.ov-flag.is-good { background: #e4f0df; color: #386344; }

.ov-shortcuts {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  margin-top: 0.25rem;
}

.ov-shortcut {
  display: flex;
  align-items: center;
  gap: 0.625rem;
  padding: 0.5rem 0.625rem;
  border-radius: 0.875rem;
  background: #fffbe8;
  text-align: left;
  transition: background-color 160ms ease;
}

.ov-shortcut:hover {
  background: #fff3bd;
}

.ov-shortcut-icon {
  display: inline-flex;
  width: 1.75rem;
  height: 1.75rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.5rem;
  background: var(--md-sys-color-surface-container);
  color: #7e5600;
}

.ov-shortcut-icon.is-image {
  background: #e0f2fe;
  color: #0369a1;
}

.ov-shortcut-icon.is-notice {
  background: #fff3bd;
  color: #8a5600;
}

.ov-shortcut-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 0.0625rem;
}

.ov-shortcut-label {
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface);
}

.ov-shortcut-desc {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

/* ---------- Token ledger ---------- */
.ov-ledger {
  display: flex;
  flex-direction: column;
  border-radius: 1rem;
  background: #fffbe8;
  padding: 0.25rem 0.75rem;
}

.ov-ledger-row {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0;
  font-size: 0.75rem;
  font-variant-numeric: tabular-nums;
}

.ov-ledger-row + .ov-ledger-row {
  box-shadow: inset 0 1px 0 rgb(215 193 106 / 0.22);
}

.ov-ledger-row.is-head {
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-ledger-row.is-head span:not(:first-child),
.ov-ledger-number {
  text-align: right;
}

.ov-ledger-kind {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  color: var(--md-sys-color-on-surface);
}

.ov-ledger-swatch {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 0.125rem;
}

.ov-ledger-number {
  font-weight: 650;
  color: var(--md-sys-color-on-surface);
}

.ov-ledger-row.is-total {
  font-weight: 700;
}

.ov-ledger-row.is-total .ov-ledger-number {
  color: #7e5600;
}

/* ---------- Usage charts ---------- */
.ov-segment {
  padding: 0.375rem 0.875rem;
  border-radius: 999px;
  font-size: 0.8125rem;
  transition: background-color 160ms ease, color 160ms ease, box-shadow 160ms ease;
}

.ov-charts {
  display: grid;
  gap: 1rem;
}

.ov-charts > * {
  min-width: 0;
}

.ov-subtitle {
  font-size: 0.875rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface);
}

.ov-user-trend {
  display: flex;
  flex-direction: column;
  gap: 0.625rem;
  padding-top: 1rem;
  box-shadow: inset 0 1px 0 rgb(215 193 106 / 0.28);
}

.ov-user-trend-plot {
  height: 15rem;
  min-width: 0;
}

.ov-plot-empty {
  display: flex;
  height: 100%;
  align-items: center;
  justify-content: center;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ov-user-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0.375rem;
}

.ov-legend-item {
  display: inline-flex;
  max-width: 12rem;
  align-items: center;
  gap: 0.3125rem;
  padding: 0.1875rem 0.5rem;
  border-radius: 999px;
  background: #faf6e8;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
  transition: opacity 160ms ease;
}

.ov-legend-item.is-hidden {
  opacity: 0.45;
  text-decoration: line-through;
}

.ov-legend-key {
  width: 0.5rem;
  height: 0.5rem;
  flex-shrink: 0;
  border-radius: 999px;
}

/* ---------- Error, skeleton ---------- */
.ov-alert {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.75rem;
  padding: 0.875rem 1rem;
  border-radius: 1.25rem;
  background: #fef2f2;
  font-size: 0.875rem;
  color: #b02a20;
  box-shadow: inset 0 0 0 1px rgb(199 53 69 / 0.14);
}

.ov-alert p {
  flex: 1;
  min-width: 10rem;
}

.ov-skeleton {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.ov-skel-metric {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  padding: 0.75rem 0.875rem;
  border-radius: 1rem;
  background: #fffbe8;
}

.ov-skel-line,
.ov-skel-block {
  display: block;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  animation: ov-pulse 1.4s ease-in-out infinite;
}

.ov-skel-line {
  width: 70%;
  height: 0.625rem;
}

.ov-skel-line.is-title { width: 32%; height: 0.875rem; }
.ov-skel-line.is-label { width: 40%; }
.ov-skel-line.is-value { width: 58%; height: 1rem; }
.ov-skel-block { width: 100%; height: 8rem; border-radius: 1rem; }
.ov-skel-block.is-tall { height: 6rem; }
.ov-skel-block.is-chart { height: 14rem; }

@keyframes ov-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.55; }
}

@keyframes ov-spin {
  to { transform: rotate(360deg); }
}

@media (min-width: 640px) {
  .ov-live-grid,
  .ov-metric-grid,
  .ov-kpi-grid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .ov-resource-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (min-width: 768px) {
  .ov-panel {
    padding: 1.5rem;
  }

  .ov-user-trend-plot {
    height: 17rem;
  }
}

@media (min-width: 1024px) {
  .ov-resource-grid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }

  .ov-charts {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr);
  }
}

@media (max-width: 639px) {
  .ov-panel-controls {
    width: 100%;
  }

  .ov-panel-controls :deep(.date-picker-trigger) {
    flex: 1;
    min-width: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .ov-icon-button,
  .ov-resource-chevron,
  .ov-shortcut,
  .ov-legend-item {
    transition: none;
  }

  .ov-icon-button.is-busy svg {
    animation: none;
  }

  .ov-skel-line,
  .ov-skel-block {
    animation: none;
  }

  button.ov-resource,
  button.ov-resource:hover {
    transform: none;
    transition: none;
  }
}
</style>

