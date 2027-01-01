import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import RecycleBinDialog from './RecycleBinDialog.vue'

const api = vi.hoisted(() => vi.fn())
vi.mock('@/services/http', () => ({ apiRequest: api }))

const item = (name: string, folder = 'Trips') => ({
  folder: '/DATA/Media', path: `${folder}/${name}`, name, original: `/DATA/Media/${folder}/${name}`, size: 2048, deleted: '2027-01-01T10:00:00Z',
})
const listing = (patch: Record<string, unknown> = {}) => ({
  retention_days: 30, total: 2, total_size: 4096, available: true, incomplete: false, items: [item('plan.txt'), item('map.png')], ...patch,
})
let data = listing()
let results: Array<Record<string, unknown>> = []

const button = (wrapper: VueWrapper, text: string) => wrapper.findAll('button').find((entry) => entry.text().startsWith(text))!
const posted = (path: string) => api.mock.calls.filter(([url, options]) => url === path && options.body).map(([, options]) => JSON.parse(options.body))

async function render() {
  const wrapper = mount(RecycleBinDialog, { props: { open: true }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('RecycleBinDialog', () => {
  beforeEach(() => {
    data = listing()
    results = []
    api.mockReset()
    api.mockImplementation(async (_path: string, options: { method: string }) => ({ success: 200, data: options.method === 'GET' ? data : results }))
  })

  it('lists deleted files with the folder they were in and restores the selection', async () => {
    const wrapper = await render()
    expect(wrapper.text()).toContain('/DATA/Media/Trips')
    expect(wrapper.text()).toContain('2 files in the bin, using 4 KB')
    expect(button(wrapper, 'Restore').attributes('disabled')).toBeDefined()

    await wrapper.get('input[aria-label="Select plan.txt"]').trigger('change')
    results = [{ path: 'Trips/plan.txt', restored: '/DATA/Media/Trips/plan (2).txt' }]
    data = listing({ total: 1, items: [item('map.png')] })
    await button(wrapper, 'Restore').trigger('click')
    await flushPromises()

    expect(posted('/v1/samba/recycle-bin/restore')).toEqual([{ items: [{ folder: '/DATA/Media', path: 'Trips/plan.txt' }] }])
    expect(wrapper.text()).toContain('1 file restored. 1 file got a new name')
    expect(wrapper.find('input[aria-label="Select plan.txt"]').exists()).toBe(false)
    expect(wrapper.emitted('changed')).toHaveLength(1)
    wrapper.unmount()
  })

  it('says which files could not be restored', async () => {
    const wrapper = await render()
    await wrapper.get('input[aria-label="Select map.png"]').trigger('change')
    results = [{ path: 'Trips/map.png', error: 'the file is no longer in the recycle bin' }]
    await button(wrapper, 'Restore').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('1 file stayed in the bin. the file is no longer in the recycle bin')
    expect(wrapper.emitted('changed')).toBeUndefined()
    wrapper.unmount()
  })

  it('leaves files hidden by the search out of the selection', async () => {
    const wrapper = await render()
    await wrapper.get('input[aria-label="Select all"]').setValue(true)
    await wrapper.get('input[type="search"]').setValue('plan')
    expect(button(wrapper, 'Restore').text()).toBe('Restore 1 file')
    wrapper.unmount()
  })

  it('empties the bin only after the phrase is typed', async () => {
    const wrapper = await render()
    await button(wrapper, 'Empty bin').trigger('click')
    expect(button(wrapper, 'Delete for good').attributes('disabled')).toBeDefined()
    expect(posted('/v1/samba/recycle-bin/delete')).toEqual([])
    await wrapper.get('.fm-delete-phrase input').setValue('DELETE PERMANENTLY')
    data = listing({ total: 0, total_size: 0, items: [] })
    await button(wrapper, 'Delete for good').trigger('click')
    await flushPromises()
    expect(posted('/v1/samba/recycle-bin/delete')).toEqual([{ all: true, confirmation: 'DELETE PERMANENTLY' }])
    expect(wrapper.text()).toContain('The recycle bin is empty')
    wrapper.unmount()
  })

  it('changes how long files are kept, and shows a value set elsewhere', async () => {
    data = listing({ retention_days: 45 })
    const wrapper = await render()
    const select = wrapper.get('select')
    expect((select.element as HTMLSelectElement).value).toBe('45')
    await select.setValue('0')
    await flushPromises()
    expect(posted('/v1/samba/recycle-bin').pop()).toEqual({ retention_days: 0 })
    wrapper.unmount()
  })

  it('says so when Samba cannot keep deleted files', async () => {
    data = listing({ available: false })
    const wrapper = await render()
    expect(wrapper.text()).toContain('samba-vfs-modules')
    wrapper.unmount()
  })
})
