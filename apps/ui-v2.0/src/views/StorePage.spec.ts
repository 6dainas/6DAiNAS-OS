import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import StorePage from './StorePage.vue'
import { HOME_PREFERENCES_STORAGE_KEY, reloadHomePreferences } from '@/composables/use-home-preferences'

const service = vi.hoisted(() => ({ validateInstall: vi.fn(), install: vi.fn(), addSource: vi.fn(), removeSource: vi.fn() }))
const refreshMock = vi.hoisted(() => vi.fn())

vi.mock('@/services/store', () => ({ storeService: service }))
vi.mock('@/composables/use-store', async () => {
  const { ref } = await import('vue')
  const app = (id: string, title: string, category: string, extra: Record<string, unknown> = {}) => ({
    id, title, tagline: `${title} tagline`, description: `${title} description`, developer: `${title} team`, author: 'Catalog',
    category, architectures: ['amd64', 'arm64'], installed: false, ...extra,
  })
  return {
    useStore: () => ({
      snapshot: ref({
        source: 'registered-catalogs', refreshedAt: new Date().toISOString(), warnings: [],
        availability: { categories: true, catalog: true, stores: true, hardware: true },
        registeredStoreCount: 2, installedCount: 1, hostArchitecture: 'amd64', categories: [],
        recommendedIds: ['jellyfin'],
        sources: [
          { id: 0, url: 'https://example.test/store.zip', label: 'example.test' },
          { id: 1, url: 'https://github.com/example/community/archive/refs/heads/main.zip', label: 'example/community' },
        ],
        apps: [
          app('jellyfin', 'Jellyfin', 'Media'),
          app('immich', 'Immich', 'Photos', { installed: true }),
          app('ollama', 'Ollama', 'AI'),
          app('pi-only', 'Pi Only', 'Tools', { architectures: ['arm64'] }),
        ],
      }),
      loading: ref(false), refreshing: ref(false), error: ref(null), refreshStore: refreshMock,
    }),
  }
})

const names = (wrapper: VueWrapper) => wrapper.findAll('.store-card .store-name').map((item) => item.text())
const card = (wrapper: VueWrapper, name: string) => wrapper.findAll('.store-card').find((item) => item.get('.store-name').text() === name)!
const dialogButton = (wrapper: VueWrapper, label: string) => wrapper.findAll('.ui-dialog button').find((item) => item.text().trim() === label)!

describe('StorePage', () => {
  beforeEach(() => {
    Object.values(service).forEach((mock) => mock.mockReset())
    refreshMock.mockReset()
    refreshMock.mockResolvedValue(undefined)
    service.validateInstall.mockResolvedValue({ appId: 'ollama', yaml: 'services: {}', message: 'ok' })
    service.install.mockResolvedValue('started')
    service.addSource.mockResolvedValue(undefined)
    service.removeSource.mockResolvedValue(undefined)
  })

  it('shows every free app that runs on this NAS, with no stat tiles and no paid features', () => {
    const wrapper = mount(StorePage)
    expect(wrapper.get('.ui-title h1').text()).toBe('App Store')
    expect(wrapper.get('.ui-title p').text()).toContain('No account and no payment')
    expect(names(wrapper)).toEqual(['Immich', 'Jellyfin', 'Ollama'])
    expect(wrapper.get('.store-compatible').text()).toContain('amd64')
    expect(wrapper.get('.store-compatible').text()).toContain('1 hidden')
    expect(wrapper.find('.store-summary-grid').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Personalized recommendations')
    expect(wrapper.get('a[href="/ui-v2/#/marketplace"]').text()).toContain('Marketplace')
    wrapper.unmount()
  })

  it('filters by category chip, by the page search and by the header search', async () => {
    const wrapper = mount(StorePage)
    const chips = wrapper.findAll('.ui-chips button')
    expect(chips.map((chip) => chip.text())).toEqual(['All 3', 'AI 1', 'Media 1', 'Photos 1'])
    await chips[2].trigger('click')
    expect(names(wrapper)).toEqual(['Jellyfin'])
    await chips[0].trigger('click')

    await wrapper.get('.store-search input').setValue('olla')
    expect(names(wrapper)).toEqual(['Ollama'])
    await wrapper.get('.store-search input').setValue('')
    await wrapper.setProps({ searchQuery: 'photos' })
    expect(names(wrapper)).toEqual(['Immich'])
    await wrapper.setProps({ searchQuery: 'nothing like this' })
    expect(wrapper.text()).toContain('No app matches')
    wrapper.unmount()
  })

  it('can show the apps that do not run on this NAS, and says so in their details', async () => {
    const wrapper = mount(StorePage, { attachTo: document.body })
    await wrapper.get('.store-compatible input').setValue(false)
    expect(names(wrapper)).toContain('Pi Only')
    await card(wrapper, 'Pi Only').get('.store-name').trigger('click')
    await flushPromises()
    expect(wrapper.get('.store-facts').text()).toContain('amd64 is not in that list')
    wrapper.unmount()
  })

  it('shows the recommended apps only on the unfiltered first view', async () => {
    const wrapper = mount(StorePage)
    expect(wrapper.findAll('.store-feature .store-name').map((item) => item.text())).toEqual(['Jellyfin'])
    await wrapper.get('.store-search input').setValue('j')
    expect(wrapper.find('.store-feature').exists()).toBe(false)
    wrapper.unmount()
  })

  it('leaves the recommended row out when Settings > General > Home switches it off', async () => {
    localStorage.setItem(HOME_PREFERENCES_STORAGE_KEY, JSON.stringify({ recommendedApps: false, sidebarNotice: true }))
    reloadHomePreferences()
    const wrapper = mount(StorePage)
    expect(wrapper.find('.store-feature').exists()).toBe(false)
    // The app itself is still in the list.
    expect(wrapper.text()).toContain('Jellyfin')
    wrapper.unmount()
    localStorage.removeItem(HOME_PREFERENCES_STORAGE_KEY)
    reloadHomePreferences()
  })

  it('installs in one press, after the NAS has checked the app', async () => {
    const wrapper = mount(StorePage, { attachTo: document.body })
    await card(wrapper, 'Ollama').get('button.ui-button.primary').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ui-dialog').text()).toContain('Ollama description')
    expect(service.validateInstall).not.toHaveBeenCalled()

    await dialogButton(wrapper, 'Install').trigger('click')
    await vi.waitFor(() => expect(service.install).toHaveBeenCalled())
    await flushPromises()
    expect(service.validateInstall).toHaveBeenCalledWith('ollama')
    expect(service.install).toHaveBeenCalledWith({ appId: 'ollama', yaml: 'services: {}', message: 'ok' })
    expect(service.validateInstall.mock.invocationCallOrder[0]).toBeLessThan(service.install.mock.invocationCallOrder[0])
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    expect(wrapper.get('.ui-banner.ok').text()).toContain('Ollama is being installed')
    expect(card(wrapper, 'Ollama').text()).toContain('Installing…')
    expect(card(wrapper, 'Ollama').find('button.ui-button.primary').exists()).toBe(false)
    wrapper.unmount()
  })

  it('names the extra access of a risky app and installs only after a second press', async () => {
    const validation = { appId: 'ollama', yaml: 'services:\n  a:\n    privileged: true\n    cap_add: [SYS_ADMIN]\n', message: 'ok' }
    service.validateInstall.mockResolvedValue(validation)
    const wrapper = mount(StorePage, { attachTo: document.body })
    await card(wrapper, 'Ollama').get('button.ui-button.primary').trigger('click')
    await dialogButton(wrapper, 'Install').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('.app-risks').exists()).toBe(true))
    expect(wrapper.get('.app-risks').text()).toContain('Full control of this NAS')
    expect(wrapper.get('.app-risks').text()).toContain('SYS_ADMIN')
    expect(service.install).not.toHaveBeenCalled()

    // Closing forgets the warning; the next attempt checks and warns again.
    await dialogButton(wrapper, 'Cancel').trigger('click')
    await card(wrapper, 'Ollama').get('button.ui-button.primary').trigger('click')
    expect(wrapper.find('.app-risks').exists()).toBe(false)
    await dialogButton(wrapper, 'Install').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('.app-risks').exists()).toBe(true))

    await dialogButton(wrapper, 'Install anyway').trigger('click')
    await flushPromises()
    expect(service.validateInstall).toHaveBeenCalledTimes(2)
    expect(service.install).toHaveBeenCalledWith(validation)
    wrapper.unmount()
  })

  it('does not install when the check fails, and lists the ports in the way', async () => {
    const { ComposeValidationError } = await vi.importActual<typeof import('@/services/apps')>('@/services/apps')
    service.validateInstall.mockRejectedValue(new ComposeValidationError('there are ports in use', 400, {
      portsInUse: { tcp: ['11434'], udp: [] }, portsOutOfRange: [],
    }))
    const wrapper = mount(StorePage, { attachTo: document.body })
    await card(wrapper, 'Ollama').get('button.ui-button.primary').trigger('click')
    await flushPromises()
    await dialogButton(wrapper, 'Install').trigger('click')
    await flushPromises()
    expect(service.install).not.toHaveBeenCalled()
    expect(wrapper.get('.store-problem').text()).toContain('TCP ports already in use: 11434')
    expect(wrapper.find('.ui-dialog').exists()).toBe(true)
    wrapper.unmount()
  })

  it('offers no install for an app that is already installed', async () => {
    const wrapper = mount(StorePage, { attachTo: document.body })
    expect(card(wrapper, 'Immich').text()).toContain('✓ Installed')
    await card(wrapper, 'Immich').get('.store-name').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.ui-dialog button').some((item) => item.text().trim() === 'Install')).toBe(false)
    expect(wrapper.get('.ui-dialog a[href="/ui-v2/#/apps"]').text()).toContain('Open Apps')
    wrapper.unmount()
  })

  it('lists the app sources and adds one', async () => {
    const wrapper = mount(StorePage)
    await wrapper.findAll('.ui-tabs button')[1].trigger('click')
    expect(wrapper.findAll('.store-sources li strong').map((item) => item.text())).toEqual(['example.test', 'example/community'])
    expect(wrapper.get('.store-add-source').text()).toContain('Add only sources you trust')

    await wrapper.get('#store-source-address').setValue('https://new.example/store.zip')
    await wrapper.get('.store-add-source').trigger('submit')
    await flushPromises()
    expect(service.addSource).toHaveBeenCalledWith('https://new.example/store.zip')
    expect((wrapper.get('#store-source-address').element as HTMLInputElement).value).toBe('')
    expect(wrapper.get('.ui-banner.ok').text()).toContain('The source is being added')
    wrapper.unmount()
  })

  it('says why a source was not added', async () => {
    service.addSource.mockRejectedValue(new Error('app store source already exists'))
    const wrapper = mount(StorePage)
    await wrapper.findAll('.ui-tabs button')[1].trigger('click')
    await wrapper.get('#store-source-address').setValue('https://example.test/store.zip')
    await wrapper.get('.store-add-source').trigger('submit')
    await flushPromises()
    expect(wrapper.get('.store-sources .ui-banner.bad').text()).toContain('already exists')
    wrapper.unmount()
  })

  it('asks before removing a source, then reads the list again', async () => {
    const wrapper = mount(StorePage, { attachTo: document.body })
    await wrapper.findAll('.ui-tabs button')[1].trigger('click')
    await wrapper.get('button[aria-label="Remove example/community"]').trigger('click')
    await flushPromises()
    expect(service.removeSource).not.toHaveBeenCalled()
    expect(wrapper.get('.ui-dialog').text()).toContain('Remove example/community?')
    expect(wrapper.get('.ui-dialog').text()).toContain('stay installed')

    await dialogButton(wrapper, 'Remove source').trigger('click')
    await flushPromises()
    expect(service.removeSource).toHaveBeenCalledWith(1)
    expect(refreshMock).toHaveBeenCalledWith(true)
    expect(wrapper.find('.ui-dialog').exists()).toBe(false)
    wrapper.unmount()
  })
})
