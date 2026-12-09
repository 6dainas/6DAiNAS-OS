import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { ref, type Ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import FilesPage from './FilesPage.vue'
import type { FileEntry, FileSnapshot } from '@/types/files'

const serviceMock = vi.hoisted(() => ({
  createFolder: vi.fn(), createFile: vi.fn(), rename: vi.fn(), operate: vi.fn(), deletePermanently: vi.fn(), upload: vi.fn(), download: vi.fn(),
}))
const state = vi.hoisted(() => ({ snapshot: null as unknown as Ref<FileSnapshot>, refresh: null as unknown as ReturnType<typeof vi.fn> }))

vi.mock('@/services/files', () => ({ filesService: serviceMock }))
vi.mock('@/composables/use-files', async () => {
  const vue = await import('vue')
  return {
    useFiles: () => ({
      snapshot: state.snapshot, loading: vue.ref(false), refreshing: vue.ref(false), error: vue.ref(null), refreshFiles: state.refresh,
    }),
  }
})

const entry = (name: string, isDirectory = false, parent = '/DATA', extra: Partial<FileEntry> = {}): FileEntry => ({
  name, path: `${parent}/${name}`, isDirectory, size: isDirectory ? 4096 : 1024, modifiedAt: '2026-08-12T10:00:00Z',
  kind: isDirectory ? 'folder' : 'document', shared: false, ...extra,
})

function makeSnapshot(patch: Partial<FileSnapshot> = {}): FileSnapshot {
  return {
    source: 'live-local-files', currentPath: '/DATA', warnings: [], refreshedAt: new Date().toISOString(),
    storage: { used: 750, total: 1000, available: 250, percent: 75 },
    directoryAvailable: true, hardenedOperationsAvailable: true,
    rootFolders: [entry('Documents', true)],
    entries: [entry('Documents', true), entry('Report.pdf')],
    ...patch,
  }
}

const setEntries = (entries: FileEntry[]) => { state.snapshot.value = { ...state.snapshot.value, entries } }
const button = (wrapper: VueWrapper, text: string, scope = '.fm-commands') =>
  wrapper.findAll(`${scope} button`).find((item) => item.text().replace(/\s+/g, ' ').trim().startsWith(text))!
const row = (wrapper: VueWrapper, name: string) => wrapper.findAll('tbody tr').find((item) => item.text().includes(name))!

async function render(patch: Partial<FileSnapshot> = {}, props: Record<string, unknown> = {}) {
  state.snapshot = ref(makeSnapshot(patch)) as Ref<FileSnapshot>
  const wrapper = mount(FilesPage, { props, attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('FilesPage', () => {
  beforeEach(() => {
    Object.values(serviceMock).forEach((mock) => mock.mockReset())
    state.refresh = vi.fn(async (path?: string) => {
      if (path) state.snapshot.value = { ...state.snapshot.value, currentPath: path }
    })
    serviceMock.createFolder.mockImplementation(async (parent: string, name: string) => setEntries([...state.snapshot.value.entries, entry(name, true, parent)]))
    serviceMock.createFile.mockImplementation(async (parent: string, name: string) => setEntries([...state.snapshot.value.entries, entry(name, false, parent)]))
    serviceMock.rename.mockImplementation(async (target: FileEntry, name: string) => setEntries(state.snapshot.value.entries.map((item) => (item.path === target.path ? { ...item, name, path: `/DATA/${name}` } : item))))
  })

  it('shows the command bar and drops the tiles, the gated cards and the disabled Share', async () => {
    const wrapper = await render()
    for (const label of ['New', 'Cut', 'Copy', 'Paste', 'Rename', 'Download', 'Delete']) expect(button(wrapper, label)).toBeTruthy()
    expect(wrapper.findAll('.fm-commands button').some((item) => item.text().includes('Share'))).toBe(false)
    expect(wrapper.text()).not.toContain('GATED')
    expect(wrapper.text()).not.toContain('Storage Free')
    expect(wrapper.text()).not.toContain('Not reported')
    expect(wrapper.get('.fm-status').text()).toContain('2 items')
    expect(wrapper.get('.fm-status').text()).toContain('250 B free of 1000 B')
    wrapper.unmount()
  })

  it('lists the places of the design beside the folders, and marks the ones not built yet', async () => {
    const wrapper = await render()
    const tree = wrapper.get('.fm-tree')
    expect(tree.findAll('h2').map((title) => title.text())).toEqual(['This NAS', 'Locations', 'Shared', 'Deleted'])
    expect(tree.findAll('a').map((link) => [link.text(), link.attributes('href')])).toEqual([
      ['Drives and pools', '/ui-v2/#/storage'], ['Network shares', '/ui-v2/#/connect'],
    ])
    // Not built: plain rows with a Planned mark, nothing to press.
    expect(tree.findAll('.fm-tree-planned').map((row) => row.text())).toEqual(['Shared with me Planned', 'Recycle bin Planned'])
    expect(tree.findAll('.fm-tree-planned button')).toHaveLength(0)
    wrapper.unmount()
  })

  it('filters the folder with the header search', async () => {
    const wrapper = await render({}, { searchQuery: 'report' })
    expect(wrapper.get('.fm-list').text()).toContain('Report.pdf')
    expect(wrapper.get('.fm-list').text()).not.toContain('Documents')
    wrapper.unmount()
  })

  it('creates a folder under a free name and goes straight to renaming it', async () => {
    const wrapper = await render({ entries: [entry('New folder', true), entry('Report.pdf')] })
    await button(wrapper, 'New').trigger('click')
    await wrapper.findAll('.ui-menu button').find((item) => item.text().startsWith('Folder'))!.trigger('click')
    await flushPromises()

    expect(serviceMock.createFolder).toHaveBeenCalledWith('/DATA', 'New folder (2)')
    const input = wrapper.get('input.fm-rename')
    expect((input.element as HTMLInputElement).value).toBe('New folder (2)')
    expect(document.activeElement).toBe(input.element)

    await input.setValue('Invoices')
    await input.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(serviceMock.rename).toHaveBeenCalledWith(expect.objectContaining({ name: 'New folder (2)' }), 'Invoices')
    expect(wrapper.find('input.fm-rename').exists()).toBe(false)
    expect(row(wrapper, 'Invoices').classes()).toContain('selected')
    wrapper.unmount()
  })

  it('creates an empty text file from the New menu', async () => {
    const wrapper = await render()
    await button(wrapper, 'New').trigger('click')
    await wrapper.findAll('.ui-menu button').find((item) => item.text().startsWith('Text file'))!.trigger('click')
    await flushPromises()
    expect(serviceMock.createFile).toHaveBeenCalledWith('/DATA', 'New text file.txt')
    expect((wrapper.get('input.fm-rename').element as HTMLInputElement).value).toBe('New text file.txt')
    wrapper.unmount()
  })

  it('refuses a name that is already in the folder, and keeps the editor open', async () => {
    const wrapper = await render()
    await row(wrapper, 'Report.pdf').trigger('click')
    await button(wrapper, 'Rename').trigger('click')
    await flushPromises()
    const input = wrapper.get('input.fm-rename')
    await input.setValue('documents')
    await input.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(serviceMock.rename).not.toHaveBeenCalled()
    expect(wrapper.get('.fm-rename-box small').text()).toContain('already in this folder')
    expect(wrapper.find('input.fm-rename').exists()).toBe(true)

    await input.trigger('keydown', { key: 'Escape' })
    expect(wrapper.find('input.fm-rename').exists()).toBe(false)
    wrapper.unmount()
  })

  it('cuts a file, opens a folder and pastes it there', async () => {
    const wrapper = await render()
    await row(wrapper, 'Report.pdf').trigger('click')
    await button(wrapper, 'Cut').trigger('click')
    expect(row(wrapper, 'Report.pdf').classes()).toContain('cut')
    expect(wrapper.get('.fm-clipboard').text()).toContain('1 item cut')

    await row(wrapper, 'Documents').trigger('dblclick')
    await flushPromises()
    expect(state.refresh).toHaveBeenCalledWith('/DATA/Documents')

    await button(wrapper, 'Paste here', '.fm-clipboard').trigger('click')
    await flushPromises()
    expect(serviceMock.operate).toHaveBeenCalledWith('move', [expect.objectContaining({ path: '/DATA/Report.pdf' })], '/DATA/Documents')
    expect(wrapper.find('.fm-clipboard').exists()).toBe(false)
    expect(wrapper.get('.ui-banner.ok').text()).toContain('1 item moved to Documents')
    wrapper.unmount()
  })

  it('keeps a copied item on the clipboard after pasting', async () => {
    const wrapper = await render()
    await row(wrapper, 'Report.pdf').trigger('click')
    await button(wrapper, 'Copy').trigger('click')
    await button(wrapper, 'Paste').trigger('click')
    await flushPromises()
    expect(serviceMock.operate).toHaveBeenCalledWith('copy', [expect.objectContaining({ name: 'Report.pdf' })], '/DATA')
    expect(wrapper.get('.fm-clipboard').text()).toContain('1 item copied')
    wrapper.unmount()
  })

  it('deletes one file after a single confirmation', async () => {
    const wrapper = await render()
    await row(wrapper, 'Report.pdf').trigger('click')
    await button(wrapper, 'Delete').trigger('click')
    await flushPromises()
    const dialog = wrapper.get('.ui-dialog')
    expect(dialog.text()).toContain('Delete “Report.pdf” for good?')
    expect(dialog.find('input').exists()).toBe(false)
    const confirm = dialog.findAll('button').find((item) => item.text() === 'Delete for good')!
    expect(confirm.attributes('disabled')).toBeUndefined()
    await confirm.trigger('click')
    await flushPromises()
    expect(serviceMock.deletePermanently).toHaveBeenCalledWith([expect.objectContaining({ name: 'Report.pdf' })])
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    wrapper.unmount()
  })

  it('needs the phrase typed before a folder can be deleted', async () => {
    const wrapper = await render()
    await row(wrapper, 'Documents').trigger('click')
    await button(wrapper, 'Delete').trigger('click')
    await flushPromises()
    const confirm = () => wrapper.findAll('.ui-dialog button').find((item) => item.text() === 'Delete for good')!
    expect(wrapper.get('.ui-dialog').text()).toContain('Everything inside the folder goes with it')
    expect(confirm().attributes('disabled')).toBeDefined()
    await wrapper.get('.ui-dialog input').setValue('DELETE PERMANENTLY')
    expect(confirm().attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('moves focus into the delete dialog, closes on Escape and returns focus', async () => {
    const wrapper = await render()
    await row(wrapper, 'Report.pdf').trigger('click')
    const trigger = button(wrapper, 'Delete')
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('click')
    await flushPromises()
    const cancel = wrapper.findAll('.ui-dialog button').find((item) => item.text() === 'Cancel')!
    expect(document.activeElement).toBe(cancel.element)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })

  it('keeps a row focused when its checkbox is cleared', async () => {
    const wrapper = await render()
    const report = row(wrapper, 'Report.pdf')
    await report.trigger('click')
    expect(report.classes()).toEqual(expect.arrayContaining(['focused', 'selected']))
    await report.get('input[type="checkbox"]').setValue(false)
    expect(report.classes()).toContain('focused')
    expect(report.classes()).not.toContain('selected')
    wrapper.unmount()
  })

  it('selects with Ctrl and Shift like a desktop', async () => {
    const wrapper = await render({ entries: [entry('a.txt'), entry('b.txt'), entry('c.txt')] })
    await row(wrapper, 'a.txt').trigger('click')
    await row(wrapper, 'c.txt').trigger('click', { shiftKey: true })
    expect(wrapper.findAll('tbody tr.selected')).toHaveLength(3)
    await row(wrapper, 'b.txt').trigger('click', { ctrlKey: true })
    expect(wrapper.findAll('tbody tr.selected').map((item) => item.text().includes('b.txt'))).toEqual([false, false])
    expect(wrapper.get('.fm-status').text()).toContain('2 selected')
    wrapper.unmount()
  })

  it('answers the keyboard: F2, Ctrl+C, Delete, arrows', async () => {
    const wrapper = await render()
    const list = wrapper.get('.fm-list')
    await row(wrapper, 'Documents').trigger('click')
    await list.trigger('keydown', { key: 'ArrowDown' })
    expect(row(wrapper, 'Report.pdf').classes()).toContain('selected')

    await list.trigger('keydown', { key: 'c', ctrlKey: true })
    expect(wrapper.get('.fm-clipboard').text()).toContain('1 item copied')

    await list.trigger('keydown', { key: 'F2' })
    await flushPromises()
    expect((wrapper.get('input.fm-rename').element as HTMLInputElement).value).toBe('Report.pdf')
    await wrapper.get('input.fm-rename').trigger('keydown', { key: 'Escape' })

    await list.trigger('keydown', { key: 'Delete' })
    await flushPromises()
    expect(wrapper.find('.ui-dialog').exists()).toBe(true)
    wrapper.unmount()
  })

  it('opens the commands on right-click and selects the row under the pointer', async () => {
    const wrapper = await render()
    await row(wrapper, 'Report.pdf').trigger('contextmenu', { clientX: 200, clientY: 200 })
    expect(row(wrapper, 'Report.pdf').classes()).toContain('selected')
    const menu = wrapper.get('.fm-context')
    expect(menu.findAll('button').map((item) => item.text().split(' ')[0])).toEqual(['Cut', 'Copy', 'Paste', 'Rename', 'Download', 'Copy', 'New', 'Delete'])

    await menu.findAll('button').find((item) => item.text().startsWith('Cut'))!.trigger('click')
    expect(wrapper.find('.fm-context').exists()).toBe(false)
    expect(wrapper.get('.fm-clipboard').text()).toContain('1 item cut')
    wrapper.unmount()
  })

  it('goes read-only when the server has no protected file API', async () => {
    const wrapper = await render({ hardenedOperationsAvailable: false })
    expect(wrapper.text()).toContain('files can be browsed but not changed here')
    expect(button(wrapper, 'New').attributes('disabled')).toBeDefined()
    await row(wrapper, 'Report.pdf').trigger('click')
    for (const label of ['Cut', 'Copy', 'Rename', 'Download', 'Delete']) expect(button(wrapper, label).attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('shows a server error and leaves the files alone', async () => {
    serviceMock.operate.mockRejectedValue(new Error('A folder cannot be copied or moved inside itself.'))
    const wrapper = await render()
    await row(wrapper, 'Documents').trigger('click')
    await button(wrapper, 'Copy').trigger('click')
    await button(wrapper, 'Paste').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-banner.bad').text()).toContain('cannot be copied or moved inside itself')
    expect(wrapper.get('.fm-clipboard').text()).toContain('1 item copied')
    wrapper.unmount()
  })
})
