import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import WorkbenchDock from '../WorkbenchDock.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ sidebarCollapsed: false }) }))

function render(kind: 'image' | 'video', mobile: boolean) {
  const media = Object.assign(new EventTarget(), { matches: mobile })
  vi.stubGlobal('matchMedia', () => media)
  const wrapper = mount(WorkbenchDock, {
    attachTo: document.body,
    props: { kind, modelValue: 'tasks', unfinishedCount: 2, tutorialUrl: '/guide', documentationUrl: '/docs' }
  })
  return { wrapper, media }
}

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = '' })

describe('workbench dock', () => {
  it.each(['image', 'video'] as const)('folds and unfolds the %s controls without changing the tab or focus', async kind => {
    const { wrapper } = render(kind, true)
    const toggle = wrapper.get<HTMLButtonElement>('.dock-toggle')
    toggle.element.focus()
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[role="tablist"]').findAll('a')).toHaveLength(0)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-label')).toBe('common.expandWorkbenchMenu')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(wrapper.get('.dock-items').attributes('aria-hidden')).toBe('true')
    expect(wrapper.get('.dock-items').element.hasAttribute('inert')).toBe(true)
    await toggle.trigger('click')
    expect(wrapper.get('.dock-items').element.hasAttribute('inert')).toBe(false)
    expect(wrapper.get('.dock-items').attributes('aria-hidden')).toBeUndefined()
    expect(wrapper.findAll('a')).toHaveLength(2)
    expect(wrapper.get('[aria-selected="true"]').text()).toContain(`${kind}Workbench.tasks`)
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(document.activeElement).toBe(toggle.element)
    wrapper.unmount()
  })

  it('activates a stationary touch without a synthetic click, but not a swipe', async () => {
    const { wrapper } = render('image', true)
    const toggle = wrapper.get('.dock-toggle')
    const point = { clientX: 20, clientY: 20 }
    const sendTouch = async (name: string, touches: typeof point[], changedTouches = touches) => {
      const event = Object.assign(new Event(name, { bubbles: true, cancelable: true }), { touches, changedTouches })
      toggle.element.dispatchEvent(event)
      await nextTick()
      return event.defaultPrevented
    }
    await sendTouch('touchstart', [point])
    await sendTouch('touchmove', [{ clientX: 20, clientY: 50 }])
    expect(await sendTouch('touchend', [], [point])).toBe(false)
    expect(toggle.attributes('aria-expanded')).toBe('true')
    await sendTouch('touchstart', [point])
    expect(await sendTouch('touchend', [], [point])).toBe(true)
    expect(toggle.attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
  })

  it('exposes the entire menu on desktop even when resized from a folded phone', async () => {
    const { wrapper, media } = render('image', true)
    await wrapper.get('.dock-toggle').trigger('click')
    media.matches = false
    media.dispatchEvent(Object.assign(new Event('change'), { matches: false }))
    await nextTick()
    expect(wrapper.find('.dock-toggle').exists()).toBe(false)
    expect(wrapper.get('.dock-items').element.hasAttribute('inert')).toBe(false)
    expect(wrapper.get('#tasks-tab').attributes('aria-selected')).toBe('true')
    await wrapper.get('#tasks-tab').trigger('keydown', { key: 'Home' })
    expect(wrapper.emitted('update:modelValue')).toEqual([['workbench']])
    expect(document.activeElement).toBe(wrapper.get('#workbench-tab').element)
    wrapper.unmount()
  })
})
