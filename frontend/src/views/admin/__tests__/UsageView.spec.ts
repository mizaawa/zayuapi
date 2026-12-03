import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'

import UsageView from '../UsageView.vue'
import Pagination from '@/components/common/Pagination.vue'

const { list, exportList, getStats, getSnapshotV2, getById, getModelStats, listErrorLogs, routeQuery, aoaToSheet, sheetAddAoa, saveAs, xlsxWrite, showError, showSuccess } = vi.hoisted(() => {
  return {
    list: vi.fn(),
		exportList: vi.fn(),
    getStats: vi.fn(),
    getSnapshotV2: vi.fn(),
    getById: vi.fn(),
    getModelStats: vi.fn(),
    listErrorLogs: vi.fn(),
    routeQuery: {} as Record<string, string>,
		aoaToSheet: vi.fn(() => ({})),
		sheetAddAoa: vi.fn(),
		saveAs: vi.fn(),
		xlsxWrite: vi.fn(() => new Uint8Array([1, 2, 3])),
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }
})

const messages: Record<string, string> = {
  'admin.dashboard.timeRange': 'Time Range',
  'admin.dashboard.day': 'Day',
  'admin.dashboard.hour': 'Hour',
  'admin.usage.failedToLoadUser': 'Failed to load user',
  'usage.cacheHitRate': 'Cache hit rate',
  'usage.outputDeliverySpeed': 'TPS',
	'usage.requestedModel': 'Requested model',
	'usage.sentUpstreamModel': 'Sent upstream model',
	'usage.upstreamResponseModel': 'Upstream response model',
	'usage.upstreamModelMismatch': 'Upstream model mismatch',
	'common.yes': 'Yes',
	'common.no': 'No',
}

const formatLocalDate = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

vi.mock('@/api/admin', () => ({
  adminAPI: {
    usage: {
      list,
      getStats,
    },
    dashboard: {
      getSnapshotV2,
      getModelStats,
    },
    groups: { list: async () => ({ items: [] }) },
    users: {
      getById,
    },
  },
}))

vi.mock('@/api/admin/usage', () => ({
  adminUsageAPI: {
		list: exportList,
  },
}))

vi.mock('file-saver', () => ({ saveAs }))

vi.mock('xlsx', () => ({
	utils: {
		aoa_to_sheet: aoaToSheet,
		sheet_add_aoa: sheetAddAoa,
		book_new: vi.fn(() => ({})),
		book_append_sheet: vi.fn(),
	},
	write: xlsxWrite,
}))

vi.mock('@/api/admin/ops', () => ({
  listErrorLogs,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showWarning: vi.fn(),
    showSuccess,
    showInfo: vi.fn(),
  }),
}))

vi.mock('@/utils/format', () => ({
  formatReasoningEffort: (value: string | null | undefined) => value ?? '-',
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

vi.mock('vue-router', () => ({
  useRoute: () => ({
    query: routeQuery
  })
}))

const AppLayoutStub = { template: '<div><slot /></div>' }
const UsageFiltersStub = defineComponent({
  setup(_, { expose }) {
    const userKeyword = ref('')
    let userSearchRevision = 0
    const setUserKeyword = (email: string) => {
      userSearchRevision += 1
      userKeyword.value = email
    }
    expose({
      getUserSearchRevision: () => userSearchRevision,
      setUserKeyword,
      simulateUserInput: setUserKeyword,
    })
    return { userKeyword }
  },
  template: '<div><span data-test="user-filter-label">{{ userKeyword }}</span><slot name="after-reset" /></div>',
})
const UsageTableStub = {
  emits: ['userClick'],
  template: '<div data-test="usage-table"><button class="user-click" @click="$emit(\'userClick\', 2)">user</button></div>',
}
const UserTokenRankingStub = {
  emits: ['select-user'],
  template: '<div data-test="ranking"><button class="pick-user" @click="$emit(\'select-user\', 5, \'rank@test.com\')">pick</button></div>',
}
const ModelDistributionChartStub = {
  props: ['metric'],
  emits: ['update:metric'],
  template: `
    <div data-test="model-chart">
      <span class="metric">{{ metric }}</span>
      <button class="switch-metric" @click="$emit('update:metric', 'actual_cost')">switch</button>
    </div>
  `,
}
const GroupDistributionChartStub = {
  props: ['metric'],
  emits: ['update:metric'],
  template: `
    <div data-test="group-chart">
      <span class="metric">{{ metric }}</span>
      <button class="switch-metric" @click="$emit('update:metric', 'actual_cost')">switch</button>
    </div>
  `,
}

const mountRouteFilteredUsageView = ({ realFilters = false } = {}) => mount(UsageView, {
  global: { stubs: {
    AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: realFilters ? false : UsageFiltersStub,
    UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
    UserBalanceHistoryModal: true, Pagination: true, Select: true,
    DateRangePicker: true, Icon: true, TokenUsageTrend: true,
    ModelDistributionChart: true, GroupDistributionChart: true,
    EndpointDistributionChart: true, UserTokenRanking: true,
  } },
})

describe('admin UsageView route filters', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockReset().mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
    getById.mockReset()
  })

  afterEach(() => {
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    vi.useRealTimers()
  })

  it('shows the routed user while applying user_id to usage requests', async () => {
    routeQuery.user_id = '42'
    getById.mockResolvedValue({ id: 42, email: 'route-user@test.com' })

    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    expect(getById).toHaveBeenCalledWith(42, true)
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 42 }), expect.anything())
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('route-user@test.com')
  })

  it('cancels aggregates and never launches the delayed initial chart after navigation', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const stats = getStats.mock.calls[0][1].signal
    const models = getModelStats.mock.calls[0][1].signal
    wrapper.unmount()
    vi.advanceTimersByTime(120)
    expect(stats.aborted).toBe(true)
    expect(models.aborted).toBe(true)
    expect(getSnapshotV2).not.toHaveBeenCalled()
  })

  it('marks usage charts so they follow monitor log visibility', async () => {
    const wrapper = mountRouteFilteredUsageView()
    vi.advanceTimersByTime(120)
    await flushPromises()

    expect(getModelStats).toHaveBeenCalledWith(expect.objectContaining({ usage_view: true }), { signal: expect.any(AbortSignal) })
    expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({ usage_view: true }), { signal: expect.any(AbortSignal) })
    wrapper.unmount()
  })

  it('does not apply a stale routed user label after user_id changes', async () => {
    routeQuery.user_id = '42'
    let resolveLookup!: (user: { id: number; email: string }) => void
    getById.mockReturnValue(new Promise((resolve) => { resolveLookup = resolve }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.vm as any).filters.user_id = 84
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).setUserKeyword('current-user@test.com')

    resolveLookup({ id: 42, email: 'stale-user@test.com' })
    await flushPromises()

    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('current-user@test.com')
  })

  it('does not overwrite newer user input when the routed user lookup succeeds', async () => {
    routeQuery.user_id = '42'
    let resolveLookup!: (user: { id: number; email: string }) => void
    getById.mockReturnValue(new Promise((resolve) => { resolveLookup = resolve }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).simulateUserInput('new-search@test.com')

    resolveLookup({ id: 42, email: 'route-user@test.com' })
    await flushPromises()

    expect((wrapper.vm as any).filters.user_id).toBe(42)
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('new-search@test.com')
  })

  it('does not overwrite newer user input when the routed user lookup fails', async () => {
    routeQuery.user_id = '42'
    let rejectLookup!: (error: Error) => void
    getById.mockReturnValue(new Promise((_, reject) => { rejectLookup = reject }))

    const wrapper = mountRouteFilteredUsageView()
    await wrapper.vm.$nextTick()
    ;(wrapper.findComponent(UsageFiltersStub).vm as any).simulateUserInput('new-search@test.com')

    rejectLookup(new Error('lookup failed'))
    await flushPromises()

    expect((wrapper.vm as any).filters.user_id).toBe(42)
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('new-search@test.com')
  })

  it('shows the routed user ID when its label lookup fails', async () => {
    routeQuery.user_id = '42'
    getById.mockRejectedValue(new Error('lookup failed'))

    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 42 }), expect.anything())
    expect(wrapper.find('[data-test="user-filter-label"]').text()).toBe('42')
  })
})

describe('admin UsageView distribution metric toggles', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getById.mockReset()
    getModelStats.mockReset()

    list.mockResolvedValue({
      items: [],
      total: 0,
      pages: 0,
    })
    getStats.mockResolvedValue({
      total_requests: 0,
      total_input_tokens: 0,
      total_output_tokens: 0,
      total_cache_tokens: 0,
      total_tokens: 0,
      total_cost: 0,
      total_actual_cost: 0,
      average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({
      trend: [],
      models: [],
      groups: [],
    })
    getModelStats.mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('keeps previous model stats visible during refresh until new data arrives', async () => {
    // 首次加载返回 A
    getModelStats.mockResolvedValueOnce({ models: [{ model: 'A', total_tokens: 10 }] })

    const wrapper = mount(UsageView, {
      global: { stubs: {
        AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
        UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
        UserBalanceHistoryModal: true, AuditLogModal: true, Pagination: true, Select: true,
        DateRangePicker: true, Icon: true, TokenUsageTrend: true,
        ModelDistributionChart: ModelDistributionChartStub, GroupDistributionChart: GroupDistributionChartStub,
        EndpointDistributionChart: true, UserTokenRanking: true,
      } },
    })
    vi.advanceTimersByTime(120)
    await flushPromises()
    expect((wrapper.vm as any).requestedModelStats).toEqual([{ model: 'A', total_tokens: 10 }])

    // 刷新:让第二次 getModelStats 处于 pending,断言旧数据 A 仍在(不被清空成 [])
    let resolveSecond: (v: any) => void = () => {}
    getModelStats.mockReturnValueOnce(new Promise((res) => { resolveSecond = res }))
    ;(wrapper.vm as any).refreshData()
    await flushPromises()
    expect((wrapper.vm as any).requestedModelStats).toEqual([{ model: 'A', total_tokens: 10 }])

    // 新数据到达后替换为 B
    resolveSecond({ models: [{ model: 'B', total_tokens: 20 }] })
    await flushPromises()
    expect((wrapper.vm as any).requestedModelStats).toEqual([{ model: 'B', total_tokens: 20 }])
  })

  it('keeps model and group metric toggles independent without refetching chart data', async () => {
    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: true,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: ModelDistributionChartStub,
          GroupDistributionChart: GroupDistributionChartStub,
          UserTokenRanking: true,
        },
      },
    })

    vi.advanceTimersByTime(120)
    await flushPromises()

    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
    const now = new Date()
    const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000)
    expect(getSnapshotV2).toHaveBeenCalledWith(expect.objectContaining({
      start_date: formatLocalDate(yesterday),
      end_date: formatLocalDate(now),
      granularity: 'hour'
    }), { signal: expect.any(AbortSignal) })

    const modelChart = wrapper.find('[data-test="model-chart"]')
    const groupChart = wrapper.find('[data-test="group-chart"]')

    expect(modelChart.find('.metric').text()).toBe('tokens')
    expect(groupChart.find('.metric').text()).toBe('tokens')

    await modelChart.find('.switch-metric').trigger('click')
    await flushPromises()

    expect(modelChart.find('.metric').text()).toBe('actual_cost')
    expect(groupChart.find('.metric').text()).toBe('tokens')
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)

    await groupChart.find('.switch-metric').trigger('click')
    await flushPromises()

    expect(modelChart.find('.metric').text()).toBe('actual_cost')
    expect(groupChart.find('.metric').text()).toBe('actual_cost')
    expect(getSnapshotV2).toHaveBeenCalledTimes(1)
  })
})

describe('admin UsageView handleUserClick', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getById.mockReset()

    list.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({ trend: [], models: [], groups: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('opens user via include_deleted when clicking a usage row user', async () => {
    getById.mockResolvedValue({ id: 2, email: 'd@test.com', deleted_at: '2026-05-28T00:00:00Z' })

    const wrapper = mount(UsageView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          UsageStatsCards: true,
          UsageFilters: UsageFiltersStub,
          UsageTable: UsageTableStub,
          UsageExportProgress: true,
          UsageCleanupDialog: true,
          UserBalanceHistoryModal: true,
          AuditLogModal: true,
          Pagination: true,
          Select: true,
          DateRangePicker: true,
          Icon: true,
          TokenUsageTrend: true,
          ModelDistributionChart: true,
          GroupDistributionChart: true,
          EndpointDistributionChart: true,
          UserTokenRanking: true,
        },
      },
    })

    vi.advanceTimersByTime(120)
    await flushPromises()

    await wrapper.find('[data-test="usage-table"] .user-click').trigger('click')
    await flushPromises()

    expect(getById).toHaveBeenCalledWith(2, true)
  })
})

describe('admin UsageView errors tab filter forwarding', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getModelStats.mockReset()
    listErrorLogs.mockReset()

    list.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockResolvedValue({ models: [] })
    listErrorLogs.mockResolvedValue({ items: [], total: 0, pages: 0 })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('forwards model/account_id/group_id to listErrorLogs on the errors tab', async () => {
    const wrapper = mount(UsageView, {
      global: { stubs: {
        AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
        UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
        UserBalanceHistoryModal: true, AuditLogModal: true, Pagination: true, Select: true,
        DateRangePicker: true, Icon: true, TokenUsageTrend: true,
        ModelDistributionChart: true, GroupDistributionChart: true, EndpointDistributionChart: true,
        UserTokenRanking: true, OpsErrorLogTable: true, OpsErrorDetailModal: true,
      } },
    })
    vi.advanceTimersByTime(120)
    await flushPromises()

    // 模拟用户在过滤器里选择了模型/账户/分组
    const vm = wrapper.vm as any
    vm.filters.model = 'gpt-5.3-codex'
    vm.filters.account_id = 7
    vm.filters.group_id = 3
    await flushPromises()

    // 切换到「错误请求」标签（第二个 tab 按钮）触发 loadAdminErrors
    const tabs = wrapper.findAll('[data-testid="usage-detail-tab"]')
    await tabs[1].trigger('click')
    await flushPromises()

    expect(listErrorLogs).toHaveBeenCalledWith(expect.objectContaining({
      view: 'all',
      model: 'gpt-5.3-codex',
      account_id: 7,
      group_id: 3,
    }))
  })
})

describe('admin UsageView ranking tab', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    list.mockReset()
    getStats.mockReset()
    getSnapshotV2.mockReset()
    getModelStats.mockReset()

    list.mockResolvedValue({ items: [], total: 0, pages: 0 })
    getStats.mockResolvedValue({
      total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
      total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
    })
    getSnapshotV2.mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockResolvedValue({ models: [] })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('mounts ranking lazily and drill-down sets user filter then jumps back to usage tab', async () => {
    const wrapper = mount(UsageView, {
      global: { stubs: {
        AppLayout: AppLayoutStub, UsageStatsCards: true, UsageFilters: UsageFiltersStub,
        UsageTable: true, UsageExportProgress: true, UsageCleanupDialog: true,
        UserBalanceHistoryModal: true, Pagination: true, Select: true,
        DateRangePicker: true, Icon: true, TokenUsageTrend: true,
        ModelDistributionChart: true, GroupDistributionChart: true, EndpointDistributionChart: true,
        UserTokenRanking: UserTokenRankingStub, OpsErrorLogTable: true, OpsErrorDetailModal: true,
      } },
    })
    vi.advanceTimersByTime(120)
    await flushPromises()

    // 懒挂载:切到排行 tab 前不渲染
    expect(wrapper.find('[data-test="ranking"]').exists()).toBe(false)

    const tabs = wrapper.findAll('[data-testid="usage-detail-tab"]')
    expect(tabs).toHaveLength(3)
    await tabs[2].trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-test="ranking"]').exists()).toBe(true)

    // 下钻:设置 user_id、切回用量明细 tab 并按新筛选重新拉取列表
    list.mockClear()
    await wrapper.find('[data-test="ranking"] .pick-user').trigger('click')
    await flushPromises()

    expect((wrapper.vm as any).activeTab).toBe('usage')
    expect((wrapper.vm as any).filters.user_id).toBe(5)
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ user_id: 5 }), expect.anything())
  })
})

describe('admin UsageView columns and export', () => {
	beforeEach(() => {
		localStorage.clear()
		vi.useFakeTimers()
		list.mockReset().mockResolvedValue({ items: [], total: 0, pages: 0 })
		exportList.mockReset().mockResolvedValue({
			items: [{
				id: 1,
				created_at: '2026-08-04T00:00:00Z',
				model: 'gpt-5.6-sol',
				upstream_model: 'gpt-5.5',
				upstream_response_model: 'gpt-5.4',
				upstream_model_mismatch: true,
				request_type: 'sync',
				input_tokens: 1,
				output_tokens: 1,
				cache_read_tokens: 0,
				cache_creation_tokens: 0,
				duration_ms: 10,
			}],
			total: 1,
			pages: 1,
		})
		getStats.mockReset().mockResolvedValue({
			total_requests: 0, total_input_tokens: 0, total_output_tokens: 0,
			total_cache_tokens: 0, total_tokens: 0, total_cost: 0, total_actual_cost: 0, average_duration_ms: 0,
		})
		getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
		getModelStats.mockReset().mockResolvedValue({ models: [] })
		aoaToSheet.mockClear()
		sheetAddAoa.mockClear()
		saveAs.mockClear()
		xlsxWrite.mockClear()
    showError.mockClear()
    showSuccess.mockClear()
	})

	afterEach(() => {
		vi.useRealTimers()
	})

	it('exports requested, sent, response, and mismatch as separate admin columns', async () => {
		const wrapper = mountRouteFilteredUsageView()
		vi.advanceTimersByTime(120)
		await flushPromises()

		await (wrapper.vm as any).exportToExcel()
		await flushPromises()

		const headers = aoaToSheet.mock.calls[0][0][0]
		expect(headers.slice(4, 8)).toEqual([
			'Requested model',
			'Sent upstream model',
			'Upstream response model',
			'Upstream model mismatch',
		])
		const row = sheetAddAoa.mock.calls[0][1][0]
		expect(row.slice(4, 8)).toEqual(['gpt-5.6-sol', 'gpt-5.5', 'gpt-5.4', 'Yes'])
		expect(saveAs).toHaveBeenCalledTimes(1)
	})

  it('exports all pages while counting once and keeping the original filters', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const vm = wrapper.vm as any
    const originalStartDate = vm.filters.start_date
    const originalEndDate = vm.filters.end_date
    vm.filters.model = 'gpt-5.4'
    const log = { model: 'gpt-5.4', input_tokens: 1, output_tokens: 1 }
    exportList.mockReset()
    exportList.mockImplementationOnce(() => {
      vm.filters.model = 'changed-model'
      vm.filters.start_date = '2026-01-01'
      return Promise.resolve({ items: Array.from({ length: 1000 }, () => log), total: 1001 })
    })
    exportList.mockResolvedValueOnce({ items: [log], total: 1001 })

    await vm.exportToExcel()

    expect(exportList).toHaveBeenCalledTimes(2)
    for (let page = 1; page <= 2; page++) {
      expect(exportList).toHaveBeenNthCalledWith(page, expect.objectContaining({
        page, page_size: 1000, exact_total: page === 1, model: 'gpt-5.4', start_date: originalStartDate,
      }), expect.objectContaining({ signal: expect.any(AbortSignal), timeout: 120000 }))
    }
    expect(sheetAddAoa.mock.calls.map(call => call[1].length)).toEqual([1000, 1])
    expect(saveAs).toHaveBeenCalledWith(expect.any(Blob), `usage_${originalStartDate}_to_${originalEndDate}.xlsx`)
    expect(vm.exportProgress.current).toBe(1001)
    wrapper.unmount()
  })

  it('cancels an in-flight export without downloading or showing an error', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const vm = wrapper.vm as any
    exportList.mockImplementationOnce((_params, { signal }) => new Promise((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')), { once: true })
    }))
    const pending = vm.exportToExcel()
    await flushPromises()
    vm.cancelExport()
    await pending

    expect(saveAs).not.toHaveBeenCalled()
    expect(showError).not.toHaveBeenCalled()
    expect(vm.exporting).toBe(false)
    expect(vm.exportProgress.show).toBe(false)
    wrapper.unmount()
  })

  it('does not download a partial export when a later page fails and shows the reason', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    exportList.mockReset()
    exportList.mockResolvedValueOnce({ items: Array.from({ length: 1000 }, () => ({ model: 'gpt-5.4' })), total: 1001 })
    exportList.mockRejectedValueOnce({ status: 503, message: 'Database unavailable' })
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})

    await (wrapper.vm as any).exportToExcel()

    expect(saveAs).not.toHaveBeenCalled()
    expect(showSuccess).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('usage.exportFailed: Database unavailable')
    errorSpy.mockRestore()
    wrapper.unmount()
  })

  it('places the default-on upstream cost before API key and restores only the admin display preference', async () => {
    localStorage.setItem('user-usage-hidden-columns', '["model"]')
    let wrapper = mountRouteFilteredUsageView({ realFilters: true })
    await flushPromises()
    const columnsButton = () => wrapper.get('button[title="admin.users.columnSettings"]')
    const options = () => wrapper.findAll('.admin-column-option')
    const table = () => wrapper.getComponent({ name: 'UsageTable' })
    for (const label of ['common.refresh', 'common.reset']) {
      const neighbor = wrapper.findAll('.usage-filters-buttons button').find(b => b.text() === label)!
      expect(columnsButton().classes()).toEqual(neighbor.classes())
    }
    await columnsButton().trigger('click')
    expect(options().slice(0, 2).map(b => b.text())).toEqual(['admin.usage.channelOriginalPrice', 'usage.apiKeyFilter'])
    expect(options()[0].attributes('aria-pressed')).toBe('true')
    expect(table().props('showAccountBilling')).toBe(true)
    const listCalls = list.mock.calls.length
    await options()[0].trigger('click')
    expect(options()[0].attributes('aria-pressed')).toBe('false')
    expect(table().props('showAccountBilling')).toBe(false)
    expect(list).toHaveBeenCalledTimes(listCalls)
    expect(JSON.parse(localStorage.getItem('usage-hidden-columns')!)).toContain('channel_original_price')
    expect(localStorage.getItem('user-usage-hidden-columns')).toBe('["model"]')
    wrapper.unmount()

    wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    expect(table().props('showAccountBilling')).toBe(false)
    await columnsButton().trigger('click')
    expect(options()[0].attributes('aria-pressed')).toBe('false')
    await options()[0].trigger('click')
    expect(table().props('showAccountBilling')).toBe(true)
    expect(JSON.parse(localStorage.getItem('usage-hidden-columns')!)).not.toContain('channel_original_price')
    wrapper.unmount()
  })

  it('shows the cache hit rate between tokens and cost and allows toggling it', async () => {
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    const columnKeys = () => (wrapper.vm as any).visibleColumns.map((column: { key: string }) => column.key)
    const tokensIndex = columnKeys().indexOf('tokens')
    expect(columnKeys().slice(tokensIndex, tokensIndex + 3)).toEqual(['tokens', 'cache_hit_rate', 'cost'])

    await wrapper.get('button[title="admin.users.columnSettings"]').trigger('click')
    const cacheHitRateToggle = wrapper.findAll('button').find(button => button.text() === 'Cache hit rate')!
    expect(cacheHitRateToggle.exists()).toBe(true)

    await cacheHitRateToggle.trigger('click')
    expect(columnKeys()).not.toContain('cache_hit_rate')
    expect(JSON.parse(localStorage.getItem('usage-hidden-columns')!)).toContain('cache_hit_rate')

    await cacheHitRateToggle.trigger('click')
    expect(columnKeys()).toContain('cache_hit_rate')
    wrapper.unmount()
  })

  it.each([
    { input: 25, cached: 75, expected: '75.0%' },
    { input: 99, cached: 1, expected: '1.0%' },
    { input: 100, cached: 0, expected: '-' },
  ])('exports cache hit rate as $expected for $cached cached tokens', async ({ input, cached, expected }) => {
    exportList.mockResolvedValue({
      items: [{ input_tokens: input, cache_read_tokens: cached, cache_creation_tokens: 0 }],
      total: 1,
      pages: 1,
    })
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    await (wrapper.vm as any).exportToExcel()

    const headers = aoaToSheet.mock.calls[0][0][0]
    const hitRateIndex = headers.indexOf('Cache hit rate')
    expect(hitRateIndex).toBeGreaterThan(-1)
    expect(headers[hitRateIndex - 1]).toBe('admin.usage.cacheCreationTokens')
    expect(headers[hitRateIndex + 1]).toBe('admin.usage.inputCost')
    expect(sheetAddAoa.mock.calls[0][1][0][hitRateIndex]).toBe(expected)
    wrapper.unmount()
  })

  it.each([
    { output_tokens: 101, duration_ms: 345, expected: 292.8 },
    { output_tokens: 0, duration_ms: 345, expected: '' },
    { output_tokens: 101, duration_ms: null, expected: '' },
    { output_tokens: 101, duration_ms: 0, expected: '' },
    { output_tokens: 101, duration_ms: 345, billing_mode: 'image', expected: '' },
  ])('exports output delivery speed as $expected for $output_tokens tokens in $duration_ms ms', async ({ expected, ...usage }) => {
    exportList.mockResolvedValue({ items: [usage], total: 1, pages: 1 })
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()

    await (wrapper.vm as any).exportToExcel()

    const headers = aoaToSheet.mock.calls[0][0][0]
    const speedIndex = headers.indexOf('TPS (tok/s)')
    expect(speedIndex).toBeGreaterThan(-1)
    expect(headers[speedIndex - 1]).toBe('usage.duration')
    expect(sheetAddAoa.mock.calls[0][1][0][speedIndex]).toBe(expected)
    wrapper.unmount()
  })
})

describe('admin UsageView pagination totals', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    Object.keys(routeQuery).forEach((key) => delete routeQuery[key])
    getSnapshotV2.mockReset().mockResolvedValue({ trend: [], models: [], groups: [] })
    getModelStats.mockReset().mockResolvedValue({ models: [] })
    getStats.mockReset()
    list.mockReset().mockResolvedValue({ items: [{}], total: 21, pages: 2, total_is_exact: false })
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('fills the page picker from the matching stats count when the list skipped its count', async () => {
    let resolveStats!: (stats: { total_requests: number }) => void
    getStats.mockReturnValueOnce(new Promise((resolve) => { resolveStats = resolve }))
    const wrapper = mountRouteFilteredUsageView()
    await flushPromises()
    const pager = () => wrapper.findComponent(Pagination)
    expect(pager().props()).toMatchObject({ variant: 'picker', total: 21, totalIsExact: false })

    resolveStats({ total_requests: 2573 })
    await flushPromises()
    expect(pager().props()).toMatchObject({ total: 2573, totalIsExact: true })

    // Stats for other filters never size the pager; the list's lower bound does until they arrive.
    getStats.mockReturnValueOnce(new Promise(() => {}))
    ;(wrapper.vm as any).filters.model = 'gpt-5.4'
    ;(wrapper.vm as any).applyFilters()
    await flushPromises()
    expect(pager().props()).toMatchObject({ total: 21, totalIsExact: false })
    wrapper.unmount()
  })
})
