import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

import Select from '@/components/common/Select.vue'
import { VIDEO_RESOLUTIONS } from '@/constants/channel'
import { formIntervalsToAPI, validateIntervals, validatePricingTiers } from '../types'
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
  it.each(['video', 'video_per_request'] as const)('edits optional reference video counts after audio for %s', async billing_mode => {
    const wrapper = mount(PricingEntryCard, {
      props: { entry: { ...videoEntry(), billing_mode, per_request_price: 1, media_limits: { max_images: 1, max_audios: 0 } } },
      global: { stubs: { Icon: true, Select: true, ModelTagInput: true } },
    })
    const fields = wrapper.findAll('[data-limit]').map(el => el.attributes('data-limit'))
    expect(fields).toEqual(['max_images', 'max_audios', 'max_videos', ...(billing_mode === 'video' ? ['min_seconds', 'max_seconds'] : [])])
    const input = wrapper.get<HTMLInputElement>('[data-limit="max_videos"]')
    expect(input.element.value).toBe('')
    for (const value of ['0', '2', '-1', '1.5', '2147483648', '']) {
      await input.setValue(value)
      const updated = wrapper.emitted<PricingFormEntry[]>('update')!.at(-1)![0]
      expect(updated.media_limits).toEqual({ max_images: 1, max_audios: 0, max_videos: value === '' ? undefined : Number(value) })
      expect(validatePricingTiers(updated, key => key)).toBe(['-1', '1.5', '2147483648'].includes(value) ? 'admin.channels.form.invalidMediaLimit' : null)
      await wrapper.setProps({ entry: updated })
    }
    wrapper.unmount()
  })

  it('accepts an optional inclusive duration floor and refuses invalid bounds', async () => {
    const wrapper = mount(PricingEntryCard, {
      props: { entry: { ...videoEntry(), per_request_price: 1, media_limits: { max_seconds: 5 } } },
      global: { stubs: { Icon: true, Select: true, ModelTagInput: true } },
    })
    const input = wrapper.get<HTMLInputElement>('[data-limit="min_seconds"]')
    expect(input.element.value).toBe('')
    for (const [value, error] of [['2', null], ['5', null], ['6', 'invalidDurationBounds'], ['-1', 'invalidMediaLimit'], ['1.5', 'invalidMediaLimit'], ['', null]] as const) {
      await input.setValue(value)
      const updated = wrapper.emitted<PricingFormEntry[]>('update')!.at(-1)![0]
      expect(updated.media_limits?.min_seconds).toBe(value === '' ? undefined : Number(value))
      expect(validatePricingTiers(updated, key => key)).toBe(error ? `admin.channels.form.${error}` : null)
      await wrapper.setProps({ entry: updated })
    }
  })

  it('creates the standard video resolution tiers in order', async () => {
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

    for (const expected of VIDEO_RESOLUTIONS) {
      const button = addTier()
      if (!button) throw new Error('Add tier button not found')
      await button.trigger('click')
      const updates = wrapper.emitted<PricingFormEntry[]>('update') ?? []
      const updated = updates.at(-1)?.[0]
      expect(updated?.intervals.at(-1)?.tier_label).toBe(expected)
      await wrapper.setProps({ entry: updated })
    }
  })

  it('switches to per-clip billing without carrying over per-second rates and edits resolution/duration tiers', async () => {
    const wrapper = mount(PricingEntryCard, {
      props: { entry: { ...videoEntry([emptyInterval('4k')]), per_request_price: 0.1, media_limits: { min_seconds: 3, max_seconds: 6, max_videos: 1 } } },
      global: { stubs: { Icon: true, Teleport: true, ModelTagInput: true } },
    })
    const selector = wrapper.getComponent(Select)
    expect(selector.props('options')).toContainEqual({ value: 'video_per_request', label: 'admin.channels.billingMode.videoPerRequest' })
    selector.vm.$emit('update:modelValue', 'video_per_request')
    const update = async () => {
      const entry = wrapper.emitted<PricingFormEntry[]>('update')!.at(-1)![0]
      await wrapper.setProps({ entry })
      return entry
    }
    const clip = await update()
    expect(clip).toMatchObject({ billing_mode: 'video_per_request', per_request_price: null, intervals: [] })
    expect(JSON.parse(JSON.stringify(clip.media_limits))).toEqual({ max_videos: 1 })
    expect(wrapper.text()).toContain('admin.channels.form.defaultVideoPerRequestPrice')
    expect(wrapper.text()).toContain('admin.channels.form.videoPerRequestTiers')
    const add = wrapper.get('button.pricing-add-button')
    await add.trigger('click')
    expect((await update()).intervals[0].tier_label).toBe('480p')
    const row = wrapper.getComponent(IntervalRow)
    expect(row.find('select').exists()).toBe(false)
    expect(row.findAll('.interval-label').map(label => label.text().split(' ')[0])).toEqual(
      ['resolution', 'startSeconds', 'endSeconds', 'perRequestPrice'].map(key => 'admin.channels.form.' + key))
    await row.get('button[aria-haspopup="listbox"]').trigger('click')
    const options = row.findAll('[role="option"]')
    expect(options.map(option => option.text())).toEqual([...VIDEO_RESOLUTIONS])
    await options.find(option => option.text() === '1080p')!.trigger('click')
    await update()
    const [start, end, price] = row.findAll('input[type="number"]')
    await start.setValue('1.5')
    expect((await update()).intervals[0].start_seconds).toBe(1.5) // never truncate into a valid tier
    await start.setValue('1'); await update()
    await end.setValue('5'); await update()
    await price.setValue('0')
    expect((await update()).intervals[0]).toMatchObject({ tier_label: '1080p', start_seconds: 1, end_seconds: 5, per_request_price: '0' })
    await add.trigger('click')
    expect((await update()).intervals[1].tier_label).toBe('480p')
    wrapper.unmount()
  })

  it('can add another range after every standard resolution is in use', async () => {
    const entry = { ...videoEntry(VIDEO_RESOLUTIONS.map(label => emptyInterval(label))), billing_mode: 'video_per_request' as const }
    const wrapper = mount(PricingEntryCard, { props: { entry }, global: { stubs: { Select: true, ModelTagInput: true, Icon: true } } })
    await wrapper.get('button.pricing-add-button').trigger('click')
    expect(wrapper.emitted<PricingFormEntry[]>('update')!.at(-1)![0].intervals).toHaveLength(VIDEO_RESOLUTIONS.length + 1)
    wrapper.unmount()
  })

  const tier = (start?: number | null, end?: number | null, label = '4k'): IntervalFormEntry => ({
    ...emptyInterval(label), start_seconds: start, end_seconds: end, per_request_price: 0,
  })
  const validate = (...tiers: IntervalFormEntry[]) => validateIntervals(tiers, 'video_per_request', key => key)

  it('accepts legacy tiers, exact lengths and disjoint ranges in any order for the same resolution', () => {
    expect(validate(tier(null, null))).toBeNull()
    expect(validate(tier(2147483647, 2147483647))).toBeNull()
    expect(validate(tier(6, 6, '4K'), tier(1, 5), tier(9, 12), tier(1, 5, '720p'), tier(null, null, '480p'))).toBeNull()
    expect(validate(emptyInterval('720p'))).toContain('videoPriceRequired')
    expect(validate(tier(1, 2, 'auto'))).toContain('videoResolution')
  })

  it.each([
    [1, null], [null, 1], [0, 1], [-1, 3], [1.5, 3], [1, 2.5], [6, 5], [1, Infinity], [1, 2147483648],
  ])('rejects invalid duration bounds [%s, %s]', (start, end) => {
    expect(validate(tier(start, end))).toContain('videoDuration')
  })

  it('rejects inclusive overlaps, containment and mixing a universal tier in either order', () => {
    for (const [a, b] of [[tier(1, 5), tier(5, 10, '4K')], [tier(2, 3), tier(1, 8)], [tier(), tier(2, 3)], [tier(), tier()]]) {
      expect(validate(a, b)).toContain('videoDurationConflict')
      expect(validate(b, a)).toContain('videoDurationConflict')
    }
  })

  it('does not send clip bounds in a per-second payload', () => {
    const [iv] = formIntervalsToAPI([tier(1, 5)], 'video')
    expect(iv).not.toHaveProperty('start_seconds')
    expect(iv).not.toHaveProperty('end_seconds')
  })

  it('labels video tiers as resolutions and offers all standard options without token bounds', () => {
    const wrapper = mount(IntervalRow, {
      props: { interval: emptyInterval('480p'), mode: 'video' },
      global: { stubs: { Icon: true } },
    })

    expect(wrapper.text()).toContain('admin.channels.form.resolution')
    expect(wrapper.getComponent(Select).props('options').map(o => o.value)).toEqual([...VIDEO_RESOLUTIONS])
    expect(wrapper.findAll('input[type="number"]')).toHaveLength(1)
  })
})
