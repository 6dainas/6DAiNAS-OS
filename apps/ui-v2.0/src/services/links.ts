import { ApiError, apiRequest } from './http'
import { t } from '@/i18n'

/**
 * Links to other web pages, kept per account (#225). The classic home screen
 * reads and writes the same list, so its fields keep their names, and fields
 * this UI does not know are written back as they were.
 */

const LINKS_PATH = '/v1/users/current/custom/link'

export interface AppLink {
  name: string
  /** Undefined when the saved address is not an http or https one. */
  url?: string
  /** The address as it was saved. */
  address: string
  iconUrl?: string
}

interface StoredLink {
  name?: unknown
  hostname?: unknown
  icon?: unknown
  app_type?: unknown
  status?: unknown
  [key: string]: unknown
}

export interface LinksService {
  list(): Promise<AppLink[]>
  /** Adds a link, or changes the one called `previousName`. */
  save(link: { name: string; address: string; icon: string }, previousName?: string): Promise<AppLink[]>
  remove(name: string): Promise<AppLink[]>
}

/** The address when it is a complete http or https one, else undefined. */
export function webAddress(value: string): string | undefined {
  try {
    const url = new URL(value.trim())
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.hostname ? url.href : undefined
  } catch {
    return undefined
  }
}

/** Old releases saved a link as type, host and state. */
function currentShape(link: StoredLink): StoredLink {
  if (!link.type) return link
  const { type, host, state, custom_id: _customId, ...rest } = link
  return { ...rest, app_type: type, hostname: host, status: state }
}

async function readStored(): Promise<StoredLink[]> {
  const response = await apiRequest<{ data?: unknown }>(LINKS_PATH)
  let data = response?.data
  if (typeof data === 'string' && data.trim()) {
    try { data = JSON.parse(data) } catch { /* handled below */ }
  }
  if (data === undefined || data === null || data === '') return []
  // Writing over a list that can't be read would lose it.
  if (!Array.isArray(data)) throw new ApiError(t('The saved links can’t be read.'), 502)
  return data.filter((item): item is StoredLink => Boolean(item) && typeof item === 'object').map(currentShape)
}

function toLinks(stored: StoredLink[]): AppLink[] {
  const links = new Map<string, AppLink>()
  for (const item of stored) {
    const name = typeof item.name === 'string' ? item.name : ''
    if (!name || links.has(name)) continue
    const address = typeof item.hostname === 'string' ? item.hostname : ''
    links.set(name, { name, address, url: webAddress(address), iconUrl: typeof item.icon === 'string' ? webAddress(item.icon) : undefined })
  }
  return [...links.values()].sort((left, right) => left.name.localeCompare(right.name))
}

async function writeStored(stored: StoredLink[]): Promise<AppLink[]> {
  await apiRequest(LINKS_PATH, { method: 'POST', body: JSON.stringify(stored) })
  return toLinks(stored)
}

class LiveLinksService implements LinksService {
  async list(): Promise<AppLink[]> {
    return toLinks(await readStored())
  }

  async save(link: { name: string; address: string; icon: string }, previousName?: string): Promise<AppLink[]> {
    const name = link.name.trim()
    const icon = link.icon.trim()
    if (!name) throw new ApiError(t('Give the link a name.'), 400)
    const url = webAddress(link.address)
    if (!url) throw new ApiError(t('Enter a complete address that starts with http:// or https://.'), 400)
    if (icon && !webAddress(icon)) throw new ApiError(t('The icon address must start with http:// or https://.'), 400)

    const stored = await readStored()
    // The classic UI tells links apart by name alone.
    if (name !== previousName && stored.some((item) => item.name === name)) throw new ApiError(t('There is already a link called {name}.', { name }), 409)
    const next: StoredLink = { name, hostname: link.address.trim(), icon, app_type: 'LinkApp', status: 'running' }
    const index = previousName === undefined ? -1 : stored.findIndex((item) => item.name === previousName)
    if (index < 0) return writeStored([...stored, next])
    return writeStored(stored.map((item, position) => (position === index ? { ...item, ...next } : item)))
  }

  async remove(name: string): Promise<AppLink[]> {
    return writeStored((await readStored()).filter((item) => item.name !== name))
  }
}

export const linksService: LinksService = new LiveLinksService()
