<template>
  <div class="rounded-lg border border-gray-200 bg-gray-50 p-3 dark:border-dark-600 dark:bg-dark-800">
    <!-- Collapsed summary header (clickable) -->
    <div
      class="flex cursor-pointer select-none items-center gap-2"
      @click="collapsed = !collapsed"
    >
      <Icon
        :name="collapsed ? 'chevronRight' : 'chevronDown'"
        size="sm"
        :stroke-width="2"
        class="flex-shrink-0 text-gray-400 transition-transform duration-200"
      />

      <!-- Summary: model tags + billing badge -->
      <div v-if="collapsed" class="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
        <!-- Compact model tags (show first 3) -->
        <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1">
          <span
            v-for="(m, i) in entry.models.slice(0, 3)"
            :key="i"
            class="inline-flex shrink-0 rounded px-1.5 py-0.5 text-xs"
            :class="getPlatformTagClass(props.platform || '')"
          >
            {{ m }}
          </span>
          <span
            v-if="entry.models.length > 3"
            class="whitespace-nowrap text-xs text-gray-400"
          >
            +{{ entry.models.length - 3 }}
          </span>
          <span
            v-if="entry.models.length === 0"
            class="text-xs italic text-gray-400"
          >
            {{ t('admin.channels.form.noModels') }}
          </span>
        </div>

        <!-- Billing mode badge -->
        <span
          class="flex-shrink-0 rounded-full bg-primary-100 px-2 py-0.5 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
        >
          {{ billingModeLabel }}
        </span>
      </div>

      <!-- Expanded: show the label "Pricing Entry" or similar -->
      <div v-else class="flex-1 text-xs font-medium text-gray-500 dark:text-gray-400">
        {{ t('admin.channels.form.pricingEntry') }}
      </div>

      <!-- Remove button (always visible, stop propagation) -->
      <button
        type="button"
        @click.stop="emit('remove')"
        class="flex-shrink-0 rounded-lg p-1.5 text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-900/20"
        :title="t('common.delete')"
        :aria-label="t('common.delete')"
      >
        <Icon name="trash" size="sm" />
      </button>
    </div>

    <!-- Expandable content with transition -->
    <div
      class="collapsible-content"
      :class="{ 'collapsible-content--collapsed': collapsed }"
    >
      <div class="collapsible-inner">
        <!-- Header: Models + Billing Mode -->
        <div class="mt-3 flex flex-col gap-2 sm:flex-row sm:items-start">
          <div class="w-full min-w-0 sm:flex-1">
            <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.form.models') }} <span class="text-red-500">*</span>
            </label>
            <ModelTagInput
              :models="entry.models"
              :platform="props.platform"
              @update:models="onModelsUpdate($event)"
              :placeholder="t('admin.channels.form.modelsPlaceholder')"
              class="mt-1"
            />
          </div>
          <div class="w-full sm:w-40 sm:flex-shrink-0">
            <label class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.form.billingMode') }}
            </label>
            <Select
              :modelValue="entry.billing_mode"
              @update:modelValue="changeBillingMode($event as BillingMode)"
              :options="billingModeOptions"
              class="mt-1"
            />
          </div>
        </div>

        <!-- Token mode -->
        <div v-if="entry.billing_mode === 'token' || entry.billing_mode === 'token_peak'">
          <!-- Default prices (fallback when no interval matches) -->
          <label class="mt-3 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t(entry.billing_mode === 'token_peak' ? 'admin.channels.form.fallbackPrices' : 'admin.channels.form.defaultPrices') }}
            <span class="ml-1 font-normal text-gray-400">{{ priceSymbol }}{{ t('admin.channels.form.perMillionTokenUnit') }}</span>
          </label>
          <TokenPriceFields :value="entry" class="mt-1" @change="(field, value) => emit('update', { ...entry, [field]: value })" />
          <TokenWindowsEditor v-if="entry.billing_mode === 'token_peak'" :windows="entry.time_windows || []"
            @update="windows => emit('update', { ...entry, time_windows: windows })" />
          <!-- Token intervals (channel-only; group long-context uses official presets) -->
          <div v-if="entry.billing_mode === 'token' && !hideTokenIntervals" class="mt-3">
            <div class="pricing-section-head">
              <label class="min-w-0 text-xs font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.channels.form.intervals') }}
                <span class="ml-1 whitespace-nowrap font-normal text-gray-400">(min, max]</span>
              </label>
              <button type="button" @click="addInterval" class="pricing-add-button btn btn-secondary btn-sm">
                <Icon name="plus" size="xs" :stroke-width="2" />{{ t('admin.channels.form.addInterval') }}
              </button>
            </div>
            <div v-if="entry.intervals && entry.intervals.length > 0" class="mt-2 space-y-2">
              <IntervalRow
                v-for="(iv, idx) in entry.intervals"
                :key="idx"
                :interval="iv"
                :invalid="invalidTiers[idx]"
                :mode="entry.billing_mode"
                :currency="currency"
                @update="updateInterval(idx, $event)"
                @remove="removeInterval(idx)"
              />
            </div>
          </div>
        </div>

        <!-- Per-request mode -->
        <div v-else-if="entry.billing_mode === 'per_request'">
          <!-- Default per-request price -->
          <label class="mt-3 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ t('admin.channels.form.defaultPerRequestPrice') }}
            <span class="ml-1 font-normal text-gray-400">{{ priceSymbol }}</span>
          </label>
          <div class="mt-1 w-full sm:w-48">
            <input :value="entry.per_request_price" @input="emitField('per_request_price', ($event.target as HTMLInputElement).value)"
              type="number" step="any" min="0" class="input text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
          </div>

          <!-- Tiers -->
          <div class="pricing-section-head mt-3">
            <label class="min-w-0 text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.channels.form.requestTiers') }}
            </label>
            <button type="button" @click="addInterval" class="pricing-add-button btn btn-secondary btn-sm">
              <Icon name="plus" size="xs" :stroke-width="2" />{{ t('admin.channels.form.addTier') }}
            </button>
          </div>
          <div v-if="entry.intervals && entry.intervals.length > 0" class="mt-2 space-y-2">
            <IntervalRow
              v-for="(iv, idx) in entry.intervals"
              :key="idx"
              :interval="iv"
                :invalid="invalidTiers[idx]"
              :mode="entry.billing_mode"
              :currency="currency"
              @update="updateInterval(idx, $event)"
              @remove="removeInterval(idx)"
            />
          </div>
          <div v-else class="mt-2 rounded border border-dashed border-gray-300 p-3 text-center text-xs text-gray-400 dark:border-dark-500">
            {{ t('admin.channels.form.noTiersYet') }}
          </div>
        </div>

        <!-- Image/video mode -->
        <div v-else-if="entry.billing_mode === 'image' || isVideoMode(entry.billing_mode)">
          <!-- A configured resolution tier is an allowlist, not an optional quote. -->
          <label class="mt-3 block text-xs font-medium text-gray-500 dark:text-gray-400">
            {{ mediaDefaultPriceLabel }}
            <span class="ml-1 font-normal text-gray-400">{{ priceSymbol }}</span>
          </label>
          <div class="mt-1 w-full sm:w-48">
            <input :value="entry.per_request_price" @input="emitField('per_request_price', ($event.target as HTMLInputElement).value)"
              type="number" step="any" min="0" class="input text-sm" :placeholder="t('admin.channels.form.pricePlaceholder')" />
          </div>

          <div v-if="isVideoMode(entry.billing_mode)" class="mt-3">
            <div class="grid gap-2" :class="perClip ? 'sm:grid-cols-3' : 'sm:grid-cols-2 xl:grid-cols-5'">
              <label v-for="field in limitFields" :key="field" class="text-xs font-medium text-gray-500 dark:text-gray-400">
                {{ t('admin.channels.form.' + field) }}
                <input :data-limit="field" :value="entry.media_limits?.[field] ?? ''" type="number" min="0" step="1" class="input mt-1 text-sm" :placeholder="t('admin.channels.form.unlimited')" @input="setLimit(field, $event)" />
              </label>
            </div>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.limitHint') }}</p>
          </div>
          <!-- Resolution tiers -->
          <div class="pricing-section-head mt-3">
            <label class="min-w-0 text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ mediaTiersLabel }}
            </label>
            <button type="button" @click="addMediaTier" class="pricing-add-button btn btn-secondary btn-sm">
              <Icon name="plus" size="xs" :stroke-width="2" />{{ t('admin.channels.form.addTier') }}
            </button>
          </div>
          <p v-if="entry.intervals?.length" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.resolutionAllowlistHint') }}</p>
          <p v-if="perClip" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.videoDurationHint') }}</p>
          <div v-if="entry.intervals && entry.intervals.length > 0" class="mt-2 space-y-2">
            <IntervalRow
              v-for="(iv, idx) in entry.intervals"
              :key="idx"
              :interval="iv"
                :invalid="invalidTiers[idx]"
              :mode="entry.billing_mode"
              :currency="currency"
              @update="updateInterval(idx, $event)"
              @remove="removeInterval(idx)"
            />
          </div>
          <div v-if="isVideoMode(entry.billing_mode)" class="mt-3">
            <div class="pricing-section-head">
              <span class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.allowedRatios') }}</span>
              <button type="button" class="pricing-add-button btn btn-secondary btn-sm" @click="setRatios([...ratioRows, ':'])"><Icon name="plus" size="xs" />{{ t('admin.channels.form.addRatio') }}</button>
            </div>
            <div v-for="(ratio, i) in ratioRows" :key="i" class="mt-2 flex items-center gap-2 rounded-lg border border-gray-200 bg-white p-2 dark:border-dark-600 dark:bg-dark-800">
              <input type="number" min="1" max="10000" step="1" class="input min-w-0 flex-1 text-sm" :aria-label="t('videoWorkbench.width')" placeholder="16" :value="ratio.split(':')[0]" @input="setRatioPart(i, 0, $event)" />
              <span aria-hidden="true" class="text-gray-400">:</span>
              <input type="number" min="1" max="10000" step="1" class="input min-w-0 flex-1 text-sm" :aria-label="t('videoWorkbench.height')" placeholder="9" :value="ratio.split(':')[1]" @input="setRatioPart(i, 1, $event)" />
              <button type="button" class="p-2 text-gray-400 hover:text-red-500" :aria-label="t('common.delete')" @click="setRatios(ratioRows.filter((_, idx) => idx !== i))"><Icon name="trash" size="sm" /></button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import TokenPriceFields from './TokenPriceFields.vue'
import TokenWindowsEditor from './TokenWindowsEditor.vue'
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import IntervalRow from './IntervalRow.vue'
import ModelTagInput from './ModelTagInput.vue'
import { BILLING_MODE_VIDEO_PER_REQUEST, VIDEO_RESOLUTIONS, isVideoMode } from '@/constants/channel'
import type { PricingFormEntry, IntervalFormEntry } from './types'
import { perTokenToMTok, getPlatformTagClass, validateIntervals } from './types'
import type { PlatformPricingCurrency } from '@/utils/channelPricingCurrency'
import type { BillingMode } from '@/api/admin/channels'
import channelsAPI from '@/api/admin/channels'

const { t } = useI18n()

const props = withDefaults(defineProps<{
  entry: PricingFormEntry
  platform?: string
  hideTokenIntervals?: boolean
  currency?: PlatformPricingCurrency
}>(), {
  hideTokenIntervals: false,
})

const emit = defineEmits<{
  update: [entry: PricingFormEntry]
  remove: []
}>()

// Collapse state: entries with existing models default to collapsed
const collapsed = ref(props.entry.models.length > 0)
const priceSymbol = computed(() => props.currency?.discounted_cny ? '¥' : '$')

const billingModeOptions = computed(() => [
  { value: 'token', label: t('admin.channels.billingMode.token') },
  ...(!props.hideTokenIntervals ? [{ value: 'token_peak', label: t('admin.channels.billingMode.tokenPeak') }] : []),
  { value: 'per_request', label: t('admin.channels.billingMode.perRequest') },
  { value: 'image', label: t('admin.channels.billingMode.image') },
  { value: 'video', label: t('admin.channels.billingMode.video') },
  { value: BILLING_MODE_VIDEO_PER_REQUEST, label: t('admin.channels.billingMode.videoPerRequest') }
])

const billingModeLabel = computed(() => {
  const opt = billingModeOptions.value.find(o => o.value === props.entry.billing_mode)
  return opt ? opt.label : props.entry.billing_mode
})

const perClip = computed(() => props.entry.billing_mode === BILLING_MODE_VIDEO_PER_REQUEST)
const referenceLimitFields = ['max_images', 'max_audios', 'max_videos'] as const
type LimitKey = (typeof referenceLimitFields)[number] | 'min_seconds' | 'max_seconds'
const limitFields = computed<readonly LimitKey[]>(() => perClip.value ? referenceLimitFields : [...referenceLimitFields, 'min_seconds', 'max_seconds'])
const ratioRows = computed(() => props.entry.media_limits?.ratios ?? [])
function setLimit(key: LimitKey, event: Event) {
  const el = event.target as HTMLInputElement
  emit('update', { ...props.entry, media_limits: { ...props.entry.media_limits, [key]: el.value === '' && !el.validity.badInput ? undefined : el.valueAsNumber } })
}
function setRatios(ratios: string[]) { emit('update', { ...props.entry, media_limits: {...props.entry.media_limits, ratios} }) }
function setRatioPart(i: number, side: number, event: Event) {
  const rows = [...ratioRows.value], parts = rows[i]!.split(':')
  parts[side] = (event.target as HTMLInputElement).value
  rows[i] = parts.join(':'); setRatios(rows)
}
const mediaDefaultPriceLabel = computed(() => perClip.value ? t('admin.channels.form.defaultVideoPerRequestPrice')
  : props.entry.billing_mode === 'video' ? t('admin.channels.form.defaultVideoPrice') : t('admin.channels.form.defaultImagePrice'))
const mediaTiersLabel = computed(() => perClip.value ? t('admin.channels.form.videoPerRequestTiers')
  : props.entry.billing_mode === 'video' ? t('admin.channels.form.videoTiers') : t('admin.channels.form.imageTiers'))
const nextVideoResolution = computed(() => VIDEO_RESOLUTIONS.find(label =>
  !props.entry.intervals?.some(iv => iv.tier_label.trim().toLowerCase() === label)) ?? VIDEO_RESOLUTIONS[0])

const invalidTiers = computed(() => (props.entry.intervals || []).map(iv => {
  const mode = props.entry.billing_mode
  const missingRequestPrice = mode !== 'token' && (iv.per_request_price == null || iv.per_request_price === '')
  return missingRequestPrice || !!validateIntervals([iv], mode, t)
}))

function changeBillingMode(mode: BillingMode) {
  if (mode === props.entry.billing_mode) return
  // Never silently reuse a per-second price as a per-clip price (or vice versa).
  const clearPrice = mode === BILLING_MODE_VIDEO_PER_REQUEST || perClip.value
  emit('update', { ...props.entry, billing_mode: mode, intervals: [], time_windows: [], media_limits: isVideoMode(mode) && isVideoMode(props.entry.billing_mode) ? { ...props.entry.media_limits, min_seconds: undefined, max_seconds: undefined } : undefined,
    per_request_price: clearPrice ? null : props.entry.per_request_price })
}

function emitField(field: keyof PricingFormEntry, value: string) {
  emit('update', { ...props.entry, [field]: value === '' ? null : value })
}

function addInterval() {
  const intervals = [...(props.entry.intervals || [])]
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: '',
    input_price: null, output_price: null, cache_write_price: null,
    cache_read_price: null, per_request_price: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

function addMediaTier() {
  const intervals = [...(props.entry.intervals || [])]
  const imageResolution = ['1K','2K','4K'].find(label => !intervals.some(iv => iv.tier_label === label))
  intervals.push({
    min_tokens: 0, max_tokens: null, tier_label: (isVideoMode(props.entry.billing_mode) ? nextVideoResolution.value : imageResolution) || '',
    input_price: null, output_price: null, cache_write_price: null,
    cache_read_price: null, per_request_price: null,
    sort_order: intervals.length
  })
  emit('update', { ...props.entry, intervals })
}

function updateInterval(idx: number, updated: IntervalFormEntry) {
  const intervals = [...(props.entry.intervals || [])]
  intervals[idx] = updated
  emit('update', { ...props.entry, intervals })
}

function removeInterval(idx: number) {
  const intervals = [...(props.entry.intervals || [])]
  intervals.splice(idx, 1)
  emit('update', { ...props.entry, intervals })
}

async function onModelsUpdate(newModels: string[]) {
  const oldModels = props.entry.models
  emit('update', { ...props.entry, models: newModels })

  // 仅在「空条目首次加入单个模型」时自动填充默认价：
  // 条目已有模型时（即使价格留空、按各模型的官方默认价回退）追加模型不应改写整条价格，
  // 一次加入多个模型也不应把第一个模型的价格套用到整条，否则条目内所有模型都会被静默改价。
  const addedModels = newModels.filter(m => !oldModels.includes(m))
  if (oldModels.length !== 0 || addedModels.length !== 1) return

  // 检查是否所有价格字段都为空
  const e = props.entry
  const hasPrice = e.input_price != null || e.output_price != null ||
                   e.cache_write_price != null || e.cache_read_price != null
  if (hasPrice) return

  // 查询第一个新增模型的默认价格
  try {
    const result = await channelsAPI.getModelDefaultPricing(addedModels[0])
    if (result.found) {
      emit('update', {
        ...props.entry,
        models: newModels,
        input_price: perTokenToMTok(result.input_price ?? null),
        output_price: perTokenToMTok(result.output_price ?? null),
        cache_write_price: perTokenToMTok(result.cache_write_price ?? null),
        cache_read_price: perTokenToMTok(result.cache_read_price ?? null),
        image_input_price: perTokenToMTok(result.image_input_price ?? null),
        image_output_price: perTokenToMTok(result.image_output_price ?? null),
      })
    }
  } catch {
    // 查询失败不影响用户操作
  }
}
</script>

<style scoped>
.collapsible-content {
  display: grid;
  grid-template-rows: 1fr;
  transition: grid-template-rows 0.25s ease;
}

.collapsible-content--collapsed {
  grid-template-rows: 0fr;
}

.collapsible-inner {
  overflow: hidden;
}

.pricing-section-head {
  @apply flex flex-wrap items-center justify-between gap-2;
}

.pricing-add-button {
  @apply shrink-0 gap-1 whitespace-nowrap;
}
</style>
