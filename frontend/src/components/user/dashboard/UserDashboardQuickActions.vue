<template>
  <section class="dash-actions">
    <header class="dash-actions-head">
      <h2 class="dash-actions-title">{{ t('dashboard.quickActions') }}</h2>
      <span class="dash-actions-hint">{{ actions.length }}</span>
    </header>
    <div class="dash-actions-list">
      <button
        v-for="action in actions"
        :key="action.path"
        type="button"
        class="dash-action"
        :class="`is-${action.tone}`"
        @click="router.push(action.path)"
      >
        <span class="dash-action-icon">
          <Icon :name="action.icon" size="md" />
        </span>
        <span class="dash-action-copy">
          <span class="dash-action-label">{{ action.label }}</span>
          <span class="dash-action-desc">{{ action.description }}</span>
        </span>
        <Icon name="chevronRight" size="sm" class="dash-action-chevron" />
      </button>
    </div>
  </section>
</template>
<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'
const router = useRouter()
const { t } = useI18n()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()

type QuickAction = {
  path: string
  icon: 'key' | 'chart' | 'sparkles' | 'gift'
  tone: 'key' | 'usage' | 'image' | 'redeem'
  label: string
  description: string
}

const actions = computed<QuickAction[]>(() => {
  const list: QuickAction[] = [
    { path: '/keys', icon: 'key', tone: 'key', label: t('dashboard.createApiKey'), description: t('dashboard.generateNewKey') },
    { path: '/usage', icon: 'chart', tone: 'usage', label: t('dashboard.viewUsage'), description: t('dashboard.checkDetailedLogs') },
  ]
  if (canUseBatchImage.value) {
    list.push({ path: '/batch-image', icon: 'sparkles', tone: 'image', label: t('dashboard.batchImageAgent'), description: t('dashboard.batchImageAgentDesc') })
  }
  list.push({ path: '/redeem', icon: 'gift', tone: 'redeem', label: t('dashboard.redeemCode'), description: t('dashboard.addBalanceWithCode') })
  return list
})

onMounted(() => {
  void refreshBatchImageAccess()
})
</script>
<style scoped>
.dash-actions {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.75rem;
  padding: 1.25rem;
  border-radius: 1.5rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.dash-actions-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.dash-actions-title {
  font-size: 0.9375rem;
  font-weight: 750;
  color: var(--md-sys-color-on-surface);
}

.dash-actions-hint {
  display: inline-flex;
  min-width: 1.25rem;
  height: 1.25rem;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: #faf6e8;
  font-size: 0.625rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-actions-list {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.dash-action {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 0.75rem;
  padding: 0.6875rem;
  border-radius: 0.875rem;
  background: #fffbe8;
  text-align: left;
  box-shadow: inset 0 0 0 1px transparent;
  transition: background-color 160ms ease, box-shadow 160ms ease;
}

.dash-action:hover {
  background: #fff8d8;
  box-shadow: inset 0 0 0 1px rgb(215 193 106 / 0.45);
}

.dash-action-icon {
  display: inline-flex;
  width: 2.25rem;
  height: 2.25rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.75rem;
  background: var(--md-sys-color-surface-container);
  color: #7e5600;
}

.dash-action.is-usage .dash-action-icon {
  background: #e4f0df;
  color: #386344;
}

.dash-action.is-image .dash-action-icon {
  background: #e0f2fe;
  color: #0369a1;
}

.dash-action.is-redeem .dash-action-icon {
  background: #ffedd5;
  color: #b34a0d;
}

.dash-action-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 0.0625rem;
}

.dash-action-label {
  font-size: 0.8125rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface);
}

.dash-action-desc {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-action-chevron {
  flex-shrink: 0;
  color: var(--md-sys-color-on-surface-variant);
  opacity: 0.45;
  transition: opacity 160ms ease, transform 200ms var(--theme-ease-out);
}

.dash-action:hover .dash-action-chevron {
  opacity: 1;
  transform: translateX(2px);
}

@media (min-width: 768px) {
  .dash-actions {
    padding: 1.5rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dash-action,
  .dash-action-chevron {
    transition: none;
  }

  .dash-action:hover .dash-action-chevron {
    transform: none;
  }
}
</style>
