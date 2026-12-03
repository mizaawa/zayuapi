<template>
  <BaseDialog
    :show="state.step !== 'closed'" :title="title" :z-index="60"
    :close-on-escape="!importing" :show-close-button="!importing" @close="close"
  >
    <p class="mb-3 break-words text-sm font-medium">{{ t('admin.channels.transfer.target', { name: channelName, id: channelId }) }}</p>

    <div v-if="mode === 'export'" class="space-y-2">
      <p class="input-hint">{{ t('admin.channels.transfer.exportHint') }}</p>
      <dl v-if="state.step === 'export'" class="grid grid-cols-2 gap-3 rounded-lg border border-gray-200 p-3 dark:border-dark-600">
        <div class="col-span-2">
          <dt class="input-hint">{{ t('admin.channels.transfer.platforms') }}</dt>
          <dd class="break-words text-sm font-medium">{{ state.preview.platforms.join(', ') || t('common.none') }}</dd>
        </div>
        <div>
          <dt class="input-hint">{{ t('admin.channels.transfer.modelPriceCount') }}</dt>
          <dd class="font-semibold tabular-nums">{{ state.preview.modelPriceCount }}</dd>
        </div>
        <div>
          <dt class="input-hint">{{ t('admin.channels.transfer.accountRuleCount') }}</dt>
          <dd class="font-semibold tabular-nums">{{ state.preview.accountRuleCount }}</dd>
        </div>
      </dl>
      <p class="input-hint">{{ t('admin.channels.transfer.scope') }}</p>
      <p v-if="state.step === 'export' && state.downloaded" role="status" class="text-sm">{{ t('admin.channels.transfer.downloadStarted') }}</p>
    </div>
    <div v-else-if="state.step === 'file'" class="space-y-3">
      <p class="text-sm text-amber-700 dark:text-amber-400">{{ t('admin.channels.transfer.replaceHint') }}</p>
      <label
        class="block cursor-pointer rounded-xl border border-dashed border-gray-300 p-4 text-center focus-within:ring-2 focus-within:ring-primary-500 dark:border-dark-600"
        @dragover.prevent @drop.prevent="selectFile($event.dataTransfer?.files)"
      >
        <input type="file" accept=".json" class="sr-only" @change="selectFile(($event.target as HTMLInputElement).files)" />
        <span class="block break-all text-sm font-medium">{{ state.file?.name || t('common.chooseFile') }}</span>
        <span class="input-hint">{{ t('admin.channels.transfer.fileHint') }}</span>
      </label>
    </div>
    <dl v-else-if="state.step === 'success'" role="status" class="grid grid-cols-3 gap-2 text-center">
      <div v-for="key in counts" :key="key" class="rounded-lg border border-gray-200 p-2 dark:border-dark-600">
        <dt class="input-hint">{{ t('admin.channels.transfer.' + key) }}</dt>
        <dd class="text-lg font-semibold tabular-nums">{{ state.result[key] }}</dd>
      </div>
    </dl>
    <p v-if="state.step === 'loading' || importing" role="status" class="mt-3 flex items-center gap-2 text-sm">
      <Icon name="refresh" size="sm" class="animate-spin" />
      {{ importing ? t('admin.channels.transfer.validating') : t('admin.channels.transfer.exporting') }}
    </p>
    <pre v-if="errorMessage" role="alert" class="mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">{{ errorMessage }}</pre>
    <button v-if="state.step === 'load-error'" type="button" class="btn btn-secondary btn-sm mt-2" @click="retryExport">
      {{ t('admin.channels.transfer.retryExport') }}
    </button>

    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-2">
        <button v-if="mode === 'export'" type="button" class="btn btn-primary gap-2" :disabled="state.step !== 'export'" @click="download">
          <Icon name="download" size="sm" />{{ t('admin.channels.transfer.download') }}
        </button>
        <button v-else-if="state.step === 'file' || importing" type="button" class="btn btn-primary gap-2"
          :disabled="state.step !== 'file' || !state.file" @click="submitImport">
          <Icon name="upload" size="sm" />{{ t('common.import') }}
        </button>
        <button v-else-if="state.step === 'failure'" type="button" class="btn btn-secondary gap-2" @click="copyToClipboard(state.message)">
          <Icon name="copy" size="sm" />{{ t('common.copy') }}
        </button>
        <button type="button" class="btn btn-secondary" :disabled="importing" @click="close">{{ t('common.close') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { ChannelPricingConfig, PricingConfigImportResult } from '@/api/admin/channels'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ mode: 'import' | 'export'; channelId: number; channelName: string }>()
const emit = defineEmits<{ close: []; imported: [channelId: number] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const maxBytes = 2 * 1024 * 1024
const counts = ['added', 'modified', 'removed'] as const

type State =
  | { step: 'closed' | 'loading' | 'importing' }
  | { step: 'export'; preview: ReturnType<typeof preparePreview>; downloaded?: boolean; downloadError?: string }
  | { step: 'file'; file: File | null }
  | { step: 'failure' | 'load-error'; message: string }
  | { step: 'success'; result: PricingConfigImportResult }
const state = shallowRef<State>({ step: 'closed' })
const importing = computed(() => state.value.step === 'importing')
const title = computed(() => {
  if (state.value.step === 'failure') return t('admin.channels.transfer.importFailed')
  if (state.value.step === 'success') return t('admin.channels.transfer.imported')
  return props.mode === 'import' ? t('admin.channels.transfer.importTitle') : t('admin.channels.transfer.exportTitle')
})
const errorMessage = computed(() => {
  if (state.value.step === 'failure' || state.value.step === 'load-error') return state.value.message
  if (state.value.step === 'export') return state.value.downloadError
  return undefined
})

watch([() => props.mode, () => props.channelId], ([mode, id]) => {
  if (mode === 'export') void loadExport(id)
  else state.value = { step: 'file', file: null }
}, { immediate: true })
onBeforeUnmount(() => { state.value = { step: 'closed' } })

function close() {
  if (importing.value || state.value.step === 'closed') return
  state.value = { step: 'closed' }
  emit('close')
}

function preparePreview(config: ChannelPricingConfig, id: number) {
  const platforms = new Set(Object.keys(config.model_mapping))
  for (const row of config.model_pricing) platforms.add(row.platform)
  for (const rule of config.account_stats_pricing_rules) {
    for (const row of rule.pricing) platforms.add(row.platform)
  }
  // V1 feature maps are keyed by platform; legacy boolean flags and group IDs do not name one.
  for (const feature of Object.values(config.features_config)) {
    if (feature && typeof feature === 'object' && !Array.isArray(feature)) {
      for (const platform of Object.keys(feature)) platforms.add(platform)
    }
  }
  platforms.delete('') // A legacy account rule can match any platform.

  // Retain only one immutable file and its small summary, not a second reactive copy of the DTO.
  const name = `channel-${id}-pricing-config.json`
  const options = { type: 'application/json' }
  const pretty = JSON.stringify(config, null, 2) + '\n'
  const file = pretty.length <= maxBytes ? new File([pretty], name, options) : null
  return {
    file: file && file.size <= maxBytes ? file : new File([JSON.stringify(config)], name, options),
    platforms: [...platforms].sort(),
    modelPriceCount: config.model_pricing.length,
    accountRuleCount: config.account_stats_pricing_rules.length,
  }
}

async function loadExport(id: number) {
  // Each open/retry owns its pending state. Closing, unmounting or switching channel invalidates it.
  const pending = { step: 'loading' } as const
  state.value = pending
  try {
    const config = await adminAPI.channels.exportPricingConfig(id)
    if (state.value === pending) state.value = { step: 'export', preview: preparePreview(config, id) }
  } catch (error) {
    if (state.value === pending) state.value = { step: 'load-error', message: extractApiErrorMessage(error, t('admin.channels.transfer.exportFailed')) }
  }
}

function retryExport() {
  if (state.value.step === 'load-error') void loadExport(props.channelId)
}

function download() {
  if (state.value.step !== 'export') return
  const { preview } = state.value
  try {
    const link = document.createElement('a')
    const url = URL.createObjectURL(preview.file)
    try {
      link.href = url
      link.download = preview.file.name
      document.body.appendChild(link)
      link.click()
    } finally {
      link.remove()
      // Let the browser start the download before releasing its URL, even if the dialog closes.
      setTimeout(() => URL.revokeObjectURL(url), 0)
    }
    state.value = { step: 'export', preview, downloaded: true }
  } catch (error) {
    state.value = { step: 'export', preview, downloadError: extractApiErrorMessage(error, t('admin.channels.transfer.exportFailed')) }
  }
}

function selectFile(files?: FileList | null) {
  if (state.value.step !== 'file' || !files?.length) return
  const file = files[0]
  if (files.length !== 1 || !/\.json$/i.test(file.name)) {
    state.value = { step: 'failure', message: t('admin.channels.transfer.oneJSON') }
  } else if (file.size > maxBytes) {
    state.value = { step: 'failure', message: t('admin.channels.transfer.tooLarge') }
  } else if (!file.size) {
    state.value = { step: 'failure', message: t('admin.channels.transfer.emptyFile') }
  } else {
    state.value = { step: 'file', file }
  }
}

async function submitImport() {
  if (state.value.step !== 'file' || !state.value.file) return
  const { file } = state.value
  const id = props.channelId
  const pending = { step: 'importing' } as const
  state.value = pending
  try {
    const bytes = await new Promise<ArrayBuffer>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(reader.result as ArrayBuffer)
      reader.onerror = () => reject(new Error(t('admin.channels.transfer.readFailed')))
      reader.readAsArrayBuffer(file)
    })
    if (state.value !== pending) return
    // Keep even the BOM and leading/trailing blank lines. The server validates
    // both JSON syntax and the pricing schema against these exact file offsets.
    let raw: string
    try {
      raw = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes)
    } catch {
      throw new Error(t('admin.channels.transfer.invalidUTF8'))
    }
    const result = await adminAPI.channels.importPricingConfig(id, raw)
    if (state.value !== pending) return
    state.value = { step: 'success', result }
    emit('imported', id)
  } catch (error) {
    if (state.value === pending) state.value = { step: 'failure', message: extractApiErrorMessage(error, t('admin.channels.transfer.importFailed')) }
  }
}
</script>
