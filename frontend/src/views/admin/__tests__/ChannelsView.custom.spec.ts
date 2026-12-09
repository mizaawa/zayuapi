import { defineComponent, nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { Channel, ChannelPricingConfig } from '@/api/admin/channels'
import zhChannelMessages from '@/i18n/locales/zh/admin/channels'
import type { AdminGroup } from '@/types'

const {
  listChannels, getChannel, exportPricingConfig, importPricingConfig,
  getAllGroups,
  getWebSearchConfig,
  syncPricingModels,
  updateChannel,
} = vi.hoisted(() => ({
  listChannels: vi.fn(),
  getChannel: vi.fn(),
  exportPricingConfig: vi.fn(),
  importPricingConfig: vi.fn(),
  getAllGroups: vi.fn(),
  getWebSearchConfig: vi.fn(),
  syncPricingModels: vi.fn(),
  updateChannel: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    channels: {
      list: listChannels,
      getById: getChannel,
      exportPricingConfig, importPricingConfig,
      create: vi.fn(),
      update: updateChannel,
      remove: vi.fn(),
      syncPricingModels,
    },
    groups: { getAll: getAllGroups },
    settings: { getWebSearchEmulationConfig: getWebSearchConfig },
    accounts: { list: vi.fn(), getById: vi.fn() },
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn(), showWarning: vi.fn() }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => ({
        'admin.channels.createChannel': 'Create Channel',
        'admin.channels.transfer.heading': zhChannelMessages.channels.transfer.heading,
        'admin.groups.platforms.anthropic': 'Anthropic',
        'admin.groups.platforms.openai': 'OpenAI',
        'admin.groups.platforms.gemini': 'Gemini',
        'admin.groups.platforms.antigravity': 'Antigravity',
        'admin.groups.platforms.grok': 'Grok',
        'admin.groups.platforms.custom': 'Custom',
      }[key] ?? key),
    }),
  }
})

import ChannelsView from '@/views/admin/ChannelsView.vue'
import PricingEntryCard from '@/components/admin/channel/PricingEntryCard.vue'
import PricingConfigTransfer from '@/components/admin/channel/PricingConfigTransfer.vue'

const groups = [
  { id: 12, name: 'Custom group', platform: 'composite', rate_multiplier: 1, account_count: 2 },
  { id: 13, name: 'OpenAI group', platform: 'openai', rate_multiplier: 1, account_count: 3 },
] as AdminGroup[]

const customChannel: Channel = {
  id: 77,
  name: 'Custom pricing',
  description: 'Custom upstream pricing',
  status: 'active',
  billing_model_source: 'channel_mapped',
  restrict_models: true,
  features_config: {},
  group_ids: [12],
  model_pricing: [{
    platform: 'custom',
    models: ['videos-mini-480p'],
    billing_mode: 'video',
    input_price: null,
    output_price: null,
    cache_write_price: null,
    cache_read_price: null,
    image_input_price: null,
    image_output_price: null,
    per_request_price: 0.25,
    intervals: [],
  }],
  model_mapping: { custom: { 'public-video': 'videos-mini-480p' } },
  apply_pricing_to_account_stats: false,
  account_stats_pricing_rules: [],
  created_at: '2026-09-17T00:00:00Z',
  updated_at: '2026-09-17T00:00:00Z',
}

const AppLayoutStub = defineComponent({ template: '<main><slot /></main>' })
const TablePageLayoutStub = defineComponent({
  template: '<section><slot name="filters" /><slot name="table" /><slot name="pagination" /></section>',
})
const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] } },
  template: '<div><div v-for="row in data" :key="row.id"><slot name="cell-actions" :row="row" /></div><slot v-if="data.length === 0" name="empty" /></div>',
})
const BaseDialogStub = defineComponent({
  props: { show: { type: Boolean, default: false } },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
})
const SelectStub = defineComponent({
  props: {
    modelValue: { type: [String, Number], default: '' },
    options: { type: Array, default: () => [] },
  },
  template: '<select><option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option></select>',
})
const ToggleStub = defineComponent({
  props: { modelValue: { type: Boolean, default: false } },
  emits: ['update:modelValue'],
  template: '<input type="checkbox" :checked="modelValue" @change="$emit(\'update:modelValue\', $event.target.checked)" />',
})
const PricingEntryCardStub = defineComponent({
  props: {
    entry: { type: Object, required: true },
    platform: { type: String, default: '' },
  },
  template: '<div data-testid="pricing-entry" :data-platform="platform">{{ entry.models.join(",") }}</div>',
})

function mountView(stubPricingEntries = true) {
  return mount(ChannelsView, {
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: true,
        BaseDialog: BaseDialogStub,
        ConfirmDialog: true,
        EmptyState: true,
        Select: SelectStub,
        Icon: true,
        PlatformIcon: true,
        Toggle: ToggleStub,
        PricingEntryCard: stubPricingEntries ? PricingEntryCardStub : false,
      },
    },
  })
}

async function openCreateDialog() {
  const wrapper = mountView()
  await flushPromises()
  const button = wrapper.findAll('button').find(item => item.text().includes('Create Channel'))
  if (!button) throw new Error('Create Channel button not found')
  await button.trigger('click')
  await flushPromises()
  return wrapper
}

async function enableCustomPlatform(wrapper: ReturnType<typeof mountView>) {
  const label = wrapper.findAll('label').find(item => item.text().includes('Custom'))
  if (!label) throw new Error('Custom platform option not found')
  await label.get('input[type="checkbox"]').setValue(true)
  await nextTick()

  const tab = wrapper.findAll('button.channel-tab').find(item => item.text().includes('Custom'))
  if (!tab) throw new Error('Custom platform tab not found')
  await tab.trigger('click')
  await nextTick()
}

async function enableOpenAIPlatform(wrapper: ReturnType<typeof mountView>) {
  const label = wrapper.findAll('label').find(item => item.text().includes('OpenAI'))
  if (!label) throw new Error('OpenAI platform option not found')
  await label.get('input[type="checkbox"]').setValue(true)
  await nextTick()

  const tab = wrapper.findAll('button.channel-tab').find(item => item.text().includes('OpenAI'))
  if (!tab) throw new Error('OpenAI platform tab not found')
  await tab.trigger('click')
  await nextTick()
}

function mockSavedChannel(channel: Channel) {
  listChannels.mockResolvedValue({ items: [channel], total: 1 })
  getChannel.mockResolvedValue(channel)
}

function button(wrapper: Pick<ReturnType<typeof mountView>, 'findAll'>, label: string) {
  const found = wrapper.findAll('button').find(b => b.text() === label)
  if (!found) throw new Error('Button not found: ' + label)
  return found
}

async function openSavedEditor() {
  mockSavedChannel(customChannel)
  const wrapper = mountView()
  await flushPromises()
  await button(wrapper, 'common.edit').trigger('click')
  await flushPromises()
  return wrapper
}

describe('ChannelsView pricing', () => {
  beforeEach(() => {
    listChannels.mockReset().mockResolvedValue({ items: [], total: 0 })
    getChannel.mockReset()
    exportPricingConfig.mockReset()
    importPricingConfig.mockReset()
    getAllGroups.mockReset().mockResolvedValue(groups)
    getWebSearchConfig.mockReset().mockResolvedValue({ enabled: false, providers: [] })
    syncPricingModels.mockReset().mockResolvedValue({ models: [] })
    updateChannel.mockReset().mockResolvedValue(customChannel)
  })

  it('enables model restriction by default for new channels and keeps a saved channel setting', async () => {
    const restrictInput = (wrapper: ReturnType<typeof mountView>) =>
      wrapper.findAll('label').find(label => label.text() === 'admin.channels.form.restrictModels')!.get('input').element as HTMLInputElement

    const created = await openCreateDialog()
    expect(restrictInput(created).checked).toBe(true)
    created.unmount()

    mockSavedChannel({ ...customChannel, restrict_models: false })
    const edited = mountView()
    await flushPromises()
    await button(edited, 'common.edit').trigger('click')
    await flushPromises()
    expect(restrictInput(edited).checked).toBe(false)
    edited.unmount()
  })

  it('shows why a new channel cannot transfer pricing before saving', async () => {
    const wrapper = await openCreateDialog()
    expect(wrapper.text()).toContain('admin.channels.transfer.saveFirst')
    for (const label of ['common.import', 'common.export']) {
      const transfer = button(wrapper, label)
      expect(transfer.attributes('disabled')).toBeDefined()
      await transfer.trigger('click')
    }
    expect(wrapper.findComponent(PricingConfigTransfer).exists()).toBe(false)
    expect(getChannel).not.toHaveBeenCalled()
    expect(exportPricingConfig).not.toHaveBeenCalled()
    expect(importPricingConfig).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('exports by saved channel ID even when every platform has been unchecked in the draft', async () => {
    const wrapper = await openSavedEditor()
    await wrapper.findAll('label').find(label => label.text() === 'Custom')!.get('input').setValue(false)
    await wrapper.get('input[required]').setValue('Unsaved name')
    const saved: ChannelPricingConfig = {
      version: 1, billing_model_source: 'channel_mapped', restrict_models: true, apply_pricing_to_account_stats: false,
      features_config: {}, group_ids: [12], model_mapping: { openai: { alias: 'gpt' } },
      model_pricing: customChannel.model_pricing, account_stats_pricing_rules: [],
    }
    exportPricingConfig.mockResolvedValueOnce(saved)
    const transfer = button(wrapper, 'common.export')
    const row = transfer.element.parentElement?.parentElement
    expect(row?.querySelector('p')?.textContent).toBe('批量管理账号渠道定价')
    expect(row?.previousElementSibling?.textContent).toContain('admin.channels.form.applyPricingToAccountStats')
    expect(transfer.element.previousElementSibling).toBe(button(wrapper, 'common.import').element)
    await transfer.trigger('click')
    const modal = wrapper.getComponent(PricingConfigTransfer)
    expect(modal.props()).toEqual({ mode: 'export', channelId: 77, channelName: customChannel.name })
    await flushPromises()
    expect(exportPricingConfig).toHaveBeenCalledExactlyOnceWith(77)
    expect(modal.findAll('dd').map(dd => dd.text())).toEqual(['custom, openai', '1', '0'])
    await button(wrapper, 'common.close').trigger('click')
    expect((wrapper.get('input[required]').element as HTMLInputElement).value).toBe('Unsaved name')
    expect(updateChannel).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('never submits the stale draft after import, including while reload is pending or has failed', async () => {
    const wrapper = await openSavedEditor()
    await wrapper.get('input[required]').setValue('Draft name to keep')
    await wrapper.get('textarea').setValue('Draft description to keep')
    await button(wrapper, 'common.import').trigger('click')
    await wrapper.get('#channel-form').trigger('submit') // e.g. implicit submit while the modal is open
    expect(updateChannel).not.toHaveBeenCalled()

    let failReload!: (reason: Error) => void
    getChannel.mockReturnValueOnce(new Promise((_, reject) => { failReload = reject }))
    importPricingConfig.mockResolvedValue({ added: 1, modified: 0, removed: 2 })
    const modal = wrapper.getComponent(PricingConfigTransfer)
    const input = modal.get('input[type=file]')
    const raw = '\n{"version": 1}\n'
    Object.defineProperty(input.element, 'files', { value: [new File([raw], 'config.json')] })
    await input.trigger('change')
    await button(modal, 'common.import').trigger('click')
    await vi.waitFor(() => expect(wrapper.findAll('dd')).toHaveLength(3))
    expect(importPricingConfig).toHaveBeenCalledExactlyOnceWith(77, raw)
    await button(wrapper, 'common.close').trigger('click')
    await wrapper.get('#channel-form').trigger('submit')
    expect(updateChannel).not.toHaveBeenCalled()

    failReload(new Error('detail request failed'))
    await flushPromises()
    expect(wrapper.text()).toContain('admin.channels.transfer.reloadFailed')
    expect(wrapper.get('button[form=channel-form]').attributes('disabled')).toBeDefined()
    await wrapper.get('#channel-form').trigger('submit')
    expect(updateChannel).not.toHaveBeenCalled()

    const importedPricing = { ...customChannel.model_pricing[0], models: ['imported-clip'], per_request_price: 3 }
    getChannel.mockResolvedValueOnce({ ...customChannel, status: 'disabled', model_pricing: [importedPricing],
      apply_pricing_to_account_stats: true, model_mapping: { custom: { clip: 'imported-clip' } },
      account_stats_pricing_rules: [{ name: 'Imported rule', group_ids: [12], account_ids: [], pricing: [importedPricing] }],
      features_config: { pricing_currency: { custom: { official_cny: true, discounted_cny: false } } },
    })
    await button(wrapper, 'admin.channels.transfer.retryReload').trigger('click')
    await flushPromises()
    expect(getChannel.mock.calls).toEqual([[77], [77], [77]])
    expect(importPricingConfig).toHaveBeenCalledOnce() // retry is a GET, not another PUT
    expect((wrapper.get('input[required]').element as HTMLInputElement).value).toBe('Draft name to keep')
    expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe('Draft description to keep')
    expect(wrapper.findAll('[data-testid=pricing-entry]').map(x => x.text())).toEqual(['imported-clip', 'imported-clip'])
    expect(updateChannel).not.toHaveBeenCalled()
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    // Saving the preserved basic edits must not re-serialize the imported snapshot.
    expect(updateChannel).toHaveBeenCalledExactlyOnceWith(77, {
      name: 'Draft name to keep', description: 'Draft description to keep', status: 'disabled',
    })
    wrapper.unmount()
  })

  it('bases subsequent pricing edits on the imported configuration and keeps a dirty status', async () => {
    const wrapper = await openSavedEditor()
    wrapper.get('#channel-form').getComponent(SelectStub).vm.$emit('update:modelValue', 'disabled')
    await button(wrapper, 'common.import').trigger('click')
    const pricing = { ...customChannel.model_pricing[0], models: ['new-model'] }
    getChannel.mockResolvedValueOnce({ ...customChannel, restrict_models: false, model_pricing: [pricing] })
    const modal = wrapper.getComponent(PricingConfigTransfer)
    modal.vm.$emit('imported', 77)
    modal.vm.$emit('close')
    await flushPromises()
    const restrict = wrapper.findAll('label').find(label => label.text() === 'admin.channels.form.restrictModels')!
    await restrict.get('input').setValue(true)
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    expect(updateChannel).toHaveBeenCalledExactlyOnceWith(77, expect.objectContaining({
      status: 'disabled', restrict_models: true, model_pricing: [expect.objectContaining(pricing)],
    }))
    wrapper.unmount()
  })

  it('ignores a late import reload after closing and reopening even the same channel', async () => {
    const wrapper = await openSavedEditor()
    await button(wrapper, 'common.import').trigger('click')
    let finishReload!: (channel: Channel) => void
    getChannel.mockReturnValueOnce(new Promise(resolve => { finishReload = resolve }))
    const modal = wrapper.getComponent(PricingConfigTransfer)
    modal.vm.$emit('imported', 77)
    modal.vm.$emit('close')
    await nextTick()
    await button(wrapper, 'common.cancel').trigger('click')
    getChannel.mockResolvedValueOnce({ ...customChannel, name: 'New edit session' })
    await button(wrapper, 'common.edit').trigger('click')
    await flushPromises()
    finishReload({ ...customChannel, name: 'Late reload from old session' })
    await flushPromises()
    expect((wrapper.get('input[required]').element as HTMLInputElement).value).toBe('New edit session')
    expect(updateChannel).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('offers Custom and binds it only to composite-backed Custom groups', async () => {
    const wrapper = await openCreateDialog()
    await enableCustomPlatform(wrapper)

    expect(wrapper.text()).toContain('Custom group')
    expect(wrapper.text()).not.toContain('OpenAI group')
  })

  it('does not expose composite-backed Custom groups to OpenAI pricing', async () => {
    const wrapper = await openCreateDialog()
    await enableOpenAIPlatform(wrapper)

    expect(wrapper.text()).toContain('OpenAI group')
    expect(wrapper.text()).not.toContain('Custom group')
  })

  it('does not offer model synchronization for Custom pricing', async () => {
    const wrapper = await openCreateDialog()
    await enableCustomPlatform(wrapper)

    expect(wrapper.findAll('button').filter(button => (
      button.text().includes('admin.channels.form.syncLatestModels')
    ))).toHaveLength(0)
    expect(syncPricingModels).not.toHaveBeenCalled()
  })

  it('keeps model sync scoped to its original platform and disables other sync buttons', async () => {
    let resolveSync!: (value: { models: string[] }) => void
    syncPricingModels.mockReturnValue(new Promise(resolve => { resolveSync = resolve }))
    const wrapper = await openCreateDialog()
    await enableOpenAIPlatform(wrapper)
    const syncButton = () => wrapper.findAll('button').find(button => button.isVisible() && (
      button.text() === 'admin.channels.form.syncLatestModels' || button.text() === 'admin.channels.form.syncingModels'
    ))!
    await syncButton().trigger('click')

    const geminiLabel = wrapper.findAll('label').find(label => label.text() === 'Gemini')!
    await geminiLabel.get('input[type="checkbox"]').setValue(true)
    await wrapper.findAll('button.channel-tab').find(button => button.text() === 'Gemini')!.trigger('click')
    expect(syncButton().attributes('disabled')).toBeDefined()
    await syncButton().trigger('click')
    expect(syncPricingModels).toHaveBeenCalledTimes(1)
    expect(syncPricingModels).toHaveBeenCalledWith('openai')

    resolveSync({ models: ['gpt-latest'] })
    await flushPromises()
    expect(wrapper.findAll('[data-testid="pricing-entry"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="pricing-entry"]').attributes('data-platform')).toBe('openai')
    expect(wrapper.get('[data-testid="pricing-entry"]').text()).toBe('gpt-latest')
    expect(syncButton().attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('discards a model sync response after the channel form has been replaced', async () => {
    let resolveSync!: (value: { models: string[] }) => void
    syncPricingModels.mockReturnValue(new Promise(resolve => { resolveSync = resolve }))
    const wrapper = await openCreateDialog()
    await enableOpenAIPlatform(wrapper)
    await wrapper.findAll('button').find(button => button.text() === 'admin.channels.form.syncLatestModels')!.trigger('click')
    await wrapper.findAll('button').find(button => button.text() === 'common.cancel')!.trigger('click')
    await wrapper.findAll('button').find(button => button.text() === 'Create Channel')!.trigger('click')
    await flushPromises()
    await enableOpenAIPlatform(wrapper)

    resolveSync({ models: ['old-channel-model'] })
    await flushPromises()
    expect(wrapper.findAll('[data-testid="pricing-entry"]')).toHaveLength(0)
    wrapper.unmount()
  })

  it('round-trips Custom group mapping and video pricing when editing', async () => {
    mockSavedChannel(customChannel)
    const wrapper = mountView()
    await flushPromises()

    const editButton = wrapper.findAll('button').find(button => button.text().includes('common.edit'))
    if (!editButton) throw new Error('Edit button not found')
    await editButton.trigger('click')
    await flushPromises()

    const customTab = wrapper.findAll('button.channel-tab').find(button => button.text().includes('Custom'))
    if (!customTab) throw new Error('Custom tab not found')
    await customTab.trigger('click')
    await nextTick()

    expect(wrapper.get('[data-testid="pricing-entry"]').attributes('data-platform')).toBe('custom')
    expect(wrapper.get('[data-testid="pricing-entry"]').text()).toContain('videos-mini-480p')

    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()

    expect(updateChannel).toHaveBeenCalledWith(77, expect.objectContaining({
      group_ids: [12],
      model_mapping: { custom: { 'public-video': 'videos-mini-480p' } },
      model_pricing: [expect.objectContaining({
        platform: 'custom',
        models: ['videos-mini-480p'],
        billing_mode: 'video',
      })],
    }))
  })

  it('keeps per-clip ranges distinct across channel and account pricing after editing and reloading', async () => {
    const tier = { min_tokens: 0, max_tokens: null, input_price: null, output_price: null,
      cache_read_price: null, cache_write_price: null, sort_order: 0, tier_label: '720p', per_request_price: 3.5 }
    const pricing = { ...customChannel.model_pricing[0], billing_mode: 'video_per_request' as const, per_request_price: 2,
      intervals: [{ ...tier, start_seconds: 1, end_seconds: 5 }, { ...tier, start_seconds: 6, end_seconds: 10, per_request_price: 0, sort_order: 1 }] }
    const accountPrice = { ...pricing, intervals: [{ ...tier, start_seconds: 1, end_seconds: 3 }, { ...tier, tier_label: '4k' }] }
    const rule = { name: 'Account prices', group_ids: [12], account_ids: [], pricing: [accountPrice] }
    mockSavedChannel({ ...customChannel, model_pricing: [pricing], account_stats_pricing_rules: [rule] })
    const wrapper = mountView(false)
    const open = async () => {
      await button(wrapper, 'common.edit').trigger('click')
      await flushPromises()
      await wrapper.findAll('button.channel-tab').find(tab => tab.text().includes('Custom'))!.trigger('click')
    }
    await flushPromises()
    await open()
    const rows = () => wrapper.findAll('.interval-row')
    expect(rows().map(row => row.getComponent(SelectStub).props('modelValue'))).toEqual(['720p', '720p', '720p', '4k'])
    const bounds = (index: number) => rows()[index].findAll<HTMLInputElement>('input[type="number"]')
    expect(bounds(1).map(field => field.element.value)).toEqual(['6', '10', '0'])
    await bounds(2)[1].setValue('') // an incomplete account tier must block the entire save
    await wrapper.get('#channel-form').trigger('submit')
    expect(updateChannel).not.toHaveBeenCalled()
    await bounds(2)[1].setValue('4')
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    const payload = updateChannel.mock.calls[0][1]
    expect(payload.model_pricing).toEqual([expect.objectContaining(pricing)])
    expect(payload.account_stats_pricing_rules[0].pricing[0].intervals).toEqual([
      { ...accountPrice.intervals[0], end_seconds: 4 }, accountPrice.intervals[1],
    ])
    getChannel.mockResolvedValue({ ...customChannel, ...JSON.parse(JSON.stringify(payload)) })
    await open()
    expect(bounds(2).map(field => field.element.value)).toEqual(['1', '4', '3.5'])
    expect(bounds(3).map(field => field.element.value)).toEqual(['', '', '3.5'])
    wrapper.unmount()
  })

  it('switches CNY pricing to its symbol only and preserves the stored amount', async () => {
    const channel: Channel = {
      ...customChannel,
      features_config: { pricing_currency: { custom: { official_cny: false, discounted_cny: false } } },
    }
    mockSavedChannel(channel)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text().includes('common.edit'))!.trigger('click')
    await flushPromises()
    const customTab = wrapper.findAll('button.channel-tab').find(button => button.text().includes('Custom'))
    if (!customTab) throw new Error('Custom tab not found')
    await customTab.trigger('click')
    await nextTick()
    const currencyLabel = wrapper.findAll('label').find(label => label.text().includes('admin.channels.form.discountedPriceCNY'))
    if (!currencyLabel) throw new Error('Discounted price currency switch not found')
    await currencyLabel.get('input[type="checkbox"]').setValue(true)
    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()
    const request = updateChannel.mock.calls.at(-1)?.[1]
    expect(request.model_pricing).toEqual([
      expect.objectContaining({ platform: 'custom', per_request_price: 0.25 }),
    ])
    expect(request.features_config.pricing_currency.custom).toEqual({ official_cny: false, discounted_cny: true })
    wrapper.unmount()
  })

  it("no longer offers Antigravity pricing but keeps an existing channel's Antigravity config on save", async () => {
    getAllGroups.mockResolvedValue([
      ...groups,
      { id: 21, name: 'Legacy AG group', platform: 'antigravity', rate_multiplier: 1, account_count: 1 },
    ] as AdminGroup[])
    const agPricing = { ...customChannel.model_pricing[0], platform: 'antigravity', models: ['ag-model'], billing_mode: 'token', per_request_price: null }
    const agRule = { name: 'AG rule', group_ids: [21], account_ids: [], pricing: [agPricing] }
    const mixedChannel: Channel = {
      ...customChannel,
      group_ids: [12, 21],
      model_pricing: [...customChannel.model_pricing, agPricing] as Channel['model_pricing'],
      model_mapping: { ...customChannel.model_mapping, antigravity: { 'ag-alias': 'ag-model' } },
      account_stats_pricing_rules: [agRule] as Channel['account_stats_pricing_rules'],
    }
    mockSavedChannel(mixedChannel)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text().includes('common.edit'))!.trigger('click')
    await flushPromises()

    expect(wrapper.findAll('label').some(label => label.text().includes('Antigravity'))).toBe(false)
    expect(wrapper.findAll('button.channel-tab').some(tab => tab.text().includes('Antigravity'))).toBe(false)

    await wrapper.get('#channel-form').trigger('submit')
    await flushPromises()

    expect(updateChannel).toHaveBeenCalledWith(77, expect.objectContaining({
      group_ids: expect.arrayContaining([12, 21]),
      model_mapping: expect.objectContaining({ antigravity: { 'ag-alias': 'ag-model' } }),
      model_pricing: expect.arrayContaining([expect.objectContaining({ platform: 'antigravity', models: ['ag-model'] })]),
      account_stats_pricing_rules: [expect.objectContaining({ name: 'AG rule', group_ids: [21] })],
    }))
    wrapper.unmount()
  })

  it('prepends expanded pricing entries and preserves existing card state when editing', async () => {
    mockSavedChannel(customChannel)
    const wrapper = mountView(false)
    await flushPromises()

    const editButton = wrapper.findAll('button').find(button => button.text().includes('common.edit'))
    if (!editButton) throw new Error('Edit button not found')
    await editButton.trigger('click')
    await flushPromises()

    const customTab = wrapper.findAll('button.channel-tab').find(button => button.text().includes('Custom'))
    if (!customTab) throw new Error('Custom tab not found')
    await customTab.trigger('click')

    const existingCard = wrapper.getComponent(PricingEntryCard)
    expect(existingCard.get('.collapsible-content').classes()).toContain('collapsible-content--collapsed')

    const pricingSection = wrapper.findAll('div').find(element => (
      element.element.firstElementChild?.textContent?.trim() === 'admin.channels.form.modelPricing'
    ))
    if (!pricingSection) throw new Error('Model pricing section not found')
    const addButton = pricingSection.get('button')
    await addButton.trigger('click')

    let cards = wrapper.findAllComponents(PricingEntryCard)
    expect(cards.map(card => card.props('entry').models)).toEqual([[], ['videos-mini-480p']])
    expect(cards[0].get('.collapsible-content').classes()).not.toContain('collapsible-content--collapsed')
    expect(cards[1].element).toBe(existingCard.element)
    expect(cards[1].get('.collapsible-content').classes()).toContain('collapsible-content--collapsed')

    const firstAddedCard = cards[0]
    await firstAddedCard.get('input[type="text"]').setValue('draft-model')
    await addButton.trigger('click')

    cards = wrapper.findAllComponents(PricingEntryCard)
    expect(cards.map(card => card.props('entry').models)).toEqual([[], [], ['videos-mini-480p']])
    expect((cards[0].get('input[type="text"]').element as HTMLInputElement).value).toBe('')
    expect(cards[1].element).toBe(firstAddedCard.element)
    expect((cards[1].get('input[type="text"]').element as HTMLInputElement).value).toBe('draft-model')

    await cards[1].get('input[type="number"]').setValue('1.5')
    expect(wrapper.findAllComponents(PricingEntryCard)[1].element).toBe(firstAddedCard.element)
    expect(wrapper.findAllComponents(PricingEntryCard)[1].props('entry').input_price).toBe('1.5')
    expect(existingCard.props('entry').per_request_price).toBe(0.25)

    await cards[0].get('button').trigger('click')
    cards = wrapper.findAllComponents(PricingEntryCard)
    expect(cards).toHaveLength(2)
    expect(cards[0].element).toBe(firstAddedCard.element)
    expect(cards[1].element).toBe(existingCard.element)
    wrapper.unmount()
  })
})
