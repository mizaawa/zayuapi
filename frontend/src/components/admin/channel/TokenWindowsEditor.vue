<template>
  <section class="mt-4 space-y-2" data-testid="token-windows">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-xs font-semibold">{{ t('admin.channels.form.timeWindows') }}</h4>
      <button type="button" class="btn btn-secondary btn-sm shrink-0 gap-1 whitespace-nowrap" @click="emit('update', [...windows, emptyWindow()])"><Icon name="plus" size="xs" :stroke-width="2" />{{ t('admin.channels.form.addInterval') }}</button>
    </div>
    <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.windowHint') }}</p>
    <PricingTierFrame v-for="(w, i) in windows" :key="i" class="space-y-2" role="group"
      :aria-label="t('admin.channels.form.windowNumber', { n: i + 1 })" :invalid="!!errors[i]" @remove="emit('update', windows.filter((_, j) => i !== j))">
      <h5 class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('admin.channels.form.windowNumber', { n: i + 1 }) }}</h5>
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <template v-for="side in sides" :key="side">
          <span v-if="side === 'end'" aria-hidden="true">～</span>
          <div class="inline-flex items-center gap-1">
            <template v-for="(part, k) in parts" :key="part">
              <span v-if="k" aria-hidden="true">:</span>
              <input type="text" inputmode="numeric" maxlength="2" autocomplete="off" class="input w-11 px-1 text-center tabular-nums"
                :aria-label="`${t('admin.channels.form.' + side)} · ${t('admin.channels.form.' + part)}`" :placeholder="k ? 'mm' : 'HH'"
                :value="w[side].split(':')[k] || ''" @input="setClock(i, side, k, ($event.target as HTMLInputElement).value)"
                @blur="padClock(i, side, k)" />
            </template>
          </div>
        </template>
      </div>
      <label class="block text-xs font-medium text-gray-500 dark:text-gray-400">
        {{ t('admin.channels.form.weekdays') }}
        <input type="text" autocomplete="off" spellcheck="false" class="input mt-0.5 w-full min-w-0 text-sm" :value="w.weekdayText"
          :placeholder="t('admin.channels.form.weekdaysPlaceholder')" :aria-invalid="errors[i] === 'invalidWeekdays' || undefined"
          @input="change(i, { weekdayText: ($event.target as HTMLInputElement).value })" />
      </label>
      <TokenPriceFields :value="w" @change="(key, value) => change(i, { [key]: value })" />
      <p v-if="errors[i]" class="text-xs text-red-600 dark:text-red-400" aria-live="polite">{{ t(`admin.channels.form.${errors[i]}`) }}</p>
    </PricingTierFrame>
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { emptyWindow, tokenWindowErrors, type TokenWindowForm } from '@/utils/tokenPriceWindows'
import TokenPriceFields from './TokenPriceFields.vue'
import Icon from '@/components/icons/Icon.vue'
import PricingTierFrame from './PricingTierFrame.vue'
const props = defineProps<{ windows: TokenWindowForm[] }>()
const emit = defineEmits<{ update: [windows: TokenWindowForm[]] }>()
const { t } = useI18n()
const errors = computed(() => tokenWindowErrors(props.windows))
const sides = ['start', 'end'] as const, parts = ['hour', 'minute'] as const
function change(i: number, patch: Partial<TokenWindowForm>) { emit('update', props.windows.map((w,j) => j === i ? { ...w, ...patch } : w)) }
function setClock(i: number, side: typeof sides[number], k: number, value: string) {
  const clock = props.windows[i][side].split(':'); clock[k] = value
  change(i, { [side]: (clock[0] || '') + ':' + (clock[1] || '') })
}
function padClock(i: number, side: typeof sides[number], k: number) {
  const part = props.windows[i][side].split(':')[k]; if (/^\d$/.test(part || '')) setClock(i, side, k, '0' + part)
}
</script>
