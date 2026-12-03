import { AxiosError, type AxiosAdapter } from 'axios'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import type { ChannelPricingConfig } from '@/api/admin/channels'
import channelMessages from '@/i18n/locales/en/admin/channels'
import commonMessages from '@/i18n/locales/en/common'
import zhChannelMessages from '@/i18n/locales/zh/admin/channels'
import zhCommonMessages from '@/i18n/locales/zh/common'
import PricingConfigTransfer from '../PricingConfigTransfer.vue'

const { copyToClipboard } = vi.hoisted(() => ({ copyToClipboard: vi.fn() }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))

const endpoint = '/admin/channels/27/pricing-config'
const limit = 2 * 1024 * 1024
const prices = { input_price: 0.000002, output_price: 0.000004, cache_read_price: null, cache_write_price: 0, image_input_price: null, image_output_price: null }
const tier = { min_tokens: 0, max_tokens: null, tier_label: '4k', sort_order: 0, input_price: null, output_price: null, cache_read_price: null, cache_write_price: null, per_request_price: 1.5 }
const video = { ...prices, platform: 'custom', models: ['video-*'], billing_mode: 'video_per_request' as const, per_request_price: 0, intervals: [tier] }
const snapshot: ChannelPricingConfig = {
  version: 1, billing_model_source: 'response_model', restrict_models: true, apply_pricing_to_account_stats: false,
  features_config: { pricing_currency: { custom: { official_cny: true, discounted_cny: false } }, bedrock_cc_compat: true },
  group_ids: [3, 7], model_mapping: { anthropic: { public: 'claude' }, custom: { clip: 'video-*' } },
  model_pricing: [
    { ...prices, platform: 'openai', models: ['text-*'], billing_mode: 'token_peak', per_request_price: null, intervals: [], time_windows: [{ ...prices, start: '23:00', end: '06:00', input_price: 0 }] },
    { ...prices, platform: 'antigravity', models: ['legacy'], billing_mode: 'token', per_request_price: null, intervals: [{ ...tier, tier_label: '', min_tokens: 128000, input_price: 0.000005, per_request_price: null }] },
    { ...prices, platform: 'gemini', models: ['image-*'], billing_mode: 'image', per_request_price: 0.15, intervals: [] }, video,
  ],
  account_stats_pricing_rules: [{ name: '规则', group_ids: [7], account_ids: [42], pricing: [video] }],
}

const emptySnapshot: ChannelPricingConfig = { ...snapshot, features_config: {}, model_mapping: {}, model_pricing: [], account_stats_pricing_rules: [] }

const originalAdapter = apiClient.defaults.adapter
const adapter = vi.fn<AxiosAdapter>()
const createURL = vi.fn<(blob: Blob) => string>()
const revokeURL = vi.fn()
enableAutoUnmount(afterEach)

function respond(data: unknown) {
  adapter.mockImplementation(async config => ({ config, data: { code: 0, message: 'ok', data: await data }, status: 200, statusText: 'OK', headers: {} }))
}
function deferSnapshot() {
  let resolve!: (config: ChannelPricingConfig) => void
  respond(new Promise<ChannelPricingConfig>(done => { resolve = done }))
  return resolve
}
function render(mode: 'import' | 'export', locale = 'en') {
  const i18n = createI18n({ legacy: false, locale, messages: {
    en: { ...commonMessages, admin: channelMessages }, zh: { ...zhCommonMessages, admin: zhChannelMessages },
  } })
  return mount(PricingConfigTransfer, {
    props: { mode, channelId: 27, channelName: 'Saved channel' },
    global: { plugins: [i18n], stubs: { teleport: true, Icon: true } },
  })
}
function button(wrapper: ReturnType<typeof render>, label: string) {
  const found = wrapper.findAll('button').find(b => b.text() === label)
  if (!found) throw new Error('Button not found: ' + label)
  return found
}
async function pick(wrapper: ReturnType<typeof render>, file: File) {
  const input = wrapper.get('input[type=file]')
  Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
  await input.trigger('change')
}
async function blobText(blob: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error)
    reader.readAsText(blob)
  })
}

beforeEach(() => {
  adapter.mockReset()
  apiClient.defaults.adapter = adapter // Exercise both Axios transforms and the standard envelope interceptor.
  createURL.mockReset().mockReturnValue('blob:pricing-download')
  revokeURL.mockClear()
  copyToClipboard.mockClear()
  vi.stubGlobal('URL', class extends URL { static createObjectURL = createURL; static revokeObjectURL = revokeURL })
})
afterEach(() => {
  apiClient.defaults.adapter = originalAdapter
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('channel pricing transfer', () => {
  it.each([['import', '导入配置', '导入'], ['export', '导出配置', '下载']] as const)('opens %s directly with the exact Chinese title and footer', async (mode, title, action) => {
    respond(snapshot)
    const wrapper = render(mode, 'zh')
    await flushPromises()
    expect(wrapper.get('.modal-title').text()).toBe(title)
    expect(wrapper.findAll('.modal-footer button').map(b => b.text())).toEqual([action, '关闭'])
    expect(wrapper.text()).not.toContain('返回')
    expect(wrapper.find('input[type=file]').exists()).toBe(mode === 'import')
    await button(wrapper, '关闭').trigger('click')
    expect(adapter).toHaveBeenCalledTimes(mode === 'export' ? 1 : 0)
    expect(createURL).not.toHaveBeenCalled()
  })

  it('previews the saved snapshot on open and downloads that exact snapshot, not a second GET or channel metadata', async () => {
    respond({ ...snapshot, id: 27, name: 'private channel metadata', accounts: [{ credentials: 'not for export' }] })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.isConnected).toBe(true)
      expect(this.download).toBe('channel-27-pricing-config.json')
    })
    const wrapper = render('export')
    await flushPromises()
    expect(adapter).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ method: 'get', url: endpoint }))
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['anthropic, antigravity, custom, gemini, openai', '4', '1'])
    expect(createURL).not.toHaveBeenCalled()
    respond(emptySnapshot) // Another admin changed the DB after the preview opened.
    await button(wrapper, 'Download').trigger('click')
    expect(adapter).toHaveBeenCalledOnce()
    expect(click).toHaveBeenCalledOnce()
    const [blob] = createURL.mock.calls[0]
    expect(blob.type).toBe('application/json')
    expect(JSON.parse(await blobText(blob))).toStrictEqual(snapshot)
    expect(document.querySelector('a[download]')).toBeNull()
    expect(wrapper.get('[role=status]').text()).toBe('JSON download started.')
    await button(wrapper, 'Close').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(wrapper.emitted('imported')).toBeUndefined()
    await vi.waitFor(() => expect(revokeURL).toHaveBeenCalledExactlyOnceWith('blob:pricing-download'))
  })

  it('keeps Close available on a GET error and allows a single retry, including for rule-only and feature-only platforms', async () => {
    adapter.mockImplementationOnce(async config => ({ config, data: { code: 400, message: 'Snapshot unavailable' }, status: 200, statusText: 'OK', headers: {} }))
    const finish = deferSnapshot()
    const wrapper = render('export')
    await flushPromises()
    expect(wrapper.get('[role=alert]').text()).toBe('Snapshot unavailable')
    expect(button(wrapper, 'Close').attributes('disabled')).toBeUndefined()
    expect(button(wrapper, 'Download').attributes('disabled')).toBeDefined()
    const retry = button(wrapper, 'Retry loading configuration')
    await Promise.all([retry.trigger('click'), retry.trigger('click')])
    expect(wrapper.get('[role=status]').text()).toContain('Loading saved')
    expect(wrapper.find('[role=alert]').exists()).toBe(false)
    await button(wrapper, 'Download').trigger('click')
    finish({ ...emptySnapshot, features_config: snapshot.features_config,
      account_stats_pricing_rules: [{ name: 'stats', group_ids: [], account_ids: [42], pricing: [{ ...video, platform: 'grok' }, { ...video, platform: '' }] }],
    })
    await flushPromises()
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['custom, grok', '0', '1'])
    expect(adapter).toHaveBeenCalledTimes(2)
    expect(createURL).not.toHaveBeenCalled()
  })

  it.each(['close', 'unmount'] as const)('ignores a late GET after %s and fetches anew when reopened', async action => {
    const finish = deferSnapshot()
    const first = render('export')
    await flushPromises()
    expect(button(first, 'Download').attributes('disabled')).toBeDefined()
    if (action === 'close') {
      await button(first, 'Close').trigger('click')
      expect(first.emitted('close')).toHaveLength(1)
    } else first.unmount()
    respond(emptySnapshot)
    const reopened = render('export')
    await flushPromises()
    finish(snapshot)
    await flushPromises()
    if (action === 'close') expect(first.find('[role=dialog]').exists()).toBe(false)
    expect(reopened.findAll('dd').map(x => x.text())).toEqual(['None', '0', '0'])
    expect(adapter).toHaveBeenCalledTimes(2)
    expect(createURL).not.toHaveBeenCalled()
  })

  it('does not replace a new channel preview with an older out-of-order response', async () => {
    const finish = deferSnapshot()
    const wrapper = render('export')
    await flushPromises()
    respond(emptySnapshot)
    await wrapper.setProps({ channelId: 28, channelName: 'Another channel' })
    await flushPromises()
    finish(snapshot)
    await flushPromises()
    expect(adapter.mock.calls.map(([req]) => req.url)).toEqual([endpoint, '/admin/channels/28/pricing-config'])
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['None', '0', '0'])
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.download).toBe('channel-28-pricing-config.json')
    })
    await button(wrapper, 'Download').trigger('click')
    expect(JSON.parse(await blobText(createURL.mock.calls[0][0]))).toStrictEqual(emptySnapshot)
    await vi.waitFor(() => expect(revokeURL).toHaveBeenCalledOnce())
  })

  it('releases the URL after a local download failure and retries with the same file', async () => {
    respond(snapshot)
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementationOnce(() => { throw new Error('Download unavailable') })
    const wrapper = render('export')
    await flushPromises()
    await button(wrapper, 'Download').trigger('click')
    expect(wrapper.get('[role=alert]').text()).toBe('Download unavailable')
    expect(button(wrapper, 'Close').attributes('disabled')).toBeUndefined()
    expect(document.querySelector('a[download]')).toBeNull()
    click.mockImplementation(() => {})
    await button(wrapper, 'Download').trigger('click')
    expect(wrapper.find('[role=alert]').exists()).toBe(false)
    expect(createURL.mock.calls[1][0]).toBe(createURL.mock.calls[0][0])
    expect(adapter).toHaveBeenCalledOnce()
    await vi.waitFor(() => expect(revokeURL).toHaveBeenCalledTimes(2))
  })

  it('requires explicit submission, sends unchanged UTF-8 text at exactly 2 MiB and shows all three server counts', async () => {
    respond({ added: 0, modified: 12, removed: 3 })
    const wrapper = render('import', 'zh')
    expect(button(wrapper, '导入').attributes('disabled')).toBeDefined()
    expect(wrapper.get('input[type=file]').attributes('accept')).toBe('.json')
    expect(wrapper.get('input[type=file]').attributes('multiple')).toBeUndefined()
    const body = '\r\n  ' + JSON.stringify(snapshot, null, 2).replaceAll('\n', '\r\n') + '\r\n'
    const raw = body + ' '.repeat(limit - new Blob([body]).size)
    const file = new File([raw], 'snapshot.JSON')
    expect(file.size).toBe(limit)
    await pick(wrapper, file)
    expect(adapter).not.toHaveBeenCalled()
    const submit = button(wrapper, '导入')
    await Promise.all([submit.trigger('click'), submit.trigger('click')])
    expect(wrapper.get('[role=status]').text()).toContain('正在验证')
    expect(button(wrapper, '关闭').attributes('disabled')).toBeDefined()
    await vi.waitFor(() => expect(wrapper.emitted('imported')).toEqual([[27]]))
    expect(adapter).toHaveBeenCalledOnce()
    const [req] = adapter.mock.calls[0]
    expect(req.url).toBe(endpoint)
    expect(req.method).toBe('put')
    expect(req.headers.get('Content-Type')).toBe('application/json')
    expect(req.data).toBe(raw)
    expect(wrapper.get('.modal-title').text()).toBe('配置导入成功')
    expect(wrapper.findAll('dt').map(x => x.text())).toEqual(['新增', '修改', '删除'])
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['0', '12', '3'])
    expect(wrapper.emitted('close')).toBeUndefined()
    await button(wrapper, '关闭').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('preserves malformed JSON too, displaying and copying the exact backend line/path diagnostic', async () => {
    const message = 'Line 6, $.model_pricing[0].input_price:\r\n\t  "input_price": -1,  \r\n\r\n  expected a non-negative number\n'
    adapter.mockImplementation(async config => {
      throw new AxiosError('HTTP 400', 'ERR_BAD_REQUEST', config, undefined, {
        config, data: { code: 400, message }, status: 400, statusText: 'Bad Request', headers: {},
      })
    })
    const wrapper = render('import', 'zh')
    const raw = '\uFEFF\r\n{\n  "version": 1,\n}\n  '
    await pick(wrapper, new File([raw], 'invalid.json'))
    await button(wrapper, '导入').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('[role=alert]').exists()).toBe(true))
    expect(adapter.mock.calls[0][0].data).toBe(raw)
    expect(wrapper.get('[role=alert]').element.textContent).toBe(message)
    expect(wrapper.get('.modal-title').text()).toBe('配置导入失败')
    expect(wrapper.findAll('.modal-footer button').map(b => b.text())).toEqual(['复制', '关闭'])
    await button(wrapper, '复制').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledExactlyOnceWith(message)
    await button(wrapper, '关闭').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(wrapper.emitted('imported')).toBeUndefined()
  })

  it.each([
    { files: [new File(['{}'], 'wrong.txt')], error: 'exactly one .json' },
    { files: [new File(['{}'], 'a.json'), new File(['{}'], 'b.json')], error: 'exactly one .json' },
    { files: [new File([new Uint8Array(limit + 1)], 'large.json')], error: 'exceeds the 2 MiB' },
    { files: [new File([], 'empty.json')], error: 'empty' },
  ])('rejects $error file selection before any request', async ({ files, error }) => {
    const wrapper = render('import')
    await wrapper.get('label').trigger('drop', { dataTransfer: { files } })
    expect(wrapper.get('[role=alert]').text()).toContain(error)
    expect(adapter).not.toHaveBeenCalled()
    expect(wrapper.emitted('imported')).toBeUndefined()
  })

  it('does not upload a lossy replacement for invalid UTF-8', async () => {
    const wrapper = render('import')
    await pick(wrapper, new File([Uint8Array.of(0xff)], 'bad.json'))
    await button(wrapper, 'Import').trigger('click')
    await vi.waitFor(() => expect(wrapper.get('[role=alert]').text()).toContain('UTF-8'))
    expect(adapter).not.toHaveBeenCalled()
  })
})
