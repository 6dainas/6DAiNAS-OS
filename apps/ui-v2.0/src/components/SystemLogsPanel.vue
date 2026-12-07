<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Archive, Download, LoaderCircle, RefreshCw, Search } from '@lucide/vue'
import { LOG_LINE_OPTIONS, systemService } from '@/services/system'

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
const filteredLines = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  if (!term) return allLines.value
  return allLines.value.filter((line) => line.toLocaleLowerCase().includes(term))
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
  <section class="system-logs dashboard-card" aria-labelledby="system-logs-heading">
    <div class="system-logs-toolbar">
      <h2 id="system-logs-heading" class="sr-only">System log</h2>
      <label class="apps-local-search system-logs-search">
        <Search :size="15" />
        <span class="sr-only">Filter log lines</span>
        <input v-model="query" type="search" placeholder="Filter log lines…">
      </label>
      <label class="apps-sort-control">
        <span>Lines</span>
        <select v-model.number="lineCount" aria-label="Number of log lines to load">
          <option v-for="option in LOG_LINE_OPTIONS" :key="option" :value="option">{{ option }}</option>
        </select>
      </label>
      <label class="system-logs-toggle">
        <input v-model="autoRefresh" type="checkbox">
        <span>Auto-refresh</span>
      </label>
      <button type="button" :disabled="loading" @click="refresh">
        <RefreshCw :size="14" :class="{ spinning: loading }" /> Refresh
      </button>
      <button type="button" :disabled="!filteredLines.length || !loaded" title="Save the lines shown below as a text file" @click="saveView">
        <Download :size="14" /> Save view
      </button>
      <button type="button" :disabled="archiveBusy" title="Download every 6DAiNAS service log as a zip archive" @click="downloadArchive">
        <LoaderCircle v-if="archiveBusy" class="spinning" :size="14" /><Archive v-else :size="14" /> Download all
      </button>
    </div>

    <output class="system-logs-count" aria-live="polite">
      <template v-if="loaded">{{ filteredLines.length }} of {{ allLines.length }} lines</template>
      <template v-else-if="loading">Loading system log…</template>
    </output>
    <p v-if="error" class="apps-notice error" role="alert">{{ error }}</p>
    <p v-if="archiveError" class="apps-notice error" role="alert">{{ archiveError }}</p>

    <pre
      ref="viewer"
      class="system-logs-viewer"
      role="log"
      aria-live="off"
      aria-label="System log lines"
      tabindex="0"
    >{{ loaded ? (visibleText || (query ? 'No log lines match the filter.' : 'The system log is empty.')) : '' }}</pre>
  </section>
</template>
