<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Archive, Download, Maximize2, Pause, Play, RefreshCw, Search } from '@lucide/vue'
import { LOG_LINE_OPTIONS, systemService } from '@/services/system'
import { logLevel, type LogLevel } from '@/utils/log-level'

const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })

const AUTO_REFRESH_MS = 10_000

const rawLogs = ref('')
const loading = ref(false)
const loaded = ref(false)
const error = ref('')
const query = ref('')
const lineCount = ref<number>(LOG_LINE_OPTIONS[0])
const autoRefresh = ref(true)
const archiveBusy = ref(false)
const archiveError = ref('')
const viewer = ref<HTMLElement | null>(null)
let timer: ReturnType<typeof setInterval> | undefined

const allLines = computed(() => {
  const text = rawLogs.value.replace(/\s+$/, '')
  return text ? text.split(/\r?\n/) : []
})
const level = ref<'all' | LogLevel>('all')
const levelCounts = computed(() => {
  const counts = { all: allLines.value.length, error: 0, warn: 0, info: 0 }
  allLines.value.forEach((line) => {
    const found = logLevel(line)
    if (found) counts[found] += 1
  })
  return counts
})
const levels: Array<{ id: 'all' | LogLevel; name: string }> = [
  { id: 'all', name: 'All levels' },
  { id: 'error', name: 'Errors' },
  { id: 'warn', name: 'Warnings' },
  { id: 'info', name: 'Info' },
]
const filteredLines = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  return allLines.value.filter((line) => (level.value === 'all' || logLevel(line) === level.value)
    && (!term || line.toLocaleLowerCase().includes(term)))
})
const visibleText = computed(() => filteredLines.value.join('\n'))

function scrollToBottom(): void {
  void nextTick(() => {
    const element = viewer.value
    if (element) element.scrollTop = element.scrollHeight
  })
}

async function refresh(): Promise<void> {
  if (loading.value) return
  loading.value = true
  error.value = ''
  const element = viewer.value
  const pinned = !element || element.scrollHeight - element.scrollTop - element.clientHeight < 24
  try {
    rawLogs.value = await systemService.getLogs(lineCount.value)
    loaded.value = true
    if (pinned) scrollToBottom()
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : 'Unable to load the system log.'
  } finally {
    loading.value = false
  }
}

function saveBlob(blob: Blob, fileName: string): void {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  link.rel = 'noopener'
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1_000)
}

function saveView(): void {
  const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
  saveBlob(new Blob([`${visibleText.value}\n`], { type: 'text/plain;charset=utf-8' }), `6dainas-system-${stamp}.log`)
}

async function downloadArchive(): Promise<void> {
  archiveBusy.value = true
  archiveError.value = ''
  try {
    const archive = await systemService.downloadLogArchive()
    saveBlob(archive.blob, archive.fileName)
  } catch (reason) {
    archiveError.value = reason instanceof Error ? reason.message : 'Unable to download the log archive.'
  } finally {
    archiveBusy.value = false
  }
}

/** The log fills the screen; Esc returns. Not every browser allows it, so the button hides when it cannot work. */
const canFullScreen = typeof document !== 'undefined' && typeof document.documentElement.requestFullscreen === 'function'
function fullScreen(): void {
  void viewer.value?.requestFullscreen?.().catch(() => undefined)
}

function syncTimer(): void {
  if (timer) clearInterval(timer)
  timer = undefined
  if (!autoRefresh.value || !props.active) return
  timer = setInterval(() => {
    if (document.visibilityState === 'visible') void refresh()
  }, AUTO_REFRESH_MS)
}

watch(lineCount, () => void refresh())
watch([autoRefresh, () => props.active], syncTimer)
watch(() => props.active, (active) => {
  if (active) {
    void refresh()
    scrollToBottom()
  }
})

onMounted(() => {
  if (props.active) void refresh()
  syncTimer()
})
onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <section class="log-panel" aria-labelledby="system-logs-heading">
    <h2 id="system-logs-heading" class="sr-only">System log</h2>
    <div class="log-toolbar">
      <div class="ui-chips" role="group" aria-label="Level">
        <button v-for="item in levels" :key="item.id" type="button" :aria-pressed="level === item.id" @click="level = item.id">{{ item.name }} {{ levelCounts[item.id] }}</button>
      </div>
      <label class="log-search">
        <Search :size="14" aria-hidden="true" />
        <span class="sr-only">Filter log lines</span>
        <input v-model="query" type="search" placeholder="Filter log lines…">
      </label>
    </div>
    <div class="log-toolbar">
      <span class="ui-pill" :class="autoRefresh ? 'ok' : 'muted'">{{ autoRefresh ? '● Live' : '■ Paused' }}</span>
      <button class="ui-button" type="button" :aria-pressed="!autoRefresh" @click="autoRefresh = !autoRefresh">
        <Pause v-if="autoRefresh" :size="14" aria-hidden="true" /><Play v-else :size="14" aria-hidden="true" /> {{ autoRefresh ? 'Pause' : 'Resume' }}
      </button>
      <button class="ui-button" type="button" :disabled="loading" @click="refresh"><RefreshCw :size="14" :class="{ spinning: loading }" aria-hidden="true" /> Refresh</button>
      <label class="log-lines">
        <span>Lines</span>
        <select v-model.number="lineCount" aria-label="Number of log lines to load">
          <option v-for="option in LOG_LINE_OPTIONS" :key="option" :value="option">{{ option }}</option>
        </select>
      </label>
      <span class="log-spacer"></span>
      <button class="ui-button" type="button" :disabled="!filteredLines.length || !loaded" title="Save the lines shown below as a text file" @click="saveView"><Download :size="14" aria-hidden="true" /> Download</button>
      <button class="ui-button" type="button" :disabled="archiveBusy" title="Download every 6DAiNAS service log as a zip archive" @click="downloadArchive"><Archive :size="14" aria-hidden="true" /> {{ archiveBusy ? 'Preparing…' : 'Download all' }}</button>
      <button v-if="canFullScreen" class="ui-button" type="button" title="The log fills the screen. Esc returns." @click="fullScreen"><Maximize2 :size="14" aria-hidden="true" /> Full screen</button>
    </div>

    <output class="log-count" aria-live="polite">
      <template v-if="loaded">{{ filteredLines.length }} of {{ allLines.length }} lines</template>
      <template v-else-if="loading">Loading system log…</template>
    </output>
    <p v-if="error" class="ui-banner bad" role="alert">{{ error }}</p>
    <p v-if="archiveError" class="ui-banner bad" role="alert">{{ archiveError }}</p>

    <pre
      ref="viewer"
      class="log-view"
      role="log"
      aria-live="off"
      aria-label="System log lines"
      tabindex="0"
    >{{ loaded ? (visibleText || (query || level !== 'all' ? 'No log lines match the filter.' : 'The system log is empty.')) : '' }}</pre>
  </section>
</template>
