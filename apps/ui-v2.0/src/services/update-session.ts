/**
 * An update restarts the user service, whose sign-in keys live in memory
 * only, so everyone is signed out part-way. This remembers, for this browser
 * tab, that the sign-out belongs to an update.
 */
const KEY = '6dainas:update-started'
const MAX_AGE_MS = 30 * 60_000

export function rememberUpdateStarted(): void {
  try {
    window.sessionStorage.setItem(KEY, String(Date.now()))
  } catch {
    // Storage is blocked: the sign-in page shows its general message.
  }
}

export function forgetUpdate(): void {
  try {
    window.sessionStorage.removeItem(KEY)
  } catch {
    // Nothing was stored.
  }
}

export function updateStartedRecently(): boolean {
  try {
    const started = Number(window.sessionStorage.getItem(KEY))
    return started > 0 && Date.now() - started < MAX_AGE_MS
  } catch {
    return false
  }
}
