import { beforeEach, describe, expect, it } from 'vitest'
import { ALERT_READ_STORAGE_KEY, reloadAlertReadState, useAlertReadState } from './use-alert-read-state'

describe('useAlertReadState', () => {
  beforeEach(() => {
    localStorage.clear()
    reloadAlertReadState()
  })

  it('treats an alert as unread until it is marked, and remembers the mark', () => {
    const { isRead, markRead, unreadOf } = useAlertReadState()
    const alerts = [{ id: 'event-1' }, { id: 'current-cpu-temperature' }]
    expect(unreadOf(alerts)).toHaveLength(2)

    markRead('event-1')
    expect(isRead('event-1')).toBe(true)
    expect(unreadOf(alerts).map((alert) => alert.id)).toEqual(['current-cpu-temperature'])
    expect(JSON.parse(localStorage.getItem(ALERT_READ_STORAGE_KEY)!)).toEqual(['event-1'])

    reloadAlertReadState()
    expect(useAlertReadState().isRead('event-1')).toBe(true)
  })

  it('marks many at once without storing an id twice', () => {
    const { markRead } = useAlertReadState()
    markRead(['a', 'b', 'a'])
    markRead(['b', 'c'])
    expect(JSON.parse(localStorage.getItem(ALERT_READ_STORAGE_KEY)!)).toEqual(['a', 'b', 'c'])
  })

  it('makes a current-state alert new again once its cause has cleared', () => {
    const { isRead, markRead, forgetCleared } = useAlertReadState()
    markRead(['current-cpu-temperature', 'event-1'])

    forgetCleared(['event-9'], true)
    expect(isRead('current-cpu-temperature')).toBe(false)
    expect(isRead('event-1')).toBe(true)
  })

  it('keeps the marks when a source did not answer: a silent source is not a cleared problem', () => {
    const { isRead, markRead, forgetCleared } = useAlertReadState()
    markRead('current-cpu-temperature')
    forgetCleared([], false)
    expect(isRead('current-cpu-temperature')).toBe(true)
  })

  it('ignores a damaged store and keeps the newest 500 marks', () => {
    localStorage.setItem(ALERT_READ_STORAGE_KEY, '{not json')
    reloadAlertReadState()
    const { isRead, markRead } = useAlertReadState()
    expect(isRead('anything')).toBe(false)

    markRead(Array.from({ length: 510 }, (_, index) => `event-${index}`))
    expect(isRead('event-0')).toBe(false)
    expect(isRead('event-509')).toBe(true)
    expect(JSON.parse(localStorage.getItem(ALERT_READ_STORAGE_KEY)!)).toHaveLength(500)
  })
})
