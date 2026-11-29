<template>
  <AppLayout>
    <div class="recharge-page" data-testid="recharge-page">
      <header class="recharge-hero">
        <div class="recharge-hero-copy">
          <p class="recharge-eyebrow">{{ t('recharge.title') }}</p>
          <h1 class="recharge-title">{{ t('recharge.title') }}</h1>
          <p class="recharge-description">{{ t('recharge.description') }}</p>
        </div>

        <div class="recharge-total" data-testid="recharge-total">
          <span class="recharge-total-label">{{ t('recharge.totalRecharged') }}</span>
          <span v-if="booting" class="recharge-skeleton is-amount" aria-hidden="true"></span>
          <strong v-else class="recharge-total-value">{{ formatCurrency(totalRecharged, 'USD') }}</strong>
          <span class="recharge-total-hint">{{ t('recharge.totalRechargedHint') }}</span>
        </div>
      </header>

      <section
        v-if="booting || announcement"
        class="recharge-notice"
        aria-labelledby="recharge-notice-title"
        data-testid="recharge-notice"
      >
        <span class="recharge-notice-icon" aria-hidden="true">
          <Icon name="megaphone" size="sm" />
        </span>
        <div class="recharge-notice-body">
          <h2 id="recharge-notice-title" class="recharge-notice-title">{{ t('recharge.announcementTitle') }}</h2>
          <div v-if="booting" class="recharge-skeleton-group" aria-hidden="true">
            <span class="recharge-skeleton is-line"></span>
            <span class="recharge-skeleton is-line is-short"></span>
          </div>
          <MarkdownContent v-else :content="announcement" data-testid="recharge-notice-content" />
        </div>
      </section>

      <section class="recharge-channels" aria-labelledby="recharge-channels-title">
        <header class="recharge-section-head">
          <div class="min-w-0">
            <h2 id="recharge-channels-title" class="recharge-section-title">{{ t('recharge.channelsTitle') }}</h2>
            <p class="recharge-section-desc">{{ t('recharge.channelsDescription') }}</p>
          </div>
          <span v-if="!booting && channels.length" class="recharge-count">
            {{ channels.length }}
          </span>
        </header>

        <p v-if="loadError && !booting && !channels.length" class="recharge-error" role="alert">
          <Icon name="exclamationCircle" size="sm" class="shrink-0" />
          <span>{{ t('recharge.loadFailed') }}</span>
          <button type="button" class="recharge-retry" @click="load">{{ t('recharge.retry') }}</button>
        </p>

        <div v-if="booting" class="recharge-grid" aria-hidden="true">
          <article v-for="index in 4" :key="index" class="recharge-channel is-skeleton">
            <span class="recharge-skeleton is-icon"></span>
            <div class="w-full space-y-2">
              <span class="recharge-skeleton is-line"></span>
              <span class="recharge-skeleton is-line is-short"></span>
              <span class="recharge-skeleton is-line is-shorter"></span>
            </div>
          </article>
        </div>

        <div v-else-if="channels.length" class="recharge-grid">
          <article
            v-for="(channel, index) in channels"
            :key="`${channel.url}-${index}`"
            class="recharge-channel"
            data-testid="recharge-channel"
          >
            <div class="recharge-channel-head">
              <span class="recharge-channel-icon" aria-hidden="true">
                <img
                  v-if="channelFavicon(channel) && !failedIcons.has(index)"
                  :src="channelFavicon(channel)"
                  alt=""
                  loading="lazy"
                  referrerpolicy="no-referrer"
                  @error="markIconFailed(index)"
                />
                <span v-else class="recharge-channel-monogram">{{ channelMonogram(channel) }}</span>
              </span>
              <div class="min-w-0 flex-1">
                <h3 class="recharge-channel-name" :title="channelLabel(channel)">{{ channelLabel(channel) }}</h3>
                <p class="recharge-channel-host">{{ channelHost(channel) }}</p>
              </div>
            </div>

            <p v-if="channelDescription(channel)" class="recharge-channel-desc">{{ channelDescription(channel) }}</p>

            <a
              v-if="channelHref(channel)"
              :href="channelHref(channel)"
              class="recharge-channel-action"
              target="_blank"
              rel="noopener noreferrer"
              :aria-label="t('recharge.openChannel') + ': ' + channelLabel(channel)"
            >
              <span>{{ t('recharge.openChannel') }}</span>
              <Icon name="arrowRight" size="sm" />
            </a>
          </article>
        </div>

        <div v-else class="recharge-empty" data-testid="recharge-empty">
          <span class="recharge-empty-icon" aria-hidden="true"><Icon name="creditCard" size="lg" /></span>
          <p>{{ t('recharge.channelsEmpty') }}</p>
        </div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import MarkdownContent from '@/components/common/MarkdownContent.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { formatCurrency } from '@/utils/format'
import type { RechargeChannel } from '@/types'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const booting = ref(true)
const loadError = ref(false)
const failedIcons = ref(new Set<number>())

const publicSettings = computed(() => appStore.cachedPublicSettings)
const channels = computed<RechargeChannel[]>(() => {
  const list = publicSettings.value?.recharge_entry_channels
  return Array.isArray(list) ? list : []
})
const announcement = computed(() => publicSettings.value?.recharge_entry_announcement?.trim() || '')
const totalRecharged = computed(() => Number(authStore.user?.total_recharged) || 0)

function channelLabel(channel: RechargeChannel): string {
  return channel.name?.trim() || t('recharge.channelFallback')
}

function channelDescription(channel: RechargeChannel): string {
  return channel.description?.trim() || ''
}

function parseChannelUrl(channel: RechargeChannel): URL | null {
  try {
    const parsed = new URL(channel.url)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed : null
  } catch {
    return null
  }
}

function channelHref(channel: RechargeChannel): string {
  return parseChannelUrl(channel)?.toString() || ''
}

function channelHost(channel: RechargeChannel): string {
  return parseChannelUrl(channel)?.host || ''
}

function channelFavicon(channel: RechargeChannel): string {
  const parsed = parseChannelUrl(channel)
  return parsed ? parsed.origin + '/favicon.ico' : ''
}

function channelMonogram(channel: RechargeChannel): string {
  return Array.from(channelLabel(channel).trim())[0]?.toUpperCase() || '?'
}

function markIconFailed(index: number) {
  const next = new Set(failedIcons.value)
  next.add(index)
  failedIcons.value = next
}

async function load() {
  booting.value = true
  loadError.value = false
  const results = await Promise.allSettled([
    appStore.fetchPublicSettings(true),
    authStore.refreshUser(),
  ])
  loadError.value = results.some((result) => result.status === 'rejected') &&
    !publicSettings.value?.recharge_entry_channels
  booting.value = false
}

onMounted(() => {
  void load()
})
</script>
<style scoped>
.recharge-page {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
  color: var(--md-sys-color-on-surface);
}

.recharge-hero {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1.25rem;
  padding: 1.5rem;
  border-radius: 1.5rem;
  border: 1px solid var(--md-sys-color-outline);
  background:
    radial-gradient(120% 180% at 0% 0%, rgb(233 184 36 / 0.2), transparent 55%),
    linear-gradient(150deg, #fffdf4, #fff8dd 58%, #f7faef);
  box-shadow: var(--theme-elevation-1);
}

.recharge-hero-copy {
  min-width: 0;
  max-width: 42rem;
}

.recharge-eyebrow {
  margin: 0 0 0.35rem;
  font-size: 0.6875rem;
  font-weight: 700;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  color: #7e5600;
}

.recharge-title {
  margin: 0;
  font-size: clamp(1.5rem, 4vw, 2.1rem);
  font-weight: 780;
  letter-spacing: -0.02em;
  color: var(--md-sys-color-on-surface);
}

.recharge-description {
  margin: 0.5rem 0 0;
  font-size: 0.9rem;
  line-height: 1.7;
  color: var(--md-sys-color-on-surface-variant);
}

.recharge-total {
  display: flex;
  min-width: 12rem;
  flex-direction: column;
  gap: 0.2rem;
  padding: 0.9rem 1.1rem;
  border-radius: 1.1rem;
  border: 1px solid rgb(215 193 106 / 0.7);
  background: rgb(255 254 248 / 0.86);
}

.recharge-total-label {
  font-size: 0.75rem;
  font-weight: 600;
  color: #6b6045;
}

.recharge-total-value {
  font-size: 1.75rem;
  font-weight: 780;
  line-height: 1.15;
  color: #7e5600;
  font-variant-numeric: tabular-nums;
}

.recharge-total-hint {
  font-size: 0.6875rem;
  color: #716443;
}

.recharge-notice {
  display: flex;
  gap: 0.75rem;
  padding: 1rem 1.1rem;
  border-radius: 1.1rem;
  border: 1px solid var(--md-sys-color-outline);
  background: var(--md-sys-color-surface-container);
}

.recharge-notice-icon {
  display: inline-flex;
  height: 2rem;
  width: 2rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 0.75rem;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.recharge-notice-body {
  min-width: 0;
  flex: 1;
}

.recharge-notice-title {
  margin: 0 0 0.35rem;
  font-size: 0.9rem;
  font-weight: 700;
  color: #523a0d;
}

.recharge-notice-body :deep(.markdown-body) {
  font-size: 0.875rem;
  color: #5b5238;
}

.recharge-channels {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
}

.recharge-section-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 1rem;
}

.recharge-section-title {
  margin: 0;
  font-size: 1.05rem;
  font-weight: 720;
  color: var(--md-sys-color-on-surface);
}

.recharge-section-desc {
  margin: 0.25rem 0 0;
  font-size: 0.8125rem;
  line-height: 1.6;
  color: var(--md-sys-color-on-surface-variant);
}

.recharge-count {
  display: inline-flex;
  height: 1.75rem;
  min-width: 1.75rem;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container-high);
  color: #65460b;
  font-size: 0.75rem;
  font-weight: 700;
}

.recharge-grid {
  display: grid;
  gap: 0.9rem;
  grid-template-columns: repeat(auto-fill, minmax(17rem, 1fr));
}

.recharge-channel {
  display: flex;
  min-height: 11.5rem;
  flex-direction: column;
  gap: 0.8rem;
  padding: 1.1rem;
  border-radius: 1.15rem;
  border: 1px solid var(--md-sys-color-outline);
  background: var(--md-sys-color-surface);
  box-shadow: var(--theme-elevation-1);
  transition: box-shadow 180ms var(--theme-ease-out), transform 180ms var(--theme-ease-out), border-color 180ms ease;
}

.recharge-channel:not(.is-skeleton):hover {
  transform: translateY(-2px);
  border-color: var(--md-sys-color-primary);
  box-shadow: var(--theme-elevation-2);
}

.recharge-channel.is-skeleton {
  pointer-events: none;
}

.recharge-channel-head {
  display: flex;
  align-items: center;
  gap: 0.8rem;
}

.recharge-channel-icon {
  display: flex;
  height: 3rem;
  width: 3rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 0.95rem;
  border: 1px solid rgb(215 193 106 / 0.65);
  background: var(--md-sys-color-surface-container);
}

.recharge-channel-icon img {
  height: 2rem;
  width: 2rem;
  object-fit: contain;
}

.recharge-channel-monogram {
  font-size: 1.15rem;
  font-weight: 780;
  color: #7e5600;
}

.recharge-channel-name {
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.95rem;
  font-weight: 700;
  color: var(--md-sys-color-on-surface);
}

.recharge-channel-host {
  margin: 0.15rem 0 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.6875rem;
  color: #716443;
}

.recharge-channel-desc {
  margin: 0;
  flex: 1;
  font-size: 0.8125rem;
  line-height: 1.65;
  color: var(--md-sys-color-on-surface-variant);
  overflow-wrap: anywhere;
}

.recharge-channel-action {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: auto;
  padding: 0.55rem 0.85rem;
  border-radius: 0.8rem;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
  font-size: 0.8125rem;
  font-weight: 700;
  text-decoration: none;
  transition: background 150ms ease, transform 150ms ease;
}

.recharge-channel-action:hover {
  background: #f0c43d;
  transform: translateY(-1px);
}

.recharge-channel-action:focus-visible {
  outline: 2px solid #7e5600;
  outline-offset: 2px;
}

.recharge-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.75rem;
  padding: 3rem 1.5rem;
  border-radius: 1.15rem;
  border: 1px dashed var(--md-sys-color-outline);
  background: var(--md-sys-color-surface);
  color: var(--md-sys-color-on-surface-variant);
  text-align: center;
}

.recharge-empty-icon {
  display: inline-flex;
  height: 3rem;
  width: 3rem;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  background: var(--md-sys-color-surface-container);
  color: #7e5600;
}

.recharge-error {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin: 0;
  padding: 0.75rem 1rem;
  border-radius: 0.85rem;
  border: 1px solid rgb(207 51 40 / 0.35);
  background: rgb(207 51 40 / 0.08);
  color: #8f231a;
  font-size: 0.8125rem;
}

.recharge-retry {
  margin-left: auto;
  border-radius: 0.6rem;
  border: 1px solid rgb(207 51 40 / 0.45);
  padding: 0.2rem 0.6rem;
  font-size: 0.75rem;
  font-weight: 700;
  color: #8f231a;
}

.recharge-skeleton {
  display: inline-block;
  border-radius: 0.55rem;
  background: linear-gradient(
    90deg,
    var(--md-sys-color-surface-container) 0%,
    var(--md-sys-color-surface-container-high) 45%,
    var(--md-sys-color-surface-container) 90%
  );
  background-size: 220% 100%;
  animation: recharge-shimmer 1.4s ease-in-out infinite;
}

.recharge-skeleton.is-amount {
  height: 2rem;
  width: 8rem;
}

.recharge-skeleton.is-icon {
  height: 3rem;
  width: 3rem;
  flex-shrink: 0;
  border-radius: 0.95rem;
}

.recharge-skeleton.is-line {
  display: block;
  height: 0.65rem;
  width: 100%;
}

.recharge-skeleton.is-line.is-short {
  width: 62%;
}

.recharge-skeleton.is-line.is-shorter {
  width: 38%;
}

.recharge-skeleton-group {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}

@keyframes recharge-shimmer {
  0% { background-position: 120% 0; }
  100% { background-position: -120% 0; }
}

@media (max-width: 640px) {
  .recharge-hero {
    align-items: stretch;
    padding: 1.15rem;
  }

  .recharge-total {
    min-width: 0;
  }

  .recharge-grid {
    grid-template-columns: 1fr;
  }
}

@media (prefers-reduced-motion: reduce) {
  .recharge-skeleton {
    animation: none;
  }

  .recharge-channel:not(.is-skeleton):hover,
  .recharge-channel-action:hover {
    transform: none;
  }
}
</style>
