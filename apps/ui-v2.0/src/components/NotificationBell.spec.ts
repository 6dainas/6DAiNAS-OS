import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import NotificationBell from './NotificationBell.vue'
import type { SystemAlert } from '@/types/alerts'

const alert = (id: string, extra: Partial<SystemAlert> = {}): SystemAlert => ({
  id, title: `Alert ${id}`, message: 'Details', severity: 'warning', category: 'storage',
  timestamp: new Date().toISOString(), source: 'stored-event', dismissible: true, ...extra,
})
const alerts = [alert('a', { severity: 'critical', category: 'applications' }), alert('b'), alert('c', { category: 'event' })]

describe('NotificationBell', () => {
  it('shows how many alerts are unread, in the badge and in its name', () => {
    const bell = mount(NotificationBell, { props: { alerts, unreadIds: ['a', 'c', 'gone'], complete: true } })
    expect(bell.get('.notification-badge').text()).toBe('2')
    expect(bell.get('.notification-button').attributes('aria-label')).toBe('Notifications, 2 unread')
    expect(bell.find('.notify-panel').exists()).toBe(false)
  })

  it('has no badge when everything is read', () => {
    const bell = mount(NotificationBell, { props: { alerts, unreadIds: [], complete: true } })
    expect(bell.find('.notification-badge').exists()).toBe(false)
    expect(bell.get('.notification-button').attributes('aria-label')).toBe('Notifications')
  })

  it('opens a short list with the unread alerts first and a link to the page each is about', async () => {
    const bell = mount(NotificationBell, { props: { alerts, unreadIds: ['c'], complete: true }, attachTo: document.body })
    await bell.get('.notification-button').trigger('click')
    expect(bell.get('.notification-button').attributes('aria-expanded')).toBe('true')
    const rows = bell.findAll('.notify-panel li')
    expect(rows.map((row) => row.get('strong').text())).toEqual(['Alert c', 'Alert a', 'Alert b'])
    expect(rows[0].classes()).toContain('unread')
    expect(rows[0].get('a').attributes('href')).toBe('/ui-v2/#/alerts')
    expect(rows[1].get('a').attributes('href')).toBe('/ui-v2/#/apps')
    expect(rows[1].text()).toContain('Critical')
    expect(rows[1].get('.note-mark').text()).toBe('!')
    expect(document.activeElement).toBe(bell.get('.notify-panel').element)
    bell.unmount()
  })

  it('marks one alert read when it is followed, and all of them from Mark all read', async () => {
    const bell = mount(NotificationBell, { props: { alerts, unreadIds: ['a', 'b'], complete: true } })
    await bell.get('.notification-button').trigger('click')
    await bell.findAll('.notify-panel header button')[0].trigger('click')
    expect(bell.emitted('read')?.[0]).toEqual([['a', 'b', 'c']])

    await bell.findAll('.notify-panel li a')[0].trigger('click')
    expect(bell.emitted('read')?.[1]).toEqual([['a']])
    expect(bell.find('.notify-panel').exists()).toBe(false)
  })

  it('closes on Escape and gives the focus back to the bell', async () => {
    const bell = mount(NotificationBell, { props: { alerts, unreadIds: [], complete: true }, attachTo: document.body })
    await bell.get('.notification-button').trigger('click')
    await bell.get('.notify-panel').trigger('keydown', { key: 'Escape' })
    expect(bell.find('.notify-panel').exists()).toBe(false)
    expect(document.activeElement).toBe(bell.get('.notification-button').element)
    bell.unmount()
  })

  it('says when the list may be incomplete, and when there is nothing', async () => {
    const bell = mount(NotificationBell, { props: { alerts: [], unreadIds: [], complete: false } })
    await bell.get('.notification-button').trigger('click')
    expect(bell.get('.notify-partial').text()).toContain('may be incomplete')
    expect(bell.get('.notify-empty').text()).toBe('No alerts were reported.')
    await bell.setProps({ complete: true })
    expect(bell.get('.notify-empty').text()).toContain('Nothing needs you right now')
  })
})
