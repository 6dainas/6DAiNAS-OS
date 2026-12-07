import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AppsPage from './AppsPage.vue'

const lifecycleMock = vi.hoisted(() => vi.fn())

vi.mock('@/services/apps', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/apps')>(),
  appsService: {
    setLifecycle: lifecycleMock,
    updateApp: vi.fn(),
    getLogs: vi.fn().mockResolvedValue('service ready'),
    checkHealth: vi.fn().mockResolvedValue(true),
  },
}))

vi.mock('@/composables/use-apps', async () => {
  const { ref } = await import('vue')
  const snapshot = ref({
    source: 'live',
    refreshedAt: new Date().toISOString(),
    warnings: [],
    installedCount: 2,
    runningCount: 1,
    updateCount: 0,
    attentionCount: 0,
    resourceWatchCount: 0,
    apps: [
      {
        id: 'media', kind: 'compose', name: 'Media Vault', category: 'Official compose app',
        status: 'running', launchUrl: 'http://nas:8097/', cpuPercent: 3, memoryBytes: 512,
        memoryPercent: 25, updateAvailable: false, canManage: true,
      },
      {
        id: 'legacy', kind: 'container', name: 'Legacy Worker', category: 'Legacy container',
        status: 'exited', cpuPercent: 0, memoryBytes: 0, memoryPercent: 0,
        updateAvailable: false, canManage: false,
      },
    ],
  })
  return {
    useApps: () => ({
      snapshot,
      loading: ref(false),
      refreshing: ref(false),
      error: ref(null),
      refreshApps: vi.fn(),
      startAppsPolling: vi.fn(),
      stopAppsPolling: vi.fn(),
    }),
  }
})

describe('AppsPage', () => {
  it('filters live installed apps through the shared search query', async () => {
    const wrapper = mount(AppsPage, { props: { searchQuery: 'media' } })

    expect(wrapper.text()).toContain('Media Vault')
    expect(wrapper.text()).not.toContain('Legacy Worker')
    expect(wrapper.text()).toContain('1 of 2 apps')
  })

  it('supports route-local search and a real list/grid view switch', async () => {
    const wrapper = mount(AppsPage)

    await wrapper.get('.apps-local-search input').setValue('legacy')
    expect(wrapper.text()).toContain('Legacy Worker')
    expect(wrapper.find('.managed-app-grid').text()).not.toContain('Media Vault')
    expect(wrapper.text()).toContain('1 of 2 apps')

    await wrapper.get('[aria-label="List view"]').trigger('click')
    expect(wrapper.get('.managed-app-grid').classes()).toContain('list-view')
    expect(wrapper.get('[aria-label="List view"]').attributes('aria-pressed')).toBe('true')
  })

  it('requires confirmation before restarting a compose app', async () => {
    lifecycleMock.mockReset().mockResolvedValue(undefined)
    const wrapper = mount(AppsPage)
    const mediaCard = wrapper.findAll('.managed-app-card').find((card) => card.text().includes('Media Vault'))!
    const restartButton = mediaCard.findAll('button').find((button) => button.text().includes('Restart'))
    expect(restartButton).toBeDefined()
    await restartButton!.trigger('click')

    expect(lifecycleMock).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Restart application?')

    await wrapper.get('.app-modal-actions button:last-child').trigger('click')
    await flushPromises()
    expect(lifecycleMock).toHaveBeenCalledWith('media', 'restart')
  })

  it('moves, traps, restores, and escapes focus for both application dialogs', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    const mediaCard = wrapper.findAll('.managed-app-card').find((card) => card.text().includes('Media Vault'))!
    const restartButton = mediaCard.findAll('button').find((button) => button.text().includes('Restart'))!
    ;(restartButton.element as HTMLElement).focus()
    await restartButton.trigger('click')
    await flushPromises()

    const cancel = wrapper.get('[data-modal-initial-focus]')
    expect(document.activeElement).toBe(cancel.element)
    const confirm = wrapper.get('.app-modal-actions button:last-child')
    ;(confirm.element as HTMLElement).focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement).toBe(wrapper.get('.app-modal-close').element)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(document.activeElement).toBe(restartButton.element)

    const logsButton = mediaCard.findAll('button').find((button) => button.text().includes('Logs'))!
    ;(logsButton.element as HTMLElement).focus()
    await logsButton.trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(wrapper.get('[data-modal-initial-focus]').element)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('.app-logs-modal').exists()).toBe(false)
    expect(document.activeElement).toBe(logsButton.element)
    wrapper.unmount()
  })

  it('opens the custom app install dialog from + Add App and focuses the YAML editor', async () => {
    const wrapper = mount(AppsPage, { attachTo: document.body })
    const addButton = wrapper.get('.apps-add-button')
    expect(addButton.attributes('disabled')).toBeUndefined()

    await addButton.trigger('click')
    await flushPromises()

    expect(wrapper.get('.custom-install-modal').attributes('role')).toBe('dialog')
    expect(document.activeElement).toBe(wrapper.get('#custom-install-yaml').element)
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('.custom-install-modal').exists()).toBe(false)
    wrapper.unmount()
  })
})
