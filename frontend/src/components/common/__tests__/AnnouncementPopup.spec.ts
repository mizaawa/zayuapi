import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import AnnouncementPopup from '../AnnouncementPopup.vue'
import { useAnnouncementStore } from '@/stores/announcements'

const announcementMarkdownStyles = readFileSync(
  resolve(process.cwd(), 'src/styles/announcement-markdown.css'),
  'utf8',
)

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

const announcement = {
  id: 1,
  title: 'Preview announcement',
  content: '## Preview heading\n\n<div>HTML content</div><script>window.__xss = true</script>',
  status: 'draft' as const,
  notify_mode: 'popup' as const,
  targeting: { any_of: [] },
  created_at: '2026-07-24T07:30:00Z',
  updated_at: '2026-07-24T07:30:00Z',
}

describe('AnnouncementPopup', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    document.body.innerHTML = ''
    document.body.style.overflow = ''
  })

  it('renders mixed Markdown and HTML inside the shared styled container', async () => {
    const store = useAnnouncementStore()
    store.currentPopup = {
      id: 1,
      title: 'Mixed content announcement',
      content: [
        '## Markdown heading',
        '',
        '<div><h3>HTML heading</h3><ul><li>HTML list item</li></ul></div>',
        '',
        '<table><thead><tr><th>Status</th></tr></thead><tbody><tr><td>OK</td></tr></tbody></table>',
        '<script>window.__announcementXss = true</script>',
      ].join('\n'),
      notify_mode: 'popup',
      created_at: '2026-07-24T07:30:00Z',
      updated_at: '2026-07-24T07:30:00Z',
    }

    const wrapper = mount(AnnouncementPopup)
    await wrapper.vm.$nextTick()

    const content = document.body.querySelector('.markdown-body')
    expect(content?.querySelector('h2')?.textContent).toBe('Markdown heading')
    expect(content?.querySelector('h3')?.textContent).toBe('HTML heading')
    expect(content?.querySelector('li')?.textContent).toBe('HTML list item')
    expect(content?.querySelector('table td')?.textContent).toBe('OK')
    expect(content?.querySelector('script')).toBeNull()

    wrapper.unmount()
  })

  it.each(['h2', 'h3', 'ul', 'li', 'blockquote', 'table', 'th', 'td', 'code'])(
    'loads a shared style rule for mixed-content <%s> elements',
    (element) => {
      expect(announcementMarkdownStyles).toContain(`.markdown-body ${element}`)
    },
  )

  it('previews an admin announcement without marking it as read', async () => {
    const store = useAnnouncementStore()
    const dismissPopup = vi.spyOn(store, 'dismissPopup')
    const wrapper = mount(AnnouncementPopup, {
      props: {
        announcement,
        preview: true,
      },
    })

    expect(document.body.textContent).toContain('Preview announcement')
    expect(document.body.querySelector('.markdown-body h2')?.textContent).toBe('Preview heading')
    expect(document.body.querySelector('.markdown-body script')).toBeNull()
    expect(document.body.textContent).toContain('common.close')

    const dismissButton = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="announcement-popup-dismiss"]',
    )
    dismissButton?.click()
    await wrapper.vm.$nextTick()

    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(dismissPopup).not.toHaveBeenCalled()

    await wrapper.setProps({ announcement: null })
    expect(document.body.style.overflow).toBe('')
    wrapper.unmount()
  })

  it('labels pinned announcements in both automatic popups and admin previews', async () => {
    const store = useAnnouncementStore()
    store.currentPopup = { ...announcement, is_pinned: true }
    const wrapper = mount(AnnouncementPopup)

    expect(document.body.querySelector('[data-testid="announcement-pinned"]')?.textContent).toContain('announcements.globalPinned')

    await wrapper.setProps({ preview: true, announcement: { ...announcement, is_pinned: false } })
    expect(document.body.querySelector('[data-testid="announcement-pinned"]')).toBeNull()

    await wrapper.setProps({ announcement: { ...announcement, is_pinned: true } })
    expect(document.body.querySelector('[data-testid="announcement-pinned"]')).not.toBeNull()
    wrapper.unmount()
  })

  it.each([
    { is_pinned: true, is_category_pinned: false },
    { is_pinned: false, is_category_pinned: true },
    { is_pinned: true, is_category_pinned: true },
  ])('only offers the single receipt for pinned popups: %o', (pins) => {
    useAnnouncementStore().currentPopup = { ...announcement, ...pins }
    const wrapper = mount(AnnouncementPopup)
    expect(document.body.querySelector('[data-testid="announcement-popup-mark-all"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="announcement-popup-dismiss"]')?.textContent).toContain('announcements.confirmRead')
    wrapper.unmount()
  })

  it('labels the single receipt separately and never exposes the bulk action in preview', async () => {
    const store = useAnnouncementStore()
    store.currentPopup = announcement
    const bulk = vi.spyOn(store, 'markAllAsRead').mockResolvedValue()
    const wrapper = mount(AnnouncementPopup)
    expect(document.body.querySelector('[data-testid="announcement-popup-dismiss"]')?.textContent).toContain('announcements.confirmRead')
    const markAll = document.body.querySelector<HTMLButtonElement>('[data-testid="announcement-popup-mark-all"]')!
    expect(markAll.classList.contains('btn-secondary')).toBe(true)
    markAll.click()
    await wrapper.vm.$nextTick()
    expect(bulk).toHaveBeenCalledOnce()
    await wrapper.setProps({ preview: true, announcement })
    expect(document.body.querySelector('[data-testid="announcement-popup-mark-all"]')).toBeNull()
    expect(document.body.querySelector('[data-testid="announcement-popup-dismiss"]')?.textContent).toContain('common.close')
    wrapper.unmount()
  })

  it('keeps the existing user popup dismissal behavior', async () => {
    const store = useAnnouncementStore()
    store.currentPopup = announcement
    const dismissPopup = vi.spyOn(store, 'dismissPopup').mockResolvedValue()
    const wrapper = mount(AnnouncementPopup)

    const dismissButton = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="announcement-popup-dismiss"]',
    )
    dismissButton?.click()
    await wrapper.vm.$nextTick()

    expect(dismissPopup).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('close')).toBeUndefined()
    wrapper.unmount()
  })

  it('restores scrolling after a global popup closes without an announcement bell', async () => {
    const store = useAnnouncementStore()
    store.currentPopup = announcement
    const wrapper = mount(AnnouncementPopup)
    expect(document.body.style.overflow).toBe('hidden')

    store.currentPopup = null
    await wrapper.vm.$nextTick()
    expect(document.body.style.overflow).toBe('')
    wrapper.unmount()
  })

  it('preserves the scroll lock of a dialog underneath the announcement', async () => {
    document.body.style.overflow = 'hidden'
    const wrapper = mount(AnnouncementPopup, { props: { announcement, preview: true } })
    await wrapper.setProps({ announcement: null })
    expect(document.body.style.overflow).toBe('hidden')
    wrapper.unmount()
  })
})
