import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SystemPage from './SystemPage.vue'

const service = vi.hoisted(() => ({
  getLogs: vi.fn(),
  downloadLogArchive: vi.fn(),
  checkSshLogin: vi.fn(),
  terminalSocketUrl: vi.fn(),
  terminalLoginMessage: vi.fn(),
}))

const xterm = vi.hoisted(() => {
  const terminals: { written: string[]; disposed: boolean; dataHandler?: (data: string) => void }[] = []
  class FakeTerminal {
    cols = 100
    rows = 30
    written: string[] = []
    disposed = false
    dataHandler?: (data: string) => void
    constructor() { terminals.push(this) }
    loadAddon() {}
    open() {}
    focus() {}
    write(text: string) { this.written.push(text) }
    onData(handler: (data: string) => void) { this.dataHandler = handler; return { dispose: () => { this.dataHandler = undefined } } }
    dispose() { this.disposed = true }
  }
  class FakeFitAddon { fit() {} }
  return { terminals, FakeTerminal, FakeFitAddon }
})

const appLogs = vi.hoisted(() => ({ getLogs: vi.fn() }))
vi.mock('@/services/apps', () => ({ appsService: appLogs }))
vi.mock('@/composables/use-apps', async () => {
  const { ref } = await import('vue')
  return {
    useApps: () => ({
      snapshot: ref({ apps: [
        { id: 'media', name: 'Media Vault', canManage: true },
        { id: 'legacy', name: 'Legacy Worker', canManage: false },
        { id: 'backup', name: 'Backup Box', canManage: true },
      ] }),
      refreshApps: vi.fn(),
    }),
  }
})

vi.mock('@/services/system', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/services/system')>(),
  systemService: service,
}))

vi.mock('@/utils/xterm-loader', () => ({
  loadXterm: vi.fn(async () => ({ Terminal: xterm.FakeTerminal, FitAddon: xterm.FakeFitAddon })),
}))

class MockWebSocket {
  static CONNECTING = 0
  static OPEN = 1
  static CLOSING = 2
  static CLOSED = 3
  static instances: MockWebSocket[] = []
  readyState = MockWebSocket.CONNECTING
  binaryType = 'blob'
  sent: string[] = []
  closed = false
  onopen: (() => void) | null = null
  onmessage: ((event: { data: unknown }) => void) | null = null
  onerror: (() => void) | null = null
  onclose: (() => void) | null = null
  constructor(public url: string) { MockWebSocket.instances.push(this) }
  send(data: string) { this.sent.push(data) }
  close() { this.closed = true; this.readyState = MockWebSocket.CLOSED }
  open() { this.readyState = MockWebSocket.OPEN; this.onopen?.() }
}

const LOGS = [
  '2026-12-07 INFO gateway started',
  '2026-12-07 ERROR disk sdb not responding',
  '2026-12-07 INFO app-management ready',
].join('\n')

describe('SystemPage', () => {
  beforeEach(() => {
    vi.stubGlobal('WebSocket', MockWebSocket)
    MockWebSocket.instances = []
    xterm.terminals.length = 0
    service.getLogs.mockReset().mockResolvedValue(LOGS)
    service.checkSshLogin.mockReset().mockResolvedValue(undefined)
    service.terminalSocketUrl.mockReset().mockReturnValue('ws://nas/v1/sys/wsssh?cols=100&rows=30')
    service.terminalLoginMessage.mockReset().mockImplementation((c: { username: string, password: string, port: number }) => JSON.stringify({ type: 'login', username: c.username, password: c.password, port: String(c.port) }))
    service.downloadLogArchive.mockReset()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('opens on the system log and switches tabs with accessible tab state', async () => {
    const wrapper = mount(SystemPage, { attachTo: document.body })
    await flushPromises()
    const [logsTab, appsTab, terminalTab] = wrapper.findAll('[role="tab"]')
    expect(wrapper.findAll('[role="tab"]').map((tab) => tab.text())).toEqual(['System logs', 'App logs', 'Terminal'])

    expect(logsTab!.attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#system-panel-logs').isVisible()).toBe(true)
    expect(wrapper.get('#system-panel-terminal').isVisible()).toBe(false)
    expect(service.getLogs).toHaveBeenCalledWith(100)
    expect(appLogs.getLogs).not.toHaveBeenCalled()

    await terminalTab!.trigger('click')
    expect(terminalTab!.attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#system-panel-terminal').isVisible()).toBe(true)

    await terminalTab!.trigger('keydown', { key: 'ArrowLeft' })
    expect(appsTab!.attributes('aria-selected')).toBe('true')
    wrapper.unmount()
  })

  it('filters the system log by the level each line states, with a count on every chip', async () => {
    const wrapper = mount(SystemPage)
    await flushPromises()
    const chips = wrapper.findAll('#system-panel-logs .ui-chips button')
    expect(chips.map((chip) => chip.text())).toEqual(['All levels 3', 'Errors 1', 'Warnings 0', 'Info 2'])

    await chips[1]!.trigger('click')
    expect(wrapper.get('#system-panel-logs [role="log"]').text()).toBe('2026-12-07 ERROR disk sdb not responding')
    await chips[2]!.trigger('click')
    expect(wrapper.get('#system-panel-logs [role="log"]').text()).toBe('No log lines match the filter.')
  })

  it('pauses and resumes the live system log', async () => {
    const wrapper = mount(SystemPage)
    await flushPromises()
    const panel = wrapper.get('#system-panel-logs')
    expect(panel.get('.ui-pill').text()).toBe('● Live')
    await panel.findAll('button').find((item) => item.text().trim() === 'Pause')!.trigger('click')
    expect(panel.get('.ui-pill').text()).toBe('■ Paused')
    expect(panel.findAll('button').some((item) => item.text().trim() === 'Resume')).toBe(true)
  })

  it('reads the log of the chosen app only when the App logs tab is opened', async () => {
    appLogs.getLogs.mockReset().mockResolvedValue('media ready\nmedia scan done')
    const wrapper = mount(SystemPage)
    await flushPromises()
    expect(appLogs.getLogs).not.toHaveBeenCalled()

    await wrapper.get('#system-tab-apps').trigger('click')
    await flushPromises()
    const panel = wrapper.get('#system-panel-apps')
    // only apps 6DAiNAS-OS installed, by name; the first is chosen
    expect(panel.findAll('select[aria-label="App"] option').map((option) => option.text())).toEqual(['Backup Box', 'Media Vault'])
    expect(appLogs.getLogs).toHaveBeenCalledWith('backup', 200)

    await panel.get('select[aria-label="App"]').setValue('media')
    await flushPromises()
    expect(appLogs.getLogs).toHaveBeenLastCalledWith('media', 200)
    expect(panel.get('[role="log"]').text()).toContain('media scan done')
    expect(panel.text()).toContain('2 of 2 lines')
  })

  it('filters log lines and reports the visible count', async () => {
    const wrapper = mount(SystemPage)
    await flushPromises()
    const panel = wrapper.get('#system-panel-logs')

    expect(panel.get('[role="log"]').text()).toContain('gateway started')
    expect(panel.text()).toContain('3 of 3 lines')

    await panel.get('input[type="search"]').setValue('error')

    expect(panel.get('[role="log"]').text()).toBe('2026-12-07 ERROR disk sdb not responding')
    expect(panel.text()).toContain('1 of 3 lines')

    await panel.get('input[type="search"]').setValue('nothing-matches')
    expect(panel.get('[role="log"]').text()).toBe('No log lines match the filter.')
  })

  it('shows a full-access warning and does not keep the SSH password after connecting', async () => {
    const seen: string[] = []
    service.checkSshLogin.mockImplementation(async (credentials: { password: string }) => { seen.push(credentials.password) })
    const wrapper = mount(SystemPage)
    expect(wrapper.text()).toContain('full shell access')

    await wrapper.get('input[name="ssh-username"]').setValue('admin')
    const passwordInput = wrapper.get('input[name="ssh-password"]')
    await passwordInput.setValue('hunter2')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(seen).toEqual(['hunter2'])
    expect(service.checkSshLogin).toHaveBeenCalledWith(expect.objectContaining({ username: 'admin', port: 22 }))
    expect(service.terminalSocketUrl.mock.calls[0]).toHaveLength(1)
    expect(MockWebSocket.instances).toHaveLength(1)
    expect(wrapper.find('input[name="ssh-password"]').exists()).toBe(false)
    expect(wrapper.html()).not.toContain('hunter2')

    const socket = MockWebSocket.instances[0]!
    socket.open()
    expect(JSON.parse(socket.sent[0]!)).toEqual({ type: 'login', username: 'admin', password: 'hunter2', port: '22' })
    const passedCredentials = service.terminalLoginMessage.mock.calls[0]![0] as { password: string }
    expect(passedCredentials.password).toBe('')
    expect(JSON.parse(socket.sent[1]!)).toEqual({ type: 'resize', cols: 100, rows: 30 })
    socket.onmessage?.({ data: 'welcome\r\n' })
    expect(xterm.terminals[0]!.written).toContain('welcome\r\n')
    xterm.terminals[0]!.dataHandler?.('ls\r')
    expect(socket.sent).toContain('ls\r')

    await wrapper.get('.system-terminal-toolbar button').trigger('click')
    expect(socket.closed).toBe(true)
    expect((wrapper.get('input[name="ssh-password"]').element as HTMLInputElement).value).toBe('')
  })

  it('clears the password and shows the backend reason when the SSH check fails', async () => {
    service.checkSshLogin.mockRejectedValueOnce(new Error('Please check if the username and port are correct'))
    const wrapper = mount(SystemPage)

    await wrapper.get('input[name="ssh-username"]').setValue('admin')
    await wrapper.get('input[name="ssh-password"]').setValue('wrong')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('username and port are correct')
    expect((wrapper.get('input[name="ssh-password"]').element as HTMLInputElement).value).toBe('')
    expect(MockWebSocket.instances).toHaveLength(0)
  })

  it('closes the WebSocket and disposes the terminal when the page unmounts', async () => {
    const wrapper = mount(SystemPage)
    await wrapper.get('input[name="ssh-username"]').setValue('admin')
    await wrapper.get('input[name="ssh-password"]').setValue('hunter2')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const socket = MockWebSocket.instances[0]!
    socket.open()

    wrapper.unmount()

    expect(socket.closed).toBe(true)
    expect(socket.onmessage).toBeNull()
    expect(xterm.terminals[0]!.disposed).toBe(true)
  })
})
