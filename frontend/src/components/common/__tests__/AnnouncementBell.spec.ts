import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import AnnouncementBell from '../AnnouncementBell.vue'
import { useAnnouncementStore } from '@/stores/announcements'

const { markRead, listSnapshot } = vi.hoisted(() => ({
  markRead: vi.fn(),
  listSnapshot: vi.fn(),
}))

vi.mock('@/api', () => ({ announcementsAPI: { markRead, listSnapshot } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true, user: { id: 1 } }) }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    locale: ref('zh-CN'),
    t: (key: string, params?: Record<string, unknown>) => (
      params ? `${key}:${JSON.stringify(params)}` : key
    ),
  }),
}))
vi.mock('@/utils/format', () => ({
  formatRelativeWithDateTime: () => 'now',
  formatRelativeTime: () => 'now',
}))

enableAutoUnmount(afterEach)

const announcement = (overrides: Record<string, unknown> = {}) => ({
  id: 1,
  title: 'Notice',
  content: '## Details\n\nMarkdown body',
  category: 'system',
  notify_mode: 'silent',
  is_pinned: false,
  is_category_pinned: false,
  created_at: '2026-09-15T00:00:00Z',
  updated_at: '2026-09-15T00:00:00Z',
  ...overrides,
})

function setViewport(wide: boolean) {
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    writable: true,
    value: vi.fn().mockImplementation((query: string) => ({
      matches: wide,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(),
    })),
  })
}

function mountBell() {
  return mount(AnnouncementBell, {
    global: { stubs: { Teleport: true, Transition: true, Icon: true } },
  })
}

async function openDialog() {
  const wrapper = mountBell()
  await wrapper.get('[data-testid="announcement-bell"]').trigger('click')
  await flushPromises()
  return wrapper
}

beforeEach(async () => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  vi.spyOn(console, 'error').mockImplementation(() => {})
  localStorage.clear()
  setViewport(true)
  listSnapshot.mockResolvedValue({
    items: [
      announcement({ id: 1, title: 'Global pin', is_pinned: true }),
      announcement({
        id: 2,
        title: 'Pricing pin',
        category: 'pricing',
        is_category_pinned: true,
        created_at: '2026-09-20T00:00:00Z',
      }),
      announcement({ id: 3, title: 'Model update', category: 'model', created_at: '2026-10-05T00:00:00Z' }),
      announcement({ id: 4, title: 'System update', created_at: '2026-10-12T00:00:00Z' }),
    ],
    fetchedAt: Date.now(),
  })
  await useAnnouncementStore().fetchAnnouncements()
})

afterEach(() => {
  vi.restoreAllMocks()
  document.body.style.overflow = ''
})

describe('announcement panel', () => {
  it('shows four category tabs and filters the list to the active board', async () => {
    const wrapper = await openDialog()
    expect(wrapper.get('[data-testid="announcement-tab-all"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="announcement-tab-pricing"]').text()).toContain('announcements.categories.pricing')

    await wrapper.get('[data-testid="announcement-tab-pricing"]').trigger('click')
    expect(wrapper.find('[data-testid="announcement-row-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="announcement-row-3"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="announcement-tab-pricing"]').attributes('aria-selected')).toBe('true')
  })

  it('keeps a global pin on the all board and a board pin on its own board only', async () => {
    const wrapper = await openDialog()
    const globalPin = wrapper.get('[data-testid="announcement-pinned-1"]')
    expect(globalPin.text()).toContain('announcements.globalPinned')
    expect(wrapper.find('[data-testid="announcement-pinned-2"]').exists()).toBe(false)

    await wrapper.get('[data-testid="announcement-tab-system"]').trigger('click')
    expect(wrapper.find('[data-testid="announcement-pinned-1"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="announcement-row-1"]').exists()).toBe(true)

    await wrapper.get('[data-testid="announcement-tab-pricing"]').trigger('click')
    const boardPin = wrapper.get('[data-testid="announcement-pinned-2"]')
    expect(boardPin.text()).toContain('announcements.categoryPinned')

    await wrapper.get('[data-testid="announcement-tab-model"]').trigger('click')
    expect(wrapper.find('[data-testid="announcement-pinned-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="announcement-pinned-2"]').exists()).toBe(false)
  })

  it('never repeats a pinned announcement in the list below it', async () => {
    const wrapper = await openDialog()
    expect(wrapper.get('[data-testid="announcement-pinned-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="announcement-row-1"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="announcement-row-2"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="announcement-row-4"]').exists()).toBe(true)
  })

  it('groups the remaining announcements by month', async () => {
    const wrapper = await openDialog()
    const months = wrapper.findAll('.ann-month').map((node) => node.text())
    expect(months).toEqual(['2026年10月', '2026年9月'])
  })

  it('opens a detail pane on desktop and marks a clicked row as read', async () => {
    markRead.mockResolvedValueOnce(undefined)
    const wrapper = await openDialog()
    expect(wrapper.find('[data-testid="announcement-detail"]').exists()).toBe(true)
    expect(wrapper.find('.markdown-body').exists()).toBe(true)

    await wrapper.get('[data-testid="announcement-row-3"]').trigger('click')
    await flushPromises()
    expect(markRead).toHaveBeenCalledWith(3)
    expect(wrapper.get('[data-testid="announcement-detail"]').text()).toContain('Model update')
    expect(wrapper.get('[data-testid="announcement-row-3"]').classes()).not.toContain('is-unread')
  })

  it('swaps list and detail on mobile and returns with the back button', async () => {
    setViewport(false)
    markRead.mockResolvedValueOnce(undefined)
    const wrapper = await openDialog()
    expect(wrapper.find('[data-testid="announcement-detail"]').exists()).toBe(false)

    await wrapper.get('[data-testid="announcement-row-4"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ann-dialog').classes()).toContain('is-detail')
    expect(wrapper.get('[data-testid="announcement-detail"]').text()).toContain('System update')

    await wrapper.get('.ann-back').trigger('click')
    expect(wrapper.get('.ann-dialog').classes()).not.toContain('is-detail')
    expect(wrapper.find('[data-testid="announcement-detail"]').exists()).toBe(false)
  })

  it('marks every announcement read and disables the action afterwards', async () => {
    markRead.mockResolvedValue(undefined)
    const wrapper = await openDialog()
    expect(wrapper.get('[data-testid="announcement-mark-all"]').attributes('disabled')).toBeUndefined()

    await wrapper.get('[data-testid="announcement-mark-all"]').trigger('click')
    await flushPromises()
    expect(markRead).toHaveBeenCalledTimes(4)
    expect(useAnnouncementStore().unreadCount).toBe(0)
    expect(wrapper.get('[data-testid="announcement-mark-all"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('.ann-foot-count').text()).toContain('announcements.totalCount')
  })

  it('drops the unread-only toggle and the horizontal pinned strip', async () => {
    const wrapper = await openDialog()
    expect(wrapper.find('[data-testid="announcement-unread-only"]').exists()).toBe(false)
    expect(wrapper.find('.ann-pinned-track').exists()).toBe(false)
    expect(wrapper.find('.ann-capsules').exists()).toBe(false)
  })
})
