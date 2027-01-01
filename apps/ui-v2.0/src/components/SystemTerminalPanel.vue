<script setup lang="ts">
import { t } from '@/i18n'
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { AlertTriangle, LoaderCircle, LogOut, Plug, SquareTerminal } from '@lucide/vue'
import type { Terminal } from '@xterm/xterm'
import type { FitAddon } from '@xterm/addon-fit'
import { isValidSshPort, systemService } from '@/services/system'
import { loadXterm } from '@/utils/xterm-loader'

function themeColor(token: string, fallback: string): string {
  const value = getComputedStyle(document.documentElement).getPropertyValue(token).trim()
  return value || fallback
}

const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })

type TerminalState = 'form' | 'connecting' | 'connected'

// The backend prints this when the remote shell exits (same marker the release UI watches for).
const LOGOUT_MARKER = '\r\n\u001b[?2004l\rlogout\r\n'

const username = ref('')
const password = ref('')
const port = ref<number | ''>(22)
const state = ref<TerminalState>('form')
const formError = ref('')
const sessionNotice = ref('')
const terminalHost = ref<HTMLElement | null>(null)

let socket: WebSocket | null = null
let terminal: Terminal | null = null
let fitAddon: FitAddon | null = null
let resizeObserver: ResizeObserver | null = null
let disposeInput: { dispose(): void } | null = null
const decoder = new TextDecoder()

function sendResize(): void {
  if (!terminal || socket?.readyState !== WebSocket.OPEN) return
  socket.send(JSON.stringify({ type: 'resize', cols: terminal.cols, rows: terminal.rows }))
}

function fitTerminal(): void {
  if (!terminal || !fitAddon) return
  try {
    fitAddon.fit()
    sendResize()
  } catch {
    // The container can be hidden (inactive tab) while a resize is pending; refit on activation.
  }
}

function teardown(): void {
  resizeObserver?.disconnect()
  resizeObserver = null
  disposeInput?.dispose()
  disposeInput = null
  if (socket) {
    socket.onopen = null
    socket.onmessage = null
    socket.onerror = null
    socket.onclose = null
    if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING) socket.close()
    socket = null
  }
  terminal?.dispose()
  terminal = null
  fitAddon = null
}

function disconnect(notice = t('The terminal session was closed.')): void {
  teardown()
  state.value = 'form'
  sessionNotice.value = notice
}

async function connect(): Promise<void> {
  if (state.value !== 'form') return
  formError.value = ''
  sessionNotice.value = ''
  const portNumber = Number(port.value)
  if (!username.value.trim() || !password.value) {
    formError.value = t('Enter the SSH username and password.')
    return
  }
  if (!isValidSshPort(portNumber)) {
    formError.value = t('Enter an SSH port between 1 and 65535.')
    return
  }

  state.value = 'connecting'
  // Take the secret out of reactive state immediately; it only lives in this call's local scope.
  const credentials = { username: username.value.trim(), password: password.value, port: portNumber }
  password.value = ''

  try {
    await systemService.checkSshLogin(credentials)
    const { Terminal: XTerminal, FitAddon: XFitAddon } = await loadXterm()
    state.value = 'connected'
    await nextTick()
    if (!terminalHost.value || state.value !== 'connected') return

    const term = new XTerminal({
      cursorBlink: true,
      cursorStyle: 'underline',
      fontFamily: 'ui-monospace, SFMono-Regular, Consolas, monospace',
      fontSize: 13,
      scrollback: 5000,
      // xterm needs real colours, so they are read from the theme tokens when the terminal opens.
      theme: { background: themeColor('--plain-black', '#07070a'), foreground: themeColor('--text', '#f4f5ff'), cursor: themeColor('--accent', '#f1f3f8') },
    })
    const fit = new XFitAddon()
    term.loadAddon(fit)
    term.open(terminalHost.value)
    terminal = term
    fitAddon = fit
    try { fit.fit() } catch { /* sized on first resize */ }

    const ws = new WebSocket(systemService.terminalSocketUrl({ cols: term.cols, rows: term.rows }))
    ws.binaryType = 'arraybuffer'
    socket = ws

    ws.onopen = () => {
      // The credentials go in the first message, never in the URL; then drop them.
      ws.send(systemService.terminalLoginMessage(credentials))
      credentials.password = ''
      sendResize()
      term.focus()
    }
    ws.onmessage = (event: MessageEvent) => {
      const text = typeof event.data === 'string' ? event.data : decoder.decode(event.data as ArrayBuffer)
      if (text === LOGOUT_MARKER) {
        disconnect(t('You logged out of the SSH session.'))
        return
      }
      term.write(text)
    }
    ws.onerror = () => {
      credentials.password = ''
      sessionNotice.value = t('The terminal connection reported an error.')
    }
    ws.onclose = () => {
      credentials.password = ''
      if (socket === ws) disconnect(t('The terminal connection was closed by the server.'))
    }
    disposeInput = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(data)
    })

    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(() => fitTerminal())
      resizeObserver.observe(terminalHost.value)
    }
  } catch (reason) {
    credentials.password = ''
    teardown()
    state.value = 'form'
    formError.value = reason instanceof Error ? reason.message : t('Unable to start the SSH session.')
  }
}

watch(() => props.active, async (active) => {
  if (!active) return
  await nextTick()
  fitTerminal()
  terminal?.focus()
})

onBeforeUnmount(() => {
  password.value = ''
  teardown()
})

defineExpose({ disconnect })
</script>

<template>
  <section class="system-terminal" aria-labelledby="system-terminal-heading">
    <h2 id="system-terminal-heading" class="sr-only">{{ t('SSH terminal') }}</h2>
    <div class="ui-banner warn" role="note">
      <AlertTriangle :size="15" aria-hidden="true" />
      <span>{{ t('The terminal gives full shell access to this NAS as the account you sign in with. Commands run immediately and can change or delete system data.') }}</span>
    </div>

    <p v-if="sessionNotice" class="ui-banner" role="status">{{ sessionNotice }}</p>

    <form v-if="state !== 'connected'" class="ui-card system-ssh-form" autocomplete="off" @submit.prevent="connect">
      <div class="system-ssh-form-heading">
        <SquareTerminal :size="22" />
        <div><strong>{{ t('Connect over SSH') }}</strong><span>{{ t('Sign in with a local account. The password is sent once and never stored.') }}</span></div>
      </div>
      <label>
        <span>{{ t('Username') }}</span>
        <input v-model="username" name="ssh-username" type="text" autocomplete="username" autocapitalize="off" spellcheck="false" required :disabled="state === 'connecting'">
      </label>
      <label>
        <span>{{ t('Password') }}</span>
        <input v-model="password" name="ssh-password" type="password" autocomplete="current-password" required :disabled="state === 'connecting'">
      </label>
      <label>
        <span>{{ t('Port') }}</span>
        <input v-model.number="port" name="ssh-port" type="number" inputmode="numeric" min="1" max="65535" required :disabled="state === 'connecting'">
      </label>
      <p v-if="formError" class="ui-banner bad" role="alert">{{ formError }}</p>
      <button type="submit" class="ui-button primary" :disabled="state === 'connecting'">
        <LoaderCircle v-if="state === 'connecting'" class="spinning" :size="15" />
        <Plug v-else :size="15" />
        {{ state === 'connecting' ? t('Connecting…') : t('Connect') }}
      </button>
    </form>

    <div v-else class="ui-card system-terminal-session">
      <div class="system-terminal-toolbar">
        <span class="ui-pill ok">{{ t('● Connected as {username}', { username }) }}</span>
        <button class="ui-button" type="button" @click="disconnect(t('You disconnected the terminal session.'))"><LogOut :size="14" aria-hidden="true" /> {{ t('Disconnect') }}</button>
      </div>
      <div ref="terminalHost" class="system-terminal-host" role="application" :aria-label="t('SSH terminal session')" />
    </div>
  </section>
</template>
