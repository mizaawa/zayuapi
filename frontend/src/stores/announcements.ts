import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'
import { announcementsAPI } from '@/api'
import { useAuthStore } from './auth'
import type { AnnouncementCategory, UserAnnouncement } from '@/types'

const THROTTLE_MS = 20 * 60 * 1000 // 20 minutes
const POPUP_CACHE_PREFIX = 'announcement_popup_state_v1:'

interface PopupCache {
  initializedAt: number
  handled: Record<string, string>
  pending: Record<string, string>
}

function popupPriority(a: UserAnnouncement) {
  return a.is_pinned ? 0 : a.is_category_pinned ? 1 : 2
}

// History, counters, popup delivery and read receipts all use one row per ID.
function uniqueAnnouncements(items: UserAnnouncement[]): UserAnnouncement[] {
  const byId = new Map<number, UserAnnouncement>()
  for (const item of items) {
    const previous = byId.get(item.id)
    if (!previous || Date.parse(item.updated_at) > Date.parse(previous.updated_at)) {
      byId.set(item.id, item)
    } else if (item.updated_at === previous.updated_at) {
      byId.set(item.id, {
        ...previous,
        is_pinned: previous.is_pinned || item.is_pinned,
        is_category_pinned: previous.is_category_pinned || item.is_category_pinned,
        read_at: previous.read_at ?? item.read_at,
      })
    }
  }
  return [...byId.values()]
}

function isRevisionMap(value: unknown): value is Record<string, string> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    && Object.entries(value).every(([id, revision]) => /^\d+$/.test(id) && typeof revision === 'string')
}

function readPopupCache(userId: number): PopupCache | null {
  try {
    const raw = localStorage.getItem(`${POPUP_CACHE_PREFIX}${userId}`)
    if (!raw) return null
    const cache: unknown = JSON.parse(raw)
    if (cache && typeof cache === 'object' && 'initializedAt' in cache
      && typeof cache.initializedAt === 'number' && Number.isFinite(cache.initializedAt)
      && 'handled' in cache && isRevisionMap(cache.handled)
      && 'pending' in cache && isRevisionMap(cache.pending)) {
      return { initializedAt: cache.initializedAt, handled: cache.handled, pending: cache.pending }
    }
  } catch {
    // Storage can be unavailable in private browsing; retain session behavior.
  }
  return null
}

export const useAnnouncementStore = defineStore('announcements', () => {
  const authStore = useAuthStore()
  const announcements = ref<UserAnnouncement[]>([])
  const loading = ref(false)
  const lastFetchTime = ref(0)
  const popupQueue = ref<UserAnnouncement[]>([])
  const currentPopup = ref<UserAnnouncement | null>(null)

  let activeUserId: number | null = null
  let popupCache: PopupCache | null = null
  let sessionGeneration = 0
  let fetchRequest: Promise<void> | null = null
  let nextPopupTimer: ReturnType<typeof setTimeout> | null = null

  // Getters
  const unreadCount = computed(() =>
    announcements.value.filter((a) => !a.read_at).length
  )
  // Unread badges on the category capsules and per-board counters.
  const categoryUnreadCounts = computed<Record<AnnouncementCategory, number>>(() => {
    const counts: Record<AnnouncementCategory, number> = { system: 0, pricing: 0, model: 0 }
    for (const announcement of announcements.value) {
      if (announcement.read_at) continue
      const category = announcement.category ?? 'system'
      if (category in counts) counts[category] += 1
    }
    return counts
  })
  const categoryCounts = computed<Record<AnnouncementCategory, number>>(() => {
    const counts: Record<AnnouncementCategory, number> = { system: 0, pricing: 0, model: 0 }
    for (const announcement of announcements.value) {
      const category = announcement.category ?? 'system'
      if (category in counts) counts[category] += 1
    }
    return counts
  })
  // Global pin first, then one board pin per category. Both pins can coexist.
  const pinnedAnnouncements = computed(() =>
    announcements.value
      .filter((a) => a.is_pinned || a.is_category_pinned)
      .sort((a, b) => popupPriority(a) - popupPriority(b) || b.id - a.id)
  )
  // Popups still waiting behind the one on screen.
  const queuedPopupCount = computed(() => popupQueue.value.length)

  function authenticatedUserId() {
    return authStore.isAuthenticated ? authStore.user?.id ?? null : null
  }

  function isCurrentSession(generation: number, userId: number | null) {
    return userId !== null && generation === sessionGeneration
      && userId === activeUserId && userId === authenticatedUserId()
  }

  function persistPopupCache() {
    if (activeUserId === null || !popupCache) return
    try {
      localStorage.setItem(`${POPUP_CACHE_PREFIX}${activeUserId}`, JSON.stringify(popupCache))
    } catch {
      // A failed write must not prevent the announcement from being displayed.
    }
  }

  function fetchAnnouncements(force = false): Promise<void> {
    const userId = authenticatedUserId()
    if (userId === null) return Promise.resolve()
    if (activeUserId !== userId) {
      reset()
      activeUserId = userId
      popupCache = readPopupCache(userId)
    }
    if (fetchRequest) return fetchRequest

    const now = Date.now()
    if (!force && lastFetchTime.value > 0 && now - lastFetchTime.value < THROTTLE_MS) {
      return Promise.resolve()
    }

    const generation = sessionGeneration
    loading.value = true
    fetchRequest = (async () => {
      try {
        const snapshot = await announcementsAPI.listSnapshot(false)
        if (!isCurrentSession(generation, userId)) return
        announcements.value = uniqueAnnouncements(snapshot.items)
        lastFetchTime.value = Date.now()
        enqueueNewPopups(snapshot.fetchedAt)
      } catch (err: unknown) {
        if (!isCurrentSession(generation, userId)) return
        lastFetchTime.value = 0
        console.error('Failed to fetch announcements:', err)
      } finally {
        if (isCurrentSession(generation, userId)) {
          loading.value = false
          fetchRequest = null
        }
      }
    })()
    return fetchRequest
  }

  function enqueueNewPopups(fetchedAt: number) {
    const firstVisit = popupCache === null
    if (!popupCache) {
      popupCache = { initializedAt: fetchedAt, handled: {}, pending: {} }
    }
    const pending: Record<string, string> = {}
    const nextQueue: UserAnnouncement[] = []

    // Stable within each tier; an item with both pins belongs to the global tier only.
    for (const announcement of [...announcements.value].sort((a, b) => popupPriority(a) - popupPriority(b))) {
      const id = String(announcement.id)
      const revision = announcement.updated_at
      const isPending = popupCache.pending[id] === revision
      // A scheduled or targeted historical announcement may only become visible later.
      const updatedSinceFirstVisit = Date.parse(revision) > popupCache.initializedAt
      const knownRevision = popupCache.handled[id] ?? popupCache.pending[id]
      const changedSinceFirstVisit = knownRevision === undefined ? updatedSinceFirstVisit : knownRevision !== revision
      const pinned = popupPriority(announcement) < 2
      const popup = announcement.notify_mode === 'popup'
      const shouldShow = firstVisit
        ? pinned || (popup && !announcement.read_at)
        : (isPending && (pinned || popup)) || (popup && changedSinceFirstVisit)

      if (shouldShow) {
        pending[id] = revision
        nextQueue.push(announcement)
      } else {
        popupCache.handled[id] = revision
      }
    }

    popupCache.pending = pending
    popupQueue.value = nextQueue
    persistPopupCache()
    if (!currentPopup.value && nextPopupTimer === null) showNextPopup()
  }

  function showNextPopup() {
    if (authenticatedUserId() !== activeUserId || !popupCache) return
    currentPopup.value = popupQueue.value.shift() ?? null
    if (!currentPopup.value) return

    const { id, updated_at } = currentPopup.value
    popupCache.handled[String(id)] = updated_at
    delete popupCache.pending[String(id)]
    persistPopupCache()
  }

  async function dismissPopup() {
    if (!currentPopup.value) return
    const { id, updated_at } = currentPopup.value
    const generation = sessionGeneration
    const userId = activeUserId
    currentPopup.value = null
    void markAsRead(id, updated_at)

    if (popupQueue.value.length > 0 && nextPopupTimer === null) {
      nextPopupTimer = setTimeout(() => {
        nextPopupTimer = null
        if (isCurrentSession(generation, userId)) showNextPopup()
      }, 300)
    }
  }

  async function markAsRead(id: number, revision = announcements.value.find(a => a.id === id)?.updated_at) {
    const generation = sessionGeneration
    const userId = activeUserId
    if (!isCurrentSession(generation, userId)) return false
    try {
      await announcementsAPI.markRead(id)
      if (!isCurrentSession(generation, userId)) return false
      const ann = announcements.value.find((a) => a.id === id)
      if (ann && ann.updated_at === revision) ann.read_at = new Date().toISOString()
      return true
    } catch (err: unknown) {
      console.error('Failed to mark announcement as read:', err)
      return false
    }
  }

  async function markAllAsRead(category?: AnnouncementCategory) {
    const generation = sessionGeneration
    const userId = activeUserId
    if (!isCurrentSession(generation, userId)) return
    const displayedAtStart = currentPopup.value
    const targets = announcements.value.filter(a => !category || (a.category ?? 'system') === category)
    const acknowledged = new Map<number, string>()
    // Bound the number of authenticated writes on first login. A retry only
    // needs to persist receipts that did not already succeed.
    for (let start = 0; start < targets.length; start += 4) {
      if (!isCurrentSession(generation, userId)) return
      await Promise.all(targets.slice(start, start + 4).map(async a => {
        if (a.read_at || await markAsRead(a.id, a.updated_at)) acknowledged.set(a.id, a.updated_at)
      }))
    }
    if (!isCurrentSession(generation, userId) || !popupCache) return

    const handled = (a: UserAnnouncement) => acknowledged.get(a.id) === a.updated_at
    popupQueue.value = popupQueue.value.filter(a => !handled(a))
    for (const [id, revision] of acknowledged) {
      if (popupCache.pending[id] === revision) {
        popupCache.handled[id] = revision
        delete popupCache.pending[id]
      }
    }
    persistPopupCache()
    if (acknowledged.size !== targets.length) throw new Error('Incomplete announcement receipts')
    // An older revision can still be on screen when the bulk action acknowledges
    // its replacement. Never dismiss a different popup shown during the writes.
    const displayed = currentPopup.value
    if (displayed && (handled(displayed) || (displayed === displayedAtStart && acknowledged.has(displayed.id)))) {
      currentPopup.value = null
    }
    if (!currentPopup.value) {
      if (nextPopupTimer !== null) clearTimeout(nextPopupTimer)
      nextPopupTimer = null
      showNextPopup()
    }
  }

  function reset() {
    sessionGeneration++
    if (nextPopupTimer !== null) clearTimeout(nextPopupTimer)
    nextPopupTimer = null
    fetchRequest = null
    activeUserId = null
    popupCache = null
    announcements.value = []
    lastFetchTime.value = 0
    popupQueue.value = []
    currentPopup.value = null
    loading.value = false
  }

  watch(authenticatedUserId, reset, { flush: 'sync' })

  return {
    // State
    announcements,
    loading,
    currentPopup,
    // Getters
    unreadCount,
    categoryUnreadCounts,
    categoryCounts,
    pinnedAnnouncements,
    queuedPopupCount,
    // Actions
    fetchAnnouncements,
    dismissPopup,
    markAsRead,
    markAllAsRead,
    reset,
  }
})
