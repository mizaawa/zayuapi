import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RegisterView from '@/views/auth/RegisterView.vue'

const { getPublicSettingsMock } = vi.hoisted(() => ({
  getPublicSettingsMock: vi.fn()
}))

const publicSettings = {
  registration_enabled: true,
  email_verify_enabled: false,
  promo_code_enabled: false,
  invitation_code_enabled: false,
  affiliate_enabled: true,
  turnstile_enabled: true,
  turnstile_site_key: 'site-key',
  site_name: 'Sub2API',
  registration_email_suffix_whitelist: [],
  linuxdo_oauth_enabled: false,
  wechat_oauth_enabled: false,
  oidc_oauth_enabled: false,
  github_oauth_enabled: false,
  google_oauth_enabled: false
}

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
  useRoute: () => ({ query: {} })
}))

vi.mock('vue-i18n', () => ({
  createI18n: () => ({
    global: {
      t: (key: string) => key
    }
  }),
  useI18n: () => ({
    t: (key: string) => key,
    locale: { value: 'en' }
  })
}))

vi.mock('@/stores', () => ({
  useAuthStore: () => ({ register: vi.fn() }),
  useAppStore: () => ({
    siteName: 'Sub2API',
    fetchPublicSettings: vi.fn(),
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: vi.fn()
  })
}))

vi.mock('@/api/auth', async () => {
  const actual = await vi.importActual<typeof import('@/api/auth')>('@/api/auth')
  return {
    ...actual,
    getPublicSettings: (...args: unknown[]) => getPublicSettingsMock(...args)
  }
})

function mountRegister() {
  return mount(RegisterView, {
    global: {
      stubs: {
        LocaleSwitcher: true,
        Icon: true,
        TurnstileWidget: { template: '<div data-testid="turnstile-widget" />' },
        LoginAgreementPrompt: true,
        EmailOAuthButtons: true,
        LinuxDoOAuthSection: true,
        WechatOAuthSection: true,
        OidcOAuthSection: true,
        RouterLink: true,
        transition: false
      }
    }
  })
}

describe('RegisterView invitation layout', () => {
  beforeEach(() => {
    getPublicSettingsMock.mockReset()
    getPublicSettingsMock.mockResolvedValue(publicSettings)
  })

  it('keeps the optional affiliate invitation field before Turnstile', async () => {
    const wrapper = mountRegister()
    await flushPromises()

    const invitationField = wrapper.get('[data-testid="affiliate-invitation-field"]')
    const turnstile = wrapper.get('[data-testid="registration-turnstile"]')

    expect(invitationField.get('input').attributes('id')).toBe('affiliate_code')
    expect(invitationField.text()).toContain('common.optional')
    expect(
      invitationField.element.compareDocumentPosition(turnstile.element) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  it('uses the mandatory invitation field without duplicating the affiliate field', async () => {
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      invitation_code_enabled: true
    })

    const wrapper = mountRegister()
    await flushPromises()

    expect(wrapper.find('[data-testid="affiliate-invitation-field"]').exists()).toBe(false)
    expect(wrapper.get('#invitation_code').exists()).toBe(true)
  })
})

describe('RegisterView field guidance', () => {
  it('describes the email policy and the next step only when configured', async () => {
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings, email_verify_enabled: true, registration_email_suffix_whitelist: ['example.test']
    })
    const wrapper = mountRegister()
    await flushPromises()
    expect(wrapper.get('#email').attributes('aria-describedby')).toBe('email-policy')
    expect(wrapper.get('#email-policy').text()).toContain('auth.entry.allowedDomains')
    expect(wrapper.get('button[type=submit]').text()).toBe('auth.entry.verifyEmail')
  })

  it('labels the password reveal button in both states and keeps the password hint associated', async () => {
    getPublicSettingsMock.mockResolvedValueOnce(publicSettings)
    const wrapper = mountRegister()
    await flushPromises()
    const reveal = wrapper.get('button[aria-controls="password"]')
    expect(wrapper.find('#email-policy').exists()).toBe(false)
    expect(wrapper.get('button[type=submit]').text()).toBe('auth.createAccount')
    expect(wrapper.get('#password').attributes('aria-describedby')).toBe('password-hint')
    expect(reveal.attributes('aria-label')).toBe('auth.entry.revealPassword')
    await reveal.trigger('click')
    expect(reveal.attributes('aria-label')).toBe('auth.entry.concealPassword')
    expect(wrapper.get('#password').attributes('type')).toBe('text')
  })
})

describe('RegisterView registration announcement', () => {
  beforeEach(() => {
    getPublicSettingsMock.mockReset()
    getPublicSettingsMock.mockResolvedValue(publicSettings)
  })

  it('renders enabled Markdown content between the title and email field', async () => {
    const content = 'Welcome to Sub2API.\n\n**Read the notice**\n\n<img src=x onerror=alert(1)>'
    getPublicSettingsMock.mockResolvedValueOnce({
      ...publicSettings,
      registration_announcement_enabled: true,
      registration_announcement_content: content
    })

    const wrapper = mountRegister()
    await flushPromises()

    const announcement = wrapper.get('[data-testid="registration-announcement"]')
    const rendered = wrapper.get('[data-testid="registration-announcement-content"]')
    expect(rendered.text()).toContain('Welcome to Sub2API.')
    expect(rendered.text()).toContain('Read the notice')
    expect(rendered.html()).toContain('<strong>Read the notice</strong>')
    expect(rendered.html()).not.toContain('onerror')
    expect(announcement.html()).not.toContain('<script')
    expect(
      wrapper.get('h1').element.compareDocumentPosition(announcement.element) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
    expect(
      announcement.element.compareDocumentPosition(wrapper.get('#email').element) &
        Node.DOCUMENT_POSITION_FOLLOWING
    ).toBeTruthy()
  })

  it.each([
    { registration_announcement_enabled: false, registration_announcement_content: 'Saved notice' },
    { registration_announcement_enabled: true, registration_announcement_content: ' \n\t ' },
    {}
  ])('hides disabled, blank, or missing announcements: %j', async (settings) => {
    getPublicSettingsMock.mockResolvedValueOnce({ ...publicSettings, ...settings })

    const wrapper = mountRegister()
    await flushPromises()

    expect(wrapper.find('[data-testid="registration-announcement"]').exists()).toBe(false)
  })
})
