<template>
  <router-link
    v-if="compact"
    to="/recharge"
    class="recharge-prompt-pill"
    data-testid="recharge-entry-prompt"
    :title="t('recharge.profileEntryDescription')"
  >
    <Icon name="wallet" size="sm" />
    <span>{{ t('recharge.profileEntryAction') }}</span>
  </router-link>

  <section
    v-else
    class="recharge-prompt-card"
    data-testid="recharge-entry-prompt"
  >
    <span class="recharge-prompt-icon" aria-hidden="true"><Icon name="wallet" size="md" /></span>
    <div class="min-w-0 flex-1">
      <h2 class="recharge-prompt-title">{{ t('recharge.profileEntryTitle') }}</h2>
      <p class="recharge-prompt-desc">{{ t('recharge.profileEntryDescription') }}</p>
    </div>
    <router-link to="/recharge" class="recharge-prompt-action">
      <span>{{ t('recharge.profileEntryAction') }}</span>
      <Icon name="arrowRight" size="sm" />
    </router-link>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

withDefaults(defineProps<{
  compact?: boolean
}>(), {
  compact: false,
})

const { t } = useI18n()
</script>

<style scoped>
.recharge-prompt-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.35rem 0.7rem;
  border-radius: 999px;
  border: 1px solid rgb(215 193 106 / 0.75);
  background: rgb(255 254 248 / 0.9);
  color: #65460b;
  font-size: 0.75rem;
  font-weight: 700;
  text-decoration: none;
  transition: background 150ms ease, border-color 150ms ease;
}

.recharge-prompt-pill:hover {
  border-color: var(--md-sys-color-primary);
  background: var(--md-sys-color-surface-container);
}

.recharge-prompt-card {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1rem;
  padding: 1.1rem 1.25rem;
  border-radius: 1.25rem;
  border: 1px solid var(--md-sys-color-outline);
  background:
    radial-gradient(120% 180% at 0% 0%, rgb(233 184 36 / 0.16), transparent 60%),
    var(--md-sys-color-surface);
  box-shadow: var(--theme-elevation-1);
}

.recharge-prompt-icon {
  display: inline-flex;
  height: 2.75rem;
  width: 2.75rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.9rem;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.recharge-prompt-title {
  margin: 0;
  font-size: 0.95rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
}

.recharge-prompt-desc {
  margin: 0.2rem 0 0;
  font-size: 0.8125rem;
  line-height: 1.6;
  color: var(--md-sys-color-on-surface-variant);
}

.recharge-prompt-action {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin-left: auto;
  padding: 0.5rem 0.85rem;
  border-radius: 0.75rem;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
  font-size: 0.8125rem;
  font-weight: 700;
  text-decoration: none;
  transition: background 150ms ease;
}

.recharge-prompt-action:hover {
  background: #f0c43d;
}

.recharge-prompt-action:focus-visible,
.recharge-prompt-pill:focus-visible {
  outline: 2px solid #7e5600;
  outline-offset: 2px;
}

@media (max-width: 640px) {
  .recharge-prompt-action {
    margin-left: 0;
  }
}
</style>
