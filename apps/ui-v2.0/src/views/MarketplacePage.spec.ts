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

  it('shows the plans as planned: the design\'s figures, no price, and no button that buys', async () => {
    const wrapper = mount(MarketplacePage)
    await flushPromises()
    const plans = wrapper.findAll('.market-plans .market-plan')
    expect(plans.map((plan) => [plan.get('strong').text(), plan.get('.market-plan-head .ui-pill').text(), plan.get('.market-price').text(), plan.get('.ui-pill.ai').text()])).toEqual([
      ['Free', '✓ Current', 'Free', 'Local AI only'], ['Plus', 'Planned', 'Price not set', 'Haiku 5.5'],
      ['Pro', 'Planned', 'Price not set', 'Haiku and Sonnet 5.5'], ['Max', 'Planned', 'Price not set', 'Adds Opus 5.5'],
    ])
    expect(plans[1].findAll('li').map((item) => item.text())).toEqual(['About 3,000 messages a month', '5 sync devices', '10 users', 'Remote access relay'])

    // On the plan the owner has, what exists today is set apart from what comes with the plans.
    const free = plans[0].findAll('ul')
    expect(free[0].findAll('li').map((item) => item.text())).toEqual(['6D AI answers from the model on this NAS', 'Every feature of 6DAiNAS-OS'])
    expect(plans[0].get('.market-later').text()).toBe('When the plans arrive')
    expect(free[1].classes()).toContain('later')
    expect(free[1].findAll('li').map((item) => item.text())).toEqual(['About 50 cloud messages to try it', '2 sync devices', '3 users'])
    // The figures are a plan, and the page says so.
    expect(wrapper.get('.market-foot').text()).toContain('their limits and prices can change')

    const addons = wrapper.findAll('.market-addons .market-plan')
    expect(addons.map((addon) => addon.get('.market-plan-head .ui-pill').text())).toEqual(Array(6).fill('Planned'))
    expect(addons.map((addon) => addon.get('.market-addon-foot').text())).toEqual([
      'Included in Pro and upPrice not set', 'Included in Pro and upPrice not set', 'Monthly add-onPrice not set',
      'Monthly add-onPrice not set', 'Monthly add-onPrice not set', 'Included in Plus and upPrice not set',
    ])
    expect(wrapper.findAll('#market-panel-devices .ui-pill.muted').map((pill) => pill.text())).toEqual(Array(5).fill('Planned'))

    // Outside the tab list there is nothing to press, only links to pages that exist.
    expect(wrapper.findAll('button:not([role="tab"])')).toHaveLength(0)
    expect(wrapper.findAll('a').map((link) => link.attributes('href')).sort()).toEqual([
      '/ui-v2/#/connect', '/ui-v2/#/settings?tab=ai', '/ui-v2/#/store',
    ])
    // Nothing that reads as an offer: no currency and no call to buy.
    expect(wrapper.text()).not.toMatch(/[$₹€£]/)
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
