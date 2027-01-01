import { t } from '@/i18n'

const NAMES: Record<string, string> = {
  up: t('Up'),
  down: t('Down'),
  running: t('Running'),
  active: t('Active'),
  exited: t('Exited'),
  stopped: t('Stopped'),
  restarting: t('Restarting'),
  paused: t('Paused'),
  created: t('Created'),
  dead: t('Dead'),
  unknown: t('Unknown'),
}

/** How a state reported by the NAS, such as `running`, is shown. One that is not known here keeps its word. */
export function stateName(state: string): string {
  const key = state.trim().toLowerCase() || 'unknown'
  return Object.hasOwn(NAMES, key) ? NAMES[key] : state.charAt(0).toUpperCase() + state.slice(1)
}
