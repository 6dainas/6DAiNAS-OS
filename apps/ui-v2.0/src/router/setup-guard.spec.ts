import { describe, expect, it } from 'vitest'
import { setupGuard } from './setup-guard'

const uninitialized = async () => ({ initialized: false, key: 'k' })
const initialized = async () => ({ initialized: true, key: '' })
const unknown = async () => null

describe('setupGuard', () => {
  it('sends every route to the welcome flow while the device has no account', async () => {
    for (const name of ['dashboard', 'login', 'settings', 'files']) {
      await expect(setupGuard({ name }, uninitialized)).resolves.toEqual({ name: 'welcome' })
    }
    await expect(setupGuard({ name: 'welcome' }, uninitialized)).resolves.toBe(true)
  })

  it('sends the welcome route to sign in once the device is set up', async () => {
    await expect(setupGuard({ name: 'welcome' }, initialized)).resolves.toEqual({ name: 'login' })
    await expect(setupGuard({ name: 'dashboard' }, initialized)).resolves.toBe(true)
  })

  it('leaves navigation alone when the status is unknown', async () => {
    await expect(setupGuard({ name: 'dashboard' }, unknown)).resolves.toBe(true)
    await expect(setupGuard({ name: 'welcome' }, unknown)).resolves.toBe(true)
  })
})
