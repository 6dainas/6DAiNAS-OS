import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import AlertDeliveryCard from './AlertDeliveryCard.vue'
import { apiRequest, ApiError } from '@/services/http'

vi.mock('@/services/http', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/http')>(),
  apiRequest: vi.fn(),
}))

const idle = { last_sent_at: null, last_error: '', last_error_at: null }
function answer(changes: Record<string, unknown> = {}) {
  return {
    success: 200,
    data: {
      include_warnings: false,
      webhook: { enabled: false, url: '' },
      email: { enabled: false, host: 'mail.example.com', port: 587, security: 'starttls', username: 'nas', from: 'nas@example.com', to: ['a@example.com'] },
      email_password_set: true,
      status: { webhook: idle, email: idle },
      ...changes,
    },
  }
}

describe('AlertDeliveryCard', () => {
  const request = vi.mocked(apiRequest)
  beforeEach(() => {
    request.mockReset().mockResolvedValue(answer())
  })

  async function open() {
    const wrapper = mount(AlertDeliveryCard)
    await flushPromises()
    return wrapper
  }

  it('saves what was typed, and sends a test only with saved settings', async () => {
    const wrapper = await open()
    expect(wrapper.get('#alert-email-password-help').text()).toContain('A password is saved')
    expect(wrapper.get('button[type="submit"]').attributes('disabled')).toBeDefined()

    await wrapper.get('#alert-webhook-url').setValue('https://hooks.example.com/x')
    await wrapper.get('[role="switch"][aria-labelledby="alert-webhook"]').trigger('click')
    await wrapper.get('#alert-email-to').setValue('a@example.com; b@example.com')
    await wrapper.get('#alert-email-security').setValue('tls')
    expect(wrapper.get('[data-action="test-webhook"]').attributes('disabled')).toBeDefined()

    request.mockResolvedValue(answer({ webhook: { enabled: true, url: 'https://hooks.example.com/x' } }))
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const [path, options] = request.mock.calls[1]
    expect([path, options?.method]).toEqual(['/v1/users/alerts/settings', 'PUT'])
    expect(JSON.parse(String(options?.body))).toMatchObject({
      webhook: { enabled: true, url: 'https://hooks.example.com/x' },
      email: { to: ['a@example.com', 'b@example.com'], security: 'tls', port: 465, password: '' },
    })
    expect(wrapper.text()).toContain('Saved.')

    await wrapper.get('[data-action="test-webhook"]').trigger('click')
    await flushPromises()
    expect(request.mock.calls[2][0]).toBe('/v1/users/alerts/test/webhook')
    expect(wrapper.text()).toContain('The webhook accepted the test alert.')
  })

  it('shows the last failure, and why a test or a load failed', async () => {
    request.mockResolvedValue(answer({ status: { webhook: { ...idle, last_error: 'the webhook answered 500', last_error_at: '2027-01-01T00:00:00Z' }, email: idle } }))
    const wrapper = await open()
    expect(wrapper.text()).toContain('the webhook answered 500')
    request.mockRejectedValue(new ApiError('signing in to the mail server: 535', 422))
    await wrapper.get('[data-action="test-email"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe('Test failed. Signing in to the mail server: 535.')

    const failed = await open()
    expect(failed.get('[role="alert"]').text()).toContain('Try again')
  })
})
