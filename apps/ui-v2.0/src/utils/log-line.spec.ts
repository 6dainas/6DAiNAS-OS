import { describe, expect, it } from 'vitest'
import { logLineParts } from './log-line'

const NOW = new Date(2026, 11, 9, 10, 0, 0)
const text = (line: string) => logLineParts(line, NOW).map((part) => part.text).join('')
const kinds = (line: string) => logLineParts(line, NOW).filter((part) => part.kind !== 'text' || part.text.trim()).map((part) => [part.kind, part.text])

describe('logLineParts', () => {
  it('reads a service line as clock time, level, service and message', () => {
    const line = '2026-12-09T09:39:47.771+0530\terror\tBan 203.0.113.7 after 5 failed SSH logins\t{"service": "fail2ban"}'
    expect(kinds(line)).toEqual([['time', '09:39:47'], ['level', 'ERROR'], ['source', 'fail2ban'], ['text', 'Ban 203.0.113.7 after 5 failed SSH logins']])
    expect(text(line)).toBe('09:39:47 ERROR fail2ban  Ban 203.0.113.7 after 5 failed SSH logins')
    expect(logLineParts(line, NOW)[0]).toMatchObject({ title: '2026-12-09T09:39:47.771+0530' })
    expect(logLineParts(line, NOW).find((part) => part.kind === 'level')).toMatchObject({ level: 'error' })
  })

  it('keeps the date on a line that is not from today, and pads the level so messages line up', () => {
    expect(text('2026-12-07T23:10:01.000+0530\tinfo\tgateway started')).toBe('2026-12-07 23:10:01 INFO  gateway started')
    expect(text('2026-12-09T08:00:00.000+0530\twarn\trule set is old')).toBe('08:00:00 WARN  rule set is old')
  })

  it('keeps the fields that are not the service name, as written data', () => {
    const line = '2026-12-09T09:41:02.118+0530\tinfo\tNotified systemd\t{"func": "main.main", "line": 169}'
    expect(kinds(line)).toEqual([['time', '09:41:02'], ['level', 'INFO '], ['text', 'Notified systemd'], ['fields', '{"func": "main.main", "line": 169}']])
    const both = '2026-12-09T09:41:02.118+0530\tinfo\tready\t{"service": "gateway", "port": 80}'
    expect(kinds(both)).toEqual([['time', '09:41:02'], ['level', 'INFO '], ['source', 'gateway'], ['text', 'ready'], ['fields', '{"port":80}']])
  })

  it('shows any other line as written, marking only the level word it states', () => {
    const line = '2026-12-07 ERROR disk sdb not responding'
    expect(text(line)).toBe(line)
    expect(kinds(line)).toEqual([['text', '2026-12-07 '], ['level', 'ERROR'], ['text', ' disk sdb not responding']])
    expect(logLineParts('server listening on :8096', NOW)).toEqual([{ kind: 'text', text: 'server listening on :8096' }])
    // A debug line is marked as a level word but is none of the three levels the chips filter by.
    expect(logLineParts('DEBUG cache warm', NOW)[0]).toEqual({ kind: 'level', text: 'DEBUG', level: undefined })
  })

  it('does not take a message with tabs or a brace for a service line', () => {
    expect(text('name\tvalue\tother')).toBe('name\tvalue\tother')
    expect(kinds('2026-12-09T09:41:02.118+0530\tinfo\tpayload {not json}\t{broken')).toEqual([['time', '09:41:02'], ['level', 'INFO '], ['text', 'payload {not json}  {broken']])
  })
})
