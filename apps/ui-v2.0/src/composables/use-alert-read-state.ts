import { computed, ref } from 'vue'

/*
 * Which alerts this browser has already seen. The NAS does not record
 * "read", so it is kept here: an alert is unread until it is opened or
 * marked, on this browser only.
 */

export const ALERT_READ_STORAGE_KEY = '6dainas.ui2.alerts.read'
const MAX_REMEMBERED = 500
/** Ids of alerts derived from the current state ("the CPU is hot right now"), as the alerts service names them. */
const CURRENT_PREFIX = 'current-'

function load(): string[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(ALERT_READ_STORAGE_KEY) || '[]')
    return Array.isArray(stored) ? stored.filter((value): value is string => typeof value === 'string').slice(-MAX_REMEMBERED) : []
  } catch {
    return []
  }
}

const readIds = ref<string[]>(load())

function save(): void {
  try {
    localStorage.setItem(ALERT_READ_STORAGE_KEY, JSON.stringify(readIds.value))
  } catch {
    // Private mode or a full store: the marks then last for this visit only.
  }
}

const readSet = computed(() => new Set(readIds.value))

function isRead(id: string): boolean {
  return readSet.value.has(id)
}

function markRead(ids: string | string[]): void {
  const fresh = [...new Set(Array.isArray(ids) ? ids : [ids])].filter((id) => id && !readSet.value.has(id))
  if (!fresh.length) return
  readIds.value = [...readIds.value, ...fresh].slice(-MAX_REMEMBERED)
  save()
}

function unreadOf<T extends { id: string }>(alerts: readonly T[]): T[] {
  return alerts.filter((alert) => !readSet.value.has(alert.id))
}

/**
 * A current-state alert keeps one id for as long as the NAS reports it.
 * When it clears, forget that it was read, so that it is new again if the
 * problem comes back. Only when every source answered: a source that is
 * down must not look like a problem that went away.
 */
function forgetCleared(presentIds: readonly string[], complete: boolean): void {
  if (!complete) return
  const present = new Set(presentIds)
  const kept = readIds.value.filter((id) => !id.startsWith(CURRENT_PREFIX) || present.has(id))
  if (kept.length === readIds.value.length) return
  readIds.value = kept
  save()
}

export function useAlertReadState() {
  return { isRead, markRead, unreadOf, forgetCleared }
}

/** Reads the store again. For tests, which change localStorage behind the module's back. */
export function reloadAlertReadState(): void {
  readIds.value = load()
}
