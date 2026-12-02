<template>
  <nav
    class="workbench-tabs"
    :class="{ 'is-compact': compact, 'is-collapsed': folded }"
    :style="{
      '--dock-entries': tabs.length + links.length,
      '--sidebar-width': appStore.sidebarCollapsed ? '84px' : '256px'
    }"
    :aria-label="t(`${namespace}.title`)"
  >
    <div
      :id="`${prefix}dock-items`"
      class="dock-items"
      :inert="folded || undefined"
      :aria-hidden="folded || undefined"
    >
      <div class="view-tabs" role="tablist" :aria-label="t(`${namespace}.title`)">
        <button
          v-for="item in tabs"
          :id="`${prefix}${item.id}-tab`"
          :key="item.id"
          type="button"
          class="dock-item"
          role="tab"
          :aria-selected="tab === item.id"
          :aria-controls="`${prefix}${item.id}-panel`"
          :tabindex="tab === item.id ? 0 : -1"
          @click="tab = item.id"
          @keydown="onTabKeydown($event, item.id)"
        >
          <Icon :name="item.icon" size="sm" />{{ t(`${namespace}.${item.id}`) }}
          <span v-if="item.id === 'tasks' && unfinishedCount" class="tab-count">{{ unfinishedCount }}</span>
        </button>
      </div>
      <a
        v-for="link in links"
        :id="`${prefix}${link.id}-tab`"
        :key="link.id"
        class="dock-item"
        :href="link.url"
        target="_blank"
        rel="noopener noreferrer"
      >
        <Icon :name="link.icon" size="sm" />{{ t(`${namespace}.${link.id}`) }}
      </a>
    </div>
    <button
      v-if="compact"
      type="button"
      class="dock-toggle"
      :aria-controls="`${prefix}dock-items`"
      :aria-expanded="!folded"
      :aria-label="toggleLabel"
      :title="toggleLabel"
      @touchstart.passive="trackTap"
      @touchmove.passive="checkTapMovement"
      @touchcancel="tap = null"
      @touchend="finishTap"
      @click="collapsed = !collapsed"
    >
      <Icon name="chevronRight" size="md" />
      <span aria-hidden="true">{{ t('common.collapse') }}</span>
    </button>
  </nav>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'

type Tab = 'workbench' | 'tasks'
const tab = defineModel<Tab>({ required: true })
const props = defineProps<{
  kind: 'image' | 'video'
  unfinishedCount: number
  tutorialUrl: string
  documentationUrl: string
}>()
const { t } = useI18n()
const appStore = useAppStore()
const namespace = computed(() => `${props.kind}Workbench`)
const prefix = computed(() => props.kind === 'video' ? 'video-' : '')
const tabs = [{ id: 'workbench', icon: 'sparkles' }, { id: 'tasks', icon: 'clipboard' }] as const
const links = computed(() => ([
  { id: 'guide', icon: 'book', url: props.tutorialUrl },
  { id: 'documentation', icon: 'link', url: props.documentationUrl }
] as const).filter(link => link.url))
const compact = useMediaQuery('(max-width: 767px), (pointer: coarse) and (max-width: 1023px) and (max-height: 500px)')
const collapsed = ref(false)
const folded = computed(() => compact.value && collapsed.value)
const toggleLabel = computed(() => t(folded.value ? 'common.expandWorkbenchMenu' : 'common.collapseWorkbenchMenu'))

// A browser can suppress the synthetic click on the first tap after a fling.
// Handle a stationary touch on release, but leave scrolling, pinch and long-press alone.
let tap: { x: number; y: number; started: number } | null = null
function trackTap(event: TouchEvent) {
  const point = event.touches[0]
  tap = point && event.touches.length === 1 ? { x: point.clientX, y: point.clientY, started: event.timeStamp } : null
}
function moved(point: Touch | undefined) {
  return !tap || !point || Math.hypot(point.clientX - tap.x, point.clientY - tap.y) > 8
}
function checkTapMovement(event: TouchEvent) {
  if (event.touches.length !== 1 || moved(event.touches[0])) tap = null
}
function finishTap(event: TouchEvent) {
  const activate = tap && event.touches.length === 0 && event.timeStamp - tap.started < 500 && !moved(event.changedTouches[0])
  tap = null
  if (!activate || !event.cancelable) return
  event.preventDefault() // do not toggle again on the compatibility click
  collapsed.value = !collapsed.value
}

// Switching panels starts at their heading. Folding just the dock must never scroll the page.
watch(tab, () => { if (window.scrollY > 0) window.scrollTo({ top: 0 }) }, { flush: 'post' })

async function onTabKeydown(event: KeyboardEvent, current: Tab) {
  let target: Tab
  if (event.key === 'Home') target = 'workbench'
  else if (event.key === 'End') target = 'tasks'
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') target = current === 'tasks' ? 'workbench' : 'tasks'
  else return
  event.preventDefault()
  tab.value = target
  await nextTick()
  document.getElementById(`${prefix.value}${target}-tab`)?.focus({ preventScroll: true })
}
</script>

<style scoped>
.workbench-tabs {
  position: fixed;
  z-index: 20;
  bottom: calc(20px + env(safe-area-inset-bottom, 0px));
  left: 16px;
  right: 16px;
  width: max-content;
  max-width: calc(100% - 32px);
  margin: 0 auto;
  padding: 6px;
  display: flex;
  align-items: center;
  border: 1px solid color-mix(in srgb, var(--md-sys-color-outline) 45%, transparent);
  border-radius: 24px;
  background: var(--md-sys-color-surface);
  box-shadow: 0 8px 28px rgb(63 52 32 / 0.14);
}
.dock-items, .view-tabs { display: flex; align-items: center; gap: 5px; }
.dock-item, .dock-toggle {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  min-width: 0;
  min-height: 44px;
  touch-action: manipulation;
  padding: 0 18px;
  gap: 8px;
  border-radius: 18px;
  color: var(--md-sys-color-on-surface-variant);
  font-size: 13px;
  white-space: nowrap;
}
.dock-item[aria-selected='true'] {
  background: var(--md-sys-color-surface-container-high);
  color: var(--md-sys-color-on-surface);
  font-weight: 600;
}
.dock-item:focus-visible, .dock-toggle:focus-visible {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: -2px;
}
.tab-count {
  min-width: 16px;
  padding: 1px 4px;
  border-radius: 999px;
  font-size: 10px;
  text-align: center;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}
@media (min-width: 1024px) {
  .workbench-tabs {
    left: calc(var(--sidebar-width) + 16px);
    max-width: calc(100% - var(--sidebar-width) - 32px);
  }
}

/* Keep the same button at the trailing edge while the capsule retracts into it.
   Only the capsule (not a full-width transparent overlay) can intercept taps. */
.is-compact {
  --gutter: max(12px, env(safe-area-inset-left, 0px), env(safe-area-inset-right, 0px));
  --handle: 44px;
  --closed-width: calc(var(--handle) + 10px); /* 4px padding + 1px border, each side */
  --open-width: min(calc(100vw - 2 * var(--gutter)), calc(var(--dock-entries) * 4.5rem + var(--closed-width)));
  --motion: 240ms cubic-bezier(0.2, 0, 0.2, 1);
  left: auto;
  right: calc((100% - var(--open-width)) / 2);
  bottom: calc(12px + env(safe-area-inset-bottom, 0px));
  width: var(--open-width);
  max-width: none;
  margin: 0;
  padding: 4px;
  justify-content: flex-end;
  overflow: hidden;
  border-radius: 27px;
  transition: width var(--motion), right var(--motion);
}
.is-compact .dock-items {
  flex: none;
  width: calc(var(--open-width) - var(--closed-width));
  gap: 0;
  transition: opacity 160ms ease;
}
.is-compact .view-tabs { flex: 2 1 0; min-width: 0; gap: 0; }
.is-compact .dock-item {
  flex: 1 1 0;
  flex-direction: column;
  padding: 2px;
  gap: 3px;
  font-size: 11px;
  line-height: 1.15;
  text-align: center;
  white-space: normal;
  overflow-wrap: anywhere;
}
.is-compact .tab-count { position: absolute; top: 0; right: 2px; }
.dock-toggle {
  flex: none;
  flex-direction: column;
  width: var(--handle);
  height: var(--handle);
  padding: 0;
  gap: 0;
  border-radius: 50%;
  background: var(--md-sys-color-surface-container);
  font-size: 10px;
  transition: color 160ms, background-color 160ms;
}
.dock-toggle svg { transition: transform var(--motion); }
.dock-toggle span { max-height: 14px; overflow: hidden; transition: max-height var(--motion), opacity 160ms; }
.is-collapsed { width: var(--closed-width); right: var(--gutter); }
.is-collapsed .dock-items { opacity: 0; }
.is-collapsed .dock-toggle { background: var(--md-sys-color-primary); color: var(--md-sys-color-on-primary); }
.is-collapsed .dock-toggle svg { transform: rotate(180deg); }
.is-collapsed .dock-toggle span { max-height: 0; opacity: 0; }
/* The app's 8px custom viewport scrollbar gives touch WebKit a second,
   horizontally pannable viewport. Leave desktop and forced-colour bars alone. */
@media (pointer: coarse) and (forced-colors: none) {
  :global(body:has(.workbench-tabs.is-compact)::-webkit-scrollbar) { width: 0; height: 0; }
}
@media (prefers-reduced-motion: reduce) {
  .is-compact, .is-compact .dock-items, .dock-toggle, .dock-toggle svg, .dock-toggle span { transition: none; }
}
</style>
