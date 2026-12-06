import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import PlazaModelPricingTable from '../PlazaModelPricingTable.vue'
import type { PlazaModel } from '@/api/modelPlaza'
import type { UserPricingInterval } from '@/api/channels'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, bounds?: Record<string, number>) => {
        if (key === 'videoClipPricing.secondsRange' && bounds) return `${bounds.start}–${bounds.end} s`
        if (key === 'videoWorkbench.seconds' && bounds) return `${bounds.count} s`
        return bounds?.count != null && key.startsWith('videoWorkbench.') ? `${key}:${bounds.count}` : key
      }
    })
  }
})

function tokenModel(overrides: Partial<PlazaModel> = {}): PlazaModel {
  return {
    name: 'claude-sonnet',
    platform: 'anthropic',
    pricing: {
      billing_mode: 'token',
      input_price: 3e-6,
      output_price: 1.5e-5,
      cache_write_price: 3.75e-6,
      cache_read_price: 3e-7,
      image_input_price: null,
      image_output_price: null,
      per_request_price: null,
      intervals: []
    },
    official_pricing: {
      input_price: 3e-6,
      output_price: 1.5e-5,
      cache_write_price: 3.75e-6,
      cache_read_price: 3e-7
    },
    ...overrides
  }
}

function mountTable(
  models: PlazaModel[],
  rateMultiplier: number,
  userRateMultiplier?: number | null,
  extraProps?: {
    imageRateIndependent?: boolean
    imageRateMultiplier?: number | null
    videoRateIndependent?: boolean
    videoRateMultiplier?: number | null
  }
) {
  return mount(PlazaModelPricingTable, {
    props: { models, rateMultiplier, userRateMultiplier: userRateMultiplier ?? null, ...extraProps }
  })
}

function longContextModel(): PlazaModel {
  const model = tokenModel({ name: 'gpt-5.4', platform: 'openai' })
  model.pricing = {
    ...model.pricing!,
    input_price: 2.5e-6,
    output_price: 15e-6,
    cache_write_price: null,
    cache_read_price: 0.25e-6,
    intervals: [{
      min_tokens: 272000,
      max_tokens: null,
      tier_label: '',
      input_price: 5e-6,
      output_price: 22.5e-6,
      cache_write_price: null,
      cache_read_price: 0.5e-6,
      per_request_price: null
    }]
  }
  return model
}

describe('PlazaModelPricingTable', () => {
  it.each(['video', 'video_per_request'] as const)('publishes reference allowances for %s in both catalog layouts', billing_mode => {
    const make = (name: string, max_videos?: number, max_audios = 2) => {
      const m = tokenModel({ name, media_capabilities: { max_images: 3, max_audios, max_videos } })
      m.pricing = { ...m.pricing!, billing_mode, per_request_price: 1 }
      return m
    }
    const models = [make('unrestricted'), make('blocked', 0, 0), make('limited', 4), make('MiniMax-H3', 8)]
    for (const mediaGroup of [true, false]) {
      const wrapper = mount(PlazaModelPricingTable, { props: { models, rateMultiplier: 1, mediaGroup } })
      for (const [name, expected] of [['unrestricted', 'admin.channels.form.unlimited'], ['blocked', 'videoWorkbench.notSupported'], ['limited', '0-4'], ['MiniMax-H3', '0-3']]) {
        const model = wrapper.findAll(mediaGroup ? 'article' : 'tbody tr').find(row => row.get(mediaGroup ? 'h4' : '.pz-model .font-medium').text() === name)!
        const fact = (kind: string) => model.findAll('dt').find(dt => dt.text() === `videoWorkbench.${kind}`)!.element.nextElementSibling?.textContent
        expect(fact('videos')).toBe(expected)
        expect(fact('images')).toBe('0-3')
        expect(fact('audios')).toBe(name === 'blocked' ? 'videoWorkbench.notSupported' : '0-2')
      }
      wrapper.unmount()
    }
  })

  it.each([true, false])('prints fixed clip tiers as individual seconds in facts and price rows (mediaGroup=%s)', mediaGroup => {
    const tiers = [{ resolution: '720p', start: 5, end: 5 }, { resolution: '720p', start: 6, end: 6 }, { resolution: '1080p', start: 8, end: 12 }]
    const m = tokenModel({ name: 'clip', media_capabilities: { duration_tiers: tiers } })
    m.pricing = { ...m.pricing!, billing_mode: 'video_per_request', intervals: tiers.map(tier => ({
      min_tokens: 0, max_tokens: null, input_price: null, output_price: null, cache_read_price: null, cache_write_price: null,
      tier_label: tier.resolution, start_seconds: tier.start, end_seconds: tier.end, per_request_price: 0.5,
    })) }
    m.official_pricing = m.pricing
    const wrapper = mount(PlazaModelPricingTable, { props: { models: [m], rateMultiplier: 1, mediaGroup } })
    const labels = wrapper.findAll('dt').map(dt => dt.text())
    for (const label of ['720p · 5 s', '720p · 6 s', '1080p · 8–12 s']) {
      expect(labels.filter(text => text === label)).toHaveLength(mediaGroup ? 1 : 2) // paid and original columns
    }
    const duration = wrapper.findAll('dt').find(dt => dt.text() === 'videoWorkbench.duration')!
    expect(duration.element.nextElementSibling?.textContent).toBe('5 s / 6 s / 8–12 s')
  })

  it.each([true, false])('shows exact, open and separated duration ranges (mediaGroup=%s)', mediaGroup => {
    const entries: [string, NonNullable<PlazaModel['media_capabilities']>, string][] = [
      ['legacy', {}, 'admin.channels.form.unlimited'], ['floor', { min_seconds: 6 }, 'videoWorkbench.minSeconds:6'],
      ['one second floor', { min_seconds: 1 }, 'videoWorkbench.minSeconds:1'], ['ceiling', { max_seconds: 9 }, 'videoWorkbench.maxSeconds:9'], ['exact', { min_seconds: 7, max_seconds: 7 }, '7 s'],
      ['range', { min_seconds: 4, max_seconds: 8 }, '4–8 s'], ['MiniMax-Hailuo-2.3', { min_seconds: 7 }, '10 s'],
      ['gaps', { min_seconds: 4, duration_tiers: [{ resolution: '720p', start: 2, end: 6 }, { resolution: '1080p', start: 9, end: 12 }] }, '4–6 s / 9–12 s'],
    ]
    for (const [name, caps, expected] of entries) {
      const model = tokenModel({ name, media_capabilities: caps })
      model.pricing = { ...model.pricing!, billing_mode: 'video', per_request_price: 1 }
      const wrapper = mount(PlazaModelPricingTable, { props: { models: [model], rateMultiplier: 1, mediaGroup } })
      const duration = wrapper.findAll('dt').find(dt => dt.text() === 'videoWorkbench.duration')!
      expect(duration.element.nextElementSibling?.textContent).toBe(expected)
      wrapper.unmount()
    }
  })

  it('labels both scheduled price sections per million and preserves zero on narrow layouts', () => {
    const m = tokenModel()
    const card = {
      ...m.pricing!, billing_mode: 'token_peak' as const,
      time_windows: [{ start: '23:30', end: '02:15', input_price: 0, output_price: null,
        cache_write_price: null, cache_read_price: null, image_input_price: 0, image_output_price: null }]
    }
    const row = mountTable([{ ...m, pricing: card, official_pricing: card }], 2).get('tbody tr')
    expect(row.attributes('data-paid-heading')).toContain('modelPlaza.table.unitPerMillion')
    expect(row.attributes('data-original-heading')).toContain('modelPlaza.table.unitPerMillion')
    const inputCells = row.findAll('[data-col="modelPlaza.table.input"]')
    expect(inputCells).toHaveLength(2)
    for (const cell of inputCells) {
      expect(cell.text()).toContain('23:30–02:15 (UTC+8)')
      expect(cell.text()).toContain('$0.00')
    }
    expect(inputCells[0].text()).toContain('$6.00')
    expect(inputCells[1].text()).toContain('$3.00')
  })

  it('倍率为 1 时展示渠道单价原值($/1M),价格保底 2 位小数', () => {
    const wrapper = mountTable([tokenModel()], 1)
    const text = wrapper.text()
    expect(text).toContain('$3.00')
    expect(text).toContain('$15.00')
    // 缓存写 / 读(超过 2 位小数原样保留)
    expect(text).toContain('$3.75')
    expect(text).toContain('$0.30')
    // 倍率列
    expect(text).toContain('1x')
  })

  it('倍率 ≠ 1 时价格列为折后实付价,官方价列保持原价', () => {
    const wrapper = mountTable([tokenModel()], 0.5)
    const text = wrapper.text()
    // 实付 = 3 × 0.5 / 15 × 0.5
    expect(text).toContain('$1.50')
    expect(text).toContain('$7.50')
    // 官方价原值仍在(官方列不乘倍率)
    expect(text).toContain('$3.00')
    expect(text).toContain('$15.00')
    expect(text).toContain('0.5x')
  })

  it('用户专属倍率覆盖分组倍率,并划线展示原倍率', () => {
    const wrapper = mountTable([tokenModel()], 1, 0.8)
    const text = wrapper.text()
    // 实付按 0.8:3 × 0.8 = 2.4
    expect(text).toContain('$2.40')
    expect(text).toContain('$12.00')
    // 倍率列:原倍率划线 + 专属倍率
    const struck = wrapper.find('td .line-through')
    expect(struck.exists()).toBe(true)
    expect(struck.text()).toBe('1x')
    expect(text).toContain('0.8x')
  })

  it('changes official and discounted symbols independently without converting amounts', async () => {
    const model = tokenModel({ pricing_currency: { official_cny: true, discounted_cny: false } })
    const wrapper = mountTable([model], 0.5)
    const cells = wrapper.findAll('tbody td')
    expect(cells[1].text()).toBe('$1.50')
    expect(cells[4].text()).toBe('¥3.00')
    await wrapper.setProps({ models: [tokenModel({ pricing_currency: { official_cny: false, discounted_cny: true } })] })
    const switched = wrapper.findAll('tbody td')
    expect(switched[1].text()).toBe('¥1.50')
    expect(switched[4].text()).toBe('$3.00')
  })

  it('模型按官方输出价从高到低排序,无官方价的排最后', () => {
    const expensive = tokenModel({
      name: 'model-expensive',
      official_pricing: {
        input_price: 1e-5,
        output_price: 7.5e-5,
        cache_write_price: null,
        cache_read_price: null
      }
    })
    const cheap = tokenModel({
      name: 'model-cheap',
      official_pricing: {
        input_price: 1e-6,
        output_price: 5e-6,
        cache_write_price: null,
        cache_read_price: null
      }
    })
    const noOfficial = tokenModel({ name: 'model-no-official', official_pricing: null })

    const wrapper = mountTable([cheap, noOfficial, expensive], 1)
    const names = wrapper.findAll('tbody tr').map((tr) => tr.find('td').text())
    expect(names).toEqual(['model-expensive', 'model-cheap', 'model-no-official'])
  })

  it('官方输出价相同时按模型名降序(新版本号在前)', () => {
    const older = tokenModel({ name: 'gpt-5.5' })
    const newer = tokenModel({ name: 'gpt-5.6-sol' })

    const wrapper = mountTable([older, newer], 1)
    const names = wrapper.findAll('tbody tr').map((tr) => tr.find('td').text())
    expect(names).toEqual(['gpt-5.6-sol', 'gpt-5.5'])
  })

  it('按图片/按次计费的模型沉到末尾,不与 token 模型按官方价混排', () => {
    // 官方输出价 $10,介于下面两个 token 模型之间,但因计费模式不同应排最后
    const image = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: 0.002,
        intervals: []
      },
      official_pricing: {
        input_price: 5e-6,
        output_price: 1e-5,
        cache_write_price: null,
        cache_read_price: 1.25e-6
      }
    })
    const pricier = tokenModel({
      name: 'gpt-5.6-terra',
      official_pricing: {
        input_price: 2.5e-6,
        output_price: 1.5e-5,
        cache_write_price: null,
        cache_read_price: null
      }
    })
    const cheaper = tokenModel({
      name: 'gpt-5.6-luna',
      official_pricing: {
        input_price: 1e-6,
        output_price: 6e-6,
        cache_write_price: null,
        cache_read_price: null
      }
    })

    const wrapper = mountTable([pricier, image, cheaper], 1)
    const names = wrapper.findAll('tbody tr').map((tr) => tr.find('td').text())
    expect(names[0]).toBe('gpt-5.6-terra')
    expect(names[1]).toBe('gpt-5.6-luna')
    // 首列含「按图片计费」徽章文本,只断言模型名
    expect(names[2]).toContain('gpt-image-2')
  })

  it('两级表头:实付区与官方区各拆输入/输出/缓存列', () => {
    const wrapper = mountTable([tokenModel()], 1)
    const text = wrapper.text()
    expect(text).toContain('modelPlaza.table.paidPrice')
    expect(text).toContain('modelPlaza.table.officialPrice')
    // token 行:模型 + 实付 3 列 + 官方 3 列 + 倍率
    expect(wrapper.findAll('tbody td')).toHaveLength(8)
  })

  it('渠道原价只展示渠道缓存价，缺价时原价列留空', () => {
    const withOriginal = mountTable([tokenModel()], 1)
    expect(withOriginal.text()).toContain('$3.75')
    expect(withOriginal.text()).not.toContain('(1h')
    const withoutOriginal = mountTable([tokenModel({ official_pricing: null })], 1)
    const cells = withoutOriginal.findAll('tbody td')
    expect(cells[4].text()).toBe('-')
    expect(withoutOriginal.text()).not.toContain('modelPlaza.table.channelPriceMissing')
  })

  it('per_request 模型按单次价 × 倍率展示,官方价列显示 -', () => {
    const model = tokenModel({
      name: 'search-tool',
      pricing: {
        billing_mode: 'per_request',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: 0.04,
        intervals: []
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.5)
    const text = wrapper.text()
    // 0.04 × 0.5 = 0.02,scale=1
    expect(text).toContain('$0.02')
    expect(text).toContain('modelPlaza.table.perRequest')
    // 单位后缀跟在价格后(按次 → / 次)
    expect(text).toContain('modelPlaza.table.perUnitRequest')
  })

  it.each([
    { independent: false, independentRate: 0.25, expectedPrice: '$0.04', expectedRate: '1x0.5x' },
    { independent: true, independentRate: 0.25, expectedPrice: '$0.02', expectedRate: '0.25x' },
    { independent: true, independentRate: 0, expectedPrice: '$0.00', expectedRate: '0x' }
  ])('shows video prices per second with independent=$independent and rate=$independentRate', ({ independent, independentRate, expectedPrice, expectedRate }) => {
    const model = tokenModel({ name: 'vendor-video', platform: 'custom', official_pricing: null })
    model.pricing = { ...model.pricing!, billing_mode: 'video', per_request_price: 0.08 }
    const wrapper = mountTable([model], 1, 0.5, {
      videoRateIndependent: independent,
      videoRateMultiplier: independentRate,
      imageRateIndependent: true,
      imageRateMultiplier: 9
    })
    const cells = wrapper.findAll('tbody td')

    expect(cells[0].text()).toContain('modelPlaza.table.perVideoSecond')
    expect(cells[0].text()).not.toContain('modelPlaza.table.perRequest')
    expect(cells[1].text()).toContain(expectedPrice)
    expect(cells[1].text()).toContain('modelPlaza.table.perUnitSecond')
    expect(cells.at(-1)!.text()).toBe(expectedRate)
    expect(wrapper.find('.pz-unit').exists()).toBe(false)
  })

  it('displays per-clip video rates per request, using the video multiplier', () => {
    const m = tokenModel({ official_pricing: null })
    m.pricing = { ...m.pricing!, billing_mode: 'video_per_request', per_request_price: 3 }
    const row = mountTable([m], 2, null, { videoRateIndependent: true, videoRateMultiplier: 0.5 }).get('tbody tr')
    expect(row.text()).toContain('modelPlaza.table.perVideoRequest')
    expect(row.text()).toContain('$1.50')
    expect(row.text()).toContain('modelPlaza.table.perUnitRequest')
    expect(row.text()).not.toContain('modelPlaza.table.perUnitSecond')
  })

  it('lists every clip range separately for paid and original cards without applying a default to gaps', () => {
    const m = tokenModel({ pricing_currency: { official_cny: false, discounted_cny: true } })
    const tier = { min_tokens: 0, max_tokens: null, tier_label: '720p', input_price: null, output_price: null,
      cache_write_price: null, cache_read_price: null, per_request_price: 4 }
    m.pricing = { ...m.pricing!, billing_mode: 'video_per_request', per_request_price: 90,
      intervals: [{ ...tier, start_seconds: 1, end_seconds: 4 }, { ...tier, start_seconds: 6, end_seconds: 8, per_request_price: 0 }] }
    m.official_pricing = { ...m.pricing, per_request_price: 91, intervals: [{ ...tier, start_seconds: 2, end_seconds: 3 }, { ...tier, tier_label: '4k' }] }
    const [, paid, original] = mountTable([m], 3, null, { videoRateIndependent: true, videoRateMultiplier: 0.5 }).findAll('tbody td')
    expect(paid.findAll('dt').map(dt => dt.text())).toEqual(['720p · 1–4 s', '720p · 6–8 s'])
    expect(paid.findAll('dd').map(dd => dd.text())).toEqual(['¥2.00 modelPlaza.table.perUnitRequest', '¥0.00 modelPlaza.table.perUnitRequest'])
    expect(original.findAll('dt').map(dt => dt.text())).toEqual(['720p · 2–3 s', '4k · videoClipPricing.anyDuration'])
    expect(original.findAll('dd').map(dd => dd.text())).toEqual(Array(2).fill('$4.00 modelPlaza.table.perUnitRequest'))
    for (const cell of [paid, original]) expect(cell.text()).not.toContain('videoClipPricing.unmatched')
  })

  it('preserves resolution tiers and per-second units for video prices', () => {
    const model = tokenModel({ name: 'vendor-video', platform: 'custom', official_pricing: null })
    model.pricing = {
      ...model.pricing!, billing_mode: 'video', per_request_price: null,
      intervals: [
        { min_tokens: 0, max_tokens: null, tier_label: '720p', per_request_price: 0.08 },
        { min_tokens: 0, max_tokens: null, tier_label: '4k', per_request_price: 0.2 }
      ] as UserPricingInterval[]
    }
    const wrapper = mountTable([model], 0.1, 0.05, {
      videoRateIndependent: true, videoRateMultiplier: 0.5
    })
    const priceCell = wrapper.findAll('tbody td')[1]

    expect(priceCell.text()).toContain('720p')
    expect(priceCell.text()).toContain('$0.04')
    expect(priceCell.text()).toContain('4k')
    expect(priceCell.text()).toContain('$0.10')
    expect(priceCell.text().match(/modelPlaza.table.perUnitSecond/g)).toHaveLength(2)
    expect(wrapper.find('td .line-through').exists()).toBe(false)
  })

  it('does not apply video independent rates to per-request or image prices', () => {
    const models = (['per_request', 'image'] as const).map((mode) => {
      const model = tokenModel({ name: mode, official_pricing: null })
      model.pricing = { ...model.pricing!, billing_mode: mode, per_request_price: 0.08 }
      return model
    })
    const wrapper = mountTable(models, 1, 0.5, {
      videoRateIndependent: true, videoRateMultiplier: 0.01
    })

    for (const row of wrapper.findAll('tbody tr')) {
      expect(row.findAll('td')[1].text()).toContain('$0.04')
    }
    expect(wrapper.text()).toContain('modelPlaza.table.perUnitRequest')
    expect(wrapper.text()).toContain('modelPlaza.table.perUnitImage')
    expect(wrapper.text()).not.toContain('modelPlaza.table.perUnitSecond')
  })

  it('token 模型阶梯定价内联进输入/输出列,按倍率折算', () => {
    const model = tokenModel({
      pricing: {
        billing_mode: 'token',
        input_price: 3e-6,
        output_price: 1.5e-5,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: [
          {
            min_tokens: 0,
            max_tokens: 200000,
            tier_label: '',
            input_price: 3e-6,
            output_price: 1.5e-5,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: null
          },
          {
            min_tokens: 200000,
            max_tokens: null,
            tier_label: '',
            input_price: 6e-6,
            output_price: 3e-5,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: null
          }
        ]
      }
    })
    const wrapper = mountTable([model], 0.5)
    const text = wrapper.text()
    // 区间标签按 token 数生成
    expect(text).toContain('≤200K')
    expect(text).toContain('>200K')
    // 折后:输入 1.5 / 3,输出 7.5 / 15
    expect(text).toContain('$1.50')
    expect(text).toContain('$7.50')
    expect(text).toContain('$15.00')
  })

  it('shows base and long-context prices separately when only the >272K interval is returned', () => {
    const wrapper = mountTable([longContextModel()], 0.5, 0.2)
    const cells = wrapper.findAll('tbody td')

    expect(cells[1].findAll('div').map((tier) => tier.text())).toEqual([
      '≤272K$0.50',
      '>272K$1.00'
    ])
    expect(cells[2].findAll('div').map((tier) => tier.text())).toEqual([
      '≤272K$3.00',
      '>272K$4.50'
    ])
    const cacheTiers = cells[3].findAll('.pz-token-tier')
    expect(cacheTiers).toHaveLength(2)
    expect(cacheTiers[0].text()).toContain('≤272K')
    expect(cacheTiers[0].text()).toContain('$0.05')
    expect(cacheTiers[1].text()).toContain('>272K')
    expect(cacheTiers[1].text()).toContain('$0.10')
  })

  it('sorts explicit context tiers without duplicating the base tier or mutating the response', () => {
    const model = longContextModel()
    const base: UserPricingInterval = {
      min_tokens: 0,
      max_tokens: 272000,
      tier_label: '',
      input_price: 0,
      output_price: 10e-6,
      cache_write_price: null,
      cache_read_price: 0,
      per_request_price: null
    }
    model.pricing!.intervals.push(base)
    const originalIntervals = [...model.pricing!.intervals]
    const wrapper = mountTable([model], 0.5)
    const cells = wrapper.findAll('tbody td')

    expect(cells[1].findAll('div').map((tier) => tier.text())).toEqual([
      '≤272K$0.00',
      '>272K$2.50'
    ])
    expect(cells[2].findAll('div').map((tier) => tier.text())).toEqual([
      '≤272K$5.00',
      '>272K$11.25'
    ])
    expect(cells[3].text()).toContain('$0.00')
    expect(model.pricing!.intervals).toEqual(originalIntervals)
  })

  it('shows cache prices configured only on the long-context interval', () => {
    const model = longContextModel()
    model.pricing!.cache_read_price = null
    const wrapper = mountTable([model], 0.5)
    const cacheCell = wrapper.findAll('tbody td')[3]

    expect(cacheCell.text()).toContain('≤272K')
    expect(cacheCell.text()).toContain('>272K')
    expect(cacheCell.text()).toContain('$0.25')
    expect(cacheCell.text()).toContain('modelPlaza.table.cacheRead')
  })

  it('生图独立倍率开启时,按图价格 × 独立倍率,不乘分组倍率;倍率列展示独立倍率', () => {
    const model = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: null,
        intervals: [
          {
            min_tokens: 0,
            max_tokens: null,
            tier_label: '1K',
            input_price: null,
            output_price: null,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: 0.02
          }
        ]
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.1, null, {
      imageRateIndependent: true,
      imageRateMultiplier: 1
    })
    const text = wrapper.text()
    // 0.02 × 1(独立倍率),而非 0.02 × 0.1
    expect(text).toContain('$0.02')
    expect(text).not.toContain('$0.002')
    // 倍率列展示独立倍率 1x,而非分组倍率 0.1x
    const rateCell = wrapper.findAll('tbody tr td').at(-1)!
    expect(rateCell.text()).toBe('1x')
  })

  it('生图独立倍率关闭时,按图价格仍乘分组/专属生效倍率', () => {
    const model = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        image_output_price: null,
        per_request_price: 0.2,
        intervals: []
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.1, null, { imageRateIndependent: false })
    const text = wrapper.text()
    expect(text).toContain('$0.02')
    const rateCell = wrapper.findAll('tbody tr td').at(-1)!
    expect(rateCell.text()).toBe('0.1x')
  })

  it('按图模型主行展示阶梯芯片,不把 image_output_price(每 token)当按次价', () => {
    const model = tokenModel({
      name: 'gpt-image-2',
      pricing: {
        billing_mode: 'image',
        input_price: null,
        output_price: null,
        cache_write_price: null,
        cache_read_price: null,
        image_input_price: null,
        // 每 token 图片输出价:不应被当作按次单价展示
        image_output_price: 3e-5,
        per_request_price: null,
        intervals: [
          {
            min_tokens: 0,
            max_tokens: null,
            tier_label: '1K',
            input_price: null,
            output_price: null,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: 0.01
          },
          {
            min_tokens: 0,
            max_tokens: null,
            tier_label: '2K',
            input_price: null,
            output_price: null,
            cache_write_price: null,
            cache_read_price: null,
            per_request_price: 0.02
          }
        ]
      },
      official_pricing: null
    })
    const wrapper = mountTable([model], 0.1)
    const text = wrapper.text()
    expect(text).toContain('modelPlaza.table.perImage')
    // 芯片:1K $0.001 / 2K $0.002,单位后缀内嵌(按图 → / 张)
    expect(text).toContain('1K')
    expect(text).toContain('$0.001')
    expect(text).toContain('2K')
    expect(text).toContain('$0.002')
    expect(text).toContain('modelPlaza.table.perUnitImage')
    // 旧 bug:image_output_price × 0.1 = 0.000003 被当按次价
    expect(text).not.toContain('$0.000003')
  })

  it('Composite 分组中相同模型名按具体平台分别展示徽章', () => {
    const anthropic = tokenModel({ name: 'shared-model', platform: 'anthropic' })
    const openai = tokenModel({ name: 'shared-model', platform: 'openai' })
    const wrapper = mount(PlazaModelPricingTable, {
      props: {
        models: [anthropic, openai],
        platform: 'composite',
        rateMultiplier: 1
      }
    })

    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows.map((row) => row.find('td').text())).toEqual([
      'shared-modelAnthropic',
      'shared-modelOpenAI'
    ])
    expect(wrapper.text()).toContain('Anthropic')
    expect(wrapper.text()).toContain('OpenAI')
  })
})
