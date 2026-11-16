import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import MarketplacePage from './MarketplacePage.vue'

vi.mock('@/services/store', () => ({ storeService: { validateInstall: vi.fn(), install: vi.fn() } }))
vi.mock('@/composables/use-marketplace', async () => {
  const { ref } = await import('vue')
  const apps = Array.from({ length: 30 }, (_, index) => ({
    id: `app-${index}`, title: `Application ${String(index).padStart(2, '0')}`,
    tagline: index === 29 ? 'Special media application' : 'Registered catalog application',
    description: 'A catalog description.', developer: 'Catalog Developer', author: 'Catalog Author',
    category: index === 29 ? 'Media' : 'AI', architectures: ['amd64'], installed: index === 0,
  }))
  return {
    useMarketplace: () => ({
      snapshot: ref({
        source: 'registered-catalogs', refreshedAt: new Date().toISOString(), warnings: [], apps,
        availability: { categories: true, catalog: true, stores: true, hardware: true },
        categories: [{ id: 0, name: 'All', count: 30 }, { id: 1, name: 'AI', count: 29 }, { id: 2, name: 'Media', count: 1 }],
        registeredStoreCount: 2, installedCount: 1, hostArchitecture: 'amd64',
      }),
      loading: ref(false), refreshing: ref(false), error: ref(null), refreshMarketplace: vi.fn(),
    }),
  }
})

describe('MarketplacePage', () => {
  it('renders catalog entries in bounded batches', async () => {
    const wrapper = mount(MarketplacePage)

    expect(wrapper.findAll('.marketplace-app-card')).toHaveLength(24)
    expect(wrapper.findAll('.marketplace-summary-grid article')).toHaveLength(5)
    expect(wrapper.text()).toContain('Load 6 more applications')
    await wrapper.get('.marketplace-load-more').trigger('click')
    expect(wrapper.findAll('.marketplace-app-card')).toHaveLength(30)
  })

  it('filters by real catalog category and gates commercial features', async () => {
    const wrapper = mount(MarketplacePage)
    const mediaButton = wrapper.findAll('.marketplace-category-strip button').find((button) => button.text().includes('Media'))
    expect(mediaButton).toBeDefined()
    await mediaButton!.trigger('click')

    expect(wrapper.findAll('.marketplace-app-card')).toHaveLength(1)
    expect(wrapper.text()).toContain('Special media application')
    expect(wrapper.findAll('.marketplace-gated button')).toHaveLength(6)
    expect(wrapper.findAll('.marketplace-gated button').every((button) => button.attributes('disabled') !== undefined)).toBe(true)
  })

  it('keeps search and filters together in the route toolbar', async () => {
    const wrapper = mount(MarketplacePage)
    const search = wrapper.get('.marketplace-search input')

    await search.setValue('Special media')

    expect(wrapper.findAll('.marketplace-app-card')).toHaveLength(1)
    expect(wrapper.text()).toContain('1 matching applications')
    expect(wrapper.get('.marketplace-toolbar').findAll('select')).toHaveLength(2)
    expect(wrapper.get('.marketplace-toolbar').find('input[type="checkbox"]').exists()).toBe(true)
  })

  it('moves focus into the details dialog, traps Tab and restores focus on Escape', async () => {
    const wrapper = mount(MarketplacePage, { attachTo: document.body })
    const trigger = wrapper.findAll('.marketplace-app-card button')[1]
    ;(trigger.element as HTMLButtonElement).focus()

    await trigger.trigger('click')
    await nextTick()

    expect(document.activeElement).toBe(wrapper.get('.app-modal-close').element)
    const last = wrapper.findAll('.store-install-actions button').at(-1)!
    ;(last.element as HTMLButtonElement).focus()
    await last.trigger('keydown', { key: 'Tab' })
    expect(document.activeElement).toBe(wrapper.get('.app-modal-close').element)

    await wrapper.get('.store-detail-modal').trigger('keydown', { key: 'Escape' })
    await nextTick()
    expect(wrapper.find('.store-detail-modal').exists()).toBe(false)
    expect(document.activeElement).toBe(trigger.element)
    wrapper.unmount()
  })
})
