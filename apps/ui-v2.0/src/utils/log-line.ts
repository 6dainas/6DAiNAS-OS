import type { LogLevel } from './log-level'

/*
 * A log line cut into the parts the viewer shows apart: the time, the level,
 * the service and the message. Nothing is invented: a line that does not
 * state a part does not get one, and the text of the parts, read in order,
 * says what the line says.
 */

export type LogPartKind = 'time' | 'level' | 'source' | 'text' | 'fields'

export interface LogPart {
  kind: LogPartKind
  text: string
  /** On a level part: which level it is. */
  level?: LogLevel
  /** On a time part: the timestamp as the line wrote it. */
  title?: string
}

const LEVEL_WORD = /\b(panic|fatal|error|err|warning|warn|info|notice|debug)\b/i
const TIMESTAMP = /^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2}:\d{2})/

function levelOf(word: string): LogLevel | undefined {
  const lower = word.toLowerCase()
  if (lower === 'debug') return undefined
  if (lower === 'info' || lower === 'notice') return 'info'
  if (lower === 'warn' || lower === 'warning') return 'warn'
  return 'error'
}

function localDate(date: Date): string {
  const two = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${two(date.getMonth() + 1)}-${two(date.getDate())}`
}

/** The service a line names in its trailing fields, and the fields that are left. */
function splitFields(fields: string): { source: string; rest: string } {
  try {
    const parsed: unknown = JSON.parse(fields)
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      const { service, ...others } = parsed as Record<string, unknown>
      if (typeof service === 'string' && service) return { source: service, rest: Object.keys(others).length ? JSON.stringify(others) : '' }
    }
  } catch {
    // Not JSON after all: show it as written.
  }
  return { source: '', rest: fields }
}

/**
 * The 6DAiNAS services write "time<TAB>level<TAB>message<TAB>{fields}".
 * Such a line reads as: clock time (the date too when it is not today),
 * LEVEL, service, message, then the remaining fields. Any other line is
 * shown as written, with its level word marked if it states one.
 */
export function logLineParts(line: string, now: Date = new Date()): LogPart[] {
  const columns = line.split('\t')
  const stamp = TIMESTAMP.exec(columns[0] ?? '')
  const word = columns[1]?.trim() ?? ''
  if (columns.length >= 3 && stamp && new RegExp(`^${LEVEL_WORD.source}$`, 'i').test(word)) {
    const rest = columns.slice(2)
    const last = rest[rest.length - 1].trim()
    const hasFields = rest.length > 1 && last.startsWith('{') && last.endsWith('}')
    const { source, rest: fields } = hasFields ? splitFields(last) : { source: '', rest: '' }
    const message = (hasFields ? rest.slice(0, -1) : rest).join('  ')
    const parts: LogPart[] = [
      { kind: 'time', text: stamp[1] === localDate(now) ? stamp[2] : `${stamp[1]} ${stamp[2]}`, title: columns[0] },
      { kind: 'text', text: ' ' },
      { kind: 'level', text: word.toUpperCase().padEnd(5), level: levelOf(word) },
      { kind: 'text', text: ' ' },
    ]
    if (source) parts.push({ kind: 'source', text: source }, { kind: 'text', text: '  ' })
    parts.push({ kind: 'text', text: message })
    if (fields) parts.push({ kind: 'text', text: '  ' }, { kind: 'fields', text: fields })
    return parts
  }

  const found = LEVEL_WORD.exec(line.slice(0, 80))
  if (!found) return [{ kind: 'text', text: line }]
  const end = found.index + found[0].length
  return [
    { kind: 'text', text: line.slice(0, found.index) },
    { kind: 'level', text: found[0], level: levelOf(found[0]) },
    { kind: 'text', text: line.slice(end) },
  ].filter((part) => part.text) as LogPart[]
}
