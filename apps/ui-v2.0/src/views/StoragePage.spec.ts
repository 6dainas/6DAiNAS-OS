import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import StoragePage from './StoragePage.vue'
import type { StorageSnapshot } from '@/types/storage'

const serviceMock = vi.hoisted(() => ({
  getSnapshot: vi.fn(), createStorage: vi.fn(), formatStorage: vi.fn(), removeStorage: vi.fn(), ejectDrive: vi.fn(), mergeStorages: vi.fn(),
}))
const appsMock = vi.hoisted(() => ({ getSnapshot: vi.fn(), setLifecycle: vi.fn() }))
const state = vi.hoisted(() => ({ snapshot: null as unknown, error: null as string | null, refresh: vi.fn() }))

vi.mock('@/services/storage', () => ({ storageService: serviceMock, STORAGE_NAME_PATTERN: /^[A-Za-z0-9_]{1,32}$/ }))
vi.mock('@/services/apps', () => ({ appsService: appsMock }))
vi.mock('@/composables/use-storage', async () => {
  const { ref } = await import('vue')
  return {
    useStorage: () => ({
      snapshot: ref(state.snapshot), loading: ref(false), refreshing: ref(false), error: ref(state.error), refreshStorage: state.refresh,
    }),
  }
})

function snapshot(overrides: Partial<StorageSnapshot> = {}): StorageSnapshot {
  return {
    source: 'live-local-storage',
    volumes: [
      {
        id: 'sys', uuid: 'sys', name: 'System', fsType: 'ext4', path: '/dev/nvme0n1p2', mountPoint: '/', diskPath: '/dev/nvme0n1',
        diskModel: 'System', deviceName: 'nvme0n1p2', isSystem: true, persistedIn: 'none', merged: false,
        size: 500e9, used: 100e9, available: 400e9, percent: 20,
      },
      {
        id: 'media', uuid: 'media', name: 'Storage1', fsType: 'ext4', path: '/dev/sdb1', mountPoint: '/media/Storage1', diskPath: '/dev/sdb',
        diskModel: 'WDC WD40EFRX', deviceName: 'sdb1', isSystem: false, persistedIn: 'casaos', merged: false,
        size: 4e12, used: 3.6e12, available: 0.4e12, percent: 90,
      },
    ],
    drives: [
      { id: '/dev/nvme0n1', name: 'nvme0n1', path: '/dev/nvme0n1', model: 'System', serial: '', size: 512e9, diskType: 'SSD', interface: 'NVME', healthy: true, temperatureC: 40, partitions: 2, isSystem: true, unused: false, needsFormat: false, supported: true },
      { id: '/dev/sdb', name: 'sdb', path: '/dev/sdb', model: 'WDC WD40EFRX', serial: '', size: 4e12, diskType: 'HDD', interface: 'SATA', healthy: false, temperatureC: undefined, partitions: 1, isSystem: false, unused: false, needsFormat: false, supported: true },
      { id: '/dev/sdc', name: 'sdc', path: '/dev/sdc', model: 'Samsung T7', serial: '', size: 1e12, diskType: 'USB', interface: 'USB', healthy: true, healthProblem: { severity: 'warning', message: 'Sectors waiting to be replaced: 8.' }, healthCheckedAt: '2027-01-01T04:00:00Z', temperatureC: 35, partitions: 0, isSystem: false, unused: true, needsFormat: false, supported: true },
    ],
    unusedDrives: [],
    raidPools: [],
    merge: { enabled: false, unavailableReason: 'MergerFS is not enabled on this system, so storages cannot be merged.', mountPoint: '/DATA', sourceUuids: [], missingUuids: [] },
    storageAvailable: true,
    drivesAvailable: true,
    totals: { size: 4.5e12, used: 3.7e12, available: 0.8e12, percent: 82 },
    warnings: [],
    refreshedAt: '2026-12-07T10:00:00Z',
    ...overrides,
  }
}

function mountPage() {
  return mount(StoragePage, { attachTo: document.body })
}

function button(wrapper: ReturnType<typeof mount>, label: string) {
  return wrapper.findAll('button').find((item) => item.text().includes(label) || item.attributes('aria-label') === label)
}

describe('StoragePage', () => {
  beforeEach(() => {
    Object.values(serviceMock).forEach((mock) => mock.mockReset())
    state.refresh.mockReset()
    const base = snapshot()
    state.snapshot = { ...base, unusedDrives: [base.drives[2]] }
    state.error = null
  })

  it('shows RAID arrays only when there are some', () => {
    expect(mountPage().find('[data-raid]').exists()).toBe(false)

    state.snapshot = snapshot({ raidPools: [{ id: 'pool-health:mdadm:md0', name: 'md0', kind: 'mdadm · raid5', state: 'rebuilding', progress: 25, disksTotal: 3, disksWorking: 2, message: 'Keep the NAS on.' }] })
    const wrapper = mountPage()
    expect(wrapper.get('[data-raid="md0"]').text()).toMatch(/2 of 3.*Rebuilding.*Rebuild: 25\.0% done.*Keep the NAS on\./)
    expect(wrapper.get('.ui-title p').text()).toContain('1 RAID pool needs attention')
  })

  it('renders storages with usage, the OS tag and protected system actions', () => {
    const wrapper = mountPage()

    expect(wrapper.find('h1').text()).toBe('Storage')
    const cards = wrapper.findAll('.storage-volume')
    expect(cards).toHaveLength(2)
    expect(cards[0].text()).toContain('System')
    expect(cards[0].find('.storage-tag').text()).toBe('OS')
    expect(cards[1].text()).toContain('WDC WD40EFRX (sdb1)')
    expect(cards[1].text()).toContain('3.3 TB')
    expect(cards[1].find('[role="progressbar"]').attributes('aria-valuenow')).toBe('90')
    expect(cards[1].find('.storage-usage-bar').classes()).toContain('critical')
    expect(button(wrapper, 'Format System')?.attributes('disabled')).toBeDefined()
    expect(button(wrapper, 'Format Storage1')?.attributes('disabled')).toBeUndefined()
    const osFormat = button(wrapper, 'Format System')
    expect(osFormat?.element.parentElement?.getAttribute('title')).toBe('The OS storage cannot be formatted or removed.')
    const hintId = osFormat?.attributes('aria-describedby')
    expect(hintId).toBeTruthy()
    expect(wrapper.get(`#${hintId}`).text()).toBe('The OS storage cannot be formatted or removed.')
    expect(button(wrapper, 'Remove System')?.attributes('aria-describedby')).toBe(hintId)
    expect(button(wrapper, 'Format Storage1')?.attributes('aria-describedby')).toBeUndefined()
    expect(wrapper.get('.ui-title p').text()).toBe('3.4 TB used of 4.1 TB · 3 drives · 1 unused · 1 damaged · 1 needs attention')
    expect(wrapper.find('.app-summary-grid').exists()).toBe(false)
    const merge = wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Merge'))
    expect(merge?.attributes('disabled')).toBeDefined()
    expect(merge?.attributes('title')).toContain('MergerFS is not enabled')
    wrapper.unmount()
  })

  it('says in the merge dialog that a pool is not a backup', async () => {
    const base = snapshot()
    state.snapshot = { ...base, merge: { ...base.merge, enabled: true, unavailableReason: undefined } }
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Merge'))?.trigger('click')
    await flushPromises()

    expect(wrapper.get('[role="dialog"]').text()).toContain('A pool is not a backup')
    wrapper.unmount()
  })

  it('renders drives with interface, health and temperature in both units', async () => {
    const wrapper = mountPage()
    await wrapper.find('#storage-tab-drives').trigger('click')

    expect(wrapper.find('#storage-tab-drives').attributes('aria-selected')).toBe('true')
    const rows = wrapper.findAll('tbody tr')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('40°C / 104°F')
    expect(rows[0].text()).toContain('System')
    expect(rows[1].text()).toContain('SATA · HDD')
    expect(rows[1].text()).toContain('Damaged')
    expect(rows[2].text()).toContain('Needs attention')
    expect(rows[2].text()).toContain('Sectors waiting to be replaced: 8.')
    expect(rows[2].text()).toContain('Checked ')
    expect(rows[1].text()).toContain('N/A')
    expect(rows[2].text()).toContain('Unused')
    expect(wrapper.find('.storage-unused').text()).toContain('1 unused drive')
    wrapper.unmount()
  })

  it('opens the tab the address names, and keeps the address in step with the tab', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/storage', component: StoragePage }] })
    await router.push('/storage?tab=drives')
    const wrapper = mount(StoragePage, { global: { plugins: [router] }, attachTo: document.body })
    await flushPromises()
    expect(wrapper.get('#storage-tab-drives').attributes('aria-selected')).toBe('true')

    await wrapper.get('#storage-tab-storage').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('pools')

    // The sidebar's "Drives and health" changes the address while the page is open.
    await router.push('/storage?tab=drives')
    await flushPromises()
    expect(wrapper.get('#storage-tab-drives').attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

  it('opens and cancels the destructive confirmation with focus handling', async () => {
    const wrapper = mountPage()
    const trigger = button(wrapper, 'Remove Storage1')
    ;(trigger?.element as HTMLElement).focus()
    await trigger?.trigger('click')
    await flushPromises()

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.exists()).toBe(true)
    expect(dialog.attributes('aria-modal')).toBe('true')
    expect(dialog.text()).toContain('Remove Storage1?')
    expect(document.activeElement).toBe(dialog.find('.storage-confirm-field input').element)

    await dialog.findAll('.ui-dialog-actions button')[0].trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(serviceMock.removeStorage).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(trigger?.element)
    wrapper.unmount()
  })

  it('keeps format disabled until the storage name is typed exactly', async () => {
    serviceMock.formatStorage.mockResolvedValue(undefined)
    const wrapper = mountPage()
    await button(wrapper, 'Format Storage1')?.trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect(dialog.text()).toContain('All data on this storage will be erased')
    const confirm = dialog.find('.storage-confirm')
    const input = dialog.find('.storage-confirm-field input')
    expect(confirm.attributes('disabled')).toBeDefined()

    await input.setValue('storage1')
    expect(confirm.attributes('disabled')).toBeDefined()
    await input.setValue('Storage1')
    expect(confirm.attributes('disabled')).toBeUndefined()

    await confirm.trigger('click')
    await flushPromises()
    expect(serviceMock.formatStorage).toHaveBeenCalledWith(expect.objectContaining({ path: '/dev/sdb1', mountPoint: '/media/Storage1' }))
    expect(state.refresh).toHaveBeenCalledWith(true)
    wrapper.unmount()
  })

  it('creates storage on an unused drive only after typed confirmation when formatting', async () => {
    serviceMock.createStorage.mockResolvedValue(undefined)
    const wrapper = mountPage()
    await wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Create Storage'))?.trigger('click')

    const dialog = wrapper.find('[role="dialog"]')
    expect((dialog.find('select').element as HTMLSelectElement).value).toBe('/dev/sdc')
    expect((dialog.find('input[type="text"]').element as HTMLInputElement).value).toBe('Storage2')
    expect(dialog.text()).toContain('All data on sdc will be erased')
    const confirm = dialog.find('.storage-confirm')
    expect(confirm.attributes('disabled')).toBeDefined()

    await dialog.find('.storage-confirm-field input').setValue('Storage2')
    await confirm.trigger('click')
    await flushPromises()
    expect(serviceMock.createStorage).toHaveBeenCalledWith({ drivePath: '/dev/sdc', name: 'Storage2', format: true })
    wrapper.unmount()
  })

  it('shows partial, empty and error states without fabricated figures', () => {
    state.snapshot = snapshot({ volumes: [], drivesAvailable: false, drives: [], warnings: ['Drive inventory is temporarily unavailable.'] })
    let wrapper = mountPage()
    expect(wrapper.text()).toContain('No storage is mounted yet')
    expect(wrapper.text()).toContain('Drive inventory is temporarily unavailable.')
    // the drive inventory did not load, so the title line makes no claim about drives
    expect(wrapper.get('.ui-title p').text()).not.toContain('drive')
    expect(wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Create Storage'))?.attributes('disabled')).toBeDefined()
    wrapper.unmount()

    state.snapshot = null
    state.error = 'Gateway timeout'
    wrapper = mountPage()
    expect(wrapper.find('[role="alert"]').text()).toContain('Storage information is unavailable')
    expect(wrapper.text()).toContain('Gateway timeout')
    wrapper.unmount()

    state.error = null
    wrapper = mountPage()
    expect(wrapper.find('.ui-state').text()).toContain('Loading storage')
    wrapper.unmount()
  })

  it('ejects a USB drive, and says why when it is busy', async () => {
    const wrapper = mountPage()
    expect(wrapper.findAll('[data-drive] button').map((item) => item.attributes('aria-label'))).toEqual(['Eject Samsung T7'])
    await wrapper.get('[aria-label="Eject Samsung T7"]').trigger('click')
    serviceMock.ejectDrive.mockRejectedValueOnce(new Error('the drive is in use'))
    await wrapper.get('.storage-confirm').trigger('click')
    await flushPromises()
    expect(wrapper.get('.storage-dialog [role="alert"]').text()).toContain('the drive is in use')
    expect(wrapper.text()).not.toContain('You can unplug it now')

    serviceMock.ejectDrive.mockResolvedValueOnce(undefined)
    await wrapper.get('.storage-confirm').trigger('click')
    await flushPromises()
    expect(serviceMock.ejectDrive).toHaveBeenCalledWith(expect.objectContaining({ path: '/dev/sdc' }))
    expect(wrapper.text()).toContain('Samsung T7 was ejected. You can unplug it now.')
    wrapper.unmount()
  })
})
