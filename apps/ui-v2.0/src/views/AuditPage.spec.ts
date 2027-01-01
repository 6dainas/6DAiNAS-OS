import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/services/http'
import AuditPage from './AuditPage.vue'

const api = vi.hoisted(() => ({ apiRequest: vi.fn() }))
vi.mock('@/services/http', async (original) => ({ ...await original<typeof import('@/services/http')>(), ...api }))

const entry = (id: string, more = {}) => ({
  id, time: '2027-01-01T05:00:00Z', user_id: 1, user: 'priya', address: '192.168.1.20', action: 'share.create', target: '/DATA/photos', result: 'ok', ...more,
})
const page = (data: unknown[], more = false) => ({ data, more, retention_days: 365 })

describe('AuditPage', () => {
  beforeEach(() => { api.apiRequest.mockReset() })

  it('says who did what, and how it ended', async () => {
    api.apiRequest.mockResolvedValue(page([
      entry('3'),
      entry('2', { user_id: undefined, user: undefined, action: 'user.login', target: undefined, result: 'refused' }),
      entry('1', { user_id: undefined, user: 'system', action: 'new.thing', result: 'started' }),
    ]))
    const wrapper = mount(AuditPage)
    await flushPromises()
    const rows = wrapper.findAll('tbody tr').map((row) => row.findAll('td').slice(1).map((cell) => cell.text()))
    expect(rows).toEqual([
      ['priya', 'Share folder', '/DATA/photos', '192.168.1.20', 'Done'],
      ['Not signed in', 'Sign-in', '–', '192.168.1.20', 'Refused'],
      ['System', 'new.thing', '/DATA/photos', '192.168.1.20', 'Started'],
    ])
    expect(wrapper.text()).toContain('Kept for 365 days')
    expect(wrapper.text()).not.toContain('Show older entries')
  })

  it('filters on the NAS and adds older entries below', async () => {
    api.apiRequest.mockResolvedValue(page([entry('9')], true))
    const wrapper = mount(AuditPage)
    await flushPromises()
    await wrapper.findAll('select')[0]!.setValue('user.')
    await wrapper.findAll('select')[1]!.setValue('refused')
    await flushPromises()
    expect(api.apiRequest).toHaveBeenLastCalledWith('/v2/audit?action=user.&result=refused')

    api.apiRequest.mockResolvedValue(page([entry('5')]))
    await wrapper.get('.audit-more button').trigger('click')
    await flushPromises()
    expect(api.apiRequest).toHaveBeenLastCalledWith('/v2/audit?action=user.&result=refused&before=9')
    expect(wrapper.findAll('tbody tr')).toHaveLength(2)
    expect(wrapper.find('.audit-more').exists()).toBe(false)
  })

  it('ignores the answer to an older filter', async () => {
    const answers: ((value: unknown) => void)[] = []
    api.apiRequest.mockImplementation(() => new Promise((resolve) => answers.push(resolve)))
    api.apiRequest.mockResolvedValueOnce(page([]))
    const wrapper = mount(AuditPage)
    await flushPromises()
    expect(wrapper.text()).toContain('Nothing recorded yet')
    await wrapper.findAll('select')[0]!.setValue('user.')
    await wrapper.findAll('select')[0]!.setValue('app.')
    answers[1]!(page([entry('2', { target: 'newest' })]))
    answers[0]!(page([entry('1', { target: 'stale' })]))
    await flushPromises()
    expect(wrapper.get('tbody').text()).toContain('newest')
    expect(wrapper.get('tbody').text()).not.toContain('stale')
  })

  it('tells other accounts that it is for administrators', async () => {
    api.apiRequest.mockRejectedValue(new ApiError('Insufficient permissions', 403))
    const wrapper = mount(AuditPage)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Only an administrator')
    expect(wrapper.find('table').exists()).toBe(false)
  })
})
