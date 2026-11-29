<template>
  <section class="dash-recent">
    <header class="dash-recent-head">
      <div class="dash-recent-copy">
        <h2 class="dash-recent-title">{{ t('dashboard.recentUsage') }}</h2>
        <span class="dash-recent-range">{{ t('dashboard.last7Days') }}</span>
      </div>
      <router-link v-if="!loading && data.length > 0" to="/usage" class="dash-recent-link">
        {{ t('dashboard.viewAllUsage') }}
        <Icon name="chevronRight" size="sm" />
      </router-link>
    </header>

    <div v-if="loading" class="dash-recent-skeleton" aria-busy="true">
      <div v-for="index in 5" :key="index" class="dash-recent-skeleton-row">
        <span class="dash-recent-skeleton-icon"></span>
        <span class="dash-recent-skeleton-line"></span>
        <span class="dash-recent-skeleton-cost"></span>
      </div>
    </div>

    <div v-else-if="data.length === 0" class="dash-recent-empty">
      <span class="dash-recent-empty-icon"><Icon name="inbox" size="lg" /></span>
      <p class="dash-recent-empty-title">{{ t('dashboard.noUsageRecords') }}</p>
      <p class="dash-recent-empty-copy">{{ t('dashboard.startUsingApi') }}</p>
    </div>

    <ul v-else class="dash-recent-list">
      <li v-for="log in data" :key="log.id" class="dash-recent-row">
        <span class="dash-recent-icon" aria-hidden="true">
          <ModelIcon :model="log.model" size="18px" />
        </span>
        <div class="dash-recent-main">
          <p class="dash-recent-model" :title="log.model">{{ log.model }}</p>
          <p class="dash-recent-meta">
            <span :title="formatDateTime(log.created_at)">{{ formatRelativeTime(log.created_at) }}</span>
            <span v-if="log.api_key?.name" class="dash-recent-key" :title="log.api_key.name">
              <Icon name="key" size="xs" />
              {{ log.api_key.name }}
            </span>
          </p>
        </div>
        <div class="dash-recent-numbers">
          <p class="dash-recent-cost">
            <span :title="t('dashboard.actual')">{{ formatCost(log, log.actual_cost) }}</span>
            <span v-if="log.total_cost > log.actual_cost" class="dash-recent-list-price" :title="t('dashboard.standard')">{{ formatCost(log, log.total_cost) }}</span>
          </p>
          <p class="dash-recent-tokens" :title="`${formatNumber(log.input_tokens)} + ${formatNumber(log.output_tokens)}`">
            {{ formatNumber(log.input_tokens + log.output_tokens) }} tokens
          </p>
        </div>
      </li>
    </ul>
  </section>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import { formatDateTime, formatRelativeTime } from '@/utils/format'
import type { UsageLog } from '@/types'

defineProps<{
  data: UsageLog[]
  loading: boolean
}>()
const { t } = useI18n()
const formatCost = (log: UsageLog, usd: number) => `${log.display_cny ? '¥' : '$'}${usd.toFixed(4)}`
const formatNumber = (value: number) => (Number.isFinite(value) ? value.toLocaleString() : '0')
</script>

<style scoped>
.dash-recent {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.75rem;
  padding: 1.25rem;
  border-radius: 1.5rem;
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-highlight), var(--theme-elevation-1);
}

.dash-recent-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}

.dash-recent-copy {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 0.5rem;
}

.dash-recent-title {
  font-size: 0.9375rem;
  font-weight: 750;
  color: var(--md-sys-color-on-surface);
}

.dash-recent-range {
  padding: 0.0625rem 0.4375rem;
  border-radius: 999px;
  background: #faf6e8;
  font-size: 0.625rem;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-recent-link {
  display: inline-flex;
  align-items: center;
  gap: 0.125rem;
  font-size: 0.75rem;
  font-weight: 650;
  color: #7e5600;
}

.dash-recent-link:hover {
  color: #523a0d;
}

.dash-recent-list {
  display: flex;
  flex-direction: column;
}

.dash-recent-row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.6875rem 0.375rem;
  border-radius: 0.75rem;
  transition: background-color 150ms ease;
}

.dash-recent-row + .dash-recent-row {
  box-shadow: inset 0 1px 0 rgb(215 193 106 / 0.22);
}

.dash-recent-row:hover {
  background: #fffbe8;
}

.dash-recent-icon {
  display: inline-flex;
  width: 2.125rem;
  height: 2.125rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.75rem;
  background: #faf6e8;
}

.dash-recent-main {
  min-width: 0;
  flex: 1;
}

.dash-recent-model {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.8125rem;
  font-weight: 650;
  color: var(--md-sys-color-on-surface);
}

.dash-recent-meta {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0.625rem;
  margin-top: 0.125rem;
  font-size: 0.6875rem;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-recent-key {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 0.1875rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dash-recent-numbers {
  flex-shrink: 0;
  text-align: right;
}

.dash-recent-cost {
  display: flex;
  justify-content: flex-end;
  gap: 0.375rem;
  font-size: 0.8125rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface);
}

.dash-recent-list-price {
  font-weight: 400;
  text-decoration: line-through;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-recent-tokens {
  margin-top: 0.125rem;
  font-size: 0.6875rem;
  font-variant-numeric: tabular-nums;
  color: var(--md-sys-color-on-surface-variant);
}
.dash-recent-skeleton {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 0.25rem 0;
}

.dash-recent-skeleton-row {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.625rem 0.375rem;
}

.dash-recent-skeleton-icon,
.dash-recent-skeleton-line,
.dash-recent-skeleton-cost {
  display: block;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  animation: dash-recent-pulse 1.4s ease-in-out infinite;
}

.dash-recent-skeleton-icon {
  width: 2.125rem;
  height: 2.125rem;
  border-radius: 0.75rem;
}

.dash-recent-skeleton-line {
  width: 45%;
  height: 0.75rem;
}

.dash-recent-skeleton-cost {
  width: 14%;
  height: 0.75rem;
  margin-left: auto;
}

.dash-recent-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 2.25rem 1rem;
  text-align: center;
}

.dash-recent-empty-icon {
  display: inline-flex;
  width: 3rem;
  height: 3rem;
  align-items: center;
  justify-content: center;
  margin-bottom: 0.625rem;
  border-radius: 999px;
  background: #faf6e8;
  color: var(--md-sys-color-on-surface-variant);
}

.dash-recent-empty-title {
  font-size: 0.875rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
}

.dash-recent-empty-copy {
  margin-top: 0.25rem;
  font-size: 0.75rem;
  color: var(--md-sys-color-on-surface-variant);
}

@keyframes dash-recent-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.55; }
}

@media (min-width: 768px) {
  .dash-recent {
    padding: 1.5rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dash-recent-row {
    transition: none;
  }

  .dash-recent-skeleton-icon,
  .dash-recent-skeleton-line,
  .dash-recent-skeleton-cost {
    animation: none;
  }
}
</style>
