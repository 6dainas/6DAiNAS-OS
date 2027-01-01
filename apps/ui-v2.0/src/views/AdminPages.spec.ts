import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import InvitationsPage from './InvitationsPage.vue'
import InvitePage from './InvitePage.vue'
import SessionsPage from './SessionsPage.vue'
import UsersPage from './UsersPage.vue'
import { adminService, type Account } from '@/services/admin'
import { authService } from '@/services/auth'
import { ApiError } from '@/services/http'

vi.mock('@/services/admin', () => ({
  adminService: {
    accounts: vi.fn(), changeAccess: vi.fn(), resetPassword: vi.fn(), deleteAccount: vi.fn(), sessions: vi.fn(), revokeSession: vi.fn(),
    invitations: vi.fn(), invite: vi.fn(), renewInvitation: vi.fn(), revokeInvitation: vi.fn(), previewInvitation: vi.fn(), acceptInvitation: vi.fn(),
  },
}))
const service = vi.mocked(adminService)

const account = (id: number, username: string, more: Partial<Account> = {}): Account => ({
  id, username, role: 'member', status: 'active', created_at: '2027-01-01T00:00:00Z', sessions: 0, you: false, can_change: true, ...more,
})
const button = (wrapper: ReturnType<typeof mount>, text: string) => wrapper.findAll('button').find((item) => item.text() === text)!

beforeEach(() => {
  vi.resetAllMocks()
  service.accounts.mockResolvedValue([account(1, 'maya', { role: 'owner', you: true, can_change: false }), account(2, 'ravi')])
  service.invitations.mockResolvedValue([])
})

describe('users', () => {
  it('offers changes only for the accounts that may be changed', async () => {
    const wrapper = mount(UsersPage)
    await flushPromises()
    const [mine, other] = wrapper.findAll('tbody tr')
    expect(mine!.find('select').exists()).toBe(false)
    expect(mine!.findAll('button')).toHaveLength(0)
    expect(other!.findAll('button').map((item) => item.text())).toEqual(['Suspend', 'Reset password', 'Delete'])
  })

  it('asks before it changes a role, and shows why the NAS refused', async () => {
    const wrapper = mount(UsersPage)
    await flushPromises()
    await wrapper.get('select').setValue('admin')
    expect(service.changeAccess).not.toHaveBeenCalled()
    expect(wrapper.get('[role="dialog"]').text()).toContain('From Member to Admin')
    service.changeAccess.mockRejectedValueOnce(new ApiError('Only an owner can do that.', 403))
    await button(wrapper, 'Change role').trigger('click')
    await flushPromises()
    expect(service.changeAccess).toHaveBeenCalledWith(2, { role: 'admin' })
    expect(wrapper.get('[role="alert"]').text()).toContain('Only an owner can do that.')
    expect(wrapper.get('select').element.value).toBe('member')
  })

  it('shows a new password once', async () => {
    service.resetPassword.mockResolvedValue({ username: 'ravi', password: 'Xy12' })
    const wrapper = mount(UsersPage)
    await flushPromises()
    await button(wrapper, 'Reset password').trigger('click')
    await wrapper.get('[role="dialog"] .danger').trigger('click')
    await flushPromises()
    expect(wrapper.get('.admin-secret').text()).toBe('Xy12')
    await button(wrapper, 'Done').trigger('click')
    expect(wrapper.text()).not.toContain('Xy12')
  })
})

describe('invitations', () => {
  it('makes a link and a QR code', async () => {
    service.invite.mockResolvedValue({ data: {} as never, token: 'tok' })
    const wrapper = mount(InvitationsPage)
    await flushPromises()
    await button(wrapper, 'Invite someone').trigger('click')
    await wrapper.get('#invite-note').setValue('Ravi')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(service.invite).toHaveBeenCalledWith({ note: 'Ravi', role: 'member', hours: 168 })
    expect(wrapper.get('.admin-secret').text()).toMatch(/#\/invite\/tok$/)
    expect(wrapper.get('.qr-code path').attributes('d')).toContain('M')
  })

  it('keeps the form open when the NAS says no', async () => {
    service.invite.mockRejectedValue(new ApiError('Try again in an hour.', 429))
    const wrapper = mount(InvitationsPage)
    await flushPromises()
    await button(wrapper, 'Invite someone').trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.get('[role="dialog"] [role="alert"]').text()).toContain('Try again in an hour.')
  })
})

describe('sessions', () => {
  it('can’t end the session in use', async () => {
    const session = { user_id: 1, username: 'maya', address: '10.0.0.2', client: 'curl/8', signed_in_at: '2027-01-01T00:00:00Z', last_seen_at: '2027-01-01T00:00:00Z' }
    service.sessions.mockResolvedValue([{ ...session, id: 'a', current: true, can_revoke: false }, { ...session, id: 'b', current: false, can_revoke: true }])
    const wrapper = mount(SessionsPage)
    await flushPromises()
    expect(wrapper.findAll('tbody button')).toHaveLength(1)
    await wrapper.get('tbody button').trigger('click')
    expect(service.revokeSession).toHaveBeenCalledWith('b')
  })
})

describe('accepting an invitation', () => {
  async function open() {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/invite/:token', name: 'invite', component: InvitePage }, { path: '/', name: 'dashboard', component: { template: '<p />' } }] })
    await router.push('/invite/tok')
    const wrapper = mount(InvitePage, { global: { plugins: [router] } })
    await flushPromises()
    return { wrapper, router }
  }

  it('makes the account and signs in', async () => {
    service.previewInvitation.mockResolvedValue({ role: 'member', invited_by: 'Maya', expires_at: '2027-01-08T00:00:00Z' })
    const login = vi.spyOn(authService, 'login').mockResolvedValue({ id: 3, username: 'ravi' })
    const { wrapper, router } = await open()
    expect(wrapper.text()).toContain('Maya invited you to this NAS as Member')
    await wrapper.get('form').trigger('submit')
    expect(service.acceptInvitation).not.toHaveBeenCalled()
    await wrapper.get('[name="username"]').setValue('ravi')
    await wrapper.get('[name="new-password"]').setValue('a long password')
    await wrapper.get('[name="confirm-password"]').setValue('a long password')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(service.acceptInvitation).toHaveBeenCalledWith('tok', 'ravi', 'a long password')
    expect(login).toHaveBeenCalledWith('ravi', 'a long password')
    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('says when the link no longer works', async () => {
    service.previewInvitation.mockRejectedValue(new ApiError('This invitation no longer works.', 404))
    const { wrapper } = await open()
    expect(wrapper.find('form').exists()).toBe(false)
    expect(wrapper.text()).toContain('This invitation no longer works.')
  })
})
