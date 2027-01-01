<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { AlertTriangle, RefreshCw, X } from '@lucide/vue'
import type { Terminal } from '@xterm/xterm'
import { useModalFocus } from '@/composables/use-modal-focus'
import { appsService } from '@/services/apps'
import type { AppContainer, ManagedApp } from '@/types/apps'
import { loadXterm } from '@/utils/xterm-loader'

/*
 * A shell inside one container of an app (#222). The server lets only admins
 * open it; the session cookie signs the websocket in.
 */

const props = defineProps<{ app: ManagedApp | null }>()
const emit = defineEmits<{ close: [] }>()

type Phase = 'loading' | 'connected' | 'ended' | 'failed'

const dialog = ref<HTMLElement | null>(null)
const host = ref<HTMLElement | null>(null)
const containers = ref<AppContainer[]>([])
const containerId = ref('')
const phase = ref<Phase>('loading')
const error = ref('')

let socket: WebSocket | null = null
let terminal: Terminal | null = null
let observer: ResizeObserver | null = null
/** Each start makes the ones before it stale. */
let attempt = 0

function teardown(): void {
  attempt += 1
  observer?.disconnect()
  observer = null
  const previous = socket
  socket = null
  previous?.close()
  terminal?.dispose()
  terminal = null
}

function color(token: string, fallback: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(token).trim() || fallback
}

async function connect(): Promise<void> {
  teardown()
  const mine = attempt
  const id = containerId.value
  if (!id) return
  error.value = ''
  phase.value = 'loading'
  try {
    const { Terminal: XTerminal, FitAddon } = await loadXterm()
    await nextTick()
    if (mine !== attempt || !host.value) return
    const term = new XTerminal({
      cursorBlink: true,
      fontFamily: 'ui-monospace, SFMono-Regular, Consolas, monospace',
      fontSize: 13,
      scrollback: 5000,
      theme: { background: color('--plain-black', '#07070a'), foreground: color('--text', '#f4f5ff'), cursor: color('--accent', '#f1f3f8') },
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(host.value)
    terminal = term
    const refit = (): void => {
      try { fit.fit() } catch { /* not laid out yet */ }
    }
    refit()

    const ws = new WebSocket(appsService.terminalSocketUrl(id, { cols: term.cols, rows: term.rows }))
    ws.binaryType = 'arraybuffer'
    socket = ws
    let opened = false
    ws.onopen = () => {
      opened = true
      if (socket !== ws) return
      phase.value = 'connected'
      term.focus()
    }
    ws.onmessage = (event: MessageEvent) => {
      term.write(typeof event.data === 'string' ? event.data : new Uint8Array(event.data as ArrayBuffer))
    }
    ws.onclose = () => {
      if (socket !== ws) return
      phase.value = opened ? 'ended' : 'failed'
      if (!opened) error.value = t('The terminal did not open. Only an admin can use it, and the container must be running.')
    }
    term.onData((data) => { if (ws.readyState === WebSocket.OPEN) ws.send(data) })
    term.onResize(({ cols, rows }) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'resize', cols, rows }))
    })
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(refit)
      observer.observe(host.value)
    }
  } catch (reason) {
    if (mine !== attempt) return
    phase.value = 'failed'
    error.value = reason instanceof Error ? reason.message : t('The terminal did not open.')
  }
}

async function load(app: ManagedApp): Promise<void> {
  teardown()
  const mine = attempt
  containers.value = []
  containerId.value = ''
  error.value = ''
  phase.value = 'loading'
  try {
    const found = await appsService.getContainers(app.id)
    if (mine !== attempt) return
    containers.value = found
    const first = found.find((item) => item.main && item.running) ?? found.find((item) => item.running)
    if (!first) throw new Error(t('No container of {name} is running.', { name: app.name }))
    containerId.value = first.id
    await connect()
  } catch (reason) {
    if (mine !== attempt) return
    phase.value = 'failed'
    error.value = reason instanceof Error ? reason.message : t('The containers of this app did not load.')
  }
}

/** Keyed by id: the list behind the dialog makes new objects every 15 seconds. */
watch(() => props.app?.id, () => {
  if (props.app) void load(props.app)
  else teardown()
}, { immediate: true })

useModalFocus(computed(() => Boolean(props.app)), dialog, () => emit('close'), {
  // Esc belongs to the program in the terminal while someone types there.
  canClose: () => !(phase.value === 'connected' && host.value?.contains(document.activeElement)),
  initialFocus: '[data-modal-initial-focus]',
})
onBeforeUnmount(teardown)
</script>

<template>
  <div v-if="app" class="ui-dialog-backdrop" role="presentation">
    <section ref="dialog" class="ui-dialog app-terminal-dialog" role="dialog" aria-modal="true" aria-labelledby="app-terminal-title">
      <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" data-modal-initial-focus @click="emit('close')"><X :size="16" aria-hidden="true" /></button>
      <h2 id="app-terminal-title">{{ t('Terminal · {name}', { name: app.name }) }}</h2>
      <p>{{ t('Commands run inside the container. A mistake can break the app or its data.') }}</p>
      <label v-if="containers.length > 1" class="app-terminal-container">
        <span>{{ t('Container') }}</span>
        <select v-model="containerId" @change="connect">
          <option v-for="item in containers" :key="item.id" :value="item.id" :disabled="!item.running">{{ item.service }}{{ item.running ? '' : ' (stopped)' }}</option>
        </select>
      </label>
      <p v-if="error" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ error }}</p>
      <div ref="host" class="app-terminal-host" role="application" :aria-label="t('Terminal in {name}', { name: app.name })" />
      <p class="ui-hint" role="status">{{ phase === 'loading' ? t('Connecting…') : phase === 'connected' ? t('Connected. Type exit to leave the terminal.') : phase === 'ended' ? t('The shell ended.') : '' }}</p>
      <div class="ui-dialog-actions">
        <button v-if="phase === 'ended' || phase === 'failed'" class="ui-button" type="button" @click="containerId ? connect() : load(app)"><RefreshCw :size="14" aria-hidden="true" /> {{ t('Connect again') }}</button>
        <button class="ui-button primary" type="button" @click="emit('close')">{{ t('Close') }}</button>
      </div>
    </section>
  </div>
</template>
