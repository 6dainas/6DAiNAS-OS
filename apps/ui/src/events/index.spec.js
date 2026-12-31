import { expect, it, vi } from 'vitest'

const post = vi.hoisted(() => vi.fn())
vi.mock('@/service/service.js', () => ({ api: { post } }))
vi.mock('@/events/message_bus.js', () => ({
	default: { apps_open: async value => ({ name: 'casaos-ui:apps_open', properties: { device_id: 'abc', value } }) },
}))
const { default: messageBus } = await import('./index.js')

it('sends UI events to the message bus of the device only (#41)', async () => {
	vi.useFakeTimers()
	const fetch = vi.fn(async () => ({}))
	vi.stubGlobal('fetch', fetch)
	for (let i = 0; i < 25; i++)
		messageBus('apps_open', 'Jellyfin')
	await vi.advanceTimersByTimeAsync(20000)
	expect(post).toHaveBeenCalledTimes(25)
	expect(post.mock.calls[0][0]).toBe('/v2/message_bus/event/casaos-ui/casaos-ui:apps_open')
	expect(fetch).not.toHaveBeenCalled()
})
