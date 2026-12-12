// Built-in "system" apps shown in the classic dashboard's Apps grid that open
// pages of UI 2.0 (served by the gateway at /ui-v2/, hash router).

export const UI_V2_BASE = '/ui-v2/'

// The Cyber Attack Map lives on UI 2.0's Security page.
export const ATTACK_MAP_APP_NAME = 'Attack Map'
export const ATTACK_MAP_PATH = `${UI_V2_BASE}#/security`

/**
 * @param {string} name built-in app name
 * @returns {string|null} same-origin path the app opens, or null if it isn't a UI 2.0 shortcut
 */
export function uiV2PathFor(name) {
	return name === ATTACK_MAP_APP_NAME ? ATTACK_MAP_PATH : null
}
