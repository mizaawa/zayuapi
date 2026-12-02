import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import Select from '@/components/common/Select.vue'
import { validateIntervals } from '../types'
import IntervalRow from '../IntervalRow.vue'
import PricingEntryCard from '../PricingEntryCard.vue'
import type { IntervalFormEntry, PricingFormEntry } from '../types'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

const emptyInterval = (tierLabel = ''): IntervalFormEntry => ({
  min_tokens: 0,
  max_tokens: null,
  tier_label: tierLabel,
  input_price: null,
  output_price: null,
  cache_write_price: null,
  cache_read_price: null,
  per_request_price: null,
  sort_order: 0,
})

const videoEntry = (intervals: IntervalFormEntry[] = []): PricingFormEntry => ({
  models: ['videos-mini-480p'],
  billing_mode: 'video',
  input_price: null,
  output_price: null,
  cache_write_price: null,
  cache_read_price: null,
  image_input_price: null,
  image_output_price: null,
  per_request_price: null,
  intervals,
})

describe('channel video pricing controls', () => {
  it('creates the four standard video resolution tiers in order', async () => {
    const wrapper = mount(PricingEntryCard, {
      props: { entry: videoEntry(), platform: 'custom' },
      global: {
        stubs: {
          Icon: true,
          Select: true,
          ModelTagInput: true,
          IntervalRow: defineComponent({ template: '<div />' }),
        },
      },
    })

    const addTier = () => wrapper.findAll('button').find(button => (
      button.text().includes('admin.channels.form.addTier')
    ))

    for (const expected of ['480p', '720p', '1080p', '4k']) {
      const button = addTier()
      if (!button) throw new Error('Add tier button not found')
      await button.trigger('click')
      const updates = wrapper.emitted<PricingFormEntry[]>('update') ?? []
      const updated = updates.at(-1)?.[0]
      expect(updated?.intervals.at(-1)?.tier_label).toBe(expected)
      await wrapper.setProps({ entry: updated })
    }
  })

  it('switches to per-clip billing without carrying over per-second rates and edits resolution-only tiers', async () => {
    const wrapper = mount(PricingEntryCard, {
      props: { entry: { ...videoEntry([emptyInterval('4k')]), per_request_price: 0.1 } },
      global: { stubs: { Icon: true, Select: true, ModelTagInput: true } },
    })
    const selector = wrapper.getComponent(Select)
    expect(selector.props('options')).toContainEqual({ value: 'video_per_request', label: 'admin.channels.billingMode.videoPerRequest' })
    selector.vm.$emit('update:modelValue', 'video_per_request')
    const update = async () => {
      const entry = wrapper.emitted<PricingFormEntry[]>('update')!.at(-1)![0]
      await wrapper.setProps({ entry })
      return entry
    }
    expect(await update()).toMatchObject({ billing_mode: 'video_per_request', per_request_price: null, intervals: [] })
    expect(wrapper.text()).toContain('admin.channels.form.defaultVideoPerRequestPrice')
    expect(wrapper.text()).toContain('admin.channels.form.videoPerRequestTiers')
    const add = wrapper.get('button.pricing-add-button')
    await add.trigger('click')
    expect((await update()).intervals[0].tier_label).toBe('480p')
    const row = wrapper.getComponent(IntervalRow)
    expect(row.findAll('input')).toHaveLength(1)
    expect(row.text()).not.toContain('minTokens')
    expect(row.text()).toContain('admin.channels.form.perRequestPrice')
    await row.get('select').setValue('1080p')
    await update()
    await row.get('input').setValue('0')
    expect((await update()).intervals[0]).toMatchObject({ tier_label: '1080p', per_request_price: '0' })
    await add.trigger('click')
    expect((await update()).intervals[1].tier_label).toBe('480p')
    wrapper.unmount()
  })

  it('accepts zero prices but rejects empty or repeated per-clip tiers', () => {
    const tier = { ...emptyInterval('4k'), per_request_price: 0 }
    const validate = (tiers: IntervalFormEntry[]) => validateIntervals(tiers, 'video_per_request', key => key)
    expect(validate([tier])).toBeNull()
    expect(validate([tier, { ...tier, tier_label: '4K' }])).toContain('videoResolution')
    expect(validate([emptyInterval('720p')])).toContain('videoPriceRequired')
  })

  it('labels video tiers as resolutions and shows all standard placeholders', () => {
    const wrapper = mount(IntervalRow, {
      props: { interval: emptyInterval('480p'), mode: 'video' },
      global: { stubs: { Icon: true } },
    })

    expect(wrapper.text()).toContain('admin.channels.form.resolution')
    expect(wrapper.get('input[type="text"]').attributes('placeholder')).toBe(
      '480p / 720p / 1080p / 4k',
    )
  })
})
