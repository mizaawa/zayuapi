<template>
  <div class="tier-frame" :class="invalid ? 'border-red-400 bg-red-50 dark:border-red-500 dark:bg-red-950/20' : 'border-gray-200 bg-white dark:border-dark-500 dark:bg-dark-700'" :aria-invalid="invalid || undefined">
    <slot />
    <button type="button" class="tier-remove" :title="t('common.delete')" :aria-label="t('common.delete')" @click="$emit('remove')">
      <Icon name="x" size="sm" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

defineProps<{ invalid: boolean }>()
defineEmits<{ remove: [] }>()
const { t } = useI18n()
</script>

<style scoped>
.tier-frame { @apply relative min-w-0 rounded-lg border p-2.5 pr-10; }
.tier-remove { @apply absolute right-1 top-1 rounded-lg p-2 text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-900/20; }
</style>
