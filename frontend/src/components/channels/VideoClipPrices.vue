<template>
  <div class="space-y-1 text-xs">
    <dl class="space-y-1">
      <div v-for="(tier, index) in tiers" :key="index" class="flex flex-wrap justify-between gap-x-2">
        <dt class="font-sans text-gray-500 dark:text-gray-400">{{ tier.resolution }} · {{ tier.duration }}</dt>
        <dd class="font-mono">{{ amount(tier.price) }}</dd>
      </div>
      <div v-if="hasDefault" class="flex flex-wrap justify-between gap-x-2">
        <dt class="font-sans text-gray-500 dark:text-gray-400">{{ t('modelPlaza.table.defaultPrice') }}</dt>
        <dd class="font-mono">{{ amount(pricing.per_request_price) }}</dd>
      </div>
    </dl>
    <p v-if="!hasDefault && !tiers.length" class="font-sans text-gray-500 dark:text-gray-400">
      {{ t('videoClipPricing.priceUnavailable') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UserSupportedModelPricing } from '@/api/channels'
import { formatScaled } from '@/utils/pricing'
import { clipDurationKind } from '@/utils/videoClipPricing'

const props = withDefaults(defineProps<{
  pricing: Partial<Pick<UserSupportedModelPricing, 'intervals' | 'per_request_price'>>
  symbol: string
  unit: string
  multiplier?: number
  minFractionDigits?: number
}>(), { multiplier: 1, minFractionDigits: 2 })
const { t } = useI18n()
const tiers = computed(() => (props.pricing.intervals ?? []).map(tier => {
  const kind = clipDurationKind(tier)
  const resolution = tier.tier_label?.trim()
  let duration: string
  if (kind !== 'range') {
    duration = t(kind === 'any' ? 'videoClipPricing.anyDuration' : 'videoClipPricing.unknownDuration')
  } else if (tier.start_seconds === tier.end_seconds) {
    duration = t('videoWorkbench.seconds', { count: tier.start_seconds })
  } else {
    duration = t('videoClipPricing.secondsRange', { start: tier.start_seconds, end: tier.end_seconds })
  }
  return { kind, resolution: resolution || t('videoClipPricing.unknownResolution'), duration,
    price: kind !== 'invalid' && resolution ? tier.per_request_price : null }
}))
// A card with any duration range only prices listed matches; its legacy default is dormant.
const hasDefault = computed(() => tiers.value.length === 0 && validPrice(props.pricing.per_request_price))

function validPrice(price: number | null | undefined): price is number {
  return price != null && Number.isFinite(price) && price >= 0
}
function amount(price: number | null | undefined): string {
  if (!validPrice(price)) return t('videoClipPricing.priceUnavailable')
  return `${formatScaled(price * props.multiplier, 1, props.minFractionDigits, props.symbol)} ${props.unit}`
}
</script>
