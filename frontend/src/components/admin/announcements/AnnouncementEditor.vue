<template>
  <BaseDialog
    :show="show"
    :title="isEditing ? t('admin.announcements.editAnnouncement') : t('admin.announcements.createAnnouncement')"
    width="extra-wide"
    panel-class="ann-editor-dialog"
    @close="handleClose"
  >
    <form id="announcement-editor-form" class="ann-editor" @submit.prevent="handleSave">
      <div class="ann-editor-main">
        <section class="ann-field">
          <label class="input-label" for="ann-title">{{ t('admin.announcements.form.title') }}</label>
          <input
            id="ann-title"
            v-model="form.title"
            type="text"
            class="input ann-title-input"
            maxlength="200"
            :placeholder="t('admin.announcements.form.titlePlaceholder')"
            required
          />
          <p class="input-hint ann-count">{{ form.title.length }}/200</p>
        </section>

        <section class="ann-field">
          <div class="ann-field-head">
            <label class="input-label !mb-0">{{ t('admin.announcements.form.category') }}</label>
            <span class="input-hint !mt-0">{{ t('admin.announcements.form.categoryHint') }}</span>
          </div>
          <div class="ann-category-picker" role="radiogroup" :aria-label="t('admin.announcements.form.category')">
            <button
              v-for="category in categoryOptions"
              :key="category.value"
              type="button"
              role="radio"
              class="ann-category-option"
              :class="[{ 'is-active': form.category === category.value }, `is-${category.value}`]"
              :aria-checked="form.category === category.value"
              :data-testid="`ann-category-${category.value}`"
              @click="form.category = category.value"
            >
              <span class="ann-category-option-icon"><Icon :name="category.icon" size="sm" /></span>
              <span class="ann-category-option-copy">
                <span class="ann-category-option-label">{{ category.label }}</span>
                <span class="ann-category-option-hint">{{ category.hint }}</span>
              </span>
              <span class="ann-category-option-check" aria-hidden="true">
                <Icon v-if="form.category === category.value" name="check" size="xs" />
              </span>
            </button>
          </div>
        </section>

        <section class="ann-field ann-content-field">
          <div class="ann-field-head">
            <label class="input-label !mb-0" for="ann-content">{{ t('admin.announcements.form.content') }}</label>
            <span class="input-hint !mt-0">{{ t('admin.announcements.form.charCount', { count: contentLength }) }}</span>
          </div>

          <div class="ann-editor-tabs" role="tablist" :aria-label="t('admin.announcements.form.markdownTools')">
            <button
              type="button"
              role="tab"
              class="ann-editor-tab"
              :class="{ 'is-active': mode === 'write' }"
              :aria-selected="mode === 'write'"
              @click="mode = 'write'"
            >
              {{ t('admin.announcements.form.write') }}
            </button>
            <button
              type="button"
              role="tab"
              class="ann-editor-tab"
              :class="{ 'is-active': mode === 'preview' }"
              :aria-selected="mode === 'preview'"
              data-testid="ann-editor-preview-tab"
              @click="mode = 'preview'"
            >
              {{ t('admin.announcements.form.preview') }}
            </button>
            <span class="ann-editor-tab-hint">{{ t('admin.announcements.form.markdownTools') }}</span>
          </div>

          <div class="ann-editor-toolbar" role="toolbar" :aria-label="t('admin.announcements.form.markdownTools')">
            <button
              v-for="tool in tools"
              :key="tool.key"
              type="button"
              class="ann-tool"
              :title="tool.label"
              :aria-label="tool.label"
              :data-testid="`ann-tool-${tool.key}`"
              @click="applyTool(tool)"
            >
              {{ tool.glyph }}
            </button>
          </div>

          <textarea
            v-show="mode === 'write'"
            ref="contentRef"
            id="ann-content"
            v-model="form.content"
            class="input ann-content-input"
            rows="14"
            :placeholder="t('admin.announcements.form.contentPlaceholder')"
            required
          ></textarea>
          <div v-show="mode === 'preview'" class="ann-preview" data-testid="ann-editor-preview">
            <MarkdownContent v-if="form.content.trim()" :content="form.content" />
            <p v-else class="ann-preview-empty">{{ t('admin.announcements.form.previewEmpty') }}</p>
          </div>
        </section>

        <section class="ann-field">
          <AnnouncementTargetingEditor v-model="form.targeting" :groups="groups" />
        </section>
      </div>
      <aside class="ann-editor-side">
        <section class="ann-side-card">
          <h3 class="ann-side-title">{{ t('admin.announcements.form.publish') }}</h3>
          <div class="ann-field">
            <label class="input-label">{{ t('admin.announcements.form.status') }}</label>
            <Select v-model="form.status" :options="statusOptions" />
          </div>
          <div class="ann-field">
            <label class="input-label">{{ t('admin.announcements.form.notifyMode') }}</label>
            <Select v-model="form.notify_mode" :options="notifyModeOptions" />
            <p class="input-hint">{{ t('admin.announcements.form.notifyModeHint') }}</p>
          </div>
        </section>

        <section class="ann-side-card">
          <h3 class="ann-side-title">{{ t('admin.announcements.form.schedule') }}</h3>
          <div class="ann-field">
            <label class="input-label">{{ t('admin.announcements.form.startsAt') }}</label>
            <input v-model="form.starts_at_str" type="datetime-local" class="input" />
            <p class="input-hint">{{ t('admin.announcements.form.startsAtHint') }}</p>
          </div>
          <div class="ann-field">
            <label class="input-label">{{ t('admin.announcements.form.endsAt') }}</label>
            <input v-model="form.ends_at_str" type="datetime-local" class="input" />
            <p class="input-hint">{{ t('admin.announcements.form.endsAtHint') }}</p>
          </div>
        </section>

        <section class="ann-side-card">
          <h3 class="ann-side-title">{{ t('admin.announcements.form.pins') }}</h3>
          <div class="ann-pin-toggles">
            <button
              type="button"
              class="ann-pin-toggle"
              :class="{ 'is-active': form.is_pinned }"
              :aria-pressed="form.is_pinned"
              data-testid="ann-editor-global-pin"
              @click="form.is_pinned = !form.is_pinned"
            >
              <span class="ann-pin-toggle-icon"><Icon name="globe" size="sm" /></span>
              <span class="ann-pin-toggle-copy">
                <span class="ann-pin-toggle-label">{{ t('admin.announcements.pinnedGlobal') }}</span>
                <span class="ann-pin-toggle-hint">{{ t('admin.announcements.pinGlobalHint') }}</span>
              </span>
              <span class="ann-pin-toggle-check"><Icon v-if="form.is_pinned" name="check" size="xs" /></span>
            </button>
            <button
              type="button"
              class="ann-pin-toggle"
              :class="{ 'is-active': form.is_category_pinned }"
              :aria-pressed="form.is_category_pinned"
              data-testid="ann-editor-category-pin"
              @click="form.is_category_pinned = !form.is_category_pinned"
            >
              <span class="ann-pin-toggle-icon"><Icon name="pin" size="sm" /></span>
              <span class="ann-pin-toggle-copy">
                <span class="ann-pin-toggle-label">{{ t('admin.announcements.pinnedCategory') }}</span>
                <span class="ann-pin-toggle-hint">{{ t('admin.announcements.pinCategoryHint') }}</span>
              </span>
              <span class="ann-pin-toggle-check"><Icon v-if="form.is_category_pinned" name="check" size="xs" /></span>
            </button>
          </div>
          <p class="ann-side-note">{{ t('admin.announcements.pinScopeHint') }}</p>
        </section>

        <section class="ann-side-card is-tip">
          <h3 class="ann-side-title">{{ t('admin.announcements.form.audience') }}</h3>
          <p class="ann-side-note">{{ targetingSummary }}</p>
        </section>
      </aside>
    </form>

    <template #footer>
      <div class="ann-editor-footer">
        <span class="ann-editor-footer-hint">
          <Icon name="infoCircle" size="xs" />
          {{ isEditing ? t('admin.announcements.updatedAt', { time: formatDateTime(announcement?.updated_at ?? new Date().toISOString()) }) : t('admin.announcements.form.markdownTools') }}
        </span>
        <div class="ann-editor-footer-actions">
          <button type="button" class="btn btn-secondary" @click="handleClose">{{ t('common.cancel') }}</button>
          <button type="submit" form="announcement-editor-form" class="btn btn-primary" :disabled="saving" data-testid="ann-editor-save">
            <Icon :name="saving ? 'refresh' : 'check'" size="sm" :class="saving ? 'animate-spin' : ''" />
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>
<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import { formatDateTime, formatDateTimeLocalInput, parseDateTimeLocalInput } from '@/utils/format'
import type { AdminGroup, Announcement, AnnouncementCategory, AnnouncementTargeting } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import MarkdownContent from '@/components/common/MarkdownContent.vue'
import AnnouncementTargetingEditor from '@/components/admin/announcements/AnnouncementTargetingEditor.vue'

type CategoryOption = {
  value: AnnouncementCategory
  label: string
  hint: string
  icon: 'server' | 'dollar' | 'sparkles'
}

type Tool = {
  key: string
  glyph: string
  label: string
  before?: string
  after?: string
  prefix?: string
  block?: string
}

const props = defineProps<{
  show: boolean
  announcement?: Announcement | null
  groups: AdminGroup[]
}>()

const emit = defineEmits<{
  close: []
  saved: []
}>()

const { t } = useI18n()
const appStore = useAppStore()
const saving = ref(false)
const mode = ref<'write' | 'preview'>('write')
const contentRef = ref<HTMLTextAreaElement | null>(null)
const isEditing = computed(() => Boolean(props.announcement))

const form = reactive({
  title: '',
  content: '',
  category: 'system' as AnnouncementCategory,
  // A new announcement is published live and pops up by default; admins can
  // switch back to draft/silent when they only want to stage it.
  status: 'active',
  notify_mode: 'popup',
  is_pinned: false,
  is_category_pinned: false,
  starts_at_str: '',
  ends_at_str: '',
  targeting: { any_of: [] } as AnnouncementTargeting,
})

const categoryOptions = computed<CategoryOption[]>(() => [
  {
    value: 'system',
    label: t('admin.announcements.categories.system'),
    hint: t('admin.announcements.categoryHints.system'),
    icon: 'server',
  },
  {
    value: 'pricing',
    label: t('admin.announcements.categories.pricing'),
    hint: t('admin.announcements.categoryHints.pricing'),
    icon: 'dollar',
  },
  {
    value: 'model',
    label: t('admin.announcements.categories.model'),
    hint: t('admin.announcements.categoryHints.model'),
    icon: 'sparkles',
  },
])

const statusOptions = computed(() => [
  { value: 'draft', label: t('admin.announcements.statusLabels.draft') },
  { value: 'active', label: t('admin.announcements.statusLabels.active') },
  { value: 'archived', label: t('admin.announcements.statusLabels.archived') },
])

const notifyModeOptions = computed(() => [
  { value: 'silent', label: t('admin.announcements.notifyModeLabels.silent') },
  { value: 'popup', label: t('admin.announcements.notifyModeLabels.popup') },
])

const contentLength = computed(() => Array.from(form.content).length)

const tools = computed<Tool[]>(() => [
  { key: 'bold', glyph: 'B', label: t('admin.announcements.form.bold'), before: '**', after: '**' },
  { key: 'italic', glyph: 'I', label: t('admin.announcements.form.italic'), before: '*', after: '*' },
  { key: 'heading', glyph: 'H2', label: t('admin.announcements.form.heading'), prefix: '## ' },
  { key: 'quote', glyph: '❝', label: t('admin.announcements.form.quote'), prefix: '> ' },
  { key: 'bullet', glyph: '•', label: t('admin.announcements.form.bulletList'), prefix: '- ' },
  { key: 'ordered', glyph: '1.', label: t('admin.announcements.form.numberedList'), prefix: '1. ' },
  { key: 'link', glyph: '↗', label: t('admin.announcements.form.link'), before: '[', after: '](https://)' },
  { key: 'code', glyph: '<>', label: t('admin.announcements.form.inlineCode'), before: '`', after: '`' },
  { key: 'codeBlock', glyph: '{}', label: t('admin.announcements.form.codeBlock'), block: '```\n\n```' },
  {
    key: 'table',
    glyph: '▦',
    label: t('admin.announcements.form.table'),
    block: '| 列 1 | 列 2 |\n| --- | --- |\n| 内容 | 内容 |\n',
  },
  { key: 'divider', glyph: '—', label: t('admin.announcements.form.divider'), block: '\n---\n' },
])

const targetingSummary = computed(() => {
  const groups = form.targeting?.any_of ?? []
  if (groups.length === 0) return t('admin.announcements.targetingSummaryAll')
  return t('admin.announcements.targetingSummaryCustom', { groups: groups.length })
})
function resetForm() {
  form.title = ''
  form.content = ''
  form.category = 'system'
  form.status = 'active'
  form.notify_mode = 'popup'
  form.is_pinned = false
  form.is_category_pinned = false
  form.starts_at_str = ''
  form.ends_at_str = ''
  form.targeting = { any_of: [] }
  mode.value = 'write'
}

function fillForm(announcement: Announcement) {
  form.title = announcement.title
  form.content = announcement.content
  form.category = announcement.category ?? 'system'
  form.status = announcement.status
  form.notify_mode = announcement.notify_mode || 'popup'
  form.is_pinned = Boolean(announcement.is_pinned)
  form.is_category_pinned = Boolean(announcement.is_category_pinned)
  form.starts_at_str = announcement.starts_at
    ? formatDateTimeLocalInput(Math.floor(new Date(announcement.starts_at).getTime() / 1000))
    : ''
  form.ends_at_str = announcement.ends_at
    ? formatDateTimeLocalInput(Math.floor(new Date(announcement.ends_at).getTime() / 1000))
    : ''
  form.targeting = announcement.targeting ?? { any_of: [] }
  mode.value = 'write'
}

watch(
  () => props.show,
  (show) => {
    if (!show) return
    if (props.announcement) fillForm(props.announcement)
    else resetForm()
  },
  { immediate: true },
)

watch(
  () => props.announcement,
  (announcement) => {
    if (props.show && announcement) fillForm(announcement)
  },
)

function setTextareaSelection(start: number, end: number) {
  void nextTick(() => {
    const element = contentRef.value
    if (!element) return
    element.focus()
    element.setSelectionRange(start, end)
  })
}

function applyTool(tool: Tool) {
  const element = contentRef.value
  if (!element) return
  const content = form.content
  const start = element.selectionStart ?? content.length
  const end = element.selectionEnd ?? start
  const selected = content.slice(start, end)

  if (tool.block !== undefined) {
    const inserted = tool.block
    form.content = content.slice(0, start) + inserted + content.slice(end)
    const caret = start + inserted.length
    setTextareaSelection(caret, caret)
    return
  }

  if (tool.prefix !== undefined) {
    const lineStart = content.lastIndexOf('\n', Math.max(start - 1, 0)) + 1
    form.content = content.slice(0, lineStart) + tool.prefix + content.slice(lineStart)
    const caret = start + tool.prefix.length
    setTextareaSelection(caret, end + tool.prefix.length)
    return
  }

  const before = tool.before ?? ''
  const after = tool.after ?? ''
  form.content = content.slice(0, start) + before + selected + after + content.slice(end)
  setTextareaSelection(start + before.length, start + before.length + selected.length)
}

function buildCreatePayload() {
  return {
    title: form.title.trim(),
    content: form.content.trim(),
    category: form.category,
    status: form.status as Announcement['status'],
    notify_mode: form.notify_mode as Announcement['notify_mode'],
    is_pinned: form.is_pinned,
    is_category_pinned: form.is_category_pinned,
    targeting: form.targeting,
    starts_at: parseDateTimeLocalInput(form.starts_at_str) ?? undefined,
    ends_at: parseDateTimeLocalInput(form.ends_at_str) ?? undefined,
  }
}

function buildUpdatePayload(original: Announcement) {
  const payload: Record<string, unknown> = {}

  if (form.title !== original.title) payload.title = form.title
  if (form.content !== original.content) payload.content = form.content
  if (form.category !== (original.category ?? 'system')) payload.category = form.category
  if (form.status !== original.status) payload.status = form.status
  if (form.notify_mode !== (original.notify_mode || 'silent')) payload.notify_mode = form.notify_mode
  if (form.is_pinned !== Boolean(original.is_pinned)) payload.is_pinned = form.is_pinned
  if (form.is_category_pinned !== Boolean(original.is_category_pinned)) payload.is_category_pinned = form.is_category_pinned

  const originalStarts = original.starts_at ? Math.floor(new Date(original.starts_at).getTime() / 1000) : null
  const originalEnds = original.ends_at ? Math.floor(new Date(original.ends_at).getTime() / 1000) : null
  const newStarts = parseDateTimeLocalInput(form.starts_at_str)
  const newEnds = parseDateTimeLocalInput(form.ends_at_str)
  if (newStarts !== originalStarts) payload.starts_at = newStarts === null ? 0 : newStarts
  if (newEnds !== originalEnds) payload.ends_at = newEnds === null ? 0 : newEnds

  if (JSON.stringify(form.targeting ?? {}) !== JSON.stringify(original.targeting ?? {})) {
    payload.targeting = form.targeting
  }

  return payload
}
async function handleSave() {
  if (saving.value) return
  const title = form.title.trim()
  const content = form.content.trim()
  if (!title || !content) return

  const startsAt = parseDateTimeLocalInput(form.starts_at_str)
  const endsAt = parseDateTimeLocalInput(form.ends_at_str)
  if (startsAt !== null && endsAt !== null && startsAt >= endsAt) {
    appStore.showError(t('admin.announcements.invalidSchedule'))
    return
  }

  saving.value = true
  try {
    if (!props.announcement) {
      await adminAPI.announcements.create(buildCreatePayload())
      appStore.showSuccess(t('admin.announcements.created'))
    } else {
      const payload = buildUpdatePayload(props.announcement)
      if (Object.keys(payload).length === 0) {
        emit('close')
        return
      }
      await adminAPI.announcements.update(props.announcement.id, payload)
      appStore.showSuccess(t('admin.announcements.updated'))
    }
    emit('saved')
    emit('close')
  } catch (error: any) {
    console.error('Failed to save announcement:', error)
    appStore.showError(
      error.response?.data?.detail
        || (props.announcement ? t('admin.announcements.failedToUpdate') : t('admin.announcements.failedToCreate'))
    )
  } finally {
    saving.value = false
  }
}

function handleClose() {
  if (saving.value) return
  emit('close')
}
</script>

<style scoped>
.ann-editor {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.25rem;
}

.ann-editor-main,
.ann-editor-side {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 1rem;
}

.ann-field {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.375rem;
}

.ann-field-head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 0.25rem 0.75rem;
}

.ann-title-input {
  font-size: 1.0625rem;
  font-weight: 650;
}

.ann-count {
  align-self: flex-end;
  margin-top: -0.125rem;
  font-variant-numeric: tabular-nums;
}

.ann-category-picker {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
  gap: 0.5rem;
}

.ann-category-option {
  display: flex;
  align-items: flex-start;
  gap: 0.625rem;
  padding: 0.75rem 0.8125rem;
  border-radius: 1rem;
  background: #fffbe8;
  text-align: left;
  box-shadow: inset 0 0 0 1px transparent;
  transition: background-color 160ms ease, box-shadow 160ms ease;
}

.ann-category-option:hover {
  background: #fff8d8;
}

.ann-category-option.is-active {
  background: #fff3bd;
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.7);
}

.ann-category-option-icon {
  display: inline-flex;
  width: 2.125rem;
  height: 2.125rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.75rem;
  background: var(--md-sys-color-surface);
  color: #7e5600;
}

.ann-category-option.is-pricing .ann-category-option-icon {
  color: #b34a0d;
}

.ann-category-option.is-model .ann-category-option-icon {
  color: #0369a1;
}

.ann-category-option-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 0.125rem;
}

.ann-category-option-label {
  font-size: 0.8125rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
  overflow-wrap: anywhere;
}

.ann-category-option-hint {
  font-size: 0.6875rem;
  line-height: 1.35;
  color: var(--md-sys-color-on-surface-variant);
  overflow-wrap: anywhere;
}

.ann-category-option-check {
  display: inline-flex;
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  color: #7e5600;
}

.ann-category-option.is-active .ann-category-option-check {
  background: var(--md-sys-color-surface);
}
.ann-content-field {
  gap: 0.5rem;
}

.ann-editor-tabs {
  display: flex;
  align-items: center;
  gap: 0.25rem;
}

.ann-editor-tab {
  padding: 0.3125rem 0.75rem;
  border-radius: 999px;
  font-size: 0.75rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface-variant);
  transition: background-color 160ms ease, color 160ms ease;
}

.ann-editor-tab:hover {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.ann-editor-tab.is-active {
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
  box-shadow: var(--theme-highlight), 0 2px 8px -4px rgb(151 104 0 / 0.4);
}

.ann-editor-tab-hint {
  margin-left: auto;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ann-editor-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem;
  padding: 0.3125rem;
  border-radius: 0.875rem;
  background: var(--md-sys-color-surface-container);
}

.ann-tool {
  display: inline-flex;
  min-width: 2rem;
  height: 1.875rem;
  align-items: center;
  justify-content: center;
  padding: 0 0.375rem;
  border-radius: 0.5rem;
  font-size: 0.75rem;
  font-weight: 700;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  color: #6b6045;
  transition: background-color 150ms ease, color 150ms ease;
}

.ann-tool:hover {
  background: var(--md-sys-color-surface);
  color: #7e5600;
}

.ann-content-input {
  min-height: 18rem;
  resize: vertical;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.8125rem;
  line-height: 1.7;
}

.ann-preview {
  min-height: 18rem;
  max-height: 28rem;
  overflow-y: auto;
  padding: 1rem 1.125rem;
  border-radius: 0.875rem;
  background: var(--md-sys-color-surface);
  box-shadow: inset 0 0 0 1px var(--md-sys-color-outline);
}

.ann-preview-empty {
  display: flex;
  min-height: 16rem;
  align-items: center;
  justify-content: center;
  font-size: 0.8125rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ann-side-card {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  padding: 0.875rem;
  border-radius: 1.125rem;
  background: #fffbe8;
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.28);
}

.ann-side-card.is-tip {
  background: color-mix(in srgb, var(--md-sys-color-surface-container) 60%, var(--md-sys-color-surface));
}

.ann-side-title {
  font-size: 0.75rem;
  font-weight: 750;
  letter-spacing: 0.03em;
  color: #6b6045;
  text-transform: uppercase;
}

.ann-side-note {
  font-size: 0.75rem;
  line-height: 1.55;
  color: var(--md-sys-color-on-surface-variant);
}

.ann-pin-toggles {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.ann-pin-toggle {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.625rem;
  border-radius: 0.875rem;
  background: var(--md-sys-color-surface);
  text-align: left;
  box-shadow: inset 0 0 0 1px transparent;
  transition: background-color 160ms ease, box-shadow 160ms ease;
}

.ann-pin-toggle:hover {
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.5);
}

.ann-pin-toggle.is-active {
  background: #fff3bd;
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.7);
}

.ann-pin-toggle-icon {
  display: inline-flex;
  width: 1.875rem;
  height: 1.875rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.625rem;
  background: var(--md-sys-color-surface-container);
  color: #6b6045;
}

.ann-pin-toggle.is-active .ann-pin-toggle-icon {
  background: #3f3420;
  color: #fff3bd;
}

.ann-pin-toggle-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 0.0625rem;
}

.ann-pin-toggle-label {
  font-size: 0.75rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
}

.ann-pin-toggle-hint {
  font-size: 0.6875rem;
  line-height: 1.35;
  color: var(--md-sys-color-on-surface-variant);
}

.ann-pin-toggle-check {
  display: inline-flex;
  width: 1.125rem;
  height: 1.125rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  color: #7e5600;
}

.ann-pin-toggle.is-active .ann-pin-toggle-check {
  background: var(--md-sys-color-primary);
}

.ann-editor-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}

.ann-editor-footer-hint {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.ann-editor-footer-actions {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.5rem;
}

@media (min-width: 1024px) {
  .ann-editor {
    grid-template-columns: minmax(0, 1fr) 18rem;
    gap: 1.5rem;
  }

  .ann-editor-side {
    position: sticky;
    top: 0;
    align-self: start;
  }
}

@media (max-width: 639px) {
  .ann-editor-footer {
    flex-direction: column;
    align-items: stretch;
    gap: 0.5rem;
  }

  .ann-editor-footer-hint {
    justify-content: center;
    text-align: center;
    line-height: 1.4;
  }

  .ann-editor-footer-actions {
    width: 100%;
    flex: none;
    flex-wrap: nowrap;
  }

  .ann-editor-footer-actions .btn {
    flex: 1 1 0;
    min-width: 0;
    min-height: 2.75rem;
    padding-inline: 0.75rem;
    white-space: nowrap;
  }

  .ann-editor-footer-actions .btn svg {
    flex-shrink: 0;
  }

  .ann-category-option {
    align-items: center;
    padding: 0.625rem 0.75rem;
  }

  .ann-editor-tab-hint {
    display: none;
  }

  .ann-content-input,
  .ann-preview {
    min-height: 14rem;
  }
}
</style>
