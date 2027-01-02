import { ModalProgrammatic as Modal, ToastProgrammatic as Toast } from 'buefy'
import i18n from '@/plugins/i18n'

const RELOADED_AT = 'panel_reloaded_at'
let opening = false

/**
 * Loads the code of a panel that isn't part of the home page's download.
 *
 * After a 6DAiNAS update, a tab that was open before it asks for files that
 * no longer exist. Reloading the page gets the new version, so that is done
 * once; if it still fails (the NAS is off, say) the person is told.
 * @param {() => Promise<{default: object}>} load e.g. () => import('./X.vue')
 * @returns {Promise<object>} the component
 */
export async function loadPanel(load) {
	try {
		return (await load()).default
	} catch (error) {
		if (Date.now() - Number(sessionStorage.getItem(RELOADED_AT) || 0) > 60000) {
			sessionStorage.setItem(RELOADED_AT, String(Date.now()))
			window.location.reload()
		} else {
			Toast.open({ message: i18n.t('The request failed. Check the connection to your device and try again.'), type: 'is-danger' })
		}
		throw error
	}
}

/**
 * Loads a panel and opens it as a Buefy modal. Clicks while it is loading are
 * ignored, so a double click doesn't open it twice.
 * @param {() => Promise<{default: object}>} load
 * @param {object} options the options of $buefy.modal.open, without component
 */
export async function openPanel(load, options) {
	if (opening)
		return
	opening = true
	try {
		Modal.open({ ...options, component: await loadPanel(load) })
	} catch (error) {
		console.error(error)
	} finally {
		opening = false
	}
}
