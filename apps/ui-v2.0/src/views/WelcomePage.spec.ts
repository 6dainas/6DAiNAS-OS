import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import WelcomePage from './WelcomePage.vue'
import { authService } from '@/services/auth'
import { cachedSetupStatus, markSetupComplete, refreshSetupStatus, registerFirstAccount } from '@/services/setup'

vi.mock('@/services/auth', () => ({ authService: { login: vi.fn() } }))
vi.mock('@/services/setup', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/setup')>(),
  cachedSetupStatus: vi.fn(),
  refreshSetupStatus: vi.fn(),
  registerFirstAccount: vi.fn(),
  markSetupComplete: vi.fn(),
}))

const Stub = { template: '<div />' }

async function mountWelcome() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/welcome', name: 'welcome', component: WelcomePage },
      { path: '/login', name: 'login', component: Stub },
      { path: '/', name: 'dashboard', component: Stub },
    ],
  })
  await router.push('/welcome')
  await router.isReady()
  const wrapper = mount(WelcomePage, { global: { plugins: [router] }, attachTo: document.body })
  await flushPromises()
  return { wrapper, router }
}

async function fillAccount(wrapper: Awaited<ReturnType<typeof mountWelcome>>['wrapper'], password = 'long-enough-1', confirmation = password) {
  await wrapper.get('input[name="username"]').setValue('owner')
  await wrapper.get('input[name="new-password"]').setValue(password)
  await wrapper.get('input[name="confirm-password"]').setValue(confirmation)
}

describe('WelcomePage', () => {
  beforeEach(() => {
    vi.mocked(cachedSetupStatus).mockReset().mockResolvedValue({ initialized: false, key: 'setup-key' })
    vi.mocked(refreshSetupStatus).mockReset().mockResolvedValue({ initialized: false, key: 'fresh-key' })
    vi.mocked(registerFirstAccount).mockReset()
    vi.mocked(markSetupComplete).mockReset()
    vi.mocked(authService.login).mockReset()
  })

  it('greets first and opens the account form from Get started', async () => {
    const { wrapper } = await mountWelcome()
    expect(wrapper.get('h1').text()).toBe('Welcome to 6DAiNAS-OS')

    await wrapper.get('button.login-submit').trigger('click')
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('Create your account')
    expect(document.activeElement).toBe(wrapper.get('input[name="username"]').element)
    wrapper.unmount()
  })

  it('redirects to sign in when the device is already set up', async () => {
    vi.mocked(cachedSetupStatus).mockResolvedValue({ initialized: true, key: '' })
    const { wrapper, router } = await mountWelcome()
    expect(router.currentRoute.value.name).toBe('login')
    wrapper.unmount()
  })

  it('announces validation errors and does not register', async () => {
    const { wrapper } = await mountWelcome()
    await wrapper.get('button.login-submit').trigger('click')
    await flushPromises()
    await fillAccount(wrapper, 'short', 'shorter')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    const alerts = wrapper.findAll('[role="alert"]').map((alert) => alert.text())
    expect(alerts).toEqual(expect.arrayContaining(['Use at least 8 characters.', 'The passwords do not match.']))
    expect(wrapper.get('input[name="new-password"]').attributes('aria-invalid')).toBe('true')
    expect(registerFirstAccount).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('toggles password visibility with a named button', async () => {
    const { wrapper } = await mountWelcome()
    await wrapper.get('button.login-submit').trigger('click')
    await flushPromises()
    const toggle = wrapper.get('button[aria-label="Show password"]')
    await toggle.trigger('click')
    expect(wrapper.get('input[name="new-password"]').attributes('type')).toBe('text')
    expect(wrapper.get('button[aria-label="Hide password"]').attributes('aria-pressed')).toBe('true')
    wrapper.unmount()
  })

  it('creates the account with the setup key, signs in and opens the dashboard', async () => {
    vi.mocked(registerFirstAccount).mockResolvedValue()
    vi.mocked(authService.login).mockResolvedValue({ id: 1, username: 'owner' })
    const { wrapper, router } = await mountWelcome()
    await wrapper.get('button.login-submit').trigger('click')
    await flushPromises()
    await fillAccount(wrapper)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(registerFirstAccount).toHaveBeenCalledWith('owner', 'long-enough-1', 'setup-key')
    expect(markSetupComplete).toHaveBeenCalled()
    expect(authService.login).toHaveBeenCalledWith('owner', 'long-enough-1')
    expect(router.currentRoute.value.name).toBe('dashboard')
    wrapper.unmount()
  })

  it('shows the failure and fetches a fresh key for the next attempt', async () => {
    vi.mocked(registerFirstAccount).mockRejectedValueOnce(new Error('The setup session expired. Try again.')).mockResolvedValueOnce()
    vi.mocked(authService.login).mockResolvedValue({ id: 1, username: 'owner' })
    const { wrapper } = await mountWelcome()
    await wrapper.get('button.login-submit').trigger('click')
    await flushPromises()
    await fillAccount(wrapper)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.welcome-form-error').attributes('role')).toBe('alert')
    expect(wrapper.text()).toContain('setup session expired')

    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(registerFirstAccount).toHaveBeenLastCalledWith('owner', 'long-enough-1', 'fresh-key')
    wrapper.unmount()
  })
})
