import { computed, ref } from 'vue'

/*
 * Which dashboard cards the owner wants to see. A choice about this screen,
 * so it is kept in this browser only; every card shows until it is hidden.
 */

export const DASHBOARD_CARDS = [
  { id: 'attention', label: 'Needs attention' },
  { id: 'storage', label: 'Storage' },
  { id: 'health', label: 'System health' },
  { id: 'apps', label: 'Favourite apps' },
  { id: 'activity', label: 'Recent activity' },
] as const

export type DashboardCardId = (typeof DASHBOARD_CARDS)[number]['id']
export const DASHBOARD_CARDS_STORAGE_KEY = '6dainas.ui2.dashboard.hidden-cards'

const KNOWN = new Set<string>(DASHBOARD_CARDS.map((card) => card.id))

function load(): DashboardCardId[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(DASHBOARD_CARDS_STORAGE_KEY) || '[]')
    return Array.isArray(stored) ? stored.filter((value): value is DashboardCardId => typeof value === 'string' && KNOWN.has(value)) : []
  } catch {
    return []
  }
}

const hiddenIds = ref<DashboardCardId[]>(load())
const hidden = computed(() => new Set(hiddenIds.value))

function isShown(id: DashboardCardId): boolean {
  return !hidden.value.has(id)
}

function setShown(id: DashboardCardId, shown: boolean): void {
  if (shown === isShown(id)) return
  hiddenIds.value = shown ? hiddenIds.value.filter((value) => value !== id) : [...hiddenIds.value, id]
  try {
    localStorage.setItem(DASHBOARD_CARDS_STORAGE_KEY, JSON.stringify(hiddenIds.value))
  } catch {
    // Private mode or a full store: the choice then lasts for this visit only.
  }
}

export function useDashboardCards() {
  return { cards: DASHBOARD_CARDS, isShown, setShown }
}

/** Reads the store again. For tests, which change localStorage behind the module's back. */
export function reloadDashboardCards(): void {
  hiddenIds.value = load()
}
