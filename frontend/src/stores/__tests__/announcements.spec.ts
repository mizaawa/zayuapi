import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import { useAnnouncementStore } from '@/stores/announcements'
import type { UserAnnouncement } from '@/types'

const api = vi.hoisted(() => ({ list: vi.fn(), markRead: vi.fn(), serverTime: null as number | null }))
vi.mock('@/api', () => ({
  announcementsAPI: {
    listSnapshot: async () => ({ items: await api.list(), fetchedAt: api.serverTime ?? Date.now() }),
    markRead: api.markRead,
  }
}))
const auth = reactive({ isAuthenticated: true, user: { id: 1 } as { id: number } | null })
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))

const FIRST_VISIT = '2026-09-28T10:00:00.000Z'
const OLD_REVISION = '2026-09-01T10:00:00.000Z'
const NEW_REVISION = '2026-09-28T11:00:00.000Z'
const CACHE_KEY = 'announcement_popup_state_v1:1'

function announcement(id: number, overrides: Partial<UserAnnouncement> = {}): UserAnnouncement {
  return {
    id, title: `Announcement ${id}`, content: 'Content', notify_mode: 'popup',
    created_at: OLD_REVISION, updated_at: OLD_REVISION, ...overrides
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => { resolve = done })
  return { resolve, promise }
}

describe('announcement popup delivery', () => {
  let store: ReturnType<typeof useAnnouncementStore>

  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(FIRST_VISIT)
    vi.clearAllMocks()
    api.serverTime = null
    localStorage.clear()
    auth.isAuthenticated = true
    auth.user = { id: 1 }
    setActivePinia(createPinia())
    store = useAnnouncementStore()
    api.markRead.mockResolvedValue({ message: 'ok' })
    api.list.mockResolvedValue([])
  })

  afterEach(() => {
    store.reset()
    store.$dispose()
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  function refreshBrowser() {
    store.reset()
    store.$dispose()
    setActivePinia(createPinia())
    store = useAnnouncementStore()
  }

  it('displays the entire eligible first visit in tier order, without duplicating pins or losing history', async () => {
    api.list.mockResolvedValue([
      announcement(5),
      announcement(10, { category: 'pricing', is_category_pinned: true, notify_mode: 'silent', read_at: OLD_REVISION }),
      announcement(90, { category: 'model', is_category_pinned: true }),
      announcement(99, { notify_mode: 'silent' }),
      announcement(30, { read_at: OLD_REVISION }),
      announcement(90, { category: 'model', is_pinned: true }),
      announcement(6, { category: 'system', is_category_pinned: true }),
      announcement(9),
    ])
    await store.fetchAnnouncements()
    expect(store.currentPopup).toMatchObject({ id: 90, is_pinned: true, is_category_pinned: true })
    expect(store.announcements.map(a => a.id)).toEqual([5, 10, 90, 99, 30, 6, 9])
    expect(store.categoryCounts.model).toBe(1)

    const ordered = [90, 10, 6, 5, 9]
    for (const [index, id] of ordered.entries()) {
      expect(store.currentPopup?.id).toBe(id)
      expect(store.queuedPopupCount).toBe(ordered.length - index - 1)
      await store.dismissPopup()
      await vi.advanceTimersByTimeAsync(300)
    }
    expect(store.unreadCount).toBe(1) // The ordinary silent announcement stays in history.
    await store.fetchAnnouncements(true)
    expect(store.currentPopup).toBeNull()
  })

  it('resumes the pending first-visit tiers after refresh and marks each ID only once', async () => {
    const both = announcement(4, { is_pinned: true, is_category_pinned: true })
    api.list.mockResolvedValue([announcement(1), announcement(2, { notify_mode: 'silent' }),
      announcement(3, { is_category_pinned: true, notify_mode: 'silent' }), both, both, announcement(5)])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(4)
    expect(store.queuedPopupCount).toBe(3)
    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(3)
    await store.dismissPopup()
    await vi.advanceTimersByTimeAsync(300)
    expect(store.currentPopup?.id).toBe(1)
    await store.markAllAsRead()
    expect(api.markRead.mock.calls.map(([id]) => id).sort()).toEqual([1, 2, 3, 4, 5])
    expect(store.unreadCount).toBe(0)
    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup).toBeNull()
    expect(store.queuedPopupCount).toBe(0)
  })

  it('shows the first pinned announcement even if silent and already read', async () => {
    api.list.mockResolvedValue([announcement(1, {
      is_pinned: true, notify_mode: 'silent', read_at: OLD_REVISION
    })])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
  })

  it('shows an unread regular popup once when there is no pin', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
    expect(localStorage.getItem(CACHE_KEY)).not.toBeNull()

    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup).toBeNull()
    expect(store.announcements.map((item) => item.id)).toEqual([1])
  })

  it('does not repeat a displayed pin on refresh even when it was not dismissed', async () => {
    api.list.mockResolvedValue([announcement(1, { is_pinned: true })])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup).toBeNull()
    expect(api.markRead).not.toHaveBeenCalled()
  })

  it('preserves pending new announcements across refresh without repeating displayed versions', async () => {
    await store.fetchAnnouncements()
    vi.setSystemTime(NEW_REVISION)
    api.list.mockResolvedValue([announcement(2, { updated_at: NEW_REVISION }), announcement(3, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.id).toBe(2)

    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(3)
    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup).toBeNull()
  })

  it('automatically shows edited announcements once per version regardless of server read status', async () => {
    api.list.mockResolvedValue([announcement(1, { read_at: OLD_REVISION })])
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(1, { read_at: OLD_REVISION, updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.updated_at).toBe(NEW_REVISION)
    expect(api.markRead).not.toHaveBeenCalled()

    refreshBrowser()
    await store.fetchAnnouncements()
    expect(store.currentPopup).toBeNull()
  })

  it('detects edits to known announcements even if the client clock is ahead of the server', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    const edited = '2026-09-27T10:00:00.000Z'
    api.list.mockResolvedValue([announcement(1, { updated_at: edited })])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.updated_at).toBe(OLD_REVISION)
    await store.dismissPopup()
    await vi.advanceTimersByTimeAsync(300)
    expect(store.currentPopup).toMatchObject({ id: 1, updated_at: edited })
    expect(store.currentPopup?.read_at).toBeUndefined()
  })

  it('does not requeue an already displayed revision if a newer queued edit disappears', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(1, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    expect(store.queuedPopupCount).toBe(1)
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.updated_at).toBe(OLD_REVISION)
    expect(store.queuedPopupCount).toBe(0)
  })

  it('does not lose an edited pending revision on reload when its timestamp is behind the visit clock', async () => {
    api.list.mockResolvedValue([announcement(1), announcement(2)])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
    refreshBrowser()
    const edited = '2026-09-27T10:00:00.000Z'
    api.list.mockResolvedValue([announcement(1), announcement(2, { updated_at: edited, read_at: OLD_REVISION })])
    await store.fetchAnnouncements()
    expect(store.currentPopup).toMatchObject({ id: 2, updated_at: edited })
    expect(store.queuedPopupCount).toBe(0)
  })

  it('uses the server snapshot time to detect new announcements when the browser clock is ahead', async () => {
    api.serverTime = Date.parse('2026-09-28T09:00:00.000Z')
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(2, { updated_at: '2026-09-28T09:30:00.000Z' })])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.id).toBe(2)
  })

  it('does not automatically show new or edited silent announcements', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
    await store.dismissPopup()
    api.list.mockResolvedValue([
      announcement(1, { notify_mode: 'silent', updated_at: NEW_REVISION }),
      announcement(2, { is_category_pinned: true, notify_mode: 'silent', updated_at: NEW_REVISION })
    ])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup).toBeNull()
    expect(store.announcements).toHaveLength(2)
  })

  it('keeps newly visible historical announcements and pin-only changes from triggering popups', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
    await store.dismissPopup()
    api.list.mockResolvedValue([announcement(1, { is_pinned: true }), announcement(2)])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup).toBeNull()
    expect(store.announcements).toHaveLength(2)
  })

  it('persists bulk receipts, drains the queue and does not replay it after refresh', async () => {
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([1, 2, 3].map(id => announcement(id, { updated_at: NEW_REVISION })))
    await store.fetchAnnouncements(true)
    await store.markAllAsRead()
    expect(api.markRead.mock.calls).toEqual([[1], [2], [3]])
    expect(store.unreadCount).toBe(0)
    expect(store.currentPopup).toBeNull()
    expect(store.queuedPopupCount).toBe(0)
    refreshBrowser()
    await store.fetchAnnouncements()
    await vi.advanceTimersByTimeAsync(300)
    expect(store.currentPopup).toBeNull()
  })

  it('closes a superseded popup when mark all acknowledges its replacement', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(1, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.updated_at).toBe(OLD_REVISION)
    expect(store.queuedPopupCount).toBe(1)
    await store.markAllAsRead()
    expect(store.currentPopup).toBeNull()
    expect(store.queuedPopupCount).toBe(0)
    expect(api.markRead.mock.calls).toEqual([[1]])
  })

  it('keeps a new revision that arrived while mark-all receipts were pending', async () => {
    api.list.mockResolvedValue([announcement(1), announcement(2)])
    await store.fetchAnnouncements()
    const receipt = deferred<{ message: string }>()
    api.markRead.mockReturnValue(receipt.promise)
    const marking = store.markAllAsRead()
    api.list.mockResolvedValue([announcement(1), announcement(2, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    receipt.resolve({ message: 'ok' })
    await marking
    expect(store.currentPopup).toMatchObject({ id: 2, updated_at: NEW_REVISION })
    expect(store.unreadCount).toBe(1)
    expect(store.queuedPopupCount).toBe(0)
  })

  it('retains unacknowledged receipts and retries only the failed items', async () => {
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([1, 2].map(id => announcement(id, { updated_at: NEW_REVISION })))
    await store.fetchAnnouncements(true)
    vi.spyOn(console, 'error').mockImplementation(() => {})
    api.markRead.mockRejectedValueOnce(new Error('offline'))
    await expect(store.markAllAsRead()).rejects.toThrow()
    expect(store.currentPopup?.id).toBe(1)
    expect(store.unreadCount).toBe(1)
    await store.markAllAsRead()
    expect(api.markRead.mock.calls).toEqual([[1], [2], [1]])
    expect(store.currentPopup).toBeNull()
  })

  it('counts the popups still waiting behind the one on screen', async () => {
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([
      announcement(1, { updated_at: NEW_REVISION }),
      announcement(2, { updated_at: NEW_REVISION }),
      announcement(3, { updated_at: NEW_REVISION }),
    ])
    await store.fetchAnnouncements(true)
    expect(store.currentPopup?.id).toBe(1)
    expect(store.queuedPopupCount).toBe(2)

    await store.dismissPopup()
    await vi.advanceTimersByTimeAsync(300)
    expect(store.currentPopup?.id).toBe(2)
    expect(store.queuedPopupCount).toBe(1)

    store.reset()
    expect(store.queuedPopupCount).toBe(0)
  })

  it('waits between popups and removes pending announcements that are no longer visible', async () => {
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(1, { updated_at: NEW_REVISION }), announcement(2, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    await store.dismissPopup()
    expect(store.currentPopup).toBeNull()
    api.list.mockResolvedValue([announcement(1, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    await vi.advanceTimersByTimeAsync(300)
    expect(store.currentPopup).toBeNull()
  })

  it('shows queued announcements after the delay even when an intervening fetch runs', async () => {
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(1, { updated_at: NEW_REVISION }), announcement(2, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    await store.dismissPopup()
    await store.fetchAnnouncements(true)
    expect(store.currentPopup).toBeNull()
    await vi.advanceTimersByTimeAsync(299)
    expect(store.currentPopup).toBeNull()
    await vi.advanceTimersByTimeAsync(1)
    expect(store.currentPopup?.id).toBe(2)
  })

  it('deduplicates concurrent forced fetches and throttles later ordinary fetches', async () => {
    const request = deferred<UserAnnouncement[]>()
    api.list.mockReturnValue(request.promise)
    const first = store.fetchAnnouncements(true)
    const second = store.fetchAnnouncements(true)
    expect(api.list).toHaveBeenCalledTimes(1)
    request.resolve([])
    await Promise.all([first, second])
    await store.fetchAnnouncements()
    expect(api.list).toHaveBeenCalledTimes(1)
  })

  it('does not initialize the browser visit on failure and permits an immediate retry', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    api.list.mockRejectedValueOnce(new Error('offline'))
    await store.fetchAnnouncements()
    expect(localStorage.getItem(CACHE_KEY)).toBeNull()
    expect(store.loading).toBe(false)

    api.list.mockResolvedValue([announcement(1, { is_pinned: true })])
    await store.fetchAnnouncements()
    expect(api.list).toHaveBeenCalledTimes(2)
    expect(store.currentPopup?.id).toBe(1)
  })

  it('discards an old response after reset and does not clear a newer in-flight request', async () => {
    const oldRequest = deferred<UserAnnouncement[]>()
    const newRequest = deferred<UserAnnouncement[]>()
    api.list.mockReturnValueOnce(oldRequest.promise).mockReturnValueOnce(newRequest.promise)
    const oldFetch = store.fetchAnnouncements()
    store.reset()
    const newFetch = store.fetchAnnouncements()
    oldRequest.resolve([announcement(1, { is_pinned: true })])
    await oldFetch
    expect(store.announcements).toEqual([])
    expect(store.loading).toBe(true)
    expect(localStorage.getItem(CACHE_KEY)).toBeNull()
    newRequest.resolve([announcement(2, { is_pinned: true })])
    await newFetch
    expect(store.currentPopup?.id).toBe(2)
    expect(store.loading).toBe(false)
  })

  it('cancels delayed popup display when the user logs out', async () => {
    await store.fetchAnnouncements()
    api.list.mockResolvedValue([announcement(1, { updated_at: NEW_REVISION }), announcement(2, { updated_at: NEW_REVISION })])
    await store.fetchAnnouncements(true)
    await store.dismissPopup()
    auth.isAuthenticated = false
    await vi.advanceTimersByTimeAsync(300)
    expect(store.currentPopup).toBeNull()
    expect(store.announcements).toEqual([])
    await store.fetchAnnouncements(true)
    expect(api.list).toHaveBeenCalledTimes(2)
  })

  it('isolates account caches and ignores responses from the previous account', async () => {
    const oldRequest = deferred<UserAnnouncement[]>()
    api.list.mockReturnValueOnce(oldRequest.promise)
    const oldFetch = store.fetchAnnouncements()
    auth.user = { id: 2 }
    api.list.mockResolvedValue([announcement(2, { is_pinned: true })])
    await store.fetchAnnouncements()
    oldRequest.resolve([announcement(1, { is_pinned: true })])
    await oldFetch
    expect(store.currentPopup?.id).toBe(2)
    expect(localStorage.getItem(CACHE_KEY)).toBeNull()
    expect(localStorage.getItem('announcement_popup_state_v1:2')).not.toBeNull()
  })

  it('ignores read responses from the previous account', async () => {
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    const readRequest = deferred<{ message: string }>()
    api.markRead.mockReturnValueOnce(readRequest.promise)
    const read = store.markAsRead(1)
    auth.user = { id: 2 }
    api.list.mockResolvedValue([announcement(1)])
    await store.fetchAnnouncements()
    readRequest.resolve({ message: 'ok' })
    await read
    expect(store.announcements[0].read_at).toBeUndefined()
  })

  it('recovers from malformed browser cache', async () => {
    localStorage.setItem(CACHE_KEY, '{broken')
    api.list.mockResolvedValue([announcement(1, { is_pinned: true })])
    await store.fetchAnnouncements()
    expect(store.currentPopup?.id).toBe(1)
    expect(() => JSON.parse(localStorage.getItem(CACHE_KEY)!)).not.toThrow()
  })

  it('counts unread per category and orders both pin scopes', async () => {
    api.list.mockResolvedValue([
      announcement(1, { category: 'system', is_pinned: true, is_category_pinned: true }),
      announcement(2, { category: 'pricing', is_category_pinned: true }),
      announcement(3, { category: 'model' }),
      announcement(4, { category: 'system', read_at: FIRST_VISIT }),
    ])
    await store.fetchAnnouncements()

    expect(store.categoryUnreadCounts).toEqual({ system: 1, pricing: 1, model: 1 })
    expect(store.categoryCounts).toEqual({ system: 2, pricing: 1, model: 1 })
    expect(store.pinnedAnnouncements.map((item) => item.id)).toEqual([1, 2])
  })

  it('marks only one category when asked to clear that board', async () => {
    api.list.mockResolvedValue([
      announcement(1, { category: 'system' }),
      announcement(2, { category: 'pricing' }),
      announcement(3, { category: 'pricing' }),
    ])
    await store.fetchAnnouncements()
    await store.markAllAsRead('pricing')

    expect(api.markRead).toHaveBeenCalledTimes(2)
    expect(store.announcements.find((item) => item.id === 1)?.read_at).toBeUndefined()
    expect(store.announcements.find((item) => item.id === 2)?.read_at).toBeTruthy()
    expect(store.announcements.find((item) => item.id === 3)?.read_at).toBeTruthy()
  })
})