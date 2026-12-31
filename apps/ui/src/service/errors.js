import i18n from '../plugins/i18n'

/**
 * The server's message for a failed request, or a general one when there is
 * none: no response at all (server down, no network), or a body that isn't
 * the API's (the gateway answers 502 without one when a service is down).
 * @param {*} error what the request was rejected with
 * @param {string[]} fields the response fields to look in, in order
 */
export function apiErrorMessage(error, fields = ['message']) {
	const body = error?.response?.data
	const field = fields.find(name => typeof body?.[name] === 'string' && body[name])
	return field ? body[field] : i18n.t('The request failed. Check the connection to your device and try again.')
}
