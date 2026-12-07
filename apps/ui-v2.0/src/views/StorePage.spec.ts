import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import StorePage from './StorePage.vue'

const validateInstallMock = vi.hoisted(() => vi.fn())
const installMock = vi.hoisted(() => vi.fn())

vi.mock('@/services/store', () => ({ storeService: { validateInstall: validateInstallMock, install: installMock } }))
vi.mock('@/composables/use-store', async () => {
  const { ref } = await import('vue')
  return {
    useStore: () => ({
      snapshot: ref({
        source: 'registered-catalogs', refreshedAt: new Date().toISOString(), warnings: [],
        availability: { categories: true, catalog: true, stores: true, hardware: true },
        registeredStoreCount: 2, installedCount: 0, hostArchitecture: 'amd64',
        categories: [{ id: 1, name: 'AI', description: 'AI Apps', count: 1 }, { id: 2, name: 'Automation', description: 'Workflows', count: 1 }],
        apps: [
          { id: 'ollama', title: 'Ollama', tagline: 'Local AI models', description: 'Run local models.', developer: 'Ollama', author: 'Catalog', category: 'AI', architectures: ['amd64'], installed: false },
          { id: 'workflow', title: 'Workflow Assistant', tagline: 'Automate local tasks', description: 'Registered workflow metadata.', developer: '6D', author: 'Catalog', category: 'Automation', architectures: ['amd64'], installed: false },
        ],
      }),
      loading: ref(false), refreshing: ref(false), error: ref(null), refreshStore: vi.fn(),
    }),
  }
})

describe('StorePage', () => {
  it('uses real catalog boundaries and gates unsupported commercial features', () => {
    const wrapper = mount(StorePage)

    expect(wrapper.text()).toContain('REGISTERED CATALOGS')
    expect(wrapper.text()).toContain('does not invent ratings')
    expect(wrapper.text()).toContain('Ollama')
    expect(wrapper.findAll('.store-summary-grid article')).toHaveLength(5)
    expect(wrapper.findAll('.store-gated-actions button')).toHaveLength(4)
    expect(wrapper.findAll('.store-safety-card li > div')).toHaveLength(2)
  })

  it('combines route-local search and catalog category controls', async () => {
    const wrapper = mount(StorePage)

    await wrapper.get('.store-search-control input').setValue('workflow')
    await wrapper.get('.store-category-control select').setValue('Automation')
    expect(wrapper.find('.store-app-grid').text()).toContain('Workflow Assistant')
    expect(wrapper.find('.store-app-grid').text()).not.toContain('Ollama')
    expect(wrapper.get('.store-search-control output').text()).toBe('1 of 2')
  })

  it('requires validation and then a separate install confirmation', async () => {
    validateInstallMock.mockReset().mockResolvedValue({ appId: 'ollama', yaml: 'services: {}', message: 'passed' })
    installMock.mockReset().mockResolvedValue('started')
    const wrapper = mount(StorePage)

    const ollamaCard = wrapper.findAll('.store-app-card').find((card) => card.text().includes('Ollama'))!
    await ollamaCard.get('button').trigger('click')
    expect(installMock).not.toHaveBeenCalled()
    await wrapper.get('.store-install-actions button:last-child').trigger('click')
    await flushPromises()
    expect(validateInstallMock).toHaveBeenCalledWith('ollama')
    expect(installMock).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Dry-run validation passed')
    await wrapper.get('.store-install-actions button:last-child').trigger('click')
    await flushPromises()
    expect(installMock).toHaveBeenCalledWith({ appId: 'ollama', yaml: 'services: {}', message: 'passed' })
  })

  it('moves, traps, escapes, and restores focus for catalog details', async () => {
    const wrapper = mount(StorePage, { attachTo: document.body })
    const ollamaCard = wrapper.findAll('.store-app-card').find((card) => card.text().includes('Ollama'))!
    const trigger = ollamaCard.get('button')
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('click')
    await flushPromises()

    const cancel = wrapper.get('[data-modal-initial-focus]')
    expect(document.activeElement).toBe(cancel.element)
    const validate = wrapper.findAll('.store-install-actions button').at(-1)!
    ;(validate.element as HTMLElement).focus()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true }))
    expect(document.activeElement).toBe(wrapper.get('.store-detail-modal .app-modal-close').element)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('.store-detail-modal').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })
})
