import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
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
    appLogs.getLogs.mockReset().mockResolvedValue('')
    service.checkSshLogin.mockReset().mockResolvedValue(undefined)
    service.terminalSocketUrl.mockReset().mockReturnValue('ws://nas/v1/sys/wsssh?cols=100&rows=30')
    service.terminalLoginMessage.mockReset().mockImplementation((c: { username: string, password: string, port: number }) => JSON.stringify({ type: 'login', username: c.username, password: c.password, port: String(c.port) }))
    service.downloadLogArchive.mockReset()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('opens the tab the address names, and keeps the address in step', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/system', component: SystemPage }] })
    await router.push('/system?tab=terminal')
    const wrapper = mount(SystemPage, { global: { plugins: [router] }, attachTo: document.body })
    await flushPromises()
    expect(wrapper.get('#system-tab-terminal').attributes('aria-selected')).toBe('true')
    expect(wrapper.get('#system-panel-terminal').isVisible()).toBe(true)

    await wrapper.get('#system-tab-logs').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('logs')

    await router.push('/system?tab=apps')
    await flushPromises()
    expect(wrapper.get('#system-tab-apps').attributes('aria-selected')).toBe('true')
    wrapper.unmount()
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

  it('sets the time, level and service of a service line apart, and marks the level in any other line', async () => {
    service.getLogs.mockResolvedValue([
      '2026-12-07T09:39:47.771+0530\terror\tBan 203.0.113.7 after 5 failed SSH logins\t{"service": "fail2ban"}',
      '2026-12-07 WARN rule set is 2 days old',
      'plain line without a level',
    ].join('\n'))
    const wrapper = mount(SystemPage)
    await flushPromises()
    const lines = wrapper.findAll('#system-panel-logs .log-line')

    expect(lines.map((line) => line.text())).toEqual([
      '2026-12-07 09:39:47 ERROR fail2ban  Ban 203.0.113.7 after 5 failed SSH logins',
      '2026-12-07 WARN rule set is 2 days old',
      'plain line without a level',
    ])
    expect(lines[0]!.get('.log-time').attributes('title')).toBe('2026-12-07T09:39:47.771+0530')
    expect(lines[0]!.get('.log-level').classes()).toContain('error')
    expect(lines[0]!.get('.log-source').text()).toBe('fail2ban')
    expect(lines[1]!.get('.log-level').classes()).toContain('warn')
    expect(lines[2]!.find('.log-level').exists()).toBe(false)
  })

  it('offers the lines shown or every service log from one Download button', async () => {
    service.downloadLogArchive.mockResolvedValue({ blob: new Blob(['zip']), fileName: 'logs.zip' })
    // jsdom has no object URLs and does not download: stand in for both, for this test only.
    const objectUrls = URL as unknown as { createObjectURL?: unknown; revokeObjectURL?: unknown }
    objectUrls.createObjectURL = vi.fn(() => 'blob:log-archive')
    objectUrls.revokeObjectURL = vi.fn()
    const saved = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const wrapper = mount(SystemPage, { attachTo: document.body })
    await flushPromises()
    const panel = wrapper.get('#system-panel-logs')
    const button = panel.get('.ui-menu-anchor > button')

    expect(panel.find('[role="menu"]').exists()).toBe(false)
    await button.trigger('click')
    expect(button.attributes('aria-expanded')).toBe('true')
    expect(panel.findAll('[role="menuitem"]').map((item) => item.text())).toEqual(['The lines showntext file', 'Every service logzip archive'])

    // A click elsewhere closes the menu without downloading.
    document.body.click()
    await flushPromises()
    expect(panel.find('[role="menu"]').exists()).toBe(false)
    expect(service.downloadLogArchive).not.toHaveBeenCalled()

    await button.trigger('click')
    await panel.findAll('[role="menuitem"]')[1]!.trigger('click')
    await flushPromises()
    expect(service.downloadLogArchive).toHaveBeenCalledTimes(1)
    expect(saved).toHaveBeenCalledTimes(1)
    expect(panel.find('[role="menu"]').exists()).toBe(false)
    wrapper.unmount()
    saved.mockRestore()
    delete objectUrls.createObjectURL
    delete objectUrls.revokeObjectURL
  })

  it('pauses and resumes the live system log', async () => {
    const wrapper = mount(SystemPage)
    await flushPromises()
    const panel = wrapper.get('#system-panel-logs')
    expect(panel.get('.ui-pill').text()).toBe('● Live')
    await panel.findAll('button').find((item) => item.text().trim() === 'Pause')!.trigger('click')
    expect(panel.get('.ui-pill').text()).toBe('■ Paused')
    expect(panel.findAll('button').some((item) => item.text().trim() === 'Resume')).toBe(true)

    // Resuming reads the log at once: what was written during the pause shows without waiting.
    const reads = service.getLogs.mock.calls.length
    await panel.findAll('button').find((item) => item.text().trim() === 'Resume')!.trigger('click')
    await flushPromises()
    expect(service.getLogs.mock.calls.length).toBe(reads + 1)
    expect(panel.get('.ui-pill').text()).toBe('● Live')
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

    // The same level chips as the system log: a line counts only when it states a level.
    appLogs.getLogs.mockResolvedValue('INFO scan started\nWARN 2 items had no metadata\nlistening on :8096')
    await panel.findAll('button').find((item) => item.text().trim() === 'Reload')!.trigger('click')
    await flushPromises()
    const chips = panel.findAll('.ui-chips button')
    expect(chips.map((chip) => chip.text())).toEqual(['All levels 3', 'Errors 0', 'Warnings 1', 'Info 1'])
    await chips[2]!.trigger('click')
    expect(panel.get('[role="log"]').text()).toBe('WARN 2 items had no metadata')
    expect(panel.text()).toContain('1 of 3 lines')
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
