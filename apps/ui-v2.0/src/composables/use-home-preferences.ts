import { reactive, readonly } from 'vue'

/*
 * Settings > General > Home: two things the owner can take off the screen.
 * Choices about this screen, so they are kept in this browser only; both
 * show until they are switched off.
 */

export interface HomePreferences {
  /** The Recommended row at the top of the App Store. */
  recommendedApps: boolean
  /** The notice card at the foot of the sidebar. */
  sidebarNotice: boolean
}

export const HOME_PREFERENCES_STORAGE_KEY = '6dainas.ui2.home'
const DEFAULTS: HomePreferences = { recommendedApps: true, sidebarNotice: true }

function load(): HomePreferences {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(HOME_PREFERENCES_STORAGE_KEY) || '{}')
    const record = stored && typeof stored === 'object' ? stored as Record<string, unknown> : {}
    return {
      recommendedApps: typeof record.recommendedApps === 'boolean' ? record.recommendedApps : DEFAULTS.recommendedApps,
      sidebarNotice: typeof record.sidebarNotice === 'boolean' ? record.sidebarNotice : DEFAULTS.sidebarNotice,
    }
  } catch {
    return { ...DEFAULTS }
  }
}

const preferences = reactive<HomePreferences>(load())

function setHomePreference(key: keyof HomePreferences, value: boolean): void {
  if (preferences[key] === value) return
  preferences[key] = value
  try {
    localStorage.setItem(HOME_PREFERENCES_STORAGE_KEY, JSON.stringify(preferences))
  } catch {
    // Private mode or a full store: the choice then lasts for this visit only.
  }
}

export function useHomePreferences() {
  return { preferences: readonly(preferences), setHomePreference }
}

/** Reads the store again. For tests, which change localStorage behind the module's back. */
export function reloadHomePreferences(): void {
  Object.assign(preferences, load())
}
