import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AppSidebar from '../AppSidebar.vue'

const stores = vi.hoisted(() => ({
  app: {} as Record<string, unknown>,
  auth: {} as Record<string, unknown>,
  admin: {} as Record<string, unknown>,
  onboarding: { isCurrentStep: () => false },
  payment: { allowed: false, access: null as { exclusive_enabled: boolean } | null },
}))

vi.mock('@/stores', () => ({
  useAppStore: () => stores.app,
  useAuthStore: () => stores.auth,
  useAdminSettingsStore: () => stores.admin,
  useOnboardingStore: () => stores.onboarding,
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => stores.app }))
vi.mock('@/stores/paymentAccess', () => ({ usePaymentAccessStore: () => stores.payment }))
vi.mock('@/composables/useBatchImageAccess', () => ({
  useBatchImageAccess: () => ({ canUseBatchImage: { value: false }, refreshBatchImageAccess: vi.fn() }),
}))

const userMenu = {
  id: 'portal', label: 'User portal', icon_svg: '',
  url: 'https://portal.example.com/page?plan=pro#pricing', visibility: 'user', sort_order: 0,
}
const adminMenu = { ...userMenu, id: 'admin-portal', label: 'Admin portal', visibility: 'admin' }

let wrapper: VueWrapper
let router: Router

async function renderSidebar(enabled?: boolean, admin = false, simple = false) {
  stores.app = reactive({
    cachedPublicSettings: { custom_menu_items: [userMenu], custom_menu_force_new_tab: enabled },
    sidebarCollapsed: false, mobileOpen: false, sidebarScrollTop: 0,
    siteName: 'Test', siteLogo: '', siteVersion: '', publicSettingsLoaded: true,
    backendModeEnabled: false, toggleSidebar: vi.fn(), setMobileOpen: vi.fn(),
  })
  stores.auth = reactive({ isAdmin: admin, isSimpleMode: simple, user: { id: 42 }, token: 'test-token' })
  stores.admin = reactive({ customMenuItems: [adminMenu], fetch: vi.fn(), opsMonitoringEnabled: true })
  router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
  })
  await router.push(admin ? '/admin/settings' : '/usage')
  const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: {}, missingWarn: false, fallbackWarn: false })
  wrapper = mount(AppSidebar, {
    global: {
      plugins: [router, i18n],
      stubs: { VersionBadge: true },
    },
  })
  await flushPromises()
}

beforeEach(() => {
  stores.payment = reactive({ allowed: false, access: null })
  localStorage.setItem('sub2api-admin-panel-expanded', 'true')
  document.documentElement.classList.remove('dark')
})

afterEach(() => {
  wrapper?.unmount()
  localStorage.clear()
  document.documentElement.classList.remove('dark')
})

describe('retired custom menus', () => {
  it.each([false, true])('ignores stale custom links for admin=%s', async admin => {
    await renderSidebar(true, admin)
    expect(wrapper.text()).not.toContain(userMenu.label)
    expect(wrapper.text()).not.toContain(adminMenu.label)
    expect(wrapper.find('a[href*="/custom/"]').exists()).toBe(false)
  })
})
