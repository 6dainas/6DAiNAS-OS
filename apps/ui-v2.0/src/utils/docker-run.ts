import { t } from '@/i18n'
/**
 * Turns a pasted `docker run` command into a Compose file (#223). composerize,
 * the library the classic UI uses, translates the options. What a shell would
 * have done with the line before Docker saw it is done here.
 */

export interface DockerRunResult {
  yaml: string
  /** What the person should know before installing. */
  notes: string[]
}

/** The values 6DAiNAS-OS fills in itself when it installs an app. */
const KNOWN_VARIABLES = ['PUID', 'PGID', 'TZ']
/** Stands for a real `$` while composerize works: it drops unusual characters. */
const DOLLAR = '__6DAINAS_DOLLAR__'
const NO_COMMAND = t('Paste a command that starts with docker run.')
const ONE_COMMAND = t('Paste one docker run command only, without other commands before or after it.')

type Quote = '' | "'" | '"'

/** Joins the lines, drops comments, and refuses what only a shell can work out. */
export function readShellCommand(input: string): string {
  const text = input.replace(/\r\n?/g, '\n').replace(/^\s*[$#]\s+(?=(?:sudo\s+)?(?:docker|podman)\b)/, '').trim()
  const variables = new Set<string>()
  let quote: Quote = ''
  let output = ''

  for (let index = 0; index < text.length; index += 1) {
    const char = text[index]
    const rest = text.slice(index + 1)

    if (quote === "'") {
      if (char === "'") quote = ''
      output += char === '$' ? DOLLAR : char
      continue
    }
    if (char === '\\') {
      index += 1
      if (rest[0] === '\n') output += quote ? '' : ' '
      else if (rest[0] === '$') output += DOLLAR
      else output += char + (rest[0] ?? '')
      continue
    }
    if (char === '$') {
      const name = /^(?:([A-Za-z_]\w*)|\{([A-Za-z_]\w*)\})/.exec(rest)
      const variable = name?.[1] ?? name?.[2]
      if (variable && KNOWN_VARIABLES.includes(variable)) {
        output += `\${${variable}}`
        index += name![0].length
      } else if (variable) {
        variables.add(`$${variable}`)
      } else if (rest[0] === '(' || rest[0] === '{') {
        variables.add('$(…)')
      } else {
        output += DOLLAR
      }
      continue
    }
    if (char === '`') {
      // PowerShell ends a line with a backtick; `# text` is a comment between options.
      if (!quote && rest[0] === '\n') { output += ' '; index += 1; continue }
      const comment = /^\s*#[^`]*`/.exec(rest)
      if (!quote && comment) { index += comment[0].length; continue }
      variables.add('`…`')
      continue
    }
    if (quote === '"') {
      if (char === '"') quote = ''
      output += char
      continue
    }
    if (char === "'" || char === '"') {
      quote = char
      output += char
      continue
    }
    if (char === '#' && /(?:^|\s)$/.test(output)) {
      const end = rest.indexOf('\n')
      index = end < 0 ? text.length : index + end
      continue
    }
    if (char === '^' && rest[0] === '\n') { output += ' '; index += 1; continue }
    if (char === '\n') {
      if (/^\s*(?:sudo\s+)?(?:docker|podman)\s/.test(rest)) throw new Error(ONE_COMMAND)
      output += ' '
      continue
    }
    if ('&|;<>'.includes(char)) throw new Error(ONE_COMMAND)
    output += char
  }

  if (quote) throw new Error(t('A {quote} is opened but never closed.', { quote }))
  if (variables.size) {
    throw new Error(t('This NAS does not know the value of {variables}. Replace it with the real value first.', { variables: [...variables].join(', ') }))
  }
  return output.trim().replace(/^sudo\s+/, '')
}

interface ServiceShape {
  image?: unknown
  container_name?: unknown
  ports?: unknown
  volumes?: unknown
}

interface ComposeShape {
  services?: Record<string, ServiceShape>
  volumes?: Record<string, { external?: unknown; name?: string } | null>
  [key: string]: unknown
}

function appId(name: string, taken: string[]): string {
  const base = name.toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^[_-]+/, '') || 'app'
  let id = base
  for (let number = 2; taken.includes(id); number += 1) id = `${base}-${number}`
  return id
}

/** `8080` of `8080:80` and `127.0.0.1:8080:80/tcp`: the port behind the Open button. */
function webPort(ports: unknown): string {
  for (const port of Array.isArray(ports) ? ports : []) {
    const match = /^(?:(?:[\d.]+|\[[^\]]+\]):)?(\d+):\d+(?:\/tcp)?$/.exec(String(port))
    if (match) return match[1]
  }
  return ''
}

/** A folder relative to where the command would have been run has no meaning on the NAS. */
function absoluteFolder(path: string, app: string): string {
  const parts: string[] = []
  for (const part of path.split('/')) {
    if (part === '..') parts.pop()
    else if (part && part !== '.') parts.push(part)
  }
  return ['/DATA/AppData', app, ...parts].join('/')
}

export async function composeFromDockerRun(command: string, takenIds: string[] = []): Promise<DockerRunResult> {
  const line = readShellCommand(command)
  if (!/^(?:docker|podman)\s+(?:container\s+)?(?:run|create)\s/.test(`${line} `)) throw new Error(NO_COMMAND)

  const [{ default: composerize }, { parse, stringify }] = await Promise.all([import('composerize'), import('yaml')])
  const text = composerize(line)
  const compose = parse(text) as ComposeShape
  const [serviceName, service] = Object.entries(compose.services ?? {})[0] ?? []
  if (!serviceName || !service || !service.image) throw new Error(t('The command names no image to run.'))

  const notes: string[] = []
  const ignored = [...text.matchAll(/^# (-.*)$/gm)].map((match) => match[1].trim())
  if (ignored.length) notes.push(t('These options have no place in a Compose file and were left out: {ignored}', { ignored: ignored.join(', ') }))

  const title = String(service.container_name ?? serviceName)
  const id = appId(title, takenIds)
  if (id !== appId(title, [])) notes.push(t('An app with this name is installed already, so this one is called {id}.', { id }))

  const moved: string[] = []
  const place = (source: string): string => {
    if (source.startsWith('~')) throw new Error(t('Replace {source} with the full path of a folder, such as /DATA/AppData/{id}.', { source, id }))
    if (!/^\.\.?(?:\/|$)/.test(source)) return source
    const folder = absoluteFolder(source, id)
    moved.push(t('{source} is now {folder}', { source, folder }))
    return folder
  }
  if (Array.isArray(service.volumes)) {
    service.volumes = service.volumes.map((volume: unknown) => {
      if (typeof volume === 'string') {
        const separator = volume.indexOf(':')
        return separator < 0 ? volume : place(volume.slice(0, separator)) + volume.slice(separator)
      }
      const record = volume as { source?: unknown }
      return typeof record?.source === 'string' ? { ...record, source: place(record.source) } : volume
    })
  }
  if (moved.length) notes.push(t('Folders need a full path on the NAS: {moved}.', { moved: moved.join(', ') }))

  // `docker run` creates a volume that does not exist; an external one would stop the installation.
  const volumes = Object.entries(compose.volumes ?? {})
  for (const [name, volume] of volumes) compose.volumes![name] = { name: volume?.name ?? name }
  if (volumes.length) notes.push(t('Uninstalling the app also deletes its Docker volumes: {name}.', { name: volumes.map(([name]) => name).join(', ') }))

  const port = webPort(service.ports)
  const yaml = stringify({
    ...compose,
    name: id,
    'x-casaos': { main: serviceName, title: { en_us: title }, ...(port ? { port_map: port } : {}) },
  }, { lineWidth: 0 })
  return { yaml: yaml.replaceAll(DOLLAR, '$$$$'), notes }
}
