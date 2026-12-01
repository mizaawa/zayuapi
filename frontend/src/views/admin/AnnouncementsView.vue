<template>
  <AppLayout>
    <div class="adm-ann-page">
      <header class="adm-ann-hero">
        <div class="adm-ann-hero-copy">
          <h1 class="adm-ann-title">{{ t('admin.announcements.title') }}</h1>
          <p class="adm-ann-subtitle">{{ t('admin.announcements.description') }}</p>
        </div>
        <div class="adm-ann-hero-actions">
          <button
            type="button"
            class="btn btn-secondary adm-ann-refresh"
            :disabled="loading"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            @click="refreshAll"
          >
            <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
          </button>
          <button type="button" class="btn btn-primary" data-testid="announcement-create-open" @click="openCreate">
            <Icon name="plus" size="md" />
            {{ t('admin.announcements.createAnnouncement') }}
          </button>
        </div>

        <dl class="adm-ann-stats">
          <div class="adm-ann-stat is-total">
            <dt>{{ t('admin.announcements.stats.total') }}</dt>
            <dd>{{ stats?.total ?? pagination.total }}</dd>
          </div>
          <div class="adm-ann-stat is-active">
            <dt>{{ t('admin.announcements.stats.active') }}</dt>
            <dd>{{ stats?.by_status?.active ?? 0 }}</dd>
          </div>
          <div class="adm-ann-stat is-global">
            <dt>{{ t('admin.announcements.stats.globalPinned') }}</dt>
            <dd>{{ stats?.global_pinned ?? 0 }}</dd>
          </div>
          <div class="adm-ann-stat is-board">
            <dt>{{ t('admin.announcements.stats.categoryPinned') }}</dt>
            <dd>{{ stats?.category_pinned ?? 0 }}</dd>
          </div>
        </dl>
      </header>

      <section class="adm-ann-toolbar">
        <div class="adm-ann-capsules" role="tablist" :aria-label="t('admin.announcements.filterLabel')">
          <button
            v-for="tab in categoryTabs"
            :key="tab.key"
            type="button"
            role="tab"
            class="adm-ann-capsule"
            :class="{ 'is-active': filters.category === tab.key }"
            :aria-selected="filters.category === tab.key"
            :data-testid="`announcement-filter-${tab.key || 'all'}`"
            @click="selectCategory(tab.key)"
          >
            {{ tab.label }}
            <span v-if="tab.count > 0" class="adm-ann-capsule-count">{{ tab.count }}</span>
          </button>
        </div>

        <div class="adm-ann-tools">
          <label class="adm-ann-search">
            <Icon name="search" size="sm" aria-hidden="true" />
            <input
              v-model="searchQuery"
              type="search"
              class="adm-ann-search-input"
              :placeholder="t('admin.announcements.searchAnnouncements')"
              @input="handleSearch"
            />
          </label>
          <Select
            v-model="filters.status"
            :options="statusFilterOptions"
            class="adm-ann-status"
            @change="handleStatusChange"
          />
        </div>
      </section>
      <section class="adm-ann-list" :aria-busy="loading" data-testid="announcement-list">
        <div v-if="loading && announcements.length === 0" class="adm-ann-skeleton">
          <div v-for="index in 4" :key="index" class="adm-ann-skeleton-card">
            <span class="adm-ann-skeleton-line is-short"></span>
            <span class="adm-ann-skeleton-line is-title"></span>
            <span class="adm-ann-skeleton-line"></span>
          </div>
        </div>

        <div v-else-if="announcements.length === 0" class="adm-ann-empty">
          <span class="adm-ann-empty-icon"><Icon name="inbox" size="lg" /></span>
          <p class="adm-ann-empty-title">{{ t('admin.announcements.noResults') }}</p>
          <p class="adm-ann-empty-copy">{{ t('admin.announcements.noResultsHint') }}</p>
          <button type="button" class="btn btn-primary" @click="openCreate">
            <Icon name="plus" size="sm" />
            {{ t('admin.announcements.createAnnouncement') }}
          </button>
        </div>

        <template v-else>
          <article
            v-for="row in announcements"
            :key="row.id"
            class="adm-ann-card"
            :class="`is-${row.category ?? 'system'}`"
            :data-testid="`announcement-card-${row.id}`"
          >
            <span class="adm-ann-card-rail" aria-hidden="true"></span>
            <div class="adm-ann-card-main">
              <div class="adm-ann-card-meta">
                <span class="ann-category-chip" :class="`is-${row.category ?? 'system'}`">
                  <span class="ann-category-dot" aria-hidden="true"></span>
                  {{ categoryLabel(row.category ?? 'system') }}
                </span>
                <span class="adm-ann-badge" :class="`is-${row.status}`">{{ statusLabel(row.status) }}</span>
                <span class="adm-ann-badge is-quiet">
                  <Icon :name="row.notify_mode === 'popup' ? 'bell' : 'eyeOff'" size="xs" />
                  {{ row.notify_mode === 'popup' ? t('admin.announcements.notifyModeLabels.popup') : t('admin.announcements.notifyModeLabels.silent') }}
                </span>
                <span v-if="row.is_pinned" class="ann-pin-badge is-global" data-testid="announcement-global-pinned">
                  <Icon name="globe" size="xs" />
                  {{ t('admin.announcements.pinnedGlobal') }}
                </span>
                <span v-if="row.is_category_pinned" class="ann-pin-badge" data-testid="announcement-category-pinned">
                  <Icon name="pin" size="xs" />
                  {{ t('admin.announcements.pinnedCategory') }}
                </span>
              </div>

              <h2 class="adm-ann-card-title">{{ row.title }}</h2>
              <div class="adm-ann-card-body" tabindex="0" role="region" :aria-label="row.title">
                <MarkdownContent :content="row.content" />
              </div>

              <div class="adm-ann-card-facts">
                <span class="adm-ann-fact">
                  <Icon name="calendar" size="xs" />
                  {{ scheduleLabel(row) }}
                </span>
                <span class="adm-ann-fact">
                  <Icon name="users" size="xs" />
                  {{ targetingSummary(row.targeting) }}
                </span>
                <span class="adm-ann-fact">
                  <Icon name="eye" size="xs" />
                  {{ t('admin.announcements.readCountShort', { count: row.read_count ?? 0 }) }}
                </span>
                <span class="adm-ann-fact is-time">
                  <Icon name="clock" size="xs" />
                  {{ t('admin.announcements.updatedAt', { time: formatDateTime(row.updated_at) }) }}
                </span>
              </div>
            </div>
            <div class="adm-ann-card-actions">
              <button
                type="button"
                class="adm-ann-action"
                :class="{ 'is-on': row.is_pinned }"
                :disabled="pinningId !== null"
                :aria-pressed="Boolean(row.is_pinned)"
                :title="row.is_pinned ? t('admin.announcements.unpinGlobal') : t('admin.announcements.pinGlobal')"
                :aria-label="row.is_pinned ? t('admin.announcements.unpinGlobal') : t('admin.announcements.pinGlobal')"
                :data-testid="`announcement-pin-${row.id}`"
                @click="togglePin(row)"
              >
                <Icon :name="pinningId === row.id ? 'refresh' : 'globe'" size="sm" :class="pinningId === row.id ? 'animate-spin' : ''" />
              </button>
              <button
                type="button"
                class="adm-ann-action"
                :class="{ 'is-on': row.is_category_pinned }"
                :disabled="categoryPinningId !== null"
                :aria-pressed="Boolean(row.is_category_pinned)"
                :title="row.is_category_pinned ? t('admin.announcements.unpinCategory') : t('admin.announcements.pinCategory')"
                :aria-label="row.is_category_pinned ? t('admin.announcements.unpinCategory') : t('admin.announcements.pinCategory')"
                :data-testid="`announcement-category-pin-${row.id}`"
                @click="toggleCategoryPin(row)"
              >
                <Icon :name="categoryPinningId === row.id ? 'refresh' : 'pin'" size="sm" :class="categoryPinningId === row.id ? 'animate-spin' : ''" />
              </button>
              <span class="adm-ann-action-divider" aria-hidden="true"></span>
              <button type="button" class="adm-ann-action" :title="t('admin.announcements.preview')" :aria-label="t('admin.announcements.preview')" @click="openPreview(row)">
                <Icon name="eye" size="sm" />
              </button>
              <button type="button" class="adm-ann-action" :title="t('admin.announcements.readStatus')" :aria-label="t('admin.announcements.readStatus')" @click="openReadStatus(row)">
                <Icon name="chartBar" size="sm" />
              </button>
              <button type="button" class="adm-ann-action" :title="t('common.edit')" :aria-label="t('common.edit')" @click="openEdit(row)">
                <Icon name="edit" size="sm" />
              </button>
              <button type="button" class="adm-ann-action is-danger" :title="t('common.delete')" :aria-label="t('common.delete')" @click="handleDelete(row)">
                <Icon name="trash" size="sm" />
              </button>
            </div>
          </article>
        </template>
      </section>

      <Pagination
        v-if="pagination.total > 0"
        :page="pagination.page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        @update:page="handlePageChange"
        @update:pageSize="handlePageSizeChange"
      />
    </div>

    <AnnouncementEditor
      :show="showEditor"
      :announcement="editingAnnouncement"
      :groups="subscriptionGroups"
      @close="closeEditor"
      @saved="onSaved"
    />

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('admin.announcements.deleteAnnouncement')"
      :message="deleteMessage"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      danger
      @confirm="confirmDelete"
      @cancel="showDeleteDialog = false"
    />

    <AnnouncementReadStatusDialog
      :show="showReadStatusDialog"
      :announcement-id="readStatusAnnouncementId"
      @close="showReadStatusDialog = false"
    />

    <AnnouncementPopup
      :announcement="previewAnnouncement"
      preview
      @close="previewAnnouncement = null"
    />
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { adminAPI } from '@/api/admin'
import { formatDateTime } from '@/utils/format'
import type {
  AdminGroup,
  Announcement,
  AnnouncementCategory,
  AnnouncementStats,
  AnnouncementTargeting,
} from '@/types'

import AppLayout from '@/components/layout/AppLayout.vue'
import Pagination from '@/components/common/Pagination.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import AnnouncementEditor from '@/components/admin/announcements/AnnouncementEditor.vue'
import AnnouncementReadStatusDialog from '@/components/admin/announcements/AnnouncementReadStatusDialog.vue'
import AnnouncementPopup from '@/components/common/AnnouncementPopup.vue'
import MarkdownContent from '@/components/common/MarkdownContent.vue'

const { t } = useI18n()
const appStore = useAppStore()

const announcements = ref<Announcement[]>([])
const stats = ref<AnnouncementStats | null>(null)
const loading = ref(false)
const pinningId = ref<number | null>(null)
const categoryPinningId = ref<number | null>(null)
const searchQuery = ref('')
const subscriptionGroups = ref<AdminGroup[]>([])

const filters = reactive<{ category: '' | AnnouncementCategory; status: string }>({
  category: '',
  status: '',
})

const pagination = reactive({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0,
})

const categoryKeys: AnnouncementCategory[] = ['system', 'pricing', 'model']

const categoryTabs = computed(() => [
  {
    key: '' as const,
    label: t('admin.announcements.categories.all'),
    count: stats.value?.total ?? pagination.total,
  },
  ...categoryKeys.map((key) => ({
    key,
    label: t(`admin.announcements.categories.${key}`),
    count: stats.value?.by_category?.[key] ?? 0,
  })),
])

const statusFilterOptions = computed(() => [
  { value: '', label: t('admin.announcements.allStatus') },
  { value: 'draft', label: t('admin.announcements.statusLabels.draft') },
  { value: 'active', label: t('admin.announcements.statusLabels.active') },
  { value: 'archived', label: t('admin.announcements.statusLabels.archived') },
])

const categoryLabel = (category: AnnouncementCategory) => t(`admin.announcements.categories.${category}`)

const statusLabel = (status: string) => {
  if (status === 'draft') return t('admin.announcements.statusLabels.draft')
  if (status === 'active') return t('admin.announcements.statusLabels.active')
  if (status === 'archived') return t('admin.announcements.statusLabels.archived')
  return status
}

function targetingSummary(targeting: AnnouncementTargeting) {
  const anyOf = targeting?.any_of ?? []
  if (anyOf.length === 0) return t('admin.announcements.targetingSummaryAll')
  return t('admin.announcements.targetingSummaryCustom', { groups: anyOf.length })
}

function scheduleLabel(row: Announcement): string {
  const starts = row.starts_at ? formatDateTime(row.starts_at) : t('admin.announcements.timeImmediate')
  const ends = row.ends_at ? formatDateTime(row.ends_at) : t('admin.announcements.timeNever')
  return `${starts} → ${ends}`
}
let currentController: AbortController | null = null

async function loadAnnouncements() {
  currentController?.abort()
  const controller = new AbortController()
  currentController = controller
  const { signal } = controller

  try {
    loading.value = true
    const res = await adminAPI.announcements.list(
      pagination.page,
      pagination.page_size,
      {
        category: filters.category || undefined,
        status: filters.status || undefined,
        search: searchQuery.value || undefined,
        sort_by: 'created_at',
        sort_order: 'desc',
      },
      { signal },
    )
    if (signal.aborted || currentController !== controller) return
    announcements.value = res.items
    pagination.total = res.total
    pagination.pages = res.pages
    pagination.page = res.page
    pagination.page_size = res.page_size
  } catch (error: any) {
    if (signal.aborted || currentController !== controller || error?.name === 'AbortError' || error?.code === 'ERR_CANCELED') return
    console.error('Error loading announcements:', error)
    appStore.showError(error.response?.data?.detail || t('admin.announcements.failedToLoad'))
  } finally {
    if (currentController === controller) {
      loading.value = false
      currentController = null
    }
  }
}

async function loadStats() {
  try {
    stats.value = await adminAPI.announcements.stats()
  } catch (error) {
    console.error('Failed to load announcement stats:', error)
  }
}

async function refreshAll() {
  await Promise.all([loadAnnouncements(), loadStats()])
}

function selectCategory(category: '' | AnnouncementCategory) {
  if (filters.category === category) return
  filters.category = category
  pagination.page = 1
  void loadAnnouncements()
}

function handleStatusChange() {
  pagination.page = 1
  void loadAnnouncements()
}

let searchDebounceTimer: number | null = null
function handleSearch() {
  if (searchDebounceTimer) window.clearTimeout(searchDebounceTimer)
  searchDebounceTimer = window.setTimeout(() => {
    pagination.page = 1
    void loadAnnouncements()
  }, 300)
}

function handlePageChange(page: number) {
  pagination.page = page
  void loadAnnouncements()
}

function handlePageSizeChange(pageSize: number) {
  pagination.page_size = pageSize
  pagination.page = 1
  void loadAnnouncements()
}
function applyPinResult(next: Announcement, scope: 'global' | 'category') {
  announcements.value = announcements.value.map((item) => {
    if (item.id === next.id) return { ...item, ...next }
    if (scope === 'global' && next.is_pinned && item.is_pinned) return { ...item, is_pinned: false }
    if (
      scope === 'category'
      && next.is_category_pinned
      && item.is_category_pinned
      && (item.category ?? 'system') === (next.category ?? 'system')
    ) {
      return { ...item, is_category_pinned: false }
    }
    return item
  })
}

async function togglePin(row: Announcement) {
  if (pinningId.value !== null) return
  pinningId.value = row.id
  try {
    const result = await adminAPI.announcements.togglePin(row.id)
    applyPinResult(result.announcement, 'global')
    const message = !result.announcement.is_pinned
      ? 'admin.announcements.unpinGlobalSuccess'
      : result.replaced_announcement_id
        ? 'admin.announcements.pinGlobalReplaced'
        : 'admin.announcements.pinGlobalSuccess'
    appStore.showSuccess(t(message))
    await refreshAll()
  } catch (error: any) {
    console.error('Failed to toggle announcement pin:', error)
    appStore.showError(error.response?.data?.detail || t('admin.announcements.failedToPin'))
  } finally {
    pinningId.value = null
  }
}

async function toggleCategoryPin(row: Announcement) {
  if (categoryPinningId.value !== null) return
  categoryPinningId.value = row.id
  try {
    const result = await adminAPI.announcements.toggleCategoryPin(row.id)
    applyPinResult(result.announcement, 'category')
    const message = !result.announcement.is_category_pinned
      ? 'admin.announcements.unpinCategorySuccess'
      : result.replaced_announcement_id
        ? 'admin.announcements.pinCategoryReplaced'
        : 'admin.announcements.pinCategorySuccess'
    appStore.showSuccess(t(message))
    await refreshAll()
  } catch (error: any) {
    console.error('Failed to toggle announcement category pin:', error)
    appStore.showError(error.response?.data?.detail || t('admin.announcements.failedToPin'))
  } finally {
    categoryPinningId.value = null
  }
}
const showEditor = ref(false)
const editingAnnouncement = ref<Announcement | null>(null)

function openCreate() {
  editingAnnouncement.value = null
  showEditor.value = true
}

function openEdit(row: Announcement) {
  editingAnnouncement.value = row
  showEditor.value = true
}

function closeEditor() {
  showEditor.value = false
  editingAnnouncement.value = null
}

function onSaved() {
  void refreshAll()
}

const showDeleteDialog = ref(false)
const deletingAnnouncement = ref<Announcement | null>(null)

const deleteMessage = computed(() => {
  const base = t('admin.announcements.deleteConfirm')
  if (deletingAnnouncement.value?.is_pinned || deletingAnnouncement.value?.is_category_pinned) {
    return `${base} ${t('admin.announcements.deletePinWarning')}`
  }
  return base
})

function handleDelete(row: Announcement) {
  deletingAnnouncement.value = row
  showDeleteDialog.value = true
}

async function confirmDelete() {
  if (!deletingAnnouncement.value) return
  try {
    await adminAPI.announcements.delete(deletingAnnouncement.value.id)
    appStore.showSuccess(t('common.success'))
    showDeleteDialog.value = false
    deletingAnnouncement.value = null
    await refreshAll()
  } catch (error: any) {
    console.error('Failed to delete announcement:', error)
    appStore.showError(error.response?.data?.detail || t('admin.announcements.failedToDelete'))
  }
}

const showReadStatusDialog = ref(false)
const readStatusAnnouncementId = ref<number | null>(null)
const previewAnnouncement = ref<Announcement | null>(null)

function openPreview(row: Announcement) {
  previewAnnouncement.value = row
}

function openReadStatus(row: Announcement) {
  readStatusAnnouncementId.value = row.id
  showReadStatusDialog.value = true
}

async function loadSubscriptionGroups() {
  try {
    const all = await adminAPI.groups.getAll()
    subscriptionGroups.value = (all || []).filter((group) => group.subscription_type === 'subscription')
  } catch (error) {
    console.error('Error loading groups:', error)
  }
}

onMounted(async () => {
  await loadSubscriptionGroups()
  await refreshAll()
})

onUnmounted(() => {
  if (searchDebounceTimer) window.clearTimeout(searchDebounceTimer)
  currentController?.abort()
})
</script>
<style scoped>
.adm-ann-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.adm-ann-hero {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 1rem;
  overflow: hidden;
  padding: 1.25rem;
  border-radius: 1.5rem;
  background:
    radial-gradient(40rem 16rem at 0% 0%, rgb(255 231 138 / 0.65), transparent 70%),
    var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.adm-ann-hero-copy {
  min-width: 0;
}

.adm-ann-title {
  margin-top: 0.375rem;
  font-size: clamp(1.5rem, 3vw, 2rem);
  font-weight: 800;
  line-height: 1.2;
  letter-spacing: -0.02em;
  color: #3f3420;
}

.adm-ann-subtitle {
  margin-top: 0.25rem;
  font-size: 0.875rem;
  color: #6b6045;
}

.adm-ann-hero-actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.adm-ann-refresh {
  padding: 0.5rem 0.625rem;
}

.adm-ann-stats {
  display: grid;
  grid-column: 1 / -1;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}

.adm-ann-stat {
  display: flex;
  flex-direction: column;
  gap: 0.125rem;
  padding: 0.625rem 0.75rem;
  border-radius: 0.875rem;
  background: color-mix(in srgb, var(--md-sys-color-surface) 70%, transparent);
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.3);
}

.adm-ann-stat dt {
  font-size: 0.6875rem;
  font-weight: 600;
  color: #6b6045;
}

.adm-ann-stat dd {
  font-size: 1.375rem;
  font-weight: 750;
  font-variant-numeric: tabular-nums;
  line-height: 1.3;
  color: #3f3420;
}

.adm-ann-stat.is-active dd { color: #386344; }
.adm-ann-stat.is-global dd { color: #7e5600; }
.adm-ann-stat.is-board dd { color: #0369a1; }

.adm-ann-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.75rem;
}

.adm-ann-capsules {
  display: flex;
  min-width: 0;
  flex: 1 1 auto;
  align-items: center;
  gap: 0.25rem;
  overflow-x: auto;
  padding: 0.25rem;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  box-shadow: inset 0 1px 2px rgb(63 52 32 / 0.06);
  scrollbar-width: none;
}

.adm-ann-capsules::-webkit-scrollbar { display: none; }

.adm-ann-capsule {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 0.375rem;
  padding: 0.4375rem 0.875rem;
  border-radius: 999px;
  font-size: 0.8125rem;
  font-weight: 550;
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 160ms ease, color 160ms ease, box-shadow 160ms ease;
}

.adm-ann-capsule:hover {
  background: color-mix(in srgb, var(--md-sys-color-surface) 55%, transparent);
  color: var(--md-sys-color-on-surface);
}

.adm-ann-capsule.is-active {
  background: var(--md-sys-color-surface);
  color: #7e5600;
  font-weight: 700;
  box-shadow: var(--theme-highlight), 0 1px 2px rgb(63 52 32 / 0.08), 0 4px 10px -6px rgb(151 104 0 / 0.45);
}

.adm-ann-capsule-count {
  padding: 0 0.3125rem;
  border-radius: 999px;
  background: color-mix(in srgb, var(--md-sys-color-on-surface) 6%, transparent);
  font-size: 0.6875rem;
  font-variant-numeric: tabular-nums;
}

.adm-ann-capsule.is-active .adm-ann-capsule-count {
  background: #fff3bd;
  color: #7e5600;
}
.adm-ann-tools {
  display: flex;
  flex: 1 1 20rem;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.adm-ann-search {
  display: flex;
  min-width: 10rem;
  flex: 1;
  align-items: center;
  gap: 0.5rem;
  padding: 0 0.75rem;
  border-radius: 0.875rem;
  background: var(--md-sys-color-surface);
  box-shadow: inset 0 0 0 1px var(--md-sys-color-outline);
  color: var(--md-sys-color-on-surface-variant);
}

.adm-ann-search:focus-within {
  box-shadow: inset 0 0 0 2px var(--md-sys-color-primary);
}

.adm-ann-search-input {
  min-width: 0;
  width: 100%;
  padding: 0.5625rem 0;
  border: 0;
  background: transparent;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface);
  outline: none;
}

.adm-ann-search-input::placeholder {
  color: var(--md-sys-color-placeholder);
}

.adm-ann-status {
  min-width: 8.5rem;
}

.adm-ann-list {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.adm-ann-card {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 0.75rem;
  overflow: hidden;
  padding: 1rem 1rem 1rem 1.25rem;
  border-radius: 1.25rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
  transition: transform 180ms var(--theme-ease-out), box-shadow 180ms ease;
}

.adm-ann-card:hover {
  transform: translateY(-1px);
  box-shadow: var(--theme-highlight), var(--theme-elevation-2);
}

.adm-ann-card-rail {
  position: absolute;
  top: 1rem;
  bottom: 1rem;
  left: 0;
  width: 4px;
  border-radius: 0 999px 999px 0;
  background: #e9b824;
}

.adm-ann-card.is-pricing .adm-ann-card-rail { background: #f08a3c; }
.adm-ann-card.is-model .adm-ann-card-rail { background: #4aa3d6; }

.adm-ann-card-main {
  min-width: 0;
}

.adm-ann-card-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
}

.adm-ann-badge {
  display: inline-flex;
  align-items: center;
  gap: 0.1875rem;
  padding: 0.1875rem 0.5rem;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  font-size: 0.6875rem;
  font-weight: 650;
  color: #6b6045;
}

.adm-ann-badge.is-active {
  background: #e4f0df;
  color: #386344;
}

.adm-ann-badge.is-draft {
  background: #f1ede0;
  color: #6b6045;
}

.adm-ann-badge.is-archived {
  background: #fde8e8;
  color: #b02a20;
}

.adm-ann-badge.is-quiet {
  background: transparent;
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.4);
}

.adm-ann-card-title {
  margin-top: 0.5rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1.0625rem;
  font-weight: 750;
  line-height: 1.35;
  color: var(--md-sys-color-on-surface);
}

.adm-ann-card-body {
  min-width: 0;
  max-height: 7rem;
  margin-top: 0.5rem;
  overflow: auto;
  overflow-wrap: anywhere;
  scrollbar-width: thin;
}

.adm-ann-card-body :deep(.markdown-body) {
  font-size: 0.875rem;
}

.adm-ann-card-facts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem 0.875rem;
  margin-top: 0.625rem;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.adm-ann-fact {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  font-variant-numeric: tabular-nums;
}

.adm-ann-fact.is-time {
  opacity: 0.85;
}
.adm-ann-card-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem;
}

.adm-ann-action {
  display: inline-flex;
  width: 2.125rem;
  height: 2.125rem;
  align-items: center;
  justify-content: center;
  border-radius: 0.625rem;
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 150ms ease, color 150ms ease;
}

.adm-ann-action:hover:not(:disabled) {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.adm-ann-action:disabled {
  cursor: wait;
  opacity: 0.55;
}

.adm-ann-action.is-on {
  background: #fff3bd;
  color: #7e5600;
}

.adm-ann-action.is-danger:hover {
  background: #fde8e8;
  color: #b02a20;
}

.adm-ann-action-divider {
  width: 1px;
  height: 1.25rem;
  margin: 0 0.1875rem;
  background: rgb(215 193 106 / 0.4);
}

.ann-category-chip {
  display: inline-flex;
  width: fit-content;
  align-items: center;
  gap: 0.3125rem;
  padding: 0.1875rem 0.5rem;
  border-radius: 999px;
  background: #fff3bd;
  font-size: 0.6875rem;
  font-weight: 700;
  color: #7e5600;
}

.ann-category-chip.is-pricing {
  background: #ffedd5;
  color: #b34a0d;
}

.ann-category-chip.is-model {
  background: #e0f2fe;
  color: #0369a1;
}

.ann-category-dot {
  width: 0.375rem;
  height: 0.375rem;
  border-radius: 999px;
  background: currentColor;
}

.ann-pin-badge {
  display: inline-flex;
  align-items: center;
  gap: 0.1875rem;
  padding: 0.125rem 0.375rem;
  border-radius: 999px;
  background: #faf3dc;
  font-size: 0.625rem;
  font-weight: 650;
  color: #6b6045;
}

.ann-pin-badge.is-global {
  background: #3f3420;
  color: #fff3bd;
}

.adm-ann-skeleton {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.adm-ann-skeleton-card {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 1.25rem;
  border-radius: 1.25rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.adm-ann-skeleton-line {
  display: block;
  width: 70%;
  height: 0.625rem;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  animation: adm-ann-pulse 1.4s ease-in-out infinite;
}

.adm-ann-skeleton-line.is-short { width: 20%; }
.adm-ann-skeleton-line.is-title { width: 48%; height: 0.875rem; }

.adm-ann-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 3rem 1rem;
  border-radius: 1.25rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
  text-align: center;
}

.adm-ann-empty-icon {
  display: inline-flex;
  width: 3.5rem;
  height: 3.5rem;
  align-items: center;
  justify-content: center;
  margin-bottom: 0.75rem;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
}

.adm-ann-empty-title {
  font-size: 1rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
}

.adm-ann-empty-copy {
  margin: 0.25rem 0 1rem;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface-variant);
}

@keyframes adm-ann-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.55; }
}

@media (min-width: 640px) {
  .adm-ann-hero { padding: 1.5rem; }
  .adm-ann-stats { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}

@media (min-width: 1024px) {
  .adm-ann-card {
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: stretch;
    padding: 1.125rem 1.125rem 1.125rem 1.5rem;
  }

  .adm-ann-card-main {
    display: flex;
    flex-direction: column;
  }

  .adm-ann-card-body {
    flex: 1 1 auto;
    max-height: 22rem;
    padding-right: 0.5rem;
  }

  .adm-ann-card-facts {
    padding-top: 0.625rem;
    border-top: 1px solid color-mix(in srgb, var(--md-sys-color-outline) 24%, transparent);
  }

  .adm-ann-card-actions {
    flex-direction: column;
    align-self: center;
    gap: 0.25rem;
  }

  .adm-ann-action-divider {
    width: 1.25rem;
    height: 1px;
    margin: 0.1875rem 0;
  }
}

@media (max-width: 639px) {
  .adm-ann-hero {
    grid-template-columns: minmax(0, 1fr);
    padding: 1.125rem;
  }

  .adm-ann-hero-actions {
    width: 100%;
  }

  .adm-ann-hero-actions .btn-primary {
    flex: 1;
  }

  .adm-ann-toolbar {
    align-items: stretch;
  }

  .adm-ann-capsules {
    width: 100%;
  }

  .adm-ann-tools {
    flex-basis: 100%;
  }

  .adm-ann-status {
    min-width: 0;
    flex: 1;
  }

  .adm-ann-card-title {
    white-space: normal;
  }

  .adm-ann-card-actions {
    padding-top: 0.25rem;
    border-top: 1px solid rgb(215 193 106 / 0.3);
  }

  .adm-ann-action {
    flex: 1;
  }
}

@media (prefers-reduced-motion: reduce) {
  .adm-ann-card,
  .adm-ann-card:hover {
    transform: none;
    transition: none;
  }

  .adm-ann-skeleton-line {
    animation: none;
  }
}
</style>
