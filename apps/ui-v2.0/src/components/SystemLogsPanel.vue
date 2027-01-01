<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChevronDown, Download, Maximize2, Pause, Play, Search } from '@lucide/vue'
import LogLines from './LogLines.vue'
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
const downloadOpen = ref(false)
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
  { id: 'all', name: t('All levels') },
  { id: 'error', name: t('Errors') },
  { id: 'warn', name: t('Warnings') },
  { id: 'info', name: t('Info') },
]
const filteredLines = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  return allLines.value.filter((line) => (level.value === 'all' || logLevel(line) === level.value)
    && (!term || line.toLocaleLowerCase().includes(term)))
})
const visibleText = computed(() => filteredLines.value.join('\n'))
const emptyText = computed(() => (query.value.trim() || level.value !== 'all' ? t('No log lines match the filter.') : t('The system log is empty.')))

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
    error.value = reason instanceof Error ? reason.message : t('Unable to load the system log.')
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
  downloadOpen.value = false
  const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
  saveBlob(new Blob([`${visibleText.value}\n`], { type: 'text/plain;charset=utf-8' }), `6dainas-system-${stamp}.log`)
}

async function downloadArchive(): Promise<void> {
  downloadOpen.value = false
  archiveBusy.value = true
  archiveError.value = ''
  try {
    const archive = await systemService.downloadLogArchive()
    saveBlob(archive.blob, archive.fileName)
  } catch (reason) {
    archiveError.value = reason instanceof Error ? reason.message : t('Unable to download the log archive.')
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

function closeDownload(): void {
  downloadOpen.value = false
}
function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') closeDownload()
}

watch(lineCount, () => void refresh())
watch([autoRefresh, () => props.active], syncTimer)
// Resuming shows what was written while the log was paused, without waiting for the next tick.
watch(autoRefresh, (live) => {
  if (live && props.active) void refresh()
})
watch(() => props.active, (active) => {
  if (active) {
    void refresh()
    scrollToBottom()
  }
})

onMounted(() => {
  if (props.active) void refresh()
  syncTimer()
  document.addEventListener('click', closeDownload)
  document.addEventListener('keydown', onDocumentKeydown)
})
onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
  document.removeEventListener('click', closeDownload)
  document.removeEventListener('keydown', onDocumentKeydown)
})
</script>

<template>
  <section class="log-panel" aria-labelledby="system-logs-heading">
    <h2 id="system-logs-heading" class="sr-only">{{ t('System log') }}</h2>
    <div class="log-toolbar">
      <div class="ui-chips" role="group" :aria-label="t('Level')">
        <button v-for="item in levels" :key="item.id" type="button" :aria-pressed="level === item.id" @click="level = item.id">{{ item.name }} {{ levelCounts[item.id] }}</button>
      </div>
      <span class="log-spacer"></span>
      <label class="log-search">
        <Search :size="14" aria-hidden="true" />
        <span class="sr-only">{{ t('Filter log lines') }}</span>
        <input v-model="query" type="search" :placeholder="t('Filter log lines…')">
      </label>
      <span class="ui-pill" :class="autoRefresh ? 'ok' : 'muted'">{{ autoRefresh ? `● ${t('Live')}` : `■ ${t('Paused')}` }}</span>
      <button class="ui-button" type="button" :aria-pressed="!autoRefresh" @click="autoRefresh = !autoRefresh">
        <Pause v-if="autoRefresh" :size="14" aria-hidden="true" /><Play v-else :size="14" aria-hidden="true" /> {{ autoRefresh ? t('Pause') : t('Resume') }}
      </button>
      <div class="ui-menu-anchor">
        <button class="ui-button" type="button" aria-haspopup="menu" :aria-expanded="downloadOpen" @click.stop="downloadOpen = !downloadOpen">
          <Download :size="14" aria-hidden="true" /> {{ archiveBusy ? t('Preparing…') : t('Download') }} <ChevronDown :size="13" aria-hidden="true" />
        </button>
        <div v-if="downloadOpen" class="ui-menu ui-menu-right" role="menu" :aria-label="t('Download')">
          <button type="button" role="menuitem" :disabled="!filteredLines.length || !loaded" @click="saveView">{{ t('The lines shown') }}<span>{{ t('text file') }}</span></button>
          <button type="button" role="menuitem" :disabled="archiveBusy" @click="downloadArchive">{{ t('Every service log') }}<span>{{ t('zip archive') }}</span></button>
        </div>
      </div>
      <button v-if="canFullScreen" class="ui-button" type="button" :title="t('The log fills the screen. Esc returns.')" @click="fullScreen"><Maximize2 :size="14" aria-hidden="true" /> {{ t('Full screen') }}</button>
    </div>

    <p v-if="error" class="ui-banner bad" role="alert">{{ error }}</p>
    <p v-if="archiveError" class="ui-banner bad" role="alert">{{ archiveError }}</p>

    <div class="ui-card log-card">
      <div ref="viewer" class="log-view" role="log" aria-live="off" :aria-label="t('System log lines')" tabindex="0">
        <LogLines v-if="loaded && filteredLines.length" :lines="filteredLines" />
        <p v-else-if="loaded" class="log-empty">{{ emptyText }}</p>
      </div>
    </div>

    <div class="log-foot">
      <output class="log-count" aria-live="polite">
        <template v-if="loaded">{{ t('{count} of {count2} lines', { count: filteredLines.length, count2: allLines.length }) }}</template>
        <template v-else-if="loading">{{ t('Loading system log…') }}</template>
      </output>
      <label class="log-lines">
        <span>{{ t('Show the last') }}</span>
        <select v-model.number="lineCount" :aria-label="t('Number of log lines to load')">
          <option v-for="option in LOG_LINE_OPTIONS" :key="option" :value="option">{{ t('{option} lines', { option }) }}</option>
        </select>
      </label>
    </div>
  </section>
</template>
