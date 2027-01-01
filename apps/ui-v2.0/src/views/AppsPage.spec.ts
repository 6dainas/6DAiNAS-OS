import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useApps } from '@/composables/use-apps'
import AppsPage from './AppsPage.vue'

const service = vi.hoisted(() => ({
  setLifecycle: vi.fn(), updateApp: vi.fn(), uninstall: vi.fn(), getLogs: vi.fn(), checkHealth: vi.fn(),
  getComposeFile: vi.fn(), getTips: vi.fn(), convertContainer: vi.fn(), removeContainer: vi.fn(), validateSettings: vi.fn(), applySettings: vi.fn(),
}))
const links = vi.hoisted(() => ({ list: vi.fn(), save: vi.fn(), remove: vi.fn() }))
const downloadMock = vi.hoisted(() => vi.fn())

vi.mock('@/utils/download', () => ({ downloadText: downloadMock }))

vi.mock('@/services/links', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/links')>(),
  linksService: links,
}))

vi.mock('@/services/apps', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/apps')>(),
  appsService: service,
}))

vi.mock('@/composables/use-apps', async () => {
  const { ref } = await import('vue')
  const snapshot = ref({
    source: 'live', refreshedAt: new Date().toISOString(), warnings: [],
    installedCount: 3, runningCount: 1, updateCount: 1, attentionCount: 0, resourceWatchCount: 0,
    apps: [
      { id: 'media', kind: 'compose', name: 'Media Vault', category: 'Official compose app', status: 'running', launchUrl: 'http://nas:8097/', cpuPercent: 3, memoryBytes: 512 * 1024 * 1024, memoryPercent: 25, updateAvailable: false, canManage: true },
      { id: 'photos', kind: 'compose', name: 'Photo Box', category: 'Compose app', status: 'exited', cpuPercent: 0, memoryBytes: 0, memoryPercent: 0, updateAvailable: true, updateVersion: '2.1.0', canManage: true },
      { id: 'legacy', kind: 'container', name: 'Legacy Worker', category: 'Legacy container', status: 'exited', cpuPercent: 0, memoryBytes: 0, memoryPercent: 0, updateAvailable: false, canManage: false },
    ],
  })
  return {
    useApps: () => ({
      snapshot, loading: ref(false), refreshing: ref(false), error: ref(null),
      refreshApps: vi.fn(), startAppsPolling: vi.fn(), stopAppsPolling: vi.fn(),
    }),
  }
})

const card = (wrapper: VueWrapper, name: string) => wrapper.findAll('.app-card').find((item) => item.get('h2').text() === name)!
const action = (wrapper: VueWrapper, name: string, label: string) => card(wrapper, name).findAll('.app-card-actions button, .app-card-actions a').find((item) => item.text().trim() === label)!
const menuItem = async (wrapper: VueWrapper, name: string, label: string) => (await openMenu(wrapper, name)).findAll('button').find((item) => item.text().includes(label))!
const dialogButton = (wrapper: VueWrapper, label: string) => wrapper.findAll('.ui-dialog button').find((item) => item.text().trim() === label)!
async function openMenu(wrapper: VueWrapper, name: string) {
  await card(wrapper, name).get(`button[aria-label="More for ${name}"]`).trigger('click')
  return card(wrapper, name).get('.ui-menu')
}

describe('AppsPage', () => {
  beforeEach(() => {
    Object.values(service).forEach((mock) => mock.mockReset())
    Object.values(links).forEach((mock) => mock.mockReset())
    links.list.mockResolvedValue([])
    service.getLogs.mockResolvedValue('service ready')
    service.checkHealth.mockResolvedValue(true)
    service.getComposeFile.mockResolvedValue('name: photos\nservices:\n  web:\n    image: photo-box:2\n')
    service.getTips.mockResolvedValue('Sign in as admin / changeme.')
    service.validateSettings.mockResolvedValue('')
    service.applySettings.mockResolvedValue('')
    downloadMock.mockReset()
  })

  it('lists every app with its state as a shape and a word, and no stat tiles', () => {
    const wrapper = mount(AppsPage)
    expect(wrapper.get('.ui-title p').text()).toBe('3 installed · 1 running · 1 update')
    expect(card(wrapper, 'Media Vault').text()).toContain('✓ Running')
    expect(card(wrapper, 'Media Vault').text()).toContain('CPU 3.0% · RAM 512.0 MB')
    expect(card(wrapper, 'Photo Box').text()).toContain('■ Stopped')
    expect(wrapper.find('.app-summary-grid').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Resource Watch')
    wrapper.unmount()
  })

  it('filters with the header search and with the chips', async () => {
    const wrapper = mount(AppsPage, { props: { searchQuery: 'vault' } })
    expect(wrapper.findAll('.app-card').map((item) => item.get('h2').text())).toEqual(['Media Vault'])
    await wrapper.setProps({ searchQuery: '' })

    const chips = wrapper.findAll('.ui-chips button')
    expect(chips.map((chip) => chip.text())).toEqual(['All 3', 'Running 1', 'Stopped 2', 'Needs attention 0', 'Updates 1'])
    await chips[2].trigger('click')
    expect(wrapper.findAll('.app-card').map((item) => item.get('h2').text())).toEqual(['Legacy Worker', 'Photo Box'])
    await chips[3].trigger('click')
    expect(wrapper.find('.app-card').exists()).toBe(false)
    expect(wrapper.text()).toContain('No app matches')
    wrapper.unmount()
  })

  it('asks before stopping an app, then stops it', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await action(wrapper, 'Media Vault', 'Stop').trigger('click')
    await flushPromises()
    expect(service.setLifecycle).not.toHaveBeenCalled()
    expect(wrapper.get('.ui-dialog').text()).toContain('Stop Media Vault?')

    await dialogButton(wrapper, 'Stop').trigger('click')
    await flushPromises()
    expect(service.setLifecycle).toHaveBeenCalledWith('media', 'stop')
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    expect(wrapper.get('.ui-banner.ok').text()).toContain('Media Vault is stopping.')
    wrapper.unmount()
  })

  it('asks before restarting, and cancels without doing anything', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await action(wrapper, 'Media Vault', 'Restart').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog').text()).toContain('Restart Media Vault?')
    await dialogButton(wrapper, 'Cancel').trigger('click')
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    expect(service.setLifecycle).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('starts a stopped app at once: starting interrupts nobody', async () => {
    const wrapper = mount(AppsPage)
    await action(wrapper, 'Photo Box', 'Start').trigger('click')
    await flushPromises()
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    expect(service.setLifecycle).toHaveBeenCalledWith('photos', 'start')
    wrapper.unmount()
  })

  it('shows a waiting update as a mark on the card and keeps the update in the menu', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    expect(card(wrapper, 'Photo Box').get('.ui-pill.info').text()).toBe('↑ Update')
    expect(card(wrapper, 'Photo Box').findAll('.app-card-actions button').some((item) => item.text().includes('Update'))).toBe(false)
    expect(card(wrapper, 'Media Vault').find('.ui-pill.info').exists()).toBe(false)

    const menu = await openMenu(wrapper, 'Photo Box')
    await menu.findAll('button').find((item) => item.text().includes('Update to 2.1.0'))!.trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog').text()).toContain('Update Photo Box to 2.1.0?')
    await dialogButton(wrapper, 'Update').trigger('click')
    await flushPromises()
    expect(service.updateApp).toHaveBeenCalledWith('photos')
    wrapper.unmount()
  })

  it('uninstalls and keeps the data folders unless told otherwise', async () => {
    let wrapper = mount(AppsPage, { attachTo: document.body })
    let menu = await openMenu(wrapper, 'Photo Box')
    await menu.findAll('button').find((item) => item.text().includes('Uninstall'))!.trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog').text()).toContain('its images and its Docker volumes are removed')
    expect(wrapper.get('.ui-dialog').text()).toContain('Its data folders are kept')
    await dialogButton(wrapper, 'Uninstall').trigger('click')
    await flushPromises()
    expect(service.uninstall).toHaveBeenLastCalledWith('photos', false)
    wrapper.unmount()

    wrapper = mount(AppsPage, { attachTo: document.body })
    menu = await openMenu(wrapper, 'Photo Box')
    await menu.findAll('button').find((item) => item.text().includes('Uninstall'))!.trigger('click')
    await flushPromises()
    await wrapper.get('.ui-dialog input[type="checkbox"]').setValue(true)
    await dialogButton(wrapper, 'Uninstall').trigger('click')
    await flushPromises()
    expect(service.uninstall).toHaveBeenLastCalledWith('photos', true)
    wrapper.unmount()
  })

  it('locks an app while its uninstall runs, so it cannot be uninstalled twice', async () => {
    service.uninstall.mockResolvedValue(undefined)
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await (await menuItem(wrapper, 'Photo Box', 'Uninstall')).trigger('click')
    await flushPromises()
    await dialogButton(wrapper, 'Uninstall').trigger('click')
    await flushPromises()
    expect(service.uninstall).toHaveBeenCalledTimes(1)
    expect(card(wrapper, 'Photo Box').text()).toContain('Uninstalling')
    expect(action(wrapper, 'Photo Box', 'Start').attributes('disabled')).toBeDefined()
    expect((await menuItem(wrapper, 'Photo Box', 'Uninstall')).attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('keeps the dialog open and says why when the server refuses', async () => {
    service.setLifecycle.mockRejectedValue(new Error('The app is busy.'))
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await action(wrapper, 'Media Vault', 'Stop').trigger('click')
    await flushPromises()
    await dialogButton(wrapper, 'Stop').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog .ui-banner.bad').text()).toContain('The app is busy.')
    wrapper.unmount()
  })

  it('checks health from the menu and shows the answer on the card', async () => {
    service.checkHealth.mockResolvedValue(false)
    const wrapper = mount(AppsPage)
    const menu = await openMenu(wrapper, 'Media Vault')
    await menu.findAll('button').find((item) => item.text().includes('Check health'))!.trigger('click')
    await flushPromises()
    expect(service.checkHealth).toHaveBeenCalledWith('media')
    expect(card(wrapper, 'Media Vault').get('.app-card-health').text()).toBe('! Health check failed')
    wrapper.unmount()
  })

  it('offers to convert a single container, and says the old one is kept', async () => {
    service.convertContainer.mockResolvedValue('legacy-worker')
    const wrapper = mount(AppsPage)
    const legacy = card(wrapper, 'Legacy Worker')
    expect(legacy.findAll('button').map((item) => item.text())).toEqual(['Convert to an app…'])
    await legacy.get('button').trigger('click')
    expect(service.convertContainer).not.toHaveBeenCalled()
    expect(wrapper.get('.ui-dialog').text()).toContain('stopped, as Legacy Worker_old')
    await dialogButton(wrapper, 'Convert').trigger('click')
    await flushPromises()
    expect(service.convertContainer).toHaveBeenCalledWith('legacy')
    expect(wrapper.text()).toContain('Legacy Worker is now an app.')
    wrapper.unmount()
  })

  it('offers to delete what a conversion left behind, not to convert it again', async () => {
    const { snapshot } = useApps()
    const before = snapshot.value!.apps
    const old = { ...before.find((app) => app.id === 'legacy')!, id: 'oldid', name: 'Photos_old' }
    ;(snapshot as unknown as { value: object }).value = { ...snapshot.value, apps: [...before, old] }
    const wrapper = mount(AppsPage)
    expect(card(wrapper, 'Photos_old').text()).toContain('Kept from before Photo Box became an app')
    await card(wrapper, 'Photos_old').get('button').trigger('click')
    await dialogButton(wrapper, 'Delete').trigger('click')
    await flushPromises()
    expect(service.removeContainer).toHaveBeenCalledWith('oldid')
    wrapper.unmount()
    ;(snapshot as unknown as { value: object }).value = { ...snapshot.value, apps: before }
  })

  it('shows links below the apps, and adds and removes them', async () => {
    const router = { name: 'Router', address: 'http://192.168.1.1', url: 'http://192.168.1.1/' }
    links.list.mockResolvedValue([router])
    links.save.mockResolvedValue([router, { name: 'Docs', address: 'https://docs.test', url: 'https://docs.test/' }])
    links.remove.mockResolvedValue([])
    const wrapper = mount(AppsPage)
    await flushPromises()
    expect(wrapper.get('a[aria-label="Open Router"]').attributes('href')).toBe('http://192.168.1.1/')

    await wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Add'))!.trigger('click')
    await wrapper.findAll('.ui-menu button').find((item) => item.text().includes('Link to a web page'))!.trigger('click')
    const [address, name] = wrapper.findAll('.ui-dialog input')
    await address.setValue('https://docs.test')
    await name.setValue('Docs')
    await wrapper.get('form.ui-dialog').trigger('submit')
    await flushPromises()
    expect(links.save).toHaveBeenCalledWith({ name: 'Docs', address: 'https://docs.test', icon: '' }, undefined)
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)

    await wrapper.get('button[aria-label="Remove Router"]').trigger('click')
    await wrapper.get('form.ui-dialog').trigger('submit')
    await flushPromises()
    expect(links.remove).toHaveBeenCalledWith('Router')
    expect(wrapper.find('.app-links').exists()).toBe(false)
    wrapper.unmount()
  })

  it('opens the logs in a dialog, moves focus in, and returns it on Escape', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    const trigger = action(wrapper, 'Media Vault', 'Logs')
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('click')
    await flushPromises()
    expect(service.getLogs).toHaveBeenCalledWith('media', 200)
    expect(wrapper.get('.apps-logs').text()).toBe('service ready')
    expect(document.activeElement).toBe(wrapper.get('.ui-dialog .ui-dialog-close').element)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })

  it('shows the tips kept with an app', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await (await menuItem(wrapper, 'Photo Box', 'Tips')).trigger('click')
    await flushPromises()
    expect(service.getTips).toHaveBeenCalledWith('photos')
    expect(wrapper.get('.ui-dialog').text()).toContain('Tips · Photo Box')
    expect(wrapper.get('.apps-tips').text()).toBe('Sign in as admin / changeme.')

    service.getTips.mockResolvedValue('')
    await dialogButton(wrapper, 'Close').trigger('click')
    await (await menuItem(wrapper, 'Media Vault', 'Tips')).trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog').text()).toContain('This app has no tips.')
    wrapper.unmount()
  })

  it('saves a changed Compose file only after the NAS has checked that exact text', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await (await menuItem(wrapper, 'Photo Box', 'Settings')).trigger('click')
    await flushPromises()
    expect(service.getComposeFile).toHaveBeenCalledWith('photos')
    const editor = wrapper.get('.app-settings-dialog textarea')
    expect((editor.element as HTMLTextAreaElement).value).toContain('image: photo-box:2')
    expect(dialogButton(wrapper, 'Check file').attributes('disabled')).toBeDefined()

    const changed = 'name: photos\nservices:\n  web:\n    image: photo-box:3\n'
    await editor.setValue(changed)
    expect(wrapper.findAll('.ui-dialog button').some((item) => item.text().trim() === 'Save and apply')).toBe(false)
    await dialogButton(wrapper, 'Check file').trigger('click')
    await flushPromises()
    expect(service.validateSettings).toHaveBeenCalledWith('photos', changed)
    expect(service.applySettings).not.toHaveBeenCalled()
    expect(wrapper.get('.app-settings-dialog .ui-banner.ok').text()).toContain('passed the check')

    // editing again withdraws the pass
    await editor.setValue(`${changed}# note\n`)
    expect(wrapper.findAll('.ui-dialog button').some((item) => item.text().trim() === 'Save and apply')).toBe(false)
    await editor.setValue(changed)
    await dialogButton(wrapper, 'Save and apply').trigger('click')
    await flushPromises()
    expect(service.applySettings).toHaveBeenCalledWith('photos', changed)
    expect(wrapper.find('.app-settings-dialog').exists()).toBe(false)
    expect(wrapper.get('.ui-banner.ok').text()).toContain('The new Compose file for Photo Box is being applied.')
    wrapper.unmount()
  })

  it('does not throw away an edited Compose file on Escape or a click outside', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await (await menuItem(wrapper, 'Photo Box', 'Settings')).trigger('click')
    await flushPromises()
    await wrapper.get('.app-settings-dialog textarea').setValue('name: photos\nservices: {}\n')

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await wrapper.get('.ui-dialog-backdrop').trigger('click')
    await flushPromises()
    expect(wrapper.find('.app-settings-dialog').exists()).toBe(true)

    await dialogButton(wrapper, 'Discard and close').trigger('click')
    expect(wrapper.find('.app-settings-dialog').exists()).toBe(false)
    expect(service.applySettings).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('lists the port problems the NAS finds and does not offer to save', async () => {
    const { ComposeValidationError } = await import('@/services/apps')
    service.validateSettings.mockRejectedValue(new ComposeValidationError('there are ports in use', 400, {
      portsInUse: { tcp: ['8080'], udp: [] }, portsOutOfRange: ['70000'],
    }))
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await (await menuItem(wrapper, 'Photo Box', 'Settings')).trigger('click')
    await flushPromises()
    await wrapper.get('.app-settings-dialog textarea').setValue('name: photos\nservices: {}\n')
    await dialogButton(wrapper, 'Check file').trigger('click')
    await flushPromises()
    const problem = wrapper.get('.app-settings-problem').text()
    expect(problem).toContain('there are ports in use')
    expect(problem).toContain('TCP ports already in use: 8080')
    expect(problem).toContain('Ports out of range: 70000')
    expect(wrapper.findAll('.ui-dialog button').some((item) => item.text().trim() === 'Save and apply')).toBe(false)
    wrapper.unmount()
  })

  it('goes from Settings to the uninstall question', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await (await menuItem(wrapper, 'Photo Box', 'Settings')).trigger('click')
    await flushPromises()
    await wrapper.findAll('.app-settings-dialog button').find((item) => item.text().includes('Uninstall'))!.trigger('click')
    await flushPromises()
    expect(wrapper.find('.app-settings-dialog').exists()).toBe(false)
    expect(wrapper.get('.ui-dialog').text()).toContain('Uninstall Photo Box?')
    expect(service.uninstall).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('exports the Compose file from the menu', async () => {
    const wrapper = mount(AppsPage)
    await (await menuItem(wrapper, 'Photo Box', 'Export Compose file')).trigger('click')
    await flushPromises()
    expect(downloadMock).toHaveBeenCalledWith('photos-docker-compose.yml', expect.stringContaining('image: photo-box:2'), 'application/yaml')
    wrapper.unmount()
  })

  it('opens the custom app dialog from the Add menu', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    await wrapper.findAll('.ui-title-actions button').find((item) => item.text().includes('Add'))!.trigger('click')
    await wrapper.findAll('.ui-menu button').find((item) => item.text().includes('Custom app'))!.trigger('click')
    await flushPromises()
    expect(wrapper.find('.custom-install-dialog').exists() || wrapper.find('[role="dialog"]').exists()).toBe(true)
    wrapper.unmount()
  })
})
