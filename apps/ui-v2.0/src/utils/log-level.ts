export type LogLevel = 'error' | 'warn' | 'info'

/**
 * The level a log line states for itself, if it states one near its start
 * (the 6DAiNAS services write "time<TAB>level<TAB>message"; most other
 * software writes a word like ERROR or WARN after the time). A line that
 * states none has no level: it shows under "All levels" only.
 */
export function logLevel(line: string): LogLevel | null {
  const match = /\b(panic|fatal|error|err|warning|warn|info|notice)\b/i.exec(line.slice(0, 80))
  if (!match) return null
  const word = match[1].toLowerCase()
  if (word === 'info' || word === 'notice') return 'info'
  if (word === 'warn' || word === 'warning') return 'warn'
  return 'error'
}
