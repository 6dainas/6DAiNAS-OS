import { describe, expect, it } from 'vitest'
import { attentionItems, attentionTopic, dashboardSummary, greetingFor } from './attention'
import { dashboardFixture } from '@/data/dashboard.fixture'
import type { DashboardSnapshot } from '@/types/dashboard'

const snapshot = (patch: Partial<DashboardSnapshot> = {}): DashboardSnapshot => ({ ...structuredClone(dashboardFixture), insights: [], ...patch })
const health = (checks: DashboardSnapshot['health']['checks']): DashboardSnapshot['health'] => ({ status: 'Attention', score: 60, complete: true, checks })

describe('dashboard attention list', () => {
  it('is empty when every check passes and no insight asks for a review', () => {
    const items = attentionItems(snapshot({ insights: [{ id: 'storage', title: 'Storage capacity is stable', description: 'ok', action: 'View Storage', tone: 'blue', icon: 'storage' }] }))
    expect(items).toEqual([])
  })

  it('lists a data source that did not answer, with a retry', () => {
    const [item] = attentionItems(snapshot({ warnings: ['System telemetry is temporarily unavailable.'] }))
    expect(item).toMatchObject({ level: 'warn', title: 'System telemetry is temporarily unavailable.', action: { label: 'Try again', refresh: true } })
  })

  it('turns a review insight into an item that opens its page', () => {
    const items = attentionItems(snapshot({
      insights: [
        { id: 'storage', title: 'Storage capacity warning', description: 'Storage is 89% used.', action: 'Review Storage', tone: 'violet', icon: 'storage' },
        { id: 'apps', title: '2 app states need attention', description: 'Two containers are restarting.', action: 'Review Apps', tone: 'violet', icon: 'apps' },
      ],
    }))
    expect(items.map((item) => [item.title, item.action.href])).toEqual([
      ['Storage capacity warning', '/ui-v2/#/storage'],
      ['2 app states need attention', '/ui-v2/#/apps'],
    ])
  })

  it('does not repeat a failed check that an insight already covers', () => {
    const items = attentionItems(snapshot({
      insights: [{ id: 'storage', title: 'Storage capacity warning', description: 'Storage is 93% used.', action: 'Review Storage', tone: 'violet', icon: 'storage' }],
      health: health([
        { label: 'Storage usage 93%', healthy: false, available: true },
        { label: 'Memory usage 94%', healthy: false, available: true },
        { label: 'CPU temperature 91°C', healthy: false, available: true },
      ]),
    }))
    expect(items.map((item) => item.title)).toEqual(['Storage capacity warning', 'Memory usage 94%', 'CPU temperature 91°C'])
    expect(items[1].action.href).toBe('/ui-v2/#/analytics')
    expect(items[2].level).toBe('bad')
  })

  it('leaves out a check that could not load', () => {
    const items = attentionItems(snapshot({ health: health([{ label: 'Memory usage unavailable', healthy: false, available: false }]) }))
    expect(items).toEqual([])
  })

  it('sorts a label into its topic', () => {
    expect(attentionTopic('Storage usage 89%')).toBe('storage')
    expect(attentionTopic('2 application states need review')).toBe('apps')
    expect(attentionTopic('CPU temperature 79°C')).toBe('metrics')
  })
})

describe('dashboard greeting and summary', () => {
  it('greets by the time of day', () => {
    expect(greetingFor(new Date(2026, 11, 9, 8, 0))).toBe('Good morning')
    expect(greetingFor(new Date(2026, 11, 9, 14, 0))).toBe('Good afternoon')
    expect(greetingFor(new Date(2026, 11, 9, 21, 0))).toBe('Good evening')
  })

  it('says how many items need a look', () => {
    expect(dashboardSummary(snapshot(), 0)).toBe('Everything is running. Nothing needs you right now.')
    expect(dashboardSummary(snapshot(), 1)).toBe('Everything is running. 1 item needs a look.')
    expect(dashboardSummary(snapshot(), 3)).toBe('Everything is running. 3 items need a look.')
  })

  it('does not claim everything is running when data is missing', () => {
    const partial = snapshot({ warnings: ['Storage is temporarily unavailable.'] })
    expect(dashboardSummary(partial, 1)).toBe('Some live data did not load. 1 item needs a look.')
    expect(dashboardSummary(partial, 0)).toBe('Some live data did not load.')
  })
})
