import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import MarketplacePage from './MarketplacePage.vue'
import { getCopilotStatus } from '@/services/copilot'

vi.mock('@/services/copilot', () => ({ getCopilotStatus: vi.fn() }))

const ready = {
  enabled: true, provider: 'ollama' as const, state: 'ready' as const, ready: true, configuredModel: 'qwen3:0.6b',
  availableModels: [
    { name: 'qwen3:0.6b', digest: 'sha256:a', sizeBytes: 522_000_000, parameterSize: '751.63M', quantizationLevel: 'Q4_K_M' },
    { name: 'gemma3:1b', digest: 'sha256:b', sizeBytes: 0, parameterSize: '', quantizationLevel: '' },
  ],
  version: '0.12.3',
  limits: { maxMessages: 12, maxMessageBytes: 2048, maxConversationBytes: 3072, maxOutputTokens: 256, contextTokens: 4096 },
  message: 'Managed Local Ollama CPU is ready.', retryAvailable: false,
}

describe('MarketplacePage', () => {
  beforeEach(() => vi.mocked(getCopilotStatus).mockReset().mockResolvedValue(ready))

  it('has the four tabs of the design and opens on 6D AI', async () => {
    const wrapper = mount(MarketplacePage, { attachTo: document.body })
    await flushPromises()
    const tabs = wrapper.findAll('[role="tab"]')
    expect(tabs.map((tab) => tab.text())).toEqual(['6D AI', 'Add-ons', 'Device apps', 'Purchases'])
    expect(tabs[0].attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#market-panel-ai').isVisible()).toBe(true)

    await tabs[0].trigger('keydown', { key: 'End' })
    expect(tabs[3].attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#market-panel-purchases').isVisible()).toBe(true)
    expect(wrapper.get('#market-panel-ai').isVisible()).toBe(false)
    wrapper.unmount()
  })

  it('shows the Local AI that is really on this NAS', async () => {
    const wrapper = mount(MarketplacePage)
    await flushPromises()
    expect(wrapper.get('.market-strip').text()).toContain('Your plan: Free')
    expect(wrapper.get('.market-strip-facts').text()).toContain('qwen3:0.6b')

    const rows = wrapper.findAll('#market-panel-ai .ui-kv > div').map((row) => [row.get('dt').text(), row.get('dd').text()])
    expect(rows).toEqual([
      ['qwen3:0.6b · 751.63M · 498 MB', '✓ Installed · in use'],
      // A model that reports no size shows none.
      ['gemma3:1b', '✓ Installed'],
      ['More local models to choose from', 'Planned'],
    ])
    expect(wrapper.findAll('#market-panel-purchases tbody tr').map((row) => row.text())).toEqual([
      'Local AI · qwen3:0.6bLocal model✓ Active Free, on this NAS', 'Local AI · gemma3:1bLocal model✓ Active Free, on this NAS',
    ])
  })

  it('sells nothing: no price, no limit and no button that buys', async () => {
    const wrapper = mount(MarketplacePage)
    await flushPromises()
    const plans = wrapper.findAll('.market-plans .market-plan')
    expect(plans.map((plan) => [plan.get('strong').text(), plan.get('.market-plan-head .ui-pill').text(), plan.get('.market-price').text()])).toEqual([
      ['Free', '✓ Current', 'Free'], ['Plus', 'Planned', 'Price not set'], ['Pro', 'Planned', 'Price not set'], ['Max', 'Planned', 'Price not set'],
    ])
    expect(wrapper.findAll('.market-addons .market-plan').map((addon) => addon.get('.ui-pill').text())).toEqual(Array(6).fill('Planned'))
    expect(wrapper.findAll('#market-panel-devices .ui-pill.muted').map((pill) => pill.text())).toEqual(Array(5).fill('Planned'))

    // Outside the tab list there is nothing to press, only links to pages that exist.
    expect(wrapper.findAll('button:not([role="tab"])')).toHaveLength(0)
    expect(wrapper.findAll('a').map((link) => link.attributes('href')).sort()).toEqual([
      '/ui-v2/#/connect', '/ui-v2/#/settings?tab=ai', '/ui-v2/#/store',
    ])
    // Nothing that reads as an offer: no currency, and no counts of messages, devices or users.
    expect(wrapper.text()).not.toMatch(/[$₹€£]|\d[\d,]* (cloud )?(messages|sync devices|users)/)
    expect(wrapper.text()).not.toMatch(/\bGet (Plus|Pro|Max)\b|\bBuy\b|\bSubscribe\b/)
  })

  it('says so when the Local AI service does not answer, and lets the owner try again', async () => {
    vi.mocked(getCopilotStatus).mockRejectedValueOnce(new Error('local AI service unavailable'))
    const wrapper = mount(MarketplacePage)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('local AI service unavailable')
    expect(wrapper.get('.market-strip-facts').text()).toContain('Not reported')
    expect(wrapper.get('#market-panel-purchases').text()).toContain('Nothing here yet.')

    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.get('.market-strip-facts').text()).toContain('qwen3:0.6b')
  })

  it('does not call a Local AI that is not ready "in use"', async () => {
    vi.mocked(getCopilotStatus).mockResolvedValue({ ...ready, ready: false, state: 'provider_unavailable' })
    const wrapper = mount(MarketplacePage)
    await flushPromises()
    expect(wrapper.get('.market-strip-facts').text()).toContain('Local AI is not ready')
    expect(wrapper.get('#market-panel-ai').text()).not.toContain('in use')
  })
})
