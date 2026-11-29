import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import AnnouncementBell from '../AnnouncementBell.vue'
import { useAnnouncementStore } from '@/stores/announcements'

const { markRead, listSnapshot, showError, showSuccess } = vi.hoisted(() => ({
  markRead: vi.fn(), listSnapshot: vi.fn(), showError: vi.fn(), showSuccess: vi.fn(),
}))

vi.mock('@/api', () => ({ announcementsAPI: { markRead, listSnapshot } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true, user: { id: 1 } }) }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({
  useI18n: () => ({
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
  created_at: '2026-09-30T00:00:00Z',
  updated_at: '2026-09-30T00:00:00Z',
  ...overrides,
})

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
  listSnapshot.mockResolvedValue({
    items: [
      announcement({ id: 1, is_pinned: true, is_category_pinned: true }),
      announcement({ id: 2, category: 'pricing', title: 'Price update', is_category_pinned: true }),
      announcement({ id: 3, category: 'model', title: 'Model update' }),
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
  it('groups announcements by capsule and marks unread counts', async () => {
    const wrapper = await openDialog()
    expect(wrapper.get('[data-testid="announcement-tab-all"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('[data-testid="announcement-tab-pricing"]').text()).toContain('announcements.categories.pricing')

    await wrapper.get('[data-testid="announcement-tab-pricing"]').trigger('click')
    expect(wrapper.find('[data-testid="announcement-row-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="announcement-row-2"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="announcement-row-3"]').exists()).toBe(false)
  })

  it('shows both pin scopes and a horizontally scrollable pinned strip', async () => {
    const wrapper = await openDialog()
    const pinned = wrapper.get('[data-testid="announcement-pinned-1"]')
    expect(pinned.text()).toContain('announcements.globalPinned')
    expect(pinned.text()).toContain('announcements.categoryPinned')
    expect(wrapper.get('[data-testid="announcement-pinned-2"]').text()).toContain('announcements.categoryPinned')
    wrapper.unmount()
  })

  it('filters to unread only and shows the empty state when nothing matches', async () => {
    markRead.mockResolvedValue(undefined)
    const wrapper = await openDialog()
    await wrapper.get('[data-testid="announcement-mark-all"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="announcement-unread-only"]').trigger('click')
    expect(wrapper.find('[data-testid="announcement-row-1"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="announcement-empty-unread"]').exists()).toBe(true)
  })

  it('keeps a failed read confirmation open and only reports success after retry', async () => {
    markRead.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(undefined)
    const wrapper = await openDialog()
    await wrapper.get('[data-testid="announcement-row-1"]').trigger('click')

    await wrapper.get('[data-testid="announcement-mark-one"]').trigger('click')
    await flushPromises()
    expect(showSuccess).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalled()
    expect(wrapper.find('.markdown-body').exists()).toBe(true)
    expect(useAnnouncementStore().unreadCount).toBe(3)

    await wrapper.get('[data-testid="announcement-mark-one"]').trigger('click')
    await flushPromises()
    expect(showSuccess).toHaveBeenCalledWith('announcements.markedAsRead')
    expect(useAnnouncementStore().unreadCount).toBe(2)
    expect(wrapper.find('.markdown-body').exists()).toBe(true)
  })

  it('marks everything read with the one-click action', async () => {
    markRead.mockResolvedValue(undefined)
    const wrapper = await openDialog()
    await wrapper.get('[data-testid="announcement-mark-all"]').trigger('click')
    await flushPromises()
    expect(markRead).toHaveBeenCalledTimes(3)
    expect(useAnnouncementStore().unreadCount).toBe(0)
    expect(showSuccess).toHaveBeenCalledWith('announcements.allMarkedAsRead')
  })
})
