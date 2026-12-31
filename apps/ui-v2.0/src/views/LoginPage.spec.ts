import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import LoginPage from './LoginPage.vue'
import { authService } from '@/services/auth'
import { apiRequest } from '@/services/http'
import { rememberUpdateStarted, updateStartedRecently } from '@/services/update-session'

vi.mock('@/services/auth', () => ({ authService: { login: vi.fn() } }))
vi.mock('@/services/http', () => ({
  apiRequest: vi.fn(),
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number) {
      super(message)
    }
  },
}))

async function render(path = '/login') {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/login', component: LoginPage }, { path: '/', component: { template: '<p>home</p>' } }] })
  await router.push(path)
  const wrapper = mount(LoginPage, { global: { plugins: [router] } })
  await flushPromises()
  return { wrapper, router }
}

describe('LoginPage', () => {
  beforeEach(() => {
    vi.mocked(authService.login).mockReset()
    vi.mocked(apiRequest).mockReset().mockResolvedValue({ data: { initialized: true } })
  })

  it('names the NAS by the address it was opened at', async () => {
    const { wrapper } = await render()
    expect(wrapper.get('h1').text()).toBe('Sign in to this NAS')
    expect(wrapper.get('.login-host').text()).toBe(window.location.host)
  })

  it('says why it opened when the session ended, and names an update as the cause', async () => {
    window.sessionStorage.clear()
    expect((await render()).wrapper.find('.login-notice').exists()).toBe(false)
    expect((await render('/login?reason=expired')).wrapper.get('.login-notice').text()).toContain('Your session ended')

    rememberUpdateStarted()
    vi.mocked(authService.login).mockResolvedValue(undefined as never)
    const { wrapper } = await render('/login?reason=expired')
    expect(wrapper.get('.login-notice').text()).toContain('for the update')
    await wrapper.get('input[autocomplete="username"]').setValue('maya')
    await wrapper.get('input[autocomplete="current-password"]').setValue('secret-pass')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(updateStartedRecently()).toBe(false)
  })

  it('shows and hides the password, and hides it again after signing in', async () => {
    vi.mocked(authService.login).mockResolvedValue(undefined as never)
    const { wrapper, router } = await render()
    const field = wrapper.get('input[autocomplete="current-password"]')
    const toggle = wrapper.get('.password-toggle')
    expect(field.attributes('type')).toBe('password')
    expect(toggle.attributes('aria-label')).toBe('Show password')

    await toggle.trigger('click')
    expect(field.attributes('type')).toBe('text')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    expect(toggle.attributes('aria-label')).toBe('Hide password')

    await wrapper.get('input[autocomplete="username"]').setValue(' maya ')
    await field.setValue('secret-pass')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(authService.login).toHaveBeenCalledWith('maya', 'secret-pass')
    expect(field.attributes('type')).toBe('password')
    expect((field.element as HTMLInputElement).value).toBe('')
    expect(router.currentRoute.value.path).toBe('/')
  })

  it('sends a NAS with no account to setup instead of asking for a password', async () => {
    vi.mocked(apiRequest).mockResolvedValue({ data: { initialized: false } })
    const { wrapper } = await render()
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.get('a').attributes('href')).toBe('/ui-v2/#/welcome')
  })
})
