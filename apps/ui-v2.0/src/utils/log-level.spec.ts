import { describe, expect, it } from 'vitest'
import { logLevel } from './log-level'

describe('logLevel', () => {
  it('reads the level a 6DAiNAS service line states', () => {
    expect(logLevel('2026-12-09T10:43:57.222+0530\tinfo\trecommend list file not found')).toBe('info')
    expect(logLevel('2026-12-09T10:43:57.228+0530\terror\tfailed to save compose file')).toBe('error')
    expect(logLevel('2026-12-09T10:43:57.228+0530\twarn\tslow request')).toBe('warn')
  })

  it('reads the common spellings other software uses', () => {
    expect(logLevel('2026-12-07 ERROR disk sdb not responding')).toBe('error')
    expect(logLevel('[WARNING] rule set is 2 days old')).toBe('warn')
    expect(logLevel('Dec  9 10:00:01 nas sshd: fatal: no hostkeys')).toBe('error')
    expect(logLevel('level=notice msg="started"')).toBe('info')
  })

  it('gives no level to a line that states none, or states it only deep in the message', () => {
    expect(logLevel('gateway started')).toBeNull()
    expect(logLevel(`${'x'.repeat(90)} error`)).toBeNull()
    expect(logLevel('')).toBeNull()
  })
})
