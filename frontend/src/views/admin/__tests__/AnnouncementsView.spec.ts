import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Announcement } from '@/types'
import AnnouncementsView from '@/views/admin/AnnouncementsView.vue'

const { listAnnouncements, togglePin, toggleCategoryPin, stats, showSuccess, showError } = vi.hoisted(() => ({
  listAnnouncements: vi.fn(),
  togglePin: vi.fn(),
  toggleCategoryPin: vi.fn(),
  stats: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    announcements: {
      list: listAnnouncements,
      togglePin,
      toggleCategoryPin,
      stats,
    },
    groups: { getAll: vi.fn().mockResolvedValue([]) },
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError }),
}))

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))

function announcement(
  id: number,
  isPinned = false,
  category: Announcement['category'] = 'system',
  boardPinned = false,
): Announcement {
  return {
    id,
    title: `Announcement ${id}`,
    content: 'Announcement content',
    category,
    status: 'active',
    notify_mode: 'popup',
    is_pinned: isPinned,
    is_category_pinned: boardPinned,
    read_count: id * 2,
    targeting: {},
    created_at: '2026-09-28T00:00:00Z',
    updated_at: '2026-09-28T00:00:00Z',
  }
}

function page(items: Announcement[]) {
  return { items, total: items.length, page: 1, page_size: 20, pages: 1 }
}

function mountView() {
  return mount(AnnouncementsView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        Select: true,
        Pagination: true,
        BaseDialog: true,
        ConfirmDialog: true,
        AnnouncementReadStatusDialog: true,
        AnnouncementPopup: true,
        AnnouncementEditor: true,
      },
    },
  })
}

beforeEach(() => {
  localStorage.clear()
  vi.clearAllMocks()
  listAnnouncements.mockResolvedValue(page([announcement(1, true), announcement(2)]))
  stats.mockResolvedValue({
    total: 2,
    by_category: { system: 2 },
    by_status: { active: 2 },
    global_pinned: 1,
    category_pinned: 0,
  })
})

describe('AnnouncementsView global pin action', () => {
  it('renders the full formatted body in the card above its metadata', async () => {
    const content = 'Paragraph. '.repeat(80) + '\n\n**last paragraph**'
    listAnnouncements.mockResolvedValue(page([{ ...announcement(1), content }]))
    const wrapper = mountView()
    await flushPromises()
    const body = wrapper.get('.adm-ann-card-body')
    expect(body.get('strong').text()).toBe('last paragraph')
    expect(body.element.nextElementSibling?.classList.contains('adm-ann-card-facts')).toBe(true)
    wrapper.unmount()
  })

  it('replaces the previous pin, updates both controls, and reports the replacement', async () => {
    togglePin.mockResolvedValue({ announcement: announcement(2, true), replaced_announcement_id: 1 })
    listAnnouncements
      .mockResolvedValueOnce(page([announcement(1, true), announcement(2)]))
      .mockResolvedValueOnce(page([announcement(1), announcement(2, true)]))
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="announcement-pin-1"]').attributes('aria-pressed')).toBe('true')
    await wrapper.get('[data-testid="announcement-pin-2"]').trigger('click')
    await flushPromises()

    expect(togglePin).toHaveBeenCalledWith(2)
    expect(wrapper.get('[data-testid="announcement-pin-1"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="announcement-pin-2"]').attributes('aria-pressed')).toBe('true')
    expect(showSuccess).toHaveBeenCalledWith('admin.announcements.pinGlobalReplaced')
    wrapper.unmount()
  })

  it('unpins the selected announcement and reports success', async () => {
    togglePin.mockResolvedValue({ announcement: announcement(1) })
    listAnnouncements
      .mockResolvedValueOnce(page([announcement(1, true)]))
      .mockResolvedValueOnce(page([announcement(1)]))
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="announcement-pin-1"]').trigger('click')
    await flushPromises()

    expect(togglePin).toHaveBeenCalledWith(1)
    expect(wrapper.get('[data-testid="announcement-pin-1"]').attributes('aria-pressed')).toBe('false')
    expect(showSuccess).toHaveBeenCalledWith('admin.announcements.unpinGlobalSuccess')
    wrapper.unmount()
  })

  it('disables every global pin control while an update is in flight', async () => {
    let resolvePin!: (value: { announcement: Announcement }) => void
    togglePin.mockImplementationOnce(() => new Promise(resolve => { resolvePin = resolve }))
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="announcement-pin-2"]').trigger('click')
    expect(wrapper.get('[data-testid="announcement-pin-1"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="announcement-pin-2"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="announcement-pin-1"]').trigger('click')
    expect(togglePin).toHaveBeenCalledTimes(1)

    resolvePin({ announcement: announcement(2, true) })
    await flushPromises()
    expect(wrapper.get('[data-testid="announcement-pin-2"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('preserves current pin state and reports a failed update', async () => {
    togglePin.mockRejectedValueOnce({ response: { data: { detail: 'Pin failed' } } })
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="announcement-pin-2"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="announcement-pin-1"]').attributes('aria-pressed')).toBe('true')
    expect(showError).toHaveBeenCalledWith('Pin failed')
    expect(showSuccess).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
describe('AnnouncementsView board pin action', () => {
  it('pins a board slot and reports replacement within the same category', async () => {
    const first = announcement(1, false, 'pricing', true)
    const second = announcement(2, false, 'pricing', false)
    listAnnouncements
      .mockResolvedValueOnce(page([first, second]))
      .mockResolvedValueOnce(page([announcement(1, false, 'pricing', false), announcement(2, false, 'pricing', true)]))
    toggleCategoryPin.mockResolvedValue({ announcement: announcement(2, false, 'pricing', true), replaced_announcement_id: 1 })
    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="announcement-category-pin-2"]').trigger('click')
    await flushPromises()

    expect(toggleCategoryPin).toHaveBeenCalledWith(2)
    expect(showSuccess).toHaveBeenCalledWith('admin.announcements.pinCategoryReplaced')
    expect(wrapper.get('[data-testid="announcement-category-pin-1"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-testid="announcement-category-pin-2"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="announcement-pin-1"]').attributes('aria-pressed')).toBe('false')
    wrapper.unmount()
  })

  it('renders category counts and switches the capsule filter', async () => {
    stats.mockResolvedValue({
      total: 5,
      by_category: { system: 2, pricing: 2, model: 1 },
      by_status: { active: 5 },
      global_pinned: 1,
      category_pinned: 1,
    })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[data-testid="announcement-filter-pricing"]').text()).toContain('2')

    await wrapper.get('[data-testid="announcement-filter-model"]').trigger('click')
    await flushPromises()
    const lastCall = listAnnouncements.mock.calls.at(-1)!
    expect(lastCall[2]).toMatchObject({ category: 'model' })
    wrapper.unmount()
  })
})
