import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RechargeView from '../RechargeView.vue'

const { fetchPublicSettings, refreshUser, publicSettings } = vi.hoisted(() => ({
  fetchPublicSettings: vi.fn(),
  refreshUser: vi.fn(),
  publicSettings: {
    recharge_entry_enabled: true,
    recharge_entry_announcement: '**Pay safely**',
    recharge_entry_channels: [],
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    cachedPublicSettings: publicSettings,
    fetchPublicSettings,
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    user: { id: 1, total_recharged: 12.5 },
    refreshUser,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

function mountView() {
  return mount(RechargeView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        Icon: true,
        MarkdownContent: {
          props: ['content'],
          template: '<div class="markdown-body">{{ content }}</div>',
        },
      },
    },
  })
}

describe('RechargeView', () => {
  beforeEach(() => {
    fetchPublicSettings.mockReset()
    refreshUser.mockReset()
    publicSettings.recharge_entry_enabled = true
    publicSettings.recharge_entry_announcement = '**Pay safely**'
    publicSettings.recharge_entry_channels = []
    fetchPublicSettings.mockResolvedValue(publicSettings)
    refreshUser.mockResolvedValue({ id: 1, total_recharged: 12.5 })
  })

  it('paints the page shell with a skeleton before settings resolve', async () => {
    publicSettings.recharge_entry_channels = [{ name: 'A', url: 'https://pay.example.com' }]
    let resolveSettings!: (value: typeof publicSettings) => void
    fetchPublicSettings.mockReturnValue(new Promise((resolve) => {
      resolveSettings = resolve
    }))

    const wrapper = mountView()

    expect(wrapper.get('[data-testid="recharge-page"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="recharge-total"]').find('.recharge-skeleton').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="recharge-channel"]')).toHaveLength(0)

    resolveSettings(publicSettings)
    await flushPromises()

    expect(wrapper.get('[data-testid="recharge-total"]').text()).toContain('$12.50')
    expect(wrapper.findAll('[data-testid="recharge-channel"]')).toHaveLength(1)
    wrapper.unmount()
  })

  it('renders the Markdown notice, channel favicon and a new-tab recharge button', async () => {
    publicSettings.recharge_entry_channels = [
      { name: 'Channel A', url: 'https://pay.example.com/path', description: 'Fast top-up' },
      { name: 'Channel B', url: 'https://pay.example.org' },
    ]

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="recharge-notice"]').text()).toContain('**Pay safely**')
    const cards = wrapper.findAll('[data-testid="recharge-channel"]')
    expect(cards).toHaveLength(2)
    expect(cards[0].text()).toContain('Channel A')
    expect(cards[0].text()).toContain('pay.example.com')
    expect(cards[0].text()).toContain('Fast top-up')

    const favicon = cards[0].get('img')
    expect(favicon.attributes('src')).toBe('https://pay.example.com/favicon.ico')
    expect(favicon.attributes('loading')).toBe('lazy')
    expect(favicon.attributes('referrerpolicy')).toBe('no-referrer')

    const action = cards[0].get('a.recharge-channel-action')
    expect(action.attributes('href')).toBe('https://pay.example.com/path')
    expect(action.attributes('target')).toBe('_blank')
    expect(action.attributes('rel')).toBe('noopener noreferrer')
    expect(action.text()).toContain('recharge.openChannel')
    wrapper.unmount()
  })

  it('hides a blank notice and shows the empty-channel state', async () => {
    publicSettings.recharge_entry_announcement = '  \n  '

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-testid="recharge-notice"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="recharge-empty"]').text()).toContain('recharge.channelsEmpty')
    wrapper.unmount()
  })

  it('drops a javascript: channel URL instead of rendering a link', async () => {
    publicSettings.recharge_entry_channels = [
      { name: 'Bad', url: 'javascript:alert(1)' },
    ]

    const wrapper = mountView()
    await flushPromises()

    const card = wrapper.get('[data-testid="recharge-channel"]')
    expect(card.find('a.recharge-channel-action').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('javascript:alert')
    wrapper.unmount()
  })
})
