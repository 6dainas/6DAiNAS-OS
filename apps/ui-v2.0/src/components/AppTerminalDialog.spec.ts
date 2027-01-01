import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ManagedApp } from '@/types/apps'
import AppTerminalDialog from './AppTerminalDialog.vue'

const service = vi.hoisted(() => ({ getContainers: vi.fn(), terminalSocketUrl: vi.fn((id: string) => `ws://nas/${id}`) }))
const term = vi.hoisted(() => ({ onData: undefined as ((data: string) => void) | undefined, onResize: undefined as ((size: object) => void) | undefined, write: vi.fn() }))

vi.mock('@/services/apps', () => ({ appsService: service }))
vi.mock('@/utils/xterm-loader', () => ({
  loadXterm: async () => ({
    FitAddon: class { fit() {} },
    Terminal: class {
      cols = 90
      rows = 20
      loadAddon() {}
      open() {}
      focus() {}
      dispose() {}
      write = term.write
      onData(handler: (data: string) => void) { term.onData = handler }
      onResize(handler: (size: object) => void) { term.onResize = handler }
    },
  }),
}))

class FakeSocket {
  static readonly OPEN = 1
  static all: FakeSocket[] = []
  readyState = 1
  onopen?: () => void
  onmessage?: (event: { data: unknown }) => void
  onclose?: () => void
  send = vi.fn()
  close = vi.fn()
  constructor(readonly url: string) { FakeSocket.all.push(this) }
}

const app = { id: 'media', name: 'Media Vault' } as ManagedApp

describe('AppTerminalDialog', () => {
  beforeEach(() => {
    FakeSocket.all = []
    vi.stubGlobal('WebSocket', FakeSocket)
    service.getContainers.mockReset().mockResolvedValue([
      { id: 'c1', service: 'db', running: true, main: false },
      { id: 'c2', service: 'web', running: true, main: true },
      { id: 'c3', service: 'worker', running: false, main: false },
    ])
  })
  afterEach(() => vi.unstubAllGlobals())

  it('opens the main container, sends what is typed, and switches container', async () => {
    const wrapper = mount(AppTerminalDialog, { props: { app } })
    await vi.waitFor(() => expect(FakeSocket.all).toHaveLength(1))
    const [first] = FakeSocket.all
    expect(first.url).toBe('ws://nas/c2')
    first.onopen?.()
    term.onData?.('ls\r')
    term.onResize?.({ cols: 120, rows: 40 })
    expect(first.send.mock.calls).toEqual([['ls\r'], ['{"type":"resize","cols":120,"rows":40}']])

    await wrapper.get('select').setValue('c1')
    await vi.waitFor(() => expect(FakeSocket.all).toHaveLength(2))
    expect(first.close).toHaveBeenCalled()
    expect(FakeSocket.all[1].url).toBe('ws://nas/c1')
    wrapper.unmount()
    expect(FakeSocket.all[1].close).toHaveBeenCalled()
  })

  it('says when the shell ended and when it never opened', async () => {
    const wrapper = mount(AppTerminalDialog, { props: { app } })
    await vi.waitFor(() => expect(FakeSocket.all).toHaveLength(1))
    FakeSocket.all[0].onopen?.()
    FakeSocket.all[0].onclose?.()
    await flushPromises()
    expect(wrapper.text()).toContain('The shell ended.')
    await wrapper.findAll('button').find((item) => item.text() === 'Connect again')!.trigger('click')
    await vi.waitFor(() => expect(FakeSocket.all).toHaveLength(2))
    FakeSocket.all[1].onclose?.()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Only an admin can use it')
    wrapper.unmount()
  })
})
