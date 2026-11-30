import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Announcement } from '@/types'
import AnnouncementEditor from '../AnnouncementEditor.vue'

const componentSource = readFileSync(
  resolve(dirname(fileURLToPath(import.meta.url)), '../AnnouncementEditor.vue'),
  'utf8',
)

const { create, update, showSuccess, showError } = vi.hoisted(() => ({
  create: vi.fn(),
  update: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: { announcements: { create, update } },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showSuccess, showError }),
}))

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => params ? `${key}:${JSON.stringify(params)}` : key }),
}))

const BaseDialogStub = {
  props: ['show', 'title'],
  template: '<div v-if="show" data-testid="dialog"><slot /><slot name="footer" /></div>',
}

function mountEditor(announcement: Announcement | null = null) {
  return mount(AnnouncementEditor, {
    props: { show: true, announcement, groups: [] },
    global: {
      stubs: {
        BaseDialog: BaseDialogStub,
        Select: { props: ['modelValue'], template: '<select :value="modelValue"></select>' },
        AnnouncementTargetingEditor: { template: '<div data-testid="targeting"></div>' },
        Icon: true,
      },
    },
  })
}

function existingAnnouncement(): Announcement {
  return {
    id: 9,
    title: 'Old title',
    content: 'Old content',
    category: 'system',
    status: 'active',
    notify_mode: 'silent',
    is_pinned: false,
    is_category_pinned: false,
    targeting: { any_of: [] },
    created_at: '2026-10-01T00:00:00Z',
    updated_at: '2026-10-01T00:00:00Z',
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  create.mockResolvedValue({})
  update.mockResolvedValue({})
})

describe('AnnouncementEditor', () => {
  it('creates an announcement with its category and both pin scopes', async () => {
    const wrapper = mountEditor()
    await wrapper.get('#ann-title').setValue('New notice')
    await wrapper.get('#ann-content').setValue('## Hello\n\nBody')
    await wrapper.get('[data-testid="ann-category-pricing"]').trigger('click')
    await wrapper.get('[data-testid="ann-editor-global-pin"]').trigger('click')
    await wrapper.get('[data-testid="ann-editor-category-pin"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      title: 'New notice',
      content: '## Hello\n\nBody',
      category: 'pricing',
      is_pinned: true,
      is_category_pinned: true,
    }))
    expect(showSuccess).toHaveBeenCalledWith('admin.announcements.created')
    expect(wrapper.emitted('saved')).toHaveLength(1)
    wrapper.unmount()
  })
  it('defaults a new announcement to live and popup notification', async () => {
    const wrapper = mountEditor()
    await wrapper.get('#ann-title').setValue('Publish now')
    await wrapper.get('#ann-content').setValue('Body')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      status: 'active',
      notify_mode: 'popup',
    }))
    wrapper.unmount()
  })

  it('sends only changed fields when editing, including category and board pin', async () => {
    const original = existingAnnouncement()
    const wrapper = mountEditor(original)
    await flushPromises()
    await wrapper.get('#ann-title').setValue('Updated title')
    await wrapper.get('[data-testid="ann-category-model"]').trigger('click')
    await wrapper.get('[data-testid="ann-editor-category-pin"]').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(update).toHaveBeenCalledWith(9, expect.objectContaining({
      title: 'Updated title',
      category: 'model',
      is_category_pinned: true,
    }))
    const payload = update.mock.calls[0][1]
    expect(payload).not.toHaveProperty('content')
    expect(payload).not.toHaveProperty('is_pinned')
    expect(showSuccess).toHaveBeenCalledWith('admin.announcements.updated')
    wrapper.unmount()
  })

  it('renders Markdown in the live preview and inserts syntax from the toolbar', async () => {
    const wrapper = mountEditor()
    const textarea = wrapper.get('#ann-content').element as HTMLTextAreaElement
    await wrapper.get('#ann-content').setValue('hello')
    textarea.setSelectionRange(0, 5)
    textarea.dispatchEvent(new Event('select'))
    await wrapper.get('[data-testid="ann-tool-bold"]').trigger('click')
    expect((wrapper.get('#ann-content').element as HTMLTextAreaElement).value).toBe('**hello**')

    await wrapper.get('#ann-content').setValue('## Preview heading')
    await wrapper.get('[data-testid="ann-editor-preview-tab"]').trigger('click')
    expect(wrapper.get('[data-testid="ann-editor-preview"]').find('h2').text()).toBe('Preview heading')
    wrapper.unmount()
  })

  it('rejects an invalid schedule before calling the API', async () => {
    const wrapper = mountEditor()
    await wrapper.get('#ann-title').setValue('Schedule')
    await wrapper.get('#ann-content').setValue('Body')
    await wrapper.get('input[type="datetime-local"]').setValue('2026-10-02T10:00')
    const inputs = wrapper.findAll('input[type="datetime-local"]')
    await inputs[1].setValue('2026-10-01T10:00')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(create).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.announcements.invalidSchedule')
    wrapper.unmount()
  })

  it('keeps the footer buttons on one line on phones', () => {
    const mobileBlock = componentSource.match(
      /@media \(max-width: 639px\) \{[\s\S]*?\n\}/,
    )?.[0] ?? ''

    expect(mobileBlock).toContain('.ann-editor-footer-actions .btn')
    expect(mobileBlock).toContain('white-space: nowrap')
    expect(mobileBlock).toContain('flex-wrap: nowrap')
  })
})
