<template>
  <AppLayout>
    <section class="video-workbench" @paste="onPaste">
      <header class="workbench-heading">
        <div class="heading-title"><Icon name="play" size="lg" /><h2>{{ t('videoWorkbench.title') }}</h2></div>
        <span class="activity"><span :class="{ busy: activeCount > 0 }"></span>{{ t('videoWorkbench.activeCount', { count: activeCount, max: settings.max_concurrent }) }}</span>
      </header>
      <div v-if="settings.announcement" class="announcement" role="status"><Icon name="infoCircle" size="sm" /><MarkdownContent :content="settings.announcement" /></div>
      <div v-if="tab === 'workbench' && (submissionError || recentTaskError)" class="workbench-message error" role="alert">
        <Icon name="exclamationCircle" size="sm" /><span>{{ t(`videoWorkbench.errors.${submissionError || recentTaskError}`) }}</span>
        <button v-if="recentTaskError && !submissionError" type="button" @click="tab = 'tasks'">{{ t('videoWorkbench.viewTask') }}</button>
      </div>
      <div v-if="tasksError" class="workbench-message error" role="alert">
        <Icon name="exclamationCircle" size="sm" /><span>{{ t('videoWorkbench.tasksError') }}</span>
        <button type="button" @click="refreshTasks">{{ t('videoWorkbench.retry') }}</button>
      </div>
      <p v-else-if="loaded && !settings.enabled" class="workbench-message">{{ t('videoWorkbench.unavailable') }}</p>

      <form v-show="tab === 'workbench'" id="video-workbench-panel" class="workbench-form" role="tabpanel" aria-labelledby="video-workbench-tab" @submit.prevent="submit">
        <div class="creative-column">
          <div class="field-title"><label for="video-prompt">{{ t('videoWorkbench.prompt') }}</label><span>{{ form.prompt.length.toLocaleString() }} / 32,000</span></div>
          <textarea id="video-prompt" v-model="form.prompt" maxlength="32000" :placeholder="t('videoWorkbench.promptPlaceholder')" class="prompt-input" spellcheck="false"></textarea>
          <div class="key-model-fields">
            <div class="parameter-field">
              <label for="video-key">{{ t('videoWorkbench.apiKey') }}</label>
              <Select id="video-key" v-model="selectedKeyId" :options="keyOptions" :aria-label="t('videoWorkbench.apiKey')" :placeholder="loadingKeys ? t('common.loading') : t('videoWorkbench.chooseKey')" :disabled="loadingKeys || submitting" />
            </div>
            <div class="parameter-field">
              <label for="video-model">{{ t('videoWorkbench.model') }}</label>
              <Select id="video-model" v-model="form.model" :options="modelOptions" :aria-label="t('videoWorkbench.model')" :placeholder="loadingModels ? t('common.loading') : t('videoWorkbench.chooseModel')" :disabled="!selectedKey || loadingModels || submitting" />
            </div>
          </div>
          <div v-if="keysError || (!loadingKeys && !keys.length)" class="inline-state">
            <span>{{ t(keysError ? 'videoWorkbench.keysError' : 'videoWorkbench.noKeys') }}</span>
            <button v-if="keysError" type="button" @click="loadKeys">{{ t('videoWorkbench.retry') }}</button>
            <router-link v-else to="/keys">{{ t('videoWorkbench.manageKeys') }}<Icon name="arrowRight" size="xs" /></router-link>
          </div>
          <div v-else-if="modelsError || (selectedKey && !loadingModels && !models.length)" class="inline-state">
            <span>{{ t(modelsError ? 'videoWorkbench.modelsError' : 'videoWorkbench.noModels') }}</span>
            <button type="button" @click="loadModels">{{ t('videoWorkbench.retry') }}</button>
          </div>
        </div>

        <div class="parameters-column">
          <div v-for="kind in mediaKinds" :key="kind.id" class="reference-field">
            <div class="field-title reference-title" :class="{ 'reference-title--unavailable': referenceLimit(kind.id) === 0 }">
              <span>{{ t(`videoWorkbench.${kind.id}`) }}</span>
              <span class="reference-status" :class="{ 'reference-status--unavailable': referenceLimit(kind.id) === 0 }" aria-live="polite">
                <Icon :name="referenceLimit(kind.id) === 0 ? kind.unavailableIcon : kind.icon" size="sm" aria-hidden="true" />
                {{ referenceStatusText(kind) }}
              </span>
            </div>
            <div v-if="referenceLimit(kind.id) > 0 || references[kind.id].length" class="reference-strip" :data-reference-kind="kind.id" @dragover.prevent @drop.prevent="kind.id === 'images' && onImageDrop($event)">
              <div v-for="(reference, index) in references[kind.id]" :key="reference.id" class="reference-item" :title="reference.name">
                <img v-if="kind.id === 'images' && reference.file" :src="reference.url" :alt="reference.name" />
                <template v-else><Icon :name="reference.remoteURL ? 'link' : 'document'" size="lg" /><span>{{ reference.name }}</span></template>
                <button type="button" :title="t('videoWorkbench.removeReference')" :aria-label="t('videoWorkbench.removeReference')" @click="removeReference(kind.id, index)"><Icon name="x" size="xs" /></button>
              </div>
              <button v-if="references[kind.id].length < referenceLimit(kind.id)" class="reference-add" type="button" :aria-label="t(`videoWorkbench.${kind.addLabel}`)" :title="t(`videoWorkbench.${kind.addLabel}`)" :disabled="submitting" @click="fileInputs[kind.id]?.click()"><Icon name="plus" size="lg" /></button>
              <button v-if="references[kind.id].length < referenceLimit(kind.id)" class="reference-add" type="button" :aria-label="t('videoWorkbench.addReferenceURL')" :title="t('videoWorkbench.addReferenceURL')" :aria-expanded="referenceURLVisible[kind.id]" :disabled="submitting" @click="referenceURLVisible[kind.id] = !referenceURLVisible[kind.id]"><Icon name="link" size="lg" /></button>
              <input :ref="element => setFileInput(kind.id, element)" type="file" multiple :accept="kind.accept" :disabled="submitting || references[kind.id].length >= referenceLimit(kind.id)" class="sr-only" tabindex="-1" :aria-label="t(`videoWorkbench.${kind.addLabel}`)" @change="onFileChange(kind.id, $event)" />
            </div>
            <div v-if="referenceURLVisible[kind.id] && references[kind.id].length < referenceLimit(kind.id)" class="reference-url">
              <label class="sr-only" :for="`video-reference-url-${kind.id}`">{{ t('videoWorkbench.referenceURL') }}</label>
              <input :id="`video-reference-url-${kind.id}`" v-model="referenceURLs[kind.id]" type="url" maxlength="8192" placeholder="https://" :disabled="submitting" @keydown.enter.prevent="addReferenceURL(kind.id)" />
              <button type="button" class="icon-button" :title="t('videoWorkbench.addReferenceURL')" :aria-label="t('videoWorkbench.addReferenceURL')" :disabled="submitting || !referenceURLs[kind.id].trim()" @click="addReferenceURL(kind.id)"><Icon name="plus" size="sm" /></button>
            </div>
            <p v-if="references[kind.id].length > referenceLimit(kind.id)" class="validation-error">{{ t('videoWorkbench.uploadLimit', { max: referenceLimit(kind.id) }) }}</p>
            <p v-if="kind.id === 'images' && modelLimits?.requiresImage && !references.images.length" class="validation-error">{{ t('videoWorkbench.referenceImageRequired') }}</p>
          </div>
          <p class="parameter-hint reference-note"><Icon name="infoCircle" size="xs" aria-hidden="true" />{{ t('videoWorkbench.parameterHint') }}</p>
          <div class="dimensions-grid">
            <div class="parameter-field"><label for="video-ratio">{{ t('videoWorkbench.aspectRatio') }}</label><Select id="video-ratio" v-model="form.ratio" :options="ratioOptions" :aria-label="t('videoWorkbench.aspectRatio')" /></div>
            <div class="parameter-field"><label for="video-resolution">{{ t('videoWorkbench.resolution') }}</label><Select id="video-resolution" v-model="form.resolution" :options="resolutionOptions" :aria-label="t('videoWorkbench.resolution')" /></div>
          </div>
          <fieldset class="parameter-field">
            <legend>{{ t('videoWorkbench.duration') }} <small v-if="caps?.min_seconds && minimumSeconds != null">{{ t('videoWorkbench.minSeconds', { count: minimumSeconds }) }}</small></legend>
            <div class="segmented duration-options" :style="{ gridTemplateColumns: `repeat(${durations.length}, minmax(0, 1fr))` }">
              <button v-for="duration in durations" :key="duration" type="button" :class="{ selected: form.duration === duration }" :aria-pressed="form.duration === duration" @click="form.duration = duration">{{ duration === 'custom' ? t('videoWorkbench.custom') : `${duration}s` }}</button>
            </div>
            <div v-if="form.duration === 'custom'" class="custom-duration">
              <label class="sr-only" for="video-custom-duration">{{ t('videoWorkbench.customDuration') }}</label>
              <input id="video-custom-duration" v-model.number="form.customDuration" type="number" :min="minimumSeconds" :max="maximumSeconds" :disabled="!durationRanges.length" step="1" :placeholder="t('videoWorkbench.customDurationPlaceholder')" />
              <span>s</span>
            </div>
            <p v-if="!durationRanges.length" class="validation-error" role="alert">{{ t('videoWorkbench.noDuration') }}</p>
            <p v-else-if="durationEntered && minimumSeconds != null && seconds < minimumSeconds" class="validation-error" role="alert">{{ t('videoWorkbench.tooShort', { min: minimumSeconds }) }}</p>
            <p v-else-if="maximumSeconds != null && seconds > maximumSeconds" class="validation-error" role="alert">{{ t('videoWorkbench.tooLong', { max: maximumSeconds }) }}</p>
            <p v-else-if="durationEntered && Number.isInteger(seconds) && !validDuration" class="validation-error" role="alert">{{ t('videoWorkbench.durationGap', { ranges: formatVideoDurationRanges(durationRanges, t) }) }}</p>
            <p v-else-if="form.duration === 'custom' && form.customDuration !== '' && !validDuration" class="validation-error">{{ modelLimits ? t(modelLimits.fixedDurations ? 'videoWorkbench.fixedModelDuration' : 'videoWorkbench.modelDuration', { min: modelLimits.minDuration, max: modelLimits.maxDuration, durations: modelLimits.durations.join(', ') }) : t('videoWorkbench.invalidDuration') }}</p>
          </fieldset>

          <button class="create-task" type="submit" :disabled="!canSubmit"><Icon :name="submitting ? 'refresh' : 'sparkles'" size="sm" :class="{ 'animate-spin': submitting }" />{{ t(submitting ? 'videoWorkbench.submitting' : 'videoWorkbench.create') }}<Icon name="arrowRight" size="sm" /></button>
        </div>
      </form>

      <div v-show="tab === 'tasks'" id="video-tasks-panel" class="tasks-panel" role="tabpanel" aria-labelledby="video-tasks-tab">
        <div class="task-notice"><Icon name="cloud" size="md" /><p>{{ t('videoWorkbench.retention', { minutes: settings.retention_minutes }) }}</p></div>
        <div class="task-toolbar">
          <div class="status-filter" :aria-label="t('videoWorkbench.tasks')"><button v-for="status in statuses" :key="status" type="button" :class="{ active: filter === status }" :aria-pressed="filter === status" @click="filter = status">{{ t(`videoWorkbench.${status}`) }}<span>{{ statusCount(status) }}</span></button></div>
          <button type="button" class="icon-button" :title="t('videoWorkbench.refresh')" :aria-label="t('videoWorkbench.refresh')" :disabled="loadingTasks || manualRefreshing" @click="refreshManually"><Icon name="refresh" size="sm" :class="{ 'animate-spin': loadingTasks || manualRefreshing }" /></button>
        </div>
        <div v-if="loadingTasks && !loaded" class="empty-tasks"><PageLoader compact delayed /></div>
        <div v-else-if="!visibleTasks.length" class="empty-tasks"><Icon name="play" size="xl" /><h3>{{ t(tasks.length ? 'videoWorkbench.emptyFiltered' : 'videoWorkbench.emptyTasks') }}</h3></div>
        <div v-else ref="taskList" class="task-list"><VideoWorkbenchTaskRow v-for="task in pagedTasks" :key="task.id" :task="task" :now="now" :key-name="keys.find(key => key.id === task.workbench.api_key_id)?.name" :downloading="downloading.has(task.id)" @download="download(task)" @delete="deleteTarget = task" /></div>
        <Pagination v-if="visibleTasks.length" :page="taskPage" @update:page="changeTaskPage" :total="visibleTasks.length" :page-size="TASKS_PER_PAGE" :show-page-size-selector="false" class="task-pagination" />
      </div>
      <WorkbenchDock
        v-model="tab"
        kind="video"
        :unfinished-count="unfinishedCount"
        :tutorial-url="tutorialURL"
        :documentation-url="documentationURL"
      />
    </section>
    <BaseDialog :show="!!deleteTarget" :title="t('videoWorkbench.deleteTitle')" width="narrow" @close="!deleting && (deleteTarget = null)">
      <p>{{ t('videoWorkbench.deleteMessage') }}</p>
      <template #footer><button type="button" class="btn btn-secondary" :disabled="deleting" @click="deleteTarget = null">{{ t('common.cancel') }}</button><button type="button" class="btn btn-danger" :disabled="deleting" @click="deleteTask">{{ t('common.delete') }}</button></template>
    </BaseDialog>
  </AppLayout>
</template>

<script setup lang="ts">
import { formatVideoDurationRanges, miniMaxVideoModelLimits, ratioKey, videoDurationRanges, videoReferenceLimit, type VideoReferenceKind } from '@/utils/mediaCapabilities'
import { VIDEO_RESOLUTIONS } from '@/constants/channel'
import { computed, onMounted, onUnmounted, reactive, ref, watch, type ComponentPublicInstance } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import MarkdownContent from '@/components/common/MarkdownContent.vue'
import Select from '@/components/common/Select.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import PageLoader from '@/components/common/PageLoader.vue'
import WorkbenchDock from '@/components/user/WorkbenchDock.vue'
import { TASKS_PER_PAGE, useWorkbenchTaskPages } from '@/composables/useWorkbenchTaskPages'
import VideoWorkbenchTaskRow from '@/components/user/VideoWorkbenchTaskRow.vue'
import { keysAPI } from '@/api/keys'
import { saveBlob } from '@/api/batchImage'
import { listVideoTasks, listVideoModels, submitVideoTask, downloadVideoTask, deleteVideoTask, safeWorkbenchLink, safeVideoTaskErrorCode, videoSubmissionErrorCode, type VideoTask, type VideoWorkbenchSettings, type VideoPayload } from '@/api/videoWorkbench'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'

interface Reference { id: string; name: string; file?: File; url: string; remoteURL?: string }
const { t } = useI18n()
const authStore = useAuthStore(), appStore = useAppStore()
const tab = ref<'workbench' | 'tasks'>('workbench')
const statuses = ['all', 'queued', 'processing', 'completed', 'failed'] as const
const defaultRatios = ['1:1', '4:3', '3:4', '16:9', '9:16']
const mediaKinds = [
  { id: 'images', payloadKey: 'referenceImages', countLabel: 'imageCount', icon: 'picture', unavailableIcon: 'pictureOff', addLabel: 'addImages', accept: 'image/png,image/jpeg,image/webp' },
  { id: 'audios', payloadKey: 'referenceAudios', countLabel: 'audioCount', icon: 'speaker', unavailableIcon: 'speakerMuted', addLabel: 'addAudios', accept: 'audio/mpeg,audio/mp3,audio/wav,audio/x-wav,audio/ogg,audio/mp4,audio/aac,audio/x-m4a,audio/webm,audio/flac,audio/x-flac' },
  { id: 'videos', payloadKey: 'referenceVideos', countLabel: 'videoCount', icon: 'play', unavailableIcon: 'ban', addLabel: 'addVideos', accept: 'video/mp4,video/webm,video/quicktime' }
] as const
const caps = computed(() => models.value.find(m => m.id === form.model)?.media_capabilities)
const ratioOptions = computed(() => (caps.value?.ratios ?? modelLimits.value?.ratios ?? defaultRatios).filter(r => !modelLimits.value?.ratios || modelLimits.value.ratios.some(v => ratioKey(v) === ratioKey(r))).map(value => ({value, label:value})))
const resolutionOptions = computed(() => (caps.value?.resolutions ?? ['auto', ...VIDEO_RESOLUTIONS]).map(value => ({ value, label: value === 'auto' ? t('videoWorkbench.auto') : value })))
const initialForm = { prompt: '', model: '', ratio: '1:1', resolution: 'auto', duration: 5 as number | 'custom', customDuration: '' as number | '' }
const form = reactive({ ...initialForm })
const modelLimits = computed(() => miniMaxVideoModelLimits(form.model))
const references = reactive<Record<VideoReferenceKind, Reference[]>>({ images: [], audios: [], videos: [] })
const referenceURLs = reactive<Record<VideoReferenceKind, string>>({ images: '', audios: '', videos: '' })
const referenceURLVisible = reactive<Record<VideoReferenceKind, boolean>>({ images: false, audios: false, videos: false })
const fileInputs: Partial<Record<VideoReferenceKind, HTMLInputElement>> = {}
const keys = ref<ApiKey[]>([]), models = ref<import('@/api/videoWorkbench').VideoModel[]>([])
const selectedKeyId = ref<number | null>(null)
const loadingKeys = ref(true), loadingModels = ref(false), loadingTasks = ref(false)
const manualRefreshing = ref(false)
const keysError = ref(false), modelsError = ref(false), tasksError = ref(false), loaded = ref(false)
const submitting = ref(false), deleting = ref(false)
const tasks = ref<VideoTask[]>([]), acceptedTasks = new Map<string, VideoTask>()
const submissionError = ref(''), recentTaskId = ref('')
const recentTaskError = computed(() => {
  const task = tasks.value.find(task => task.id === recentTaskId.value && task.expires_at > now.value)
  return task?.status === 'failed' ? safeVideoTaskErrorCode(task.error_code) : ''
})
const deleteTarget = ref<VideoTask | null>(null)
const downloading = reactive(new Set<string>())
const filter = ref<(typeof statuses)[number]>('all')
const now = ref(Math.floor(Date.now() / 1000))
const settings = reactive<VideoWorkbenchSettings>({ enabled: false, max_concurrent: 3, max_reference_images: 6, max_reference_videos: 6, max_reference_audios: 6, retention_minutes: 30, tutorial_url: '', documentation_url: '', announcement: '' })
const tutorialURL = computed(() => safeWorkbenchLink(settings.tutorial_url))
const documentationURL = computed(() => safeWorkbenchLink(settings.documentation_url))
let disposed = false, pollTimer: ReturnType<typeof setTimeout> | undefined, clockTimer: ReturnType<typeof setInterval> | undefined
let refreshAnimationTimer: ReturnType<typeof setTimeout> | undefined
let modelAbort: AbortController | undefined
const lifecycle = new AbortController()
const selectedKey = computed(() => keys.value.find(key => key.id === selectedKeyId.value))
const keyOptions = computed(() => keys.value.map(key => ({ value: key.id, label: key.name })))
const modelOptions = computed(() => models.value.map(model => ({ value: model.id, label: model.id })))
const activeCount = computed(() => statusCount('processing'))
const unfinishedCount = computed(() => statusCount('processing') + statusCount('queued'))
const visibleTasks = computed(() => tasks.value.filter(task => task.expires_at > now.value && (filter.value === 'all' || task.status === filter.value)))
const { taskList, taskPage, pagedTasks, changeTaskPage } = useWorkbenchTaskPages(visibleTasks, filter)
const seconds = computed(() => form.duration === 'custom' ? Number(form.customDuration) : form.duration)
const durationRanges = computed(() => videoDurationRanges(caps.value, modelLimits.value, form.resolution, 86400))
const minimumSeconds = computed(() => durationRanges.value[0]?.min)
const maximumSeconds = computed(() => durationRanges.value.at(-1)?.max)
const durationEntered = computed(() => form.duration !== 'custom' || form.customDuration !== '')
function allowsDuration(n: number) { return Number.isSafeInteger(n) && durationRanges.value.some(r => n >= r.min && n <= r.max) }
const durations = computed<(number | 'custom')[]>(() => [...(modelLimits.value?.durations ?? [5, 10, 30, 60]).filter(allowsDuration), 'custom'])
const validDuration = computed(() => allowsDuration(seconds.value))
const validDimensions = computed(() => ratioOptions.value.some(o => o.value === form.ratio) && resolutionOptions.value.some(o => o.value === form.resolution))
function syncDimensions() {
  if (!ratioOptions.value.some(o => o.value === form.ratio)) form.ratio = ratioOptions.value[0]?.value ?? ''
  if (!resolutionOptions.value.some(o => o.value === form.resolution)) form.resolution = resolutionOptions.value[0]?.value ?? ''
}
watch([ratioOptions, resolutionOptions], syncDimensions, { immediate: true })
const canSubmit = computed(() => loaded.value && settings.enabled && !tasksError.value && !!selectedKey.value && models.value.some(model => model.id === form.model) && !!form.prompt.trim() && validDuration.value && validDimensions.value && (!modelLimits.value?.requiresImage || references.images.length > 0) && !loadingModels.value && !submitting.value && mediaKinds.every(kind => references[kind.id].length <= referenceLimit(kind.id)))
function syncDuration() {
  // Never change a typed duration to make it billable. Only select a valid initial preset/default.
  if (form.duration === 'custom') return
  const preferred = modelLimits.value?.defaultDuration ?? 5
  const n = allowsDuration(form.duration) ? form.duration : allowsDuration(preferred) ? preferred : minimumSeconds.value
  if (n != null && durations.value.includes(n)) form.duration = n
  else {
    form.customDuration = n ?? ''
    form.duration = 'custom'
  }
}
watch(durationRanges, syncDuration)
function referenceLimit(kind: VideoReferenceKind) { return videoReferenceLimit(kind, caps.value, modelLimits.value) }
function referenceStatusText(kind: (typeof mediaKinds)[number]) {
  const max = referenceLimit(kind.id)
  if (max === 0) return t('videoWorkbench.unsupportedByModel')
  if (!Number.isFinite(max)) return t('videoWorkbench.noCountLimit')
  return t(`videoWorkbench.${kind.countLabel}`, { used: references[kind.id].length, max })
}
function statusCount(status: string) { return tasks.value.filter(task => task.expires_at > now.value && (status === 'all' || status === task.status)).length }
function setFileInput(kind: VideoReferenceKind, element: Element | ComponentPublicInstance | null) { if (element instanceof HTMLInputElement) fileInputs[kind] = element }

async function loadKeys() {
  loadingKeys.value = true; keysError.value = false
  try {
    const available: ApiKey[] = []
    for (let page = 1; ; page++) {
      const result = await keysAPI.list(page, 100, { status: 'active' }, { signal: lifecycle.signal })
      available.push(...result.items.filter(key => key.status === 'active' && (!key.expires_at || Date.parse(key.expires_at) > Date.now()) && ['custom', 'composite'].includes(key.group?.platform || '') && key.group?.video_workbench_enabled === true))
      if (!result.items.length || page >= result.pages) break
    }
    if (disposed) return
    keys.value = available
    if (!available.some(key => key.id === selectedKeyId.value)) selectedKeyId.value = available[0]?.id ?? null
  } catch { if (!disposed) keysError.value = true }
  finally { if (!disposed) loadingKeys.value = false }
}
async function loadModels() {
  modelAbort?.abort()
  const controller = new AbortController(); modelAbort = controller
  const key = selectedKey.value, previous = form.model
  form.model = ''; models.value = []; modelsError.value = false; loadingModels.value = !!key
  if (!key) return
  try {
    const result = await listVideoModels(key.key, authStore.user?.email || '', controller.signal)
    if (disposed || controller.signal.aborted) return
    models.value = result; form.model = result.find(model => model.id === previous)?.id || result[0]?.id || ''
  } catch { if (!disposed && !controller.signal.aborted) modelsError.value = true }
  finally { if (!disposed && !controller.signal.aborted) loadingModels.value = false }
}
watch(selectedKeyId, loadModels)
async function refreshTasks() {
  if (disposed || loadingTasks.value) return
  clearTimeout(pollTimer); loadingTasks.value = true
  try {
    const result = await listVideoTasks(lifecycle.signal)
    if (disposed) return
    const ids = new Set(result.tasks.map(task => task.id))
    for (const [id, task] of acceptedTasks) if (ids.has(id) || task.expires_at <= now.value) acceptedTasks.delete(id)
    tasks.value = [...result.tasks, ...acceptedTasks.values()].sort((a, b) => b.created_at - a.created_at)
    Object.assign(settings, result.settings); loaded.value = true; tasksError.value = false
  } catch { if (!disposed) tasksError.value = true }
  finally { if (!disposed) { loadingTasks.value = false; pollTimer = setTimeout(refreshTasks, unfinishedCount.value ? 3000 : 5000) } }
}
function refreshManually() {
  if (loadingTasks.value || manualRefreshing.value) return
  manualRefreshing.value = true
  refreshAnimationTimer = setTimeout(() => { manualRefreshing.value = false }, 1000)
  void refreshTasks()
}
function addFiles(kind: VideoReferenceKind, files: File[]) {
  if (submitting.value) return
  const accept = mediaKinds.find(item => item.id === kind)!.accept.split(',')
  for (const file of files) {
    if (references[kind].length >= referenceLimit(kind)) { appStore.showError(t('videoWorkbench.uploadLimit', { max: referenceLimit(kind) })); break }
    if (!accept.includes(file.type) || !file.size) { appStore.showError(t('videoWorkbench.uploadType')); continue }
    const total = Object.values(references).flat().reduce((sum, ref) => sum + (ref.file?.size ?? 0), 0)
    if (total + file.size > 47 * 1024 * 1024) { appStore.showError(t('videoWorkbench.uploadSize')); break }
    references[kind].push({ id: crypto.randomUUID(), name: file.name, file, url: kind === 'images' ? URL.createObjectURL(file) : '' })
  }
}
function addReferenceURL(kind: VideoReferenceKind) {
  if (submitting.value) return
  if (references[kind].length >= referenceLimit(kind)) { appStore.showError(t('videoWorkbench.uploadLimit', { max: referenceLimit(kind) })); return }
  const url = safeWorkbenchLink(referenceURLs[kind].trim())
  if (!url || url.length > 8192) { appStore.showError(t('videoWorkbench.invalidReferenceURL')); return }
  references[kind].push({ id: crypto.randomUUID(), name: url, url: '', remoteURL: url })
  referenceURLs[kind] = ''
  referenceURLVisible[kind] = false
}
function onFileChange(kind: VideoReferenceKind, event: Event) { const input = event.target as HTMLInputElement; addFiles(kind, Array.from(input.files || [])); input.value = '' }
function onImageDrop(event: DragEvent) { addFiles('images', Array.from(event.dataTransfer?.files || [])) }
function onPaste(event: ClipboardEvent) {
  const files = Array.from(event.clipboardData?.items || []).filter(item => item.kind === 'file' && item.type.startsWith('image/')).map(item => item.getAsFile()).filter((file): file is File => !!file)
  if (files.length) { event.preventDefault(); addFiles('images', files) }
}
function removeReference(kind: VideoReferenceKind, index: number) { references[kind].splice(index, 1).forEach(ref => { if (ref.url) URL.revokeObjectURL(ref.url) }) }
function readReference(file: File): Promise<string> {
  return new Promise((resolve, reject) => { const reader = new FileReader(); reader.onload = () => resolve(String(reader.result)); reader.onerror = () => reject(new Error(t('videoWorkbench.uploadRead'))); reader.readAsDataURL(file) })
}
async function submit() {
  if (!canSubmit.value || !selectedKey.value) return
  submissionError.value = ''
  submitting.value = true
  const key = selectedKey.value.key, email = authStore.user?.email || ''
  const draft = { ...form }
  const payload: VideoPayload = { model: form.model, prompt: form.prompt.trim(), ratio: form.ratio, resolution: form.resolution, duration: seconds.value }
  const snapshot = { images: [...references.images], audios: [...references.audios], videos: [...references.videos] }
  try {
    for (const { id, payloadKey } of mediaKinds) {
      if (snapshot[id].length) payload[payloadKey] = await Promise.all(snapshot[id].map(ref => ref.remoteURL ?? readReference(ref.file!)))
    }
    if (disposed) return
    const result = await submitVideoTask(key, email, payload)
    if (disposed) return
    recentTaskId.value = result.id
    acceptedTasks.set(result.id, result)
    if (!tasks.value.some(task => task.id === result.id)) tasks.value.unshift(result)
    if (Object.entries(draft).every(([field, value]) => form[field as keyof typeof form] === value) &&
      mediaKinds.every(({ id }) => references[id].length === snapshot[id].length && references[id].every((reference, index) => reference.id === snapshot[id][index]?.id))) {
      Object.assign(form, initialForm, { model: draft.model, duration: modelLimits.value?.defaultDuration ?? initialForm.duration })
      syncDimensions()
      syncDuration()
      for (const { id } of mediaKinds) {
        references[id].forEach(reference => { if (reference.url) URL.revokeObjectURL(reference.url) })
        references[id] = []
        referenceURLs[id] = ''
        referenceURLVisible[id] = false
      }
    }
    appStore.showSuccess(t('videoWorkbench.created')); void refreshTasks()
  } catch (error) {
    if (!disposed) {
      submissionError.value = videoSubmissionErrorCode(error) || ''
      appStore.showError(submissionError.value ? t(`videoWorkbench.errors.${submissionError.value}`) : t('videoWorkbench.submitError'))
      void refreshTasks()
    }
  }
  finally { if (!disposed) submitting.value = false }
}
async function download(task: VideoTask) {
  if (downloading.has(task.id)) return
  downloading.add(task.id)
  try { const blob = await downloadVideoTask(task.id, lifecycle.signal); const ext = task.content_type === 'video/webm' ? 'webm' : task.content_type === 'video/quicktime' ? 'mov' : 'mp4'; if (!disposed) saveBlob(blob, `video-${task.id.slice(-8)}.${ext}`) }
  catch { if (!disposed) appStore.showError(t('videoWorkbench.downloadError')) }
  finally { downloading.delete(task.id) }
}
async function deleteTask() {
  const target = deleteTarget.value
  if (!target || deleting.value) return
  deleting.value = true
  try { await deleteVideoTask(target.id); acceptedTasks.delete(target.id); tasks.value = tasks.value.filter(task => task.id !== target.id); deleteTarget.value = null; void refreshTasks() }
  catch { appStore.showError(t('videoWorkbench.deleteError')) }
  finally { deleting.value = false }
}
onMounted(() => { void loadKeys(); void refreshTasks(); clockTimer = setInterval(() => { now.value = Math.floor(Date.now() / 1000) }, 1000) })
onUnmounted(() => { disposed = true; lifecycle.abort(); modelAbort?.abort(); clearTimeout(pollTimer); clearInterval(clockTimer); clearTimeout(refreshAnimationTimer); references.images.forEach(ref => { if (ref.url) URL.revokeObjectURL(ref.url) }) })
</script>

<style scoped>
.dimensions-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
@media (max-width: 540px) { .dimensions-grid { grid-template-columns: 1fr; } }
.video-workbench { display: flex; flex-direction: column; max-width: 1320px; min-height: calc(100vh - 164px); margin: 0 auto; padding-bottom: calc(88px + env(safe-area-inset-bottom)); color: var(--md-sys-color-on-surface); letter-spacing: 0; }
.workbench-heading,.heading-title,.activity { display: flex; align-items: center; }
.workbench-heading { flex-shrink: 0; justify-content: space-between; gap: 16px; padding: 4px 0 26px; }
.heading-title { gap: 12px; } .heading-title svg { color: var(--md-sys-color-primary); }
h2 { font-size: 21px; font-weight: 600; } .activity { gap: 8px; font-size: 12px; color: var(--md-sys-color-on-surface-variant); white-space: nowrap; }
.activity > span { width: 6px; height: 6px; border-radius: 50%; background: var(--md-sys-color-outline); } .activity .busy { background: var(--md-sys-color-secondary); }
.announcement,.workbench-message { display: flex; gap: 10px; align-items: flex-start; padding: 12px 0; margin-bottom: 18px; font-size: 13px; line-height: 1.7; border-bottom: 1px solid var(--md-sys-color-outline-variant); }
.announcement { flex-shrink: 0; max-height: 160px; overflow-y: auto; } .announcement :deep(.markdown-body) { font-size: 13px; line-height: 1.7; overflow-wrap: anywhere; } .announcement svg { flex-shrink: 0; margin-top: 3px; } .error { color: var(--md-sys-color-error, #b3261e); } .workbench-message button { margin-left: auto; text-decoration: underline; }
.workbench-message span { min-width: 0; overflow-wrap: anywhere; } .workbench-message button,.workbench-message svg { flex-shrink: 0; }
.parameter-hint { color: var(--md-sys-color-on-surface-variant); font-size: 11px; line-height: 1.6; overflow-wrap: anywhere; }
.workbench-form { display: grid; padding: 0 0 30px; grid-template-columns: minmax(0,1.13fr) minmax(0,1fr); gap: 42px; }
.creative-column,.parameters-column { min-width: 0; display: flex; flex-direction: column; } .parameters-column { gap: 16px; }
.field-title { display: flex; justify-content: space-between; gap: 12px; align-items: center; margin-bottom: 12px; font-size: 13px; font-weight: 600; }
.field-title > span:last-child { font-size: 11px; font-weight: 400; color: var(--md-sys-color-on-surface-variant); }
.reference-title { justify-content: flex-start; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; }
.reference-title--unavailable { margin-bottom: 0; }
.field-title > .reference-status {
  display: inline-flex; align-items: center; gap: 5px; padding: 3px 9px; border-radius: 999px;
  background: color-mix(in srgb, var(--md-sys-color-primary) 12%, var(--md-sys-color-surface));
  color: var(--md-sys-color-on-surface); font-size: 12px; font-weight: 500; line-height: 1.5; font-variant-numeric: tabular-nums;
}
.field-title > .reference-status--unavailable {
  background: color-mix(in srgb, var(--md-sys-color-on-surface-variant) 8%, var(--md-sys-color-surface));
  color: var(--md-sys-color-on-surface-variant);
}
.reference-status svg, .reference-note svg { flex: none; }
.reference-note { display: flex; align-items: center; gap: 5px; }
.prompt-input { display: block; resize: none; aspect-ratio: 6 / 5; min-height: 0; flex: none; overflow-y: auto; width: 100%; padding: 22px; border: 1px solid var(--md-sys-color-outline); background: var(--md-sys-color-surface); border-radius: 24px; font-size: 14px; line-height: 1.9; }
.prompt-input:focus { outline: 2px solid var(--md-sys-color-primary); outline-offset: 2px; } .prompt-input::placeholder { color: var(--md-sys-color-on-surface-variant); }
.key-model-fields { display: grid; grid-template-columns: minmax(0,.9fr) minmax(0,1.1fr); gap: 16px; margin-top: 25px; }
.parameter-field { min-width: 0; border: 0; padding: 0; } .parameter-field > label,.parameter-field > legend { display: block; margin-bottom: 12px; font-size: 13px; font-weight: 600; }
.reference-strip { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; min-height: 78px; padding: 7px; border: 1px dashed var(--md-sys-color-outline); border-radius: 18px; background: var(--md-sys-color-surface); }
.reference-add,.reference-item { width: 62px; height: 62px; flex: 0 0 62px; border-radius: 8px; }
.reference-add { display: grid; place-items: center; border: 1px dashed var(--md-sys-color-outline); background: var(--md-sys-color-surface-container); color: var(--md-sys-color-on-surface-variant); }
.reference-add:hover { background: var(--md-sys-color-surface-container-high); }
.reference-item { position: relative; display: flex; flex-direction: column; justify-content: center; align-items: center; gap: 7px; background: var(--md-sys-color-surface-container); }
.reference-item > img { width: 100%; height: 100%; object-fit: cover; border-radius: 8px; }
.reference-item > span { max-width: 100%; padding: 0 5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 10px; }
.reference-item > button { position: absolute; top: -5px; right: -5px; display: grid; place-items: center; width: 22px; height: 22px; background: var(--md-sys-color-surface); border: 1px solid var(--md-sys-color-outline); border-radius: 50%; }
.reference-url { display: flex; align-items: center; gap: 8px; margin-top: 8px; }
.reference-url input { min-width: 0; flex: 1; height: 36px; padding: 6px 10px; border: 1px solid var(--md-sys-color-outline); border-radius: 8px; background: var(--md-sys-color-surface); font-size: 12px; }
.segmented { display: grid; padding: 4px; gap: 4px; border-radius: 19px; background: var(--md-sys-color-surface-container); } .five { grid-template-columns: repeat(5,minmax(0,1fr)); }
.segmented button { min-width: 0; min-height: 38px; font-size: 13px; border-radius: 16px; color: var(--md-sys-color-on-surface-variant); }
.segmented button.selected { background: var(--md-sys-color-surface); color: var(--md-sys-color-on-surface); box-shadow: 0 1px 4px rgb(0 0 0 / .08); font-weight: 600; }
.ratio-options button { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 6px; min-height: 56px; font-size: 12px; }
.ratio-outline { border: 1px solid currentColor; border-radius: 2px; opacity: .7; }
.custom-ratio { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-top: 12px; font-size: 12px; color: var(--md-sys-color-on-surface-variant); }
.custom-ratio > button { margin-right: auto; padding: 0 13px; min-height: 32px; border: 1px solid var(--md-sys-color-outline); border-radius: 16px; } .custom-ratio > button.selected { background: var(--md-sys-color-surface-container); }
.custom-ratio input { width: 55px; height: 32px; min-width: 0; text-align: center; border: 1px solid var(--md-sys-color-outline); background: var(--md-sys-color-surface); border-radius: 16px; padding: 3px; }
.custom-ratio input:disabled { opacity: .45; }
.custom-duration { display: flex; align-items: center; gap: 10px; margin-top: 12px; } .custom-duration input { min-width: 0; width: 100%; min-height: 42px; padding: 9px 12px; font-size: 13px; background: var(--md-sys-color-surface); border: 1px solid var(--md-sys-color-outline); border-radius: 8px; }
.create-task { display: flex; align-items: center; justify-content: center; gap: 10px; width: 100%; min-height: 48px; padding: 10px 18px; border-radius: 16px; background: var(--md-sys-color-primary); color: var(--md-sys-color-on-primary); font-size: 14px; font-weight: 600; }
.create-task > svg:first-child { margin-left: auto; } .create-task > svg:last-child { margin-left: auto; } .create-task:disabled { opacity: .5; cursor: not-allowed; }
.validation-error { margin-top: 8px; font-size: 12px; color: var(--md-sys-color-error, #b3261e); }
.inline-state { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 14px; font-size: 12px; color: var(--md-sys-color-on-surface-variant); } .inline-state a,.inline-state button { display: inline-flex; align-items: center; gap: 4px; text-decoration: underline; }
.task-notice { display: flex; gap: 12px; align-items: flex-start; padding: 14px 16px; background: var(--md-sys-color-surface-container); border-radius: 1rem; font-size: 12px; line-height: 1.8; color: var(--md-sys-color-on-surface-variant); }
.task-notice svg { flex-shrink: 0; margin-top: 2px; }
.task-toolbar { display: flex; justify-content: space-between; align-items: center; gap: 8px; padding: 22px 0 12px; border-bottom: 1px solid var(--md-sys-color-outline); }
.status-filter { display: flex; flex-wrap: wrap; gap: 12px; } .status-filter button { display: flex; align-items: center; gap: 7px; min-height: 30px; font-size: 12px; color: var(--md-sys-color-on-surface-variant); }
.status-filter button.active { color: var(--md-sys-color-on-surface); font-weight: 600; } .status-filter button > span { font-size: 10px; padding: 1px 6px; border-radius: 20px; background: var(--md-sys-color-surface-container); font-variant-numeric: tabular-nums; }
.icon-button { display: grid; place-items: center; flex-shrink: 0; width: 32px; height: 32px; border-radius: 8px; } .icon-button:hover { background: var(--md-sys-color-surface-container); }
.empty-tasks { min-height: 350px; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 18px; color: var(--md-sys-color-on-surface-variant); } .empty-tasks h3 { font-size: 14px; font-weight: 400; }
.task-list { scroll-margin-top: 6rem; /* clear the sticky app header when paging */ }
.task-pagination { margin-top: 16px; border-radius: 1rem; }
@media (min-width: 1600px) { .workbench-form { gap: 56px; } }
@media (max-width: 1100px) { .workbench-form { gap: 24px; } .key-model-fields { grid-template-columns: minmax(0,1fr); } }
@media (max-width: 767px) { .video-workbench { min-height: calc(100vh - 135px); } .workbench-form { grid-template-columns: minmax(0,1fr); gap: 26px; } .prompt-input { padding: 16px; } .key-model-fields { grid-template-columns: minmax(0,.9fr) minmax(0,1.1fr); gap: 12px; } h2 { font-size: 18px; } .heading-title { gap: 8px; } .activity { font-size: 11px; gap: 5px; } .workbench-heading { gap: 10px; } .status-filter { gap: 9px; } .status-filter button { font-size: 11px; gap: 4px; } }
@media (max-width: 359px) { .custom-ratio { gap: 6px; } .heading-title { gap: 5px; } h2 { font-size: 17px; } }
</style>
