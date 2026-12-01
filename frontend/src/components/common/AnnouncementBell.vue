<template>
  <div class="ann-bell-root">
    <button
      type="button"
      class="ann-bell-button"
      :class="{ 'is-unread': unreadCount > 0 }"
      :aria-label="t('announcements.title')"
      data-testid="announcement-bell"
      @click="openModal"
    >
      <Icon name="bell" size="md" />
      <span v-if="unreadCount > 0" class="ann-bell-badge" aria-hidden="true">
        <span class="ann-bell-badge-dot"></span>
      </span>
    </button>

    <Teleport to="body">
      <Transition name="ann-modal">
        <div v-if="isOpen" class="ann-overlay" @click.self="closeModal">
          <div
            class="ann-dialog"
            :class="{ 'is-detail': showDetail }"
            role="dialog"
            aria-modal="true"
            :aria-label="t('announcements.title')"
            data-testid="announcement-dialog"
          >
            <span class="ann-grabber" aria-hidden="true"></span>

            <header class="ann-top">
              <div class="ann-top-copy">
                <h2 class="ann-top-title">{{ t('announcements.title') }}</h2>
                <span v-if="unreadCount > 0" class="ann-top-unread" data-testid="announcement-unread-count">
                  {{ t('announcements.unreadCount', { count: unreadCount }) }}
                </span>
                <span v-else class="ann-top-unread is-clear">{{ t('announcements.allMarkedAsRead') }}</span>
              </div>
              <div class="ann-top-actions">
                <button
                  type="button"
                  class="ann-icon-button"
                  :class="{ 'is-busy': loading }"
                  :title="t('common.refresh')"
                  :aria-label="t('common.refresh')"
                  data-testid="announcement-refresh"
                  @click="refresh"
                >
                  <Icon name="refresh" size="sm" />
                </button>
                <button
                  type="button"
                  class="ann-icon-button"
                  :title="t('announcements.closeAnnouncement')"
                  :aria-label="t('announcements.closeAnnouncement')"
                  data-testid="announcement-close"
                  @click="closeModal"
                >
                  <Icon name="x" size="md" />
                </button>
              </div>
            </header>

            <div class="ann-main">
              <aside class="ann-side">
                <nav class="ann-tabs" role="tablist" :aria-label="t('announcements.filterLabel')">
                  <button
                    v-for="tab in tabs"
                    :key="tab.key"
                    type="button"
                    role="tab"
                    class="ann-tab"
                    :class="{ 'is-active': activeCategory === tab.key }"
                    :aria-selected="activeCategory === tab.key"
                    :data-testid="`announcement-tab-${tab.key}`"
                    @click="selectCategory(tab.key)"
                  >
                    <span class="ann-tab-label">{{ tab.label }}</span>
                    <span v-if="tab.unread > 0" class="ann-dot" :title="t('announcements.unread')" :aria-label="t('announcements.unread')"></span>
                  </button>
                </nav>

                <div ref="listElement" class="ann-list" data-testid="announcement-list">
                  <div v-if="loading && announcements.length === 0" class="ann-skeleton" aria-busy="true">
                    <span v-for="index in 5" :key="index" class="ann-skeleton-row"></span>
                    <p class="ann-skeleton-hint">{{ t('announcements.loading') }}</p>
                  </div>

                  <div v-else-if="tabCount === 0" class="ann-empty" data-testid="announcement-empty">
                    <span class="ann-empty-icon"><Icon name="inbox" size="lg" /></span>
                    <p class="ann-empty-title">{{ activeCategory === 'all' ? t('announcements.empty') : t('announcements.emptyCategory') }}</p>
                    <p class="ann-empty-copy">{{ activeCategory === 'all' ? t('announcements.emptyDescription') : t('announcements.emptyCategoryDescription') }}</p>
                    <button v-if="activeCategory !== 'all'" type="button" class="ann-empty-action" @click="selectCategory('all')">
                      {{ t('announcements.showAll') }}
                    </button>
                  </div>

                  <template v-else>
                    <button
                      v-if="pinnedItem"
                      type="button"
                      class="ann-item is-pinned"
                      :class="{ 'is-active': selected?.id === pinnedItem.id, 'is-unread': !pinnedItem.read_at }"
                      :data-testid="`announcement-pinned-${pinnedItem.id}`"
                      @click="selectItem(pinnedItem)"
                    >
                      <span class="ann-item-top">
                        <span class="ann-chip" :class="`is-${categoryOf(pinnedItem)}`">
                          <span class="ann-chip-dot" aria-hidden="true"></span>
                          {{ categoryLabel(categoryOf(pinnedItem)) }}
                        </span>
                        <span v-if="!pinnedItem.read_at" class="ann-dot" :title="t('announcements.unread')" :aria-label="t('announcements.unread')"></span>
                        <span class="ann-item-date">{{ dayLabel(pinnedItem) }}</span>
                      </span>
                      <span class="ann-item-title">{{ pinnedItem.title }}</span>
                      <span class="ann-item-excerpt">{{ excerpt(pinnedItem.content) }}</span>
                      <span class="ann-item-pin">
                        <Icon :name="activeCategory === 'all' ? 'globe' : 'pin'" size="xs" />
                        {{ activeCategory === 'all' ? t('announcements.globalPinned') : t('announcements.categoryPinned') }}
                      </span>
                    </button>

                    <template v-for="group in groups" :key="group.key">
                      <p class="ann-month">{{ group.label }}</p>
                      <button
                        v-for="item in group.items"
                        :key="item.id"
                        type="button"
                        class="ann-item"
                        :class="{ 'is-active': selected?.id === item.id, 'is-unread': !item.read_at }"
                        :data-testid="`announcement-row-${item.id}`"
                        @click="selectItem(item)"
                      >
                        <span class="ann-item-top">
                          <span class="ann-chip" :class="`is-${categoryOf(item)}`">
                            <span class="ann-chip-dot" aria-hidden="true"></span>
                            {{ categoryLabel(categoryOf(item)) }}
                          </span>
                          <span v-if="!item.read_at" class="ann-dot" :title="t('announcements.unread')" :aria-label="t('announcements.unread')"></span>
                          <span class="ann-item-date">{{ dayLabel(item) }}</span>
                        </span>
                        <span class="ann-item-title">{{ item.title }}</span>
                        <span class="ann-item-excerpt">{{ excerpt(item.content) }}</span>
                      </button>
                    </template>
                  </template>
                </div>
              </aside>

              <section v-if="selected" class="ann-detail" data-testid="announcement-detail">
                <button type="button" class="ann-back" @click="closeDetail">
                  <Icon name="chevronLeft" size="sm" />
                  {{ t('announcements.backToList') }}
                </button>

                <div class="ann-detail-tags">
                  <span class="ann-chip" :class="`is-${categoryOf(selected)}`">
                    <span class="ann-chip-dot" aria-hidden="true"></span>
                    {{ categoryLabel(categoryOf(selected)) }}
                  </span>
                  <span v-if="!selected.read_at" class="ann-detail-unread">
                    <span class="ann-dot" aria-hidden="true"></span>
                    {{ t('announcements.unread') }}
                  </span>
                </div>

                <h1 class="ann-detail-title">{{ selected.title }}</h1>
                <p class="ann-detail-meta">
                  <Icon name="clock" size="xs" />
                  <time :datetime="selected.created_at">{{ formatRelativeWithDateTime(selected.created_at) }}</time>
                  <span class="ann-meta-dot" aria-hidden="true"></span>
                  <span>{{ selected.read_at ? t('announcements.readStatus') : t('announcements.unread') }}</span>
                </p>

                <MarkdownContent class="ann-detail-markdown" :content="selected.content" />
              </section>

              <section v-else class="ann-detail is-empty">
                <div class="ann-detail-empty">
                  <span class="ann-detail-empty-icon"><Icon name="book" size="lg" /></span>
                  <p class="ann-detail-empty-title">{{ t('announcements.detailEmptyTitle') }}</p>
                  <p class="ann-detail-empty-copy">{{ t('announcements.detailEmptyCopy') }}</p>
                </div>
              </section>
            </div>

            <footer class="ann-foot">
              <button
                type="button"
                class="ann-foot-action"
                data-testid="announcement-mark-all"
                :disabled="activeUnread === 0 || markingAll"
                @click="markAllAsRead"
              >
                <Icon name="check" size="sm" />
                {{ t('announcements.markAllRead') }}
              </button>
              <span v-if="readError" class="ann-foot-count" role="alert">{{ t('announcements.readFailed') }}</span>
              <span v-else class="ann-foot-count">{{ t('announcements.totalCount', { count: tabCount }) }}</span>
              <button type="button" class="ann-foot-close" data-testid="announcement-close-bottom" @click="closeModal">
                {{ t('announcements.closeAnnouncement') }}
              </button>
            </footer>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatRelativeWithDateTime } from '@/utils/format'
import type { AnnouncementCategory, UserAnnouncement } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import MarkdownContent from '@/components/common/MarkdownContent.vue'
import '@/styles/announcement-markdown.css'
import '@/styles/announcements-panel.css'

type CategoryFilter = 'all' | AnnouncementCategory
type Tab = { key: CategoryFilter; label: string; unread: number }

const { t, locale } = useI18n()
const announcementStore = useAnnouncementStore()
const { announcements, loading, categoryUnreadCounts } = storeToRefs(announcementStore)
const unreadCount = computed(() => announcementStore.unreadCount)

const isOpen = ref(false)
const listElement = ref<HTMLElement | null>(null)
const selected = ref<UserAnnouncement | null>(null)
const activeCategory = ref<CategoryFilter>('all')
const isWide = ref(false)
const markingAll = ref(false)
const readError = ref(false)
let mediaQuery: MediaQueryList | null = null
const pendingReadIds = new Set<number>()

const categoryKeys: AnnouncementCategory[] = ['system', 'pricing', 'model']

const tabs = computed<Tab[]>(() => [
  { key: 'all', label: t('announcements.categories.all'), unread: unreadCount.value },
  ...categoryKeys.map((key) => ({
    key: key as CategoryFilter,
    label: t(`announcements.categories.${key}`),
    unread: categoryUnreadCounts.value[key],
  })),
])

const categoryOf = (item: UserAnnouncement): AnnouncementCategory => item.category ?? 'system'
const categoryLabel = (category: AnnouncementCategory) => t(`announcements.categories.${category}`)

const isZh = computed(() => locale.value.toLowerCase().startsWith('zh'))

function monthLabel(date: Date): string {
  if (Number.isNaN(date.getTime())) return ''
  if (isZh.value) return `${date.getFullYear()}年${date.getMonth() + 1}月`
  return new Intl.DateTimeFormat(locale.value, { year: 'numeric', month: 'long' }).format(date)
}

function dayLabel(item: UserAnnouncement): string {
  const date = new Date(item.created_at)
  if (Number.isNaN(date.getTime())) return ''
  if (isZh.value) return `${date.getMonth() + 1}月${date.getDate()}日`
  return new Intl.DateTimeFormat(locale.value, { month: 'short', day: 'numeric' }).format(date)
}

const timeOf = (item: UserAnnouncement): number => {
  const value = Date.parse(item.created_at)
  return Number.isFinite(value) ? value : 0
}

const tabItems = computed(() => announcements.value
  .filter((item) => activeCategory.value === 'all' || categoryOf(item) === activeCategory.value)
  .slice()
  .sort((a, b) => timeOf(b) - timeOf(a)))

// A global pin only leads the "all" board; a board pin only leads its own category.
const pinnedItem = computed<UserAnnouncement | null>(() => {
  if (activeCategory.value === 'all') {
    return announcements.value.find((item) => item.is_pinned) ?? null
  }
  return announcements.value.find(
    (item) => categoryOf(item) === activeCategory.value && item.is_category_pinned,
  ) ?? null
})

// The pinned announcement is shown once, on top; it never repeats in the month list.
const listedItems = computed(() => tabItems.value.filter((item) => item.id !== pinnedItem.value?.id))

const tabCount = computed(() => tabItems.value.length)
const activeUnread = computed(() => tabs.value.find((tab) => tab.key === activeCategory.value)?.unread ?? 0)

const groups = computed(() => {
  const result: Array<{ key: string; label: string; items: UserAnnouncement[] }> = []
  const byKey = new Map<string, { key: string; label: string; items: UserAnnouncement[] }>()
  for (const item of listedItems.value) {
    const date = new Date(item.created_at)
    const key = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`
    let group = byKey.get(key)
    if (!group) {
      group = { key, label: monthLabel(date), items: [] }
      byKey.set(key, group)
      result.push(group)
    }
    group.items.push(item)
  }
  return result
})

const showDetail = computed(() => !isWide.value && selected.value !== null)

function excerpt(content: string): string {
  return content
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/!\[[^\]]*]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]+)]\([^)]*\)/g, '$1')
    .replace(/^\s*\|.*$/gm, ' ')
    .replace(/[#>*_~|-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 96)
}

async function markAsRead(id: number) {
  const item = announcements.value.find((entry) => entry.id === id)
  if (!item || item.read_at || pendingReadIds.has(id)) return
  pendingReadIds.add(id)
  try {
    await announcementStore.markAsRead(id)
  } catch (error) {
    console.warn('[announcements] failed to mark as read', error)
  } finally {
    pendingReadIds.delete(id)
  }
}

function syncSelection() {
  if (!isOpen.value || !isWide.value) return
  const pool = [pinnedItem.value, ...listedItems.value].filter(
    (item): item is UserAnnouncement => item !== null,
  )
  if (pool.length === 0) {
    selected.value = null
    return
  }
  const current = selected.value
    ? pool.find((item) => item.id === selected.value?.id) ?? null
    : null
  const next = current ?? pool[0] ?? null
  selected.value = next
  if (next && !next.read_at) void markAsRead(next.id)
}

function selectCategory(key: CategoryFilter) {
  if (activeCategory.value === key) return
  activeCategory.value = key
  if (!isWide.value) {
    selected.value = null
  }
}

function selectItem(item: UserAnnouncement) {
  selected.value = item
  if (!item.read_at) void markAsRead(item.id)
}

function closeDetail() {
  selected.value = null
}

function openModal() {
  isOpen.value = true
  void announcementStore.fetchAnnouncements()
  if (isWide.value) {
    selected.value = null
    syncSelection()
  }
}

function closeModal() {
  isOpen.value = false
  if (!isWide.value) selected.value = null
}

async function refresh() {
  await announcementStore.fetchAnnouncements(true)
  if (!isWide.value && selected.value) {
    selected.value = announcements.value.find((item) => item.id === selected.value?.id) ?? null
  }
}

async function markAllAsRead() {
  if (markingAll.value) return
  markingAll.value = true
  readError.value = false
  try {
    await announcementStore.markAllAsRead(activeCategory.value === 'all' ? undefined : activeCategory.value)
    selected.value = selected.value
      ? announcements.value.find((item) => item.id === selected.value?.id) ?? null
      : null
  } catch {
    readError.value = true
  } finally {
    markingAll.value = false
  }
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && isOpen.value) {
    if (!isWide.value && selected.value) {
      closeDetail()
      return
    }
    closeModal()
  }
}

function handleMediaChange(event: MediaQueryListEvent | MediaQueryList) {
  isWide.value = event.matches
}

watch([announcements, activeCategory, isWide], syncSelection, { deep: false })
watch(activeCategory, () => {
  readError.value = false
  if (listElement.value) listElement.value.scrollTop = 0
}, { flush: 'post' })

onMounted(() => {
  mediaQuery = window.matchMedia('(min-width: 900px)')
  isWide.value = mediaQuery.matches
  if (typeof mediaQuery.addEventListener === 'function') {
    mediaQuery.addEventListener('change', handleMediaChange)
  } else {
    mediaQuery.addListener(handleMediaChange)
  }
  window.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  if (mediaQuery) {
    if (typeof mediaQuery.removeEventListener === 'function') {
      mediaQuery.removeEventListener('change', handleMediaChange)
    } else {
      mediaQuery.removeListener(handleMediaChange)
    }
  }
  window.removeEventListener('keydown', handleKeydown)
  document.body.style.overflow = ''
})

watch(isOpen, (open) => {
  document.body.style.overflow = open ? 'hidden' : ''
})
</script>
