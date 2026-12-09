<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { Download, Maximize2, RefreshCw, Search } from '@lucide/vue'
import LogLines from './LogLines.vue'
import { useApps } from '@/composables/use-apps'
import { appsService } from '@/services/apps'
import { downloadText } from '@/utils/download'
import { logLevel, type LogLevel } from '@/utils/log-level'

/*
 * The log of one installed app: pick the app, read its last lines. It is
 * read when asked, not followed live, because each read asks Docker for
 * the whole tail again.
 */

const LINE_OPTIONS = [200, 500, 2000] as const

const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })
const { snapshot, refreshApps } = useApps()

const appId = ref('')
const lineCount = ref<number>(LINE_OPTIONS[0])
const query = ref('')
const raw = ref('')
const loading = ref(false)
const loadedFor = ref('')
const error = ref('')
const viewer = ref<HTMLElement | null>(null)

/** Only apps 6DAiNAS-OS installed have a log it can read. */
const apps = computed(() => (snapshot.value?.apps ?? []).filter((app) => app.canManage).sort((left, right) => left.name.localeCompare(right.name)))
const lines = computed(() => {
  const text = raw.value.replace(/\s+$/, '')
  return text ? text.split(/\r?\n/) : []
})
const level = ref<'all' | LogLevel>('all')
const levels: Array<{ id: 'all' | LogLevel; name: string }> = [
  { id: 'all', name: 'All levels' },
  { id: 'error', name: 'Errors' },
  { id: 'warn', name: 'Warnings' },
  { id: 'info', name: 'Info' },
]
/** Apps word their logs as they like: a line counts for a level only when it states one. */
const levelCounts = computed(() => {
  const counts = { all: lines.value.length, error: 0, warn: 0, info: 0 }
  lines.value.forEach((line) => {
    const found = logLevel(line)
    if (found) counts[found] += 1
  })
  return counts
})
const filteredLines = computed(() => {
  const term = query.value.trim().toLocaleLowerCase()
  return lines.value.filter((line) => (level.value === 'all' || logLevel(line) === level.value)
    && (!term || line.toLocaleLowerCase().includes(term)))
})
const visibleText = computed(() => filteredLines.value.join('\n'))
const emptyText = computed(() => (query.value.trim() || level.value !== 'all' ? 'No log lines match the filter.' : 'This app has written no log lines.'))

/** The log fills the screen; Esc returns. Not every browser allows it, so the button hides when it cannot work. */
const canFullScreen = typeof document !== 'undefined' && typeof document.documentElement.requestFullscreen === 'function'
function fullScreen(): void {
  void viewer.value?.requestFullscreen?.().catch(() => undefined)
}

async function load(): Promise<void> {
  const id = appId.value
  if (!id || loading.value) return
  loading.value = true
  error.value = ''
  try {
    const text = await appsService.getLogs(id, lineCount.value)
    if (appId.value !== id) return
    raw.value = text
    loadedFor.value = id
    await nextTick()
    if (viewer.value) viewer.value.scrollTop = viewer.value.scrollHeight
  } catch (reason) {
    if (appId.value === id) error.value = reason instanceof Error ? reason.message : 'The app log did not load.'
  } finally {
    loading.value = false
  }
}

function save(): void {
  const stamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
  downloadText(`${appId.value}-${stamp}.log`, `${visibleText.value}\n`)
}

function chooseFirst(): void {
  if (!appId.value && apps.value.length) appId.value = apps.value[0].id
}

watch(apps, chooseFirst)
watch([appId, lineCount], () => {
  raw.value = ''
  loadedFor.value = ''
  if (props.active) void load()
})
watch(() => props.active, (active) => {
  if (active && appId.value && loadedFor.value !== appId.value) void load()
})

onMounted(() => {
  if (!snapshot.value) void refreshApps()
  chooseFirst()
  if (props.active && appId.value) void load()
})
</script>

<template>
  <section class="log-panel" aria-labelledby="app-logs-heading">
    <h2 id="app-logs-heading" class="sr-only">App log</h2>
    <div class="log-toolbar">
      <div class="ui-chips" role="group" aria-label="Level">
        <button v-for="item in levels" :key="item.id" type="button" :aria-pressed="level === item.id" @click="level = item.id">{{ item.name }} {{ levelCounts[item.id] }}</button>
      </div>
      <span class="log-spacer"></span>
      <label class="log-lines">
        <span class="sr-only">App</span>
        <select v-model="appId" aria-label="App" :disabled="!apps.length">
          <option v-if="!apps.length" value="">No apps installed</option>
          <option v-for="app in apps" :key="app.id" :value="app.id">{{ app.name }}</option>
        </select>
      </label>
      <label class="log-search">
        <Search :size="14" aria-hidden="true" />
        <span class="sr-only">Filter log lines</span>
        <input v-model="query" type="search" placeholder="Filter log lines…">
      </label>
      <button class="ui-button" type="button" :disabled="loading || !appId" @click="load"><RefreshCw :size="14" :class="{ spinning: loading }" aria-hidden="true" /> Reload</button>
      <button class="ui-button" type="button" :disabled="!filteredLines.length" title="Save the lines shown below as a text file" @click="save"><Download :size="14" aria-hidden="true" /> Download</button>
      <button v-if="canFullScreen && apps.length" class="ui-button" type="button" title="The log fills the screen. Esc returns." @click="fullScreen"><Maximize2 :size="14" aria-hidden="true" /> Full screen</button>
    </div>

    <p v-if="error" class="ui-banner bad" role="alert">{{ error }}</p>

    <div v-if="!apps.length" class="ui-card ui-empty">
      <strong>No app log to show</strong>
      <span>Install an app from the App Store, and its log appears here.</span>
    </div>
    <div v-else class="ui-card log-card">
      <div ref="viewer" class="log-view" role="log" aria-live="off" aria-label="App log lines" tabindex="0">
        <LogLines v-if="loadedFor && filteredLines.length" :lines="filteredLines" />
        <p v-else-if="loadedFor" class="log-empty">{{ emptyText }}</p>
      </div>
    </div>

    <div v-if="apps.length" class="log-foot">
      <output class="log-count" aria-live="polite">
        <template v-if="loadedFor">{{ filteredLines.length }} of {{ lines.length }} lines · read when you press Reload</template>
        <template v-else-if="loading">Loading the app log…</template>
      </output>
      <label class="log-lines">
        <span>Show the last</span>
        <select v-model.number="lineCount" aria-label="Number of log lines to load">
          <option v-for="option in LINE_OPTIONS" :key="option" :value="option">{{ option }} lines</option>
        </select>
      </label>
    </div>
  </section>
</template>
