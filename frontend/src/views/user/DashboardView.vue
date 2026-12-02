<template>
  <AppLayout class="dashboard-layout">
    <div class="dash-page">
      <div v-if="loading && !stats" class="dash-boot" data-testid="dashboard-boot">
        <PageLoader />
      </div>

      <div class="dash-page-body">
        <div v-if="statsError || totalsError" role="alert" class="dash-alert">
          <Icon name="exclamationCircle" size="sm" />
          <span>{{ t(statsError ? 'dashboard.statsLoadFailed' : 'dashboard.totalsLoadFailed') }}</span>
          <button
            type="button"
            class="dash-alert-retry"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            @click="statsError ? loadStats() : loadTotals()"
          >
            <Icon name="refresh" size="sm" />
          </button>
        </div>

        <UserDashboardStats
          v-if="stats"
          :stats="stats"
          :loading-totals="loadingTotals"
          :balance="user?.balance || 0"
          :is-simple="authStore.isSimpleMode"
          :platform-quotas="platformQuotas"
        />

        <UserTokenTrendCard
          :range="tokenTrendRange"
          :trend="tokenTrend"
          :start-date="tokenTrendWindow.start"
          :end-date="tokenTrendWindow.end"
          :loading="loadingTokenTrend"
          :error="tokenTrendError"
          @update:range="onTokenTrendRangeChange"
          @retry="loadTokenTrend"
        />

        <div v-if="chartsError" role="alert" class="dash-alert">
          <Icon name="exclamationCircle" size="sm" />
          <span>{{ t('dashboard.chartsLoadFailed') }}</span>
          <button type="button" class="dash-alert-retry" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="loadCharts">
            <Icon name="refresh" size="sm" />
          </button>
        </div>

        <UserDashboardCharts
          v-model:startDate="startDate"
          v-model:endDate="endDate"
          v-model:granularity="granularity"
          :loading="loadingCharts"
          :trend="trendData"
          :models="modelStats"
          @dateRangeChange="loadCharts"
          @granularityChange="loadCharts"
          @refresh="refreshAll"
        />

        <div class="dash-lower">
          <div class="dash-lower-main">
            <div v-if="recentError" role="alert" class="dash-alert">
              <Icon name="exclamationCircle" size="sm" />
              <span>{{ t('dashboard.recentLoadFailed') }}</span>
              <button type="button" class="dash-alert-retry" :title="t('common.refresh')" :aria-label="t('common.refresh')" @click="loadRecent">
                <Icon name="refresh" size="sm" />
              </button>
            </div>
            <UserDashboardRecentUsage class="dash-fill" :data="recentUsage" :loading="loadingUsage" />
          </div>
          <div class="dash-lower-side">
            <UserDashboardQuickActions />
          </div>
        </div>
      </div>
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import PageLoader from '@/components/common/PageLoader.vue'
import Icon from '@/components/icons/Icon.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import UserTokenTrendCard, { type TokenTrendRange } from '@/components/user/dashboard/UserTokenTrendCard.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const UserDashboardCharts = defineAsyncComponent(() => import('@/components/user/dashboard/UserDashboardCharts.vue'))
const { t } = useI18n()
const authStore = useAuthStore()
const user = computed(() => authStore.user)
const stats = ref<UserStatsType | null>(null)
const loading = ref(true)
const loadingUsage = ref(true)
const loadingCharts = ref(true)
const loadingTotals = ref(false)
const statsError = ref(false)
const totalsError = ref(false)
const chartsError = ref(false)
const recentError = ref(false)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)
const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))
const granularity = ref('day')
const tokenTrendRange = ref<TokenTrendRange>(7)
const tokenTrend = ref<TrendDataPoint[]>([])
const loadingTokenTrend = ref(true)
const tokenTrendError = ref(false)
const tokenTrendWindow = ref(tokenTrendDates(tokenTrendRange.value))

// Today and the preceding days, in the browser's calendar (the API client sends its timezone).
function tokenTrendDates(range: TokenTrendRange): { start: string; end: string } {
  const end = new Date()
  const start = new Date(end)
  start.setDate(start.getDate() - (range - 1))
  return { start: formatDateLocalInput(start), end: formatDateLocalInput(end) }
}

type RequestKey = 'stats' | 'totals' | 'charts' | 'recent' | 'quotas' | 'tokenTrend'
const requests = new Map<RequestKey, AbortController>()
function startRequest(key: RequestKey): AbortController {
  requests.get(key)?.abort()
  const controller = new AbortController()
  requests.set(key, controller)
  return controller
}
function isCurrent(key: RequestKey, controller: AbortController): boolean {
  return requests.get(key) === controller && !controller.signal.aborted
}
function abortRequests(): void {
  requests.forEach((controller) => controller.abort())
  requests.clear()
}

async function loadStats(): Promise<void> {
  const controller = startRequest('stats')
  requests.get('totals')?.abort()
  loadingTotals.value = false
  loading.value = true
  statsError.value = false
  totalsError.value = false
  try {
    const data = await usageAPI.getDashboardStats({ include_totals: false }, { signal: controller.signal })
    if (!isCurrent('stats', controller)) return
    stats.value = data
    if (data.totals_pending) void loadTotals()
  } catch {
    if (isCurrent('stats', controller)) statsError.value = true
  } finally {
    if (isCurrent('stats', controller)) loading.value = false
  }
}

async function loadTotals(): Promise<void> {
  const controller = startRequest('totals')
  loadingTotals.value = true
  totalsError.value = false
  try {
    const data = await usageAPI.getDashboardStats({ include_totals: true }, { signal: controller.signal })
    if (isCurrent('totals', controller)) stats.value = data
  } catch {
    if (isCurrent('totals', controller)) totalsError.value = true
  } finally {
    if (isCurrent('totals', controller)) loadingTotals.value = false
  }
}

async function loadCharts(): Promise<void> {
  const controller = startRequest('charts')
  loadingCharts.value = true
  chartsError.value = false
  const params = { start_date: startDate.value, end_date: endDate.value }
  try {
    const [trend, models] = await Promise.all([
      usageAPI.getDashboardTrend({ ...params, granularity: granularity.value === 'hour' ? 'hour' : 'day' }, { signal: controller.signal }),
      usageAPI.getDashboardModels(params, { signal: controller.signal }),
    ])
    if (!isCurrent('charts', controller)) return
    trendData.value = trend.trend || []
    modelStats.value = models.models || []
  } catch {
    if (isCurrent('charts', controller)) {
      chartsError.value = true
      trendData.value = []
      modelStats.value = []
    }
  } finally {
    if (isCurrent('charts', controller)) loadingCharts.value = false
  }
}

async function loadTokenTrend(): Promise<void> {
  const controller = startRequest('tokenTrend')
  const dates = tokenTrendDates(tokenTrendRange.value)
  loadingTokenTrend.value = true
  tokenTrendError.value = false
  try {
    const data = await usageAPI.getDashboardTrend(
      { start_date: dates.start, end_date: dates.end, granularity: 'day' },
      { signal: controller.signal },
    )
    if (!isCurrent('tokenTrend', controller)) return
    tokenTrendWindow.value = dates
    tokenTrend.value = data.trend || []
  } catch {
    if (isCurrent('tokenTrend', controller)) tokenTrendError.value = true
  } finally {
    if (isCurrent('tokenTrend', controller)) loadingTokenTrend.value = false
  }
}

function onTokenTrendRangeChange(range: TokenTrendRange): void {
  tokenTrendRange.value = range
  void loadTokenTrend()
}

async function loadRecent(): Promise<void> {
  const controller = startRequest('recent')
  loadingUsage.value = true
  recentError.value = false
  try {
    const data = await usageAPI.getDashboardRecent({ signal: controller.signal })
    if (isCurrent('recent', controller)) recentUsage.value = data.items
  } catch {
    if (isCurrent('recent', controller)) recentError.value = true
  } finally {
    if (isCurrent('recent', controller)) loadingUsage.value = false
  }
}

async function loadPlatformQuotas(): Promise<void> {
  const controller = startRequest('quotas')
  try {
    const data = await getMyPlatformQuotas({ signal: controller.signal })
    if (isCurrent('quotas', controller)) platformQuotas.value = data.platform_quotas ?? []
  } catch {
    if (isCurrent('quotas', controller)) platformQuotas.value = null
  }
}

function refreshAll(): void {
  void authStore.refreshUser().catch((error) => console.warn('Failed to refresh profile:', error))
  void loadStats()
  void loadCharts()
  void loadTokenTrend()
  void loadRecent()
  void loadPlatformQuotas()
}

watch(() => authStore.user?.id, () => {
  abortRequests()
  stats.value = null
  trendData.value = []
  modelStats.value = []
  tokenTrend.value = []
  recentUsage.value = []
  platformQuotas.value = null
  if (authStore.isAuthenticated) refreshAll()
})
onMounted(refreshAll)
onBeforeUnmount(abortRequests)
</script>
<style scoped>
.dash-page {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.dash-page-body {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.dash-boot {
  display: flex;
  min-height: 18rem;
  align-items: center;
  justify-content: center;
}

.dash-alert {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0.625rem 0.5rem 0.875rem;
  border-radius: 0.875rem;
  background: #fef2f2;
  font-size: 0.8125rem;
  color: #b02a20;
  box-shadow: inset 0 0 0 1px rgb(199 53 69 / 0.14);
}

.dash-alert-retry {
  display: inline-flex;
  margin-left: auto;
  padding: 0.375rem;
  border-radius: 0.625rem;
  color: #b02a20;
  transition: background-color 150ms ease;
}

.dash-alert-retry:hover {
  background: rgb(199 53 69 / 0.1);
}

.dash-lower {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1rem;
  align-items: stretch;
}

.dash-lower-main,
.dash-lower-side {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 1rem;
}

.dash-fill {
  flex: 1;
}

@media (min-width: 1024px) {
  .dash-page,
  .dash-page-body {
    gap: 1.25rem;
  }

  .dash-lower {
    grid-template-columns: minmax(0, 1.9fr) minmax(17rem, 1fr);
    gap: 1.25rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dash-alert-retry {
    transition: none;
  }
}
</style>
