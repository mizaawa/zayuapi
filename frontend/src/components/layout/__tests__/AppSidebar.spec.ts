import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { enableAutoUnmount, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { nextTick } from 'vue'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, describe, expect, it } from 'vitest'
import { useAppStore } from '@/stores/app'
import AppSidebar from '../AppSidebar.vue'

const componentPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AppSidebar.vue')
const componentSource = readFileSync(componentPath, 'utf8')
const headerPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AppHeader.vue')
const headerSource = readFileSync(headerPath, 'utf8')
const layoutPath = resolve(dirname(fileURLToPath(import.meta.url)), '../AppLayout.vue')
const layoutSource = readFileSync(layoutPath, 'utf8')
const stylePath = resolve(dirname(fileURLToPath(import.meta.url)), '../../../style.css')
const styleSource = readFileSync(stylePath, 'utf8')
const onboardingStylePath = resolve(dirname(fileURLToPath(import.meta.url)), '../../../styles/onboarding.css')
const onboardingStyleSource = readFileSync(onboardingStylePath, 'utf8')

enableAutoUnmount(afterEach)

async function renderSidebar() {
  const pinia = createPinia()
  const router = createRouter({
    history: createMemoryHistory('/console'),
    routes: [{ path: '/:pathMatch(.*)*', component: { render: () => null } }],
  })
  await router.push('/usage')
  const i18n = createI18n({ legacy: false, locale: 'en', messages: {}, missingWarn: false, fallbackWarn: false })
  const wrapper = mount(AppSidebar, {
    global: { plugins: [pinia, router, i18n], stubs: { VersionBadge: true } },
  })
  return { nav: wrapper.get('nav'), app: useAppStore(pinia) }
}

describe('Retired sidebar menus', () => {
  it('does not render a custom link or its uploaded SVG from legacy settings', async () => {
    const { nav, app } = await renderSidebar()
    const legacySettings = {
      model_plaza_enabled: true,
      custom_menu_items: [{
        id: 'legacy', label: 'Legacy portal', url: 'https://legacy.example/portal', visibility: 'user', sort_order: 0,
        icon_svg: '<svg xmlns="http://www.w3.org/2000/svg"><path d="M1 1h3v5"/></svg>',
      }],
    }
    app.$patch({ cachedPublicSettings: legacySettings })
    await nextTick()

    expect(nav.get('a[href="/console/model-plaza"]').text()).toBe('nav.modelPlaza')
    expect(nav.text()).not.toContain('Legacy portal')
    expect(nav.find('svg path[d="M1 1h3v5"]').exists()).toBe(false)
  })
})

describe('AppSidebar scroll position persistence', () => {
  it('binds a template ref to the sidebar nav element', () => {
    expect(componentSource).toContain('ref="sidebarNavRef"')
    expect(componentSource).toContain('sidebar-nav')
  })

  it('declares sidebarNavRef in script setup', () => {
    expect(componentSource).toContain("const sidebarNavRef = ref<HTMLElement | null>(null)")
  })

  it('saves scroll position on beforeUnmount', () => {
    expect(componentSource).toContain('onBeforeUnmount')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('sidebarNavRef.value.scrollTop')
  })

  it('restores scroll position on mount', () => {
    expect(componentSource).toContain('onMounted')
    expect(componentSource).toContain('appStore.sidebarScrollTop')
    expect(componentSource).toContain('nextTick')
  })
})

describe('AppSidebar header styles', () => {
  it('does not clip the version badge dropdown', () => {
    const sidebarHeaderBlockMatch = styleSource.match(/\.sidebar-header\s*\{[\s\S]*?\n {2}\}/)
    const sidebarBrandBlockMatch = componentSource.match(/\.sidebar-brand\s*\{[\s\S]*?\n\}/)

    expect(sidebarHeaderBlockMatch).not.toBeNull()
    expect(sidebarBrandBlockMatch).not.toBeNull()
    expect(sidebarHeaderBlockMatch?.[0]).not.toContain('@apply overflow-hidden;')
    expect(sidebarBrandBlockMatch?.[0]).not.toContain('overflow: hidden;')
  })
})

describe('AppSidebar grouped navigation', () => {
  it('keeps administrator navigation collapsed behind a persistent admin-only panel', () => {
    expect(componentSource).toContain("const adminPanelStorageKey = 'sub2api-admin-panel-expanded'")
    expect(componentSource).toContain('v-if="isAdmin"')
    expect(componentSource).toContain("t('nav.adminPanel')")
    expect(componentSource).toContain('v-show="adminPanelExpanded && !sidebarCollapsed"')
    expect(componentSource).toContain('localStorage.setItem(adminPanelStorageKey')
  })

  it('wraps personal navigation and layers the mobile backdrop above the header', () => {
    expect(componentSource).toContain('personal-panel-section')
    expect(componentSource).toContain('mobile-sidebar-backdrop fixed inset-0 z-40')
    expect(styleSource).toContain('@apply fixed inset-y-0 left-0 z-50;')
  })
})

describe('AppSidebar navigation during onboarding', () => {
  it('keeps sidebar route links clickable while Driver.js disables the rest of the page', () => {
    expect(onboardingStyleSource).toContain('.driver-active .sidebar,')
    expect(onboardingStyleSource).toContain('.driver-active .sidebar * {')
    expect(onboardingStyleSource).toContain('pointer-events: auto !important;')
  })
})

describe('AppSidebar feature management navigation', () => {
  it('does not expose feature management in the administrator sidebar', () => {
    expect(componentSource).not.toContain("path: '/admin/features', label: t('nav.featureManagement'), icon: CogIcon")
  })
})

describe('Model Plaza navigation', () => {
  it('keeps the entry out of the header and places it between channel status and subscriptions', () => {
    expect(headerSource).not.toContain('model-plaza')
    expect(headerSource).not.toContain('modelPlazaEnabled')

    const channelStatusIndex = componentSource.indexOf("{ path: '/monitor'")
    const modelPlazaIndex = componentSource.indexOf("{ path: '/model-plaza'")
    const subscriptionsIndex = componentSource.indexOf("{ path: '/subscriptions'")

    expect(channelStatusIndex).toBeGreaterThanOrEqual(0)
    expect(modelPlazaIndex).toBeGreaterThan(channelStatusIndex)
    expect(subscriptionsIndex).toBeGreaterThan(modelPlazaIndex)
  })

  it('shows a router-base-aware new-tab link only while the model plaza is enabled', async () => {
    const { nav, app } = await renderSidebar()
    expect(nav.text()).not.toContain('nav.modelPlaza')

    app.$patch({ cachedPublicSettings: { model_plaza_enabled: true } })
    await nextTick()
    const link = nav.get<HTMLAnchorElement>('a[href="/console/model-plaza"]')
    expect(link.text()).toBe('nav.modelPlaza')
    expect(link.element.target).toBe('_blank')
    expect(Array.from(link.element.relList)).toEqual(expect.arrayContaining(['noopener', 'noreferrer']))

    app.$patch({ cachedPublicSettings: { model_plaza_enabled: false } })
    await nextTick()
    expect(nav.find('a[href="/console/model-plaza"]').exists()).toBe(false)
  })

  it('uses the supplied interlocking-hexagon icon geometry', () => {
    expect(componentSource).toContain("viewBox: '0 0 48 48'")
    expect(componentSource).toContain("d: 'M17 40L4 33V17L17 10L30 17V29'")
    expect(componentSource).toContain("d: 'M30 8L43 15V31L30 38L17 31V19'")
    expect(componentSource).toContain("stroke: 'currentColor'")
    expect(componentSource).toContain("'stroke-width': '4'")
  })
})

describe('Degradation check navigation', () => {
  it('places the user entry between channel status and model plaza behind its feature flag', () => {
    const channelStatusIndex = componentSource.indexOf("{ path: '/monitor'")
    const degradationIndex = componentSource.indexOf("{ path: '/degradation'")
    const modelPlazaIndex = componentSource.indexOf("{ path: '/model-plaza'")

    expect(degradationIndex).toBeGreaterThan(channelStatusIndex)
    expect(modelPlazaIndex).toBeGreaterThan(degradationIndex)
    expect(componentSource).toContain('const flagDegradationMonitor = makeSidebarFlag(FeatureFlags.degradationMonitor)')
    expect(componentSource).toContain("{ path: '/degradation', label: t('nav.degradationCheck'), icon: DegradationIcon, featureFlag: flagDegradationMonitor }")
  })

  it('adds the admin entry under channel management after the channel monitor', () => {
    const monitorIndex = componentSource.indexOf("{ path: '/admin/channels/monitor'")
    const degradationIndex = componentSource.indexOf("{ path: '/admin/channels/degradation'")
    expect(degradationIndex).toBeGreaterThan(monitorIndex)
    expect(componentSource).toContain("{ path: '/admin/channels/degradation', label: t('nav.degradationMonitor'), icon: DegradationIcon, featureFlag: flagDegradationMonitor }")
  })
})

describe('AppSidebar console appearance', () => {
  it('removes the console theme toggle without changing the saved Home preference', () => {
    expect(componentSource).not.toContain('@click="toggleTheme"')
    expect(componentSource).not.toContain("localStorage.setItem('theme'")
    expect(layoutSource).toContain("document.documentElement.classList.remove('dark')")
    expect(layoutSource).not.toContain("localStorage.removeItem('theme')")
  })

  it('centers every icon inside the collapsed sidebar width', () => {
    const collapsedBlock = componentSource.match(/\.sidebar-link-collapsed\s*\{[\s\S]*?\n\}/)?.[0]

    expect(collapsedBlock).toContain('width: 100%;')
    expect(collapsedBlock).toContain('justify-content: center;')
    expect(collapsedBlock).toContain('padding-left: 0;')
    expect(collapsedBlock).toContain('padding-right: 0;')
  })

  it('uses an opaque page-colored mobile drawer and exposes the page canvas on desktop', () => {
    const pageColor = 'background-color: var(--md-sys-color-background);'
    expect(layoutSource.match(/\.app-shell\s*\{([^}]+)\}/)?.[1]).toContain(pageColor)
    expect(styleSource.match(/\.sidebar-nav\s*\{([^}]+)\}/)?.[1]).toContain(pageColor)
    expect(styleSource).toMatch(/@screen lg\s*\{[^}]*\.sidebar-nav\s*\{\s*background-color: transparent;/)
    for (const panel of ['sidebar-header', 'sidebar-footer']) {
      const block = componentSource.match(new RegExp(`\\.${panel}\\s*\\{([^}]+)\\}`))?.[1]
      expect(block).toContain('background: var(--md-sys-color-background);')
    }
  })

  it('floats matching brand and collapse panels above the scrolling navigation surface', () => {
    expect(componentSource).toContain('class="sidebar-footer"')
    expect(componentSource).toContain("'sidebar-footer-collapsed': sidebarCollapsed")
    expect(componentSource).toContain('.sidebar-footer {')
    expect(componentSource).toContain('.sidebar-footer-collapsed {')
    expect(componentSource).toContain('top: 0.75rem;')
    expect(componentSource).toContain('bottom: 0.75rem;')
    expect(styleSource).toContain('position: absolute;')
    expect(styleSource).toContain('padding: 6.3rem 0.75rem 5rem;')
    expect(componentSource).toContain("sidebarCollapsed ? 'w-[84px]' : 'w-64'")
    expect(layoutSource).toContain("sidebarCollapsed ? 'lg:ml-[84px]' : 'lg:ml-64'")
  })
})
