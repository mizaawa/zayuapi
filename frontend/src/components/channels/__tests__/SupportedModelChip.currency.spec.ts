import { describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { DOMWrapper, mount } from '@vue/test-utils'
import SupportedModelChip from '../SupportedModelChip.vue'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return { ...actual, useI18n: () => ({ t: (key: string, bounds?: { start: number; end: number }) => key === 'videoClipPricing.secondsRange' && bounds ? `${bounds.start}–${bounds.end} s` : key }) }
})

const basePricing = {
  input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
  image_input_price: null, image_output_price: null, per_request_price: 0.25, intervals: [],
}

describe('SupportedModelChip currency display', () => {
  it('shows every clip tier, marks missing data and only quotes a fallback on a card without resolution tiers', async () => {
    const base = { ...basePricing, billing_mode: 'video_per_request' as const }
    const tier = { min_tokens: 0, max_tokens: null, input_price: null, output_price: null, cache_write_price: null,
      cache_read_price: null, tier_label: '720p', per_request_price: 0.5 }
    const model = { name: 'clip', platform: 'custom', pricing: { ...base, intervals: [tier] } }
    const wrapper = mount(SupportedModelChip, { attachTo: document.body, props: { model }, global: { stubs: { PlatformIcon: true } } })
    const trigger = wrapper.get<HTMLElement>('[tabindex="0"]')
    trigger.element.focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    const tooltip = new DOMWrapper(document.body.querySelector<HTMLElement>('[role="tooltip"]')!)
    expect(document.activeElement).toBe(tooltip.element)
    await trigger.trigger('mouseleave', { relatedTarget: tooltip.element })
    expect(tooltip.isVisible()).toBe(true)
    expect(tooltip.text()).toContain('videoClipPricing.anyDuration')
    expect(tooltip.text()).not.toContain('$0.25')
    await wrapper.setProps({ model: { ...model, pricing: { ...base, intervals: [
      { ...tier, start_seconds: 1, end_seconds: 4 }, { ...tier, start_seconds: 5, end_seconds: 9 },
      { ...tier, tier_label: '4k', start_seconds: 1 },
    ] } } })
    expect(tooltip.findAll('dt').map(dt => dt.text())).toEqual(['720p · 1–4 s', '720p · 5–9 s', '4k · videoClipPricing.unknownDuration'])
    expect(tooltip.findAll('dd').map(dd => dd.text())).toEqual(['$0.5 availableChannels.pricing.unitPerRequest', '$0.5 availableChannels.pricing.unitPerRequest', 'videoClipPricing.priceUnavailable'])
    expect(tooltip.text()).not.toContain('videoClipPricing.unmatched')
    expect(tooltip.text()).not.toContain('$0.25')
    wrapper.unmount()
  })

  it.each(['image', 'video', 'video_per_request'] as const)('shows a CNY %s price with its billing unit', async (mode) => {
    const wrapper = mount(SupportedModelChip, {
      props: {
        model: { name: 'media-model', platform: 'openai', pricing: { ...basePricing, billing_mode: mode } },
        currency: { official_cny: false, discounted_cny: true },
      },
      global: { stubs: { Teleport: true, PlatformIcon: true } },
    })
    await wrapper.get('[tabindex="0"]').trigger('mouseenter')
    expect(wrapper.text()).toContain('¥0.25')
    expect(wrapper.text()).not.toContain('¥2')
    expect(wrapper.text()).toContain(mode === 'image' ? 'unitPerImage' : mode === 'video' ? 'unitPerSecond' : 'unitPerRequest')
    wrapper.unmount()
  })
})
