import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import FilesPage from './FilesPage.vue'

const serviceMock = vi.hoisted(() => ({
  createFolder: vi.fn(), rename: vi.fn(), operate: vi.fn(), deletePermanently: vi.fn(), upload: vi.fn(), download: vi.fn(),
}))

vi.mock('@/services/files', () => ({ filesService: serviceMock }))
vi.mock('@/composables/use-files', async () => {
  const { ref } = await import('vue')
  return {
    useFiles: () => ({
      snapshot: ref({
        source: 'live-local-files', currentPath: '/DATA', warnings: [], refreshedAt: new Date().toISOString(),
        storage: { used: 750, total: 1000, available: 250, percent: 75 },
        directoryAvailable: true,
        hardenedOperationsAvailable: true,
        rootFolders: [{ name: 'Documents', path: '/DATA/Documents', isDirectory: true, size: 4096, modifiedAt: '2026-08-12T10:00:00Z', kind: 'folder', shared: false }],
        entries: [
          { name: 'Documents', path: '/DATA/Documents', isDirectory: true, size: 4096, modifiedAt: '2026-08-12T10:00:00Z', kind: 'folder', shared: false },
          { name: 'Report.pdf', path: '/DATA/Report.pdf', isDirectory: false, size: 1024, modifiedAt: '2026-08-12T10:00:00Z', kind: 'document', shared: false },
        ],
      }), loading: ref(false), refreshing: ref(false), error: ref(null), refreshFiles: vi.fn(),
    }),
  }
})

describe('FilesPage', () => {
  beforeEach(() => Object.values(serviceMock).forEach((mock) => mock.mockReset()))

  it('states the server boundary and gates unavailable mockup capabilities', () => {
    const wrapper = mount(FilesPage)

    expect(wrapper.text()).toContain('Every operation is confined to /DATA')
    expect(wrapper.text()).toContain('Version History & Trash')
    expect(wrapper.text()).toContain('Cross-device Sync')
    expect(wrapper.text()).toContain('Storage Free')
    expect(wrapper.findAll('.files-summary-grid article')).toHaveLength(5)
    expect(wrapper.findAll('.files-capability-grid article')).toHaveLength(4)
    expect(wrapper.findAll('.files-capability-grid em').every((item) => item.text() === 'GATED')).toBe(true)
    expect(wrapper.findAll('.files-toolbar button').find((button) => button.text().includes('Share'))?.attributes('disabled')).not.toBeUndefined()
  })

  it('filters directory entries with the shared header query', () => {
    const wrapper = mount(FilesPage, { props: { searchQuery: 'report' } })

    expect(wrapper.text()).toContain('Report.pdf')
    expect(wrapper.find('.files-table-scroll').text()).not.toContain('Documents')
  })

  it('requires the permanent deletion phrase before enabling delete', async () => {
    const wrapper = mount(FilesPage)
    const reportRow = wrapper.findAll('tbody tr').find((row) => row.text().includes('Report.pdf'))
    await reportRow?.trigger('click')
    const deleteButton = wrapper.findAll('.files-toolbar button').find((button) => button.text().includes('Delete'))
    await deleteButton?.trigger('click')

    const confirm = wrapper.find('.files-dialog footer button:last-child')
    expect(confirm.attributes('disabled')).not.toBeUndefined()
    await wrapper.find('.files-dialog input').setValue('DELETE PERMANENTLY')
    expect(wrapper.find('.files-dialog footer button:last-child').attributes('disabled')).toBeUndefined()
  })

  it('keeps an explicit focused-row state after selection changes', async () => {
    const wrapper = mount(FilesPage)
    const reportRow = wrapper.findAll('tbody tr').find((row) => row.text().includes('Report.pdf'))!

    await reportRow.trigger('click')
    expect(reportRow.classes()).toContain('focused')
    expect(reportRow.classes()).toContain('selected')
    await reportRow.get('input[type="checkbox"]').setValue(false)
    expect(reportRow.classes()).toContain('focused')
    expect(reportRow.classes()).not.toContain('selected')
  })

  it('moves, traps, escapes, and restores focus for file operation dialogs', async () => {
    const wrapper = mount(FilesPage, { attachTo: document.body })
    const trigger = wrapper.findAll('.files-toolbar button').find((button) => button.text().includes('New Folder'))!
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('click')
    await flushPromises()

    const input = wrapper.get('.files-dialog input')
    expect(document.activeElement).toBe(input.element)
    const cancel = wrapper.findAll('.files-dialog footer button').find((button) => button.text() === 'Cancel')!
    ;(cancel.element as HTMLElement).focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement).toBe(wrapper.get('.files-dialog .app-modal-close').element)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('.files-dialog').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })
})
