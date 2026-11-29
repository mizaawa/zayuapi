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
            ref="dialogRef"
            class="ann-dialog"
            role="dialog"
            aria-modal="true"
            :aria-label="selected ? selected.title : t('announcements.title')"
            data-testid="announcement-dialog"
          >
            <span class="ann-grabber" aria-hidden="true"></span>

            <header class="ann-head">
              <div class="ann-head-copy">
                <h2 class="ann-title">{{ t('announcements.title') }}</h2>
                <p v-if="!selected && unreadCount > 0" class="ann-unread-line">
                  <span class="ann-unread-pulse" aria-hidden="true"></span>
                  {{ t('announcements.unreadCount', { count: unreadCount }) }}
                </p>
                <p v-else-if="!selected && announcements.length > 0" class="ann-unread-line is-clear">{{ t('announcements.allMarkedAsRead') }}</p>
              </div>
              <div class="ann-head-actions">
                <button
                  type="button"
                  class="ann-icon-button"
                  :class="{ 'is-loading': loading }"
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

            <template v-if="!selected">
              <div class="ann-filters" role="tablist" :aria-label="t('announcements.filterLabel')">
                <div class="ann-capsules">
                  <button
                    v-for="tab in tabs"
                    :key="tab.key"
                    type="button"
                    role="tab"
                    class="ann-capsule"
                    :class="{ 'is-active': activeCategory === tab.key }"
                    :aria-selected="activeCategory === tab.key"
                    :data-testid="`announcement-tab-${tab.key}`"
                    @click="selectCategory(tab.key)"
                  >
                    <span class="ann-capsule-label">{{ tab.label }}</span>
                    <span v-if="tab.unread > 0" class="ann-capsule-dot" :title="t('announcements.unread')" :aria-label="t('announcements.unread')"></span>
                    <span v-if="tab.count > 0" class="ann-capsule-count">{{ tab.count }}</span>
                  </button>
                </div>
                <button
                  type="button"
                  class="ann-unread-toggle"
                  :class="{ 'is-active': unreadOnly }"
                  :aria-pressed="unreadOnly"
                  data-testid="announcement-unread-only"
                  @click="unreadOnly = !unreadOnly"
                >
                  <span class="ann-unread-toggle-dot" aria-hidden="true"></span>
                  {{ t('announcements.unreadOnlyLabel') }}
                </button>
              </div>
              <div class="ann-body" data-testid="announcement-list">
                <div v-if="showSkeleton" class="ann-skeleton" aria-busy="true" aria-label="loading">
                  <div class="ann-skeleton-pinned">
                    <span v-for="index in 2" :key="index" class="ann-skeleton-card"></span>
                  </div>
                  <div v-for="index in 4" :key="`row-${index}`" class="ann-skeleton-row">
                    <span class="ann-skeleton-dot"></span>
                    <div class="ann-skeleton-lines">
                      <span class="ann-skeleton-line is-title"></span>
                      <span class="ann-skeleton-line"></span>
                    </div>
                  </div>
                  <p class="ann-skeleton-hint">{{ t('announcements.loading') }}</p>
                </div>

                <template v-else>
                  <section v-if="pinnedVisible.length > 0" class="ann-pinned" :aria-label="t('announcements.pinnedSection')">
                    <header class="ann-section-head">
                      <div class="ann-section-title">
                        <Icon name="pin" size="sm" />
                        {{ t('announcements.pinnedSection') }}
                      </div>
                      <div class="ann-track-actions">
                        <button type="button" class="ann-track-button" :title="t('announcements.scrollLeft')" :aria-label="t('announcements.scrollLeft')" @click="scrollPinned(-1)">
                          <Icon name="chevronLeft" size="sm" />
                        </button>
                        <button type="button" class="ann-track-button" :title="t('announcements.scrollRight')" :aria-label="t('announcements.scrollRight')" @click="scrollPinned(1)">
                          <Icon name="chevronRight" size="sm" />
                        </button>
                      </div>
                    </header>
                    <div ref="pinnedTrack" class="ann-pinned-track" :aria-label="t('announcements.scrollPinned')" tabindex="0" @keydown.left.prevent="scrollPinned(-1)" @keydown.right.prevent="scrollPinned(1)">
                      <button
                        v-for="item in pinnedVisible"
                        :key="`pin-${item.id}`"
                        type="button"
                        class="ann-pin-card"
                        :class="{ 'is-unread': !item.read_at }"
                        :data-testid="`announcement-pinned-${item.id}`"
                        @click="openDetail(item)"
                      >
                        <span class="ann-pin-card-head">
                          <span class="ann-category-chip" :class="`is-${categoryOf(item)}`">
                            <span class="ann-category-dot" aria-hidden="true"></span>
                            {{ categoryLabel(categoryOf(item)) }}
                          </span>
                          <span v-if="!item.read_at" class="ann-unread-dot" :title="t('announcements.unread')" :aria-label="t('announcements.unread')"></span>
                        </span>
                        <span class="ann-pin-card-title">{{ item.title }}</span>
                        <span class="ann-pin-badges">
                          <span v-if="item.is_pinned" class="ann-pin-badge is-global">
                            <Icon name="globe" size="xs" />
                            {{ t('announcements.globalPinned') }}
                          </span>
                          <span v-if="item.is_category_pinned" class="ann-pin-badge">
                            <Icon name="pin" size="xs" />
                            {{ t('announcements.categoryPinned') }}
                          </span>
                        </span>
                      </button>
                    </div>
                  </section>
                  <section v-if="visibleAnnouncements.length > 0" class="ann-list" :aria-label="t('announcements.title')">
                    <button
                      v-for="item in visibleAnnouncements"
                      :key="item.id"
                      type="button"
                      class="ann-row"
                      :class="{ 'is-unread': !item.read_at }"
                      :data-testid="`announcement-row-${item.id}`"
                      @click="openDetail(item)"
                    >
                      <span class="ann-row-rail" aria-hidden="true"></span>
                      <span class="ann-row-main">
                        <span class="ann-row-meta">
                          <span class="ann-category-chip" :class="`is-${categoryOf(item)}`">
                            <span class="ann-category-dot" aria-hidden="true"></span>
                            {{ categoryLabel(categoryOf(item)) }}
                          </span>
                          <span v-if="item.is_pinned" class="ann-pin-badge is-global">
                            <Icon name="globe" size="xs" />
                            {{ t('announcements.globalPinned') }}
                          </span>
                          <span v-if="item.is_category_pinned" class="ann-pin-badge">
                            <Icon name="pin" size="xs" />
                            {{ t('announcements.categoryPinned') }}
                          </span>
                          <span v-if="!item.read_at" class="ann-row-new">
                            <span class="ann-unread-dot" aria-hidden="true"></span>
                            {{ t('announcements.unread') }}
                          </span>
                        </span>
                        <span class="ann-row-title">{{ item.title }}</span>
                        <span class="ann-row-excerpt">{{ excerpt(item.content) }}</span>
                        <span class="ann-row-time">
                          <Icon name="clock" size="xs" />
                          <time :datetime="item.created_at">{{ formatRelativeWithDateTime(item.created_at) }}</time>
                        </span>
                      </span>
                      <span class="ann-row-arrow" aria-hidden="true">
                        <Icon name="chevronRight" size="sm" />
                      </span>
                    </button>
                  </section>
                  <div v-else class="ann-empty" :data-testid="emptyTestId">
                    <span class="ann-empty-icon"><Icon name="inbox" size="lg" /></span>
                    <p class="ann-empty-title">{{ emptyTitle }}</p>
                    <p class="ann-empty-copy">{{ emptyCopy }}</p>
                    <button type="button" class="ann-ghost-button" @click="resetFilters">{{ t('announcements.showAll') }}</button>
                  </div>
                </template>
              </div>

              <footer class="ann-foot">
                <div class="ann-progress">
                  <span class="ann-progress-bar" aria-hidden="true">
                    <span class="ann-progress-fill" :style="{ width: readPercent + '%' }"></span>
                  </span>
                  <span class="ann-progress-text">{{ t('announcements.progress', { read: readCount, total: announcements.length }) }}</span>
                </div>
                <div class="ann-foot-actions">
                  <button type="button" class="ann-ghost-button" data-testid="announcement-mark-all" :disabled="unreadCount === 0 || markingAll" @click="markAllAsRead">
                    <Icon name="check" size="sm" />
                    {{ t('announcements.markAllRead') }}
                  </button>
                  <button type="button" class="ann-primary-button" @click="closeModal">{{ t('announcements.closeAnnouncement') }}</button>
                </div>
              </footer>
            </template>
            <template v-else>
              <div class="ann-detail-body" data-testid="announcement-detail">
                <button type="button" class="ann-back" @click="backToList">
                  <Icon name="chevronLeft" size="sm" />
                  {{ t('announcements.backToList') }}
                </button>

                <div class="ann-detail-tags">
                  <span class="ann-category-chip" :class="`is-${categoryOf(selected)}`">
                    <span class="ann-category-dot" aria-hidden="true"></span>
                    {{ categoryLabel(categoryOf(selected)) }}
                  </span>
                  <span v-if="selected.is_pinned" class="ann-pin-badge is-global">
                    <Icon name="globe" size="xs" />
                    {{ t('announcements.globalPinned') }}
                  </span>
                  <span v-if="selected.is_category_pinned" class="ann-pin-badge">
                    <Icon name="pin" size="xs" />
                    {{ t('announcements.categoryPinned') }}
                  </span>
                  <span v-if="!selected.read_at" class="ann-detail-unread">
                    <span class="ann-unread-dot" aria-hidden="true"></span>
                    {{ t('announcements.unread') }}
                  </span>
                </div>

                <h1 class="ann-detail-title">{{ selected.title }}</h1>
                <p class="ann-detail-meta">
                  <Icon name="clock" size="xs" />
                  <time :datetime="selected.created_at">{{ formatRelativeWithDateTime(selected.created_at) }}</time>
                  <span class="ann-meta-dot" aria-hidden="true"></span>
                  <span>{{ selected.read_at ? t('announcements.readStatus') : t('announcements.markReadHint') }}</span>
                </p>

                <MarkdownContent class="ann-detail-markdown" :content="selected.content" />
              </div>

              <footer class="ann-foot">
                <div class="ann-progress">
                  <span class="ann-progress-text">{{ selected.read_at ? t('announcements.read') : t('announcements.unread') }}</span>
                </div>
                <div class="ann-foot-actions">
                  <button type="button" class="ann-ghost-button" data-testid="announcement-mark-all-detail" :disabled="unreadCount === 0 || markingAll" @click="markAllAsRead">
                    <Icon name="check" size="sm" />
                    {{ t('announcements.markAllRead') }}
                  </button>
                  <button v-if="!selected.read_at" type="button" class="ann-ghost-button" data-testid="announcement-mark-one" :disabled="marking" @click="markSelectedRead">
                    <Icon name="check" size="sm" />
                    {{ t('announcements.markRead') }}
                  </button>
                  <button type="button" class="ann-primary-button" @click="closeModal">{{ t('announcements.closeAnnouncement') }}</button>
                </div>
              </footer>
            </template>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { storeToRefs } from 'pinia'
import { useAppStore } from '@/stores/app'
import { useAnnouncementStore } from '@/stores/announcements'
import { formatRelativeWithDateTime } from '@/utils/format'
import type { AnnouncementCategory, UserAnnouncement } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import MarkdownContent from '@/components/common/MarkdownContent.vue'
import '@/styles/announcement-markdown.css'
import '@/styles/announcements-panel.css'

type CategoryFilter = 'all' | AnnouncementCategory
type Tab = { key: CategoryFilter; label: string; count: number; unread: number }

const { t } = useI18n()
const appStore = useAppStore()
const announcementStore = useAnnouncementStore()
const { announcements, loading, categoryCounts, categoryUnreadCounts, pinnedAnnouncements } = storeToRefs(announcementStore)
const unreadCount = computed(() => announcementStore.unreadCount)

const isOpen = ref(false)
const selected = ref<UserAnnouncement | null>(null)
const activeCategory = ref<CategoryFilter>('all')
const unreadOnly = ref(false)
const marking = ref(false)
const markingAll = ref(false)
const pinnedTrack = ref<HTMLElement | null>(null)
const dialogRef = ref<HTMLElement | null>(null)

const categoryKeys: AnnouncementCategory[] = ['system', 'pricing', 'model']

const tabs = computed<Tab[]>(() => [
  {
    key: 'all',
    label: t('announcements.categories.all'),
    count: announcements.value.length,
    unread: unreadCount.value,
  },
  ...categoryKeys.map((key) => ({
    key,
    label: t(`announcements.categories.${key}`),
    count: categoryCounts.value[key],
    unread: categoryUnreadCounts.value[key],
  })),
])

const categoryOf = (item: UserAnnouncement): AnnouncementCategory => item.category ?? 'system'
const categoryLabel = (category: AnnouncementCategory) => t(`announcements.categories.${category}`)

function matchesView(item: UserAnnouncement): boolean {
  if (activeCategory.value !== 'all' && categoryOf(item) !== activeCategory.value) return false
  if (unreadOnly.value && item.read_at) return false
  return true
}

const visibleAnnouncements = computed(() => announcements.value.filter(matchesView))
const pinnedVisible = computed(() => pinnedAnnouncements.value.filter(matchesView))
const showSkeleton = computed(() => loading.value && announcements.value.length === 0)
const readCount = computed(() => announcements.value.filter((item) => item.read_at).length)
const readPercent = computed(() => announcements.value.length === 0 ? 0 : Math.round((readCount.value / announcements.value.length) * 100))
const emptyTestId = computed(() => {
  if (unreadOnly.value) return 'announcement-empty-unread'
  if (activeCategory.value !== 'all') return 'announcement-empty-category'
  return 'announcement-empty'
})
const emptyTitle = computed(() => {
  if (unreadOnly.value) return t('announcements.emptyUnread')
  if (activeCategory.value !== 'all') return t('announcements.emptyCategory')
  return t('announcements.empty')
})
const emptyCopy = computed(() => {
  if (unreadOnly.value) return t('announcements.emptyUnreadDescription')
  if (activeCategory.value !== 'all') return t('announcements.emptyCategoryDescription')
  return t('announcements.emptyDescription')
})

function excerpt(content: string): string {
  return content
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/!\[[^\]]*]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]+)]\([^)]*\)/g, '$1')
    .replace(/[#>*_~|-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, 120)
}

function selectCategory(category: CategoryFilter) {
  activeCategory.value = category
}

function resetFilters() {
  activeCategory.value = 'all'
  unreadOnly.value = false
}

function scrollPinned(direction: 1 | -1) {
  const track = pinnedTrack.value
  if (!track) return
  const amount = Math.max(track.clientWidth * 0.72, 220)
  track.scrollBy({ left: direction * amount, behavior: 'smooth' })
}

function openModal() {
  isOpen.value = true
  selected.value = null
  void announcementStore.fetchAnnouncements(true)
}

function closeModal() {
  isOpen.value = false
  selected.value = null
}

function openDetail(item: UserAnnouncement) {
  selected.value = item
}

function backToList() {
  selected.value = null
}
async function markSelectedRead() {
  if (!selected.value || selected.value.read_at) return
  marking.value = true
  try {
    const marked = await announcementStore.markAsRead(selected.value.id)
    if (!marked) {
      appStore.showError(t('common.unknownError'))
      return
    }
    selected.value.read_at = new Date().toISOString()
    appStore.showSuccess(t('announcements.markedAsRead'))
  } catch (error: any) {
    appStore.showError(error?.message || t('common.unknownError'))
  } finally {
    marking.value = false
  }
}

async function markAllAsRead() {
  if (unreadCount.value === 0) return
  markingAll.value = true
  try {
    await announcementStore.markAllAsRead()
    appStore.showSuccess(t('announcements.allMarkedAsRead'))
  } catch (error: any) {
    appStore.showError(error?.message || t('common.unknownError'))
  } finally {
    markingAll.value = false
  }
}

async function refresh() {
  await announcementStore.fetchAnnouncements(true)
}

function handleEscape(event: KeyboardEvent) {
  if (!isOpen.value || event.key !== 'Escape') return
  if (selected.value) backToList()
  else closeModal()
}

let previousOverflow: string | null = null
function lockBody(locked: boolean) {
  if (locked) {
    previousOverflow ??= document.body.style.overflow
    document.body.style.overflow = 'hidden'
  } else if (previousOverflow !== null) {
    document.body.style.overflow = previousOverflow
    previousOverflow = null
  }
}

watch(isOpen, (open) => lockBody(open))

function onKeydown(event: KeyboardEvent) {
  handleEscape(event)
}

if (typeof document !== 'undefined') {
  document.addEventListener('keydown', onKeydown)
}

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  lockBody(false)
})
</script>
