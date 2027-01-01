<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle, Boxes, ChevronDown, Download, ExternalLink, FileText, HeartPulse, Lightbulb, Link, MoreHorizontal, Play, Plus, RefreshCw, RotateCw,
  Settings, Square, SquareTerminal, Store, Trash2, X,
} from '@lucide/vue'
import AppLinks from '@/components/AppLinks.vue'
import AppLogo from '@/components/AppLogo.vue'
import AppSettingsDialog from '@/components/AppSettingsDialog.vue'
import AppTerminalDialog from '@/components/AppTerminalDialog.vue'
import CustomAppInstallDialog from '@/components/CustomAppInstallDialog.vue'
import { useApps } from '@/composables/use-apps'
import { useModalFocus } from '@/composables/use-modal-focus'
import { appsService } from '@/services/apps'
import type { AppLifecycleAction, ManagedApp } from '@/types/apps'
import { downloadText } from '@/utils/download'

/*
 * Apps, UI 2.0 final design. Each installed app is a card: its state, what it
 * uses, and Open, Stop or Start, Restart and Logs. A waiting update is a mark
 * on the card; the update itself, Tips, Settings, the health check, the
 * Compose file and Uninstall are in the card's menu. Anything that interrupts
 * people asks first.
 */

type Filter = 'all' | 'running' | 'stopped' | 'attention' | 'updates'
type SortMode = 'name' | 'state' | 'resource'
type Pending =
  | { kind: 'lifecycle'; app: ManagedApp; action: AppLifecycleAction }
  | { kind: 'update'; app: ManagedApp }
  | { kind: 'uninstall'; app: ManagedApp }
  | { kind: 'convert'; app: ManagedApp }
  | { kind: 'removeOld'; app: ManagedApp }

const ATTENTION = ['created', 'restarting', 'dead', 'unknown']

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, error, refreshApps, startAppsPolling, stopAppsPolling } = useApps()

const filter = ref<Filter>('all')
const sortBy = ref<SortMode>('name')
const notice = ref('')
const failure = ref('')
const pending = ref<Pending | null>(null)
const deleteSettings = ref(false)
const working = ref(false)
/** Apps whose uninstall was accepted. The server removes them in the background, so
 * the card stays for a while; locking it stops a second uninstall (which fails with
 * "not found" and drops the "also delete data folders" choice) or a stray start. */
const uninstalling = ref<string[]>([])
const menuFor = ref<string | null>(null)
const addMenuOpen = ref(false)
const logApp = ref<ManagedApp | null>(null)
const logs = ref('')
const logsLoading = ref(false)
const logsError = ref('')
const health = ref<Record<string, boolean | 'checking'>>({})
const customInstallOpen = ref(false)
const settingsApp = ref<ManagedApp | null>(null)
const terminalApp = ref<ManagedApp | null>(null)
const linkList = ref<InstanceType<typeof AppLinks> | null>(null)
const tipsApp = ref<ManagedApp | null>(null)
const tips = ref('')
const tipsLoading = ref(false)
const tipsError = ref('')
const confirmDialog = ref<HTMLElement | null>(null)
const logsDialog = ref<HTMLElement | null>(null)
const tipsDialog = ref<HTMLElement | null>(null)

const apps = computed(() => snapshot.value?.apps ?? [])
watch(apps, (list) => {
  const ids = new Set(list.map((app) => app.id))
  if (uninstalling.value.some((id) => !ids.has(id))) uninstalling.value = uninstalling.value.filter((id) => ids.has(id))
})
const isUninstalling = (app: ManagedApp): boolean => uninstalling.value.includes(app.id)
const manageable = (app: ManagedApp): boolean => app.canManage && !isUninstalling(app)
const isRunning = (app: ManagedApp): boolean => app.status === 'running'
const isStopped = (app: ManagedApp): boolean => app.status === 'exited'
const needsAttention = (app: ManagedApp): boolean => ATTENTION.includes(app.status)

/** The app a stopped `<name>_old` container was converted to, if it is one (#224). */
function convertedTo(app: ManagedApp): ManagedApp | undefined {
  const name = app.kind === 'container' && !isRunning(app) ? /^(.+)_old\d*$/.exec(app.name)?.[1] : undefined
  const id = name?.toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^[_-]+/, '')
  return id ? apps.value.find((other) => other.kind === 'compose' && other.id === id) : undefined
}

const counts = computed(() => ({
  all: apps.value.length,
  running: apps.value.filter(isRunning).length,
  stopped: apps.value.filter(isStopped).length,
  attention: apps.value.filter(needsAttention).length,
  updates: apps.value.filter((app) => app.updateAvailable).length,
}))
const filters: Array<{ id: Filter; name: string }> = [
  { id: 'all', name: 'All' },
  { id: 'running', name: 'Running' },
  { id: 'stopped', name: 'Stopped' },
  { id: 'attention', name: 'Needs attention' },
  { id: 'updates', name: 'Updates' },
]

const terms = computed(() => props.searchQuery.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean))
const visibleApps = computed(() => apps.value
  .filter((app) => {
    const text = `${app.name} ${app.category} ${app.status} ${app.updateVersion || ''}`.toLocaleLowerCase()
    if (!terms.value.every((term) => text.includes(term))) return false
    if (filter.value === 'running') return isRunning(app)
    if (filter.value === 'stopped') return isStopped(app)
    if (filter.value === 'attention') return needsAttention(app)
    if (filter.value === 'updates') return app.updateAvailable
    return true
  })
  .sort((left, right) => {
    if (sortBy.value === 'state') return left.status.localeCompare(right.status) || left.name.localeCompare(right.name)
    if (sortBy.value === 'resource') return Math.max(right.cpuPercent, right.memoryPercent) - Math.max(left.cpuPercent, left.memoryPercent) || left.name.localeCompare(right.name)
    return left.name.localeCompare(right.name)
  }))

const summary = computed(() => {
  const updates = counts.value.updates
  return `${counts.value.all} installed · ${counts.value.running} running · ${updates} update${updates === 1 ? '' : 's'}`
})

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1)
  return `${(value / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`
}

/** State as a shape and a word, never colour alone. */
function stateOf(app: ManagedApp): { tone: 'ok' | 'muted' | 'warn' | 'bad'; mark: string; label: string } {
  if (isUninstalling(app)) return { tone: 'warn', mark: '▲', label: 'Uninstalling' }
  if (isRunning(app)) return { tone: 'ok', mark: '✓', label: 'Running' }
  if (isStopped(app)) return { tone: 'muted', mark: '■', label: 'Stopped' }
  if (app.status === 'restarting') return { tone: 'warn', mark: '▲', label: 'Restarting' }
  if (app.status === 'dead') return { tone: 'bad', mark: '!', label: 'Dead' }
  if (app.status === 'created') return { tone: 'warn', mark: '▲', label: 'Not started' }
  return { tone: 'warn', mark: '▲', label: 'Unknown state' }
}

function fallback(app: ManagedApp): string {
  return app.name.split(/[\s-_]+/).filter(Boolean).slice(0, 2).map((part) => part[0]).join('').toUpperCase() || 'AP'
}

function closeMenus(): void {
  menuFor.value = null
  addMenuOpen.value = false
}

function afterAction(message: string): void {
  notice.value = message
  window.setTimeout(() => void refreshApps(true), 1_500)
}

async function run(work: () => Promise<void>, fallbackMessage: string): Promise<boolean> {
  working.value = true
  failure.value = ''
  notice.value = ''
  try {
    await work()
    return true
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : fallbackMessage
    return false
  } finally {
    working.value = false
  }
}

/** Starting an app interrupts nobody, so it does not ask. */
async function startApp(app: ManagedApp): Promise<void> {
  closeMenus()
  if (await run(() => appsService.setLifecycle(app.id, 'start'), `${app.name} could not be started.`)) afterAction(`${app.name} is starting.`)
}

function ask(next: Pending): void {
  closeMenus()
  settingsApp.value = null
  deleteSettings.value = false
  failure.value = ''
  pending.value = next
}

function closeConfirmation(): void {
  if (!working.value) pending.value = null
}

async function confirmPending(): Promise<void> {
  const action = pending.value
  if (!action) return
  const name = action.app.name
  const done = await run(async () => {
    if (action.kind === 'update') await appsService.updateApp(action.app.id)
    else if (action.kind === 'convert') await appsService.convertContainer(action.app.id)
    else if (action.kind === 'removeOld') await appsService.removeContainer(action.app.id)
    else if (action.kind === 'uninstall') await appsService.uninstall(action.app.id, deleteSettings.value)
    else await appsService.setLifecycle(action.app.id, action.action)
  }, `The action on ${name} failed.`)
  if (!done) return
  pending.value = null
  if (action.kind === 'convert' || action.kind === 'removeOld') {
    afterAction(action.kind === 'convert' ? `${name} is now an app.` : `${name} is being deleted.`)
    return
  }
  if (action.kind === 'uninstall' && !uninstalling.value.includes(action.app.id)) uninstalling.value = [...uninstalling.value, action.app.id]
  afterAction(action.kind === 'update' ? `${name} is updating.` : action.kind === 'uninstall' ? `${name} is being uninstalled.` : action.action === 'stop' ? `${name} is stopping.` : `${name} is restarting.`)
}

const pendingCopy = computed(() => {
  const action = pending.value
  if (!action) return null
  const name = action.app.name
  if (action.kind === 'update') return { title: `Update ${name}${action.app.updateVersion ? ` to ${action.app.updateVersion}` : ''}?`, body: 'The app restarts on the new version. People using it are interrupted for a moment.', confirm: 'Update', danger: false }
  if (action.kind === 'convert') return { title: `Convert ${name} to an app?`, body: `The app uses the same folders, volumes, ports and settings. ${isRunning(action.app) ? 'People using it are interrupted for a moment. ' : ''}The old container stays on this NAS, stopped, as ${name}_old. Files it wrote outside its folders and volumes stay there and are not copied. If the app does not start, the old container is put back.`, confirm: 'Convert', danger: false }
  if (action.kind === 'removeOld') return { title: `Delete ${name}?`, body: `Only the old container is deleted, with any files it wrote outside its folders and volumes. ${convertedTo(action.app)?.name ?? 'The app'} keeps running, with its data.`, confirm: 'Delete', danger: true }
  if (action.kind === 'uninstall') return { title: `Uninstall ${name}?`, body: 'The app, its containers, its images and its Docker volumes are removed from this NAS.', confirm: 'Uninstall', danger: true }
  if (action.action === 'stop') return { title: `Stop ${name}?`, body: 'People using it lose access until you start it again.', confirm: 'Stop', danger: false }
  return { title: `Restart ${name}?`, body: 'People using it are interrupted while it comes back.', confirm: 'Restart', danger: false }
})

async function showLogs(app: ManagedApp): Promise<void> {
  closeMenus()
  logApp.value = app
  logs.value = ''
  logsError.value = ''
  logsLoading.value = true
  try {
    logs.value = await appsService.getLogs(app.id, 200)
  } catch (reason) {
    logsError.value = reason instanceof Error ? reason.message : 'The logs did not load.'
  } finally {
    logsLoading.value = false
  }
}

function closeLogs(): void {
  logApp.value = null
}

async function checkHealth(app: ManagedApp): Promise<void> {
  closeMenus()
  health.value = { ...health.value, [app.id]: 'checking' }
  try {
    health.value = { ...health.value, [app.id]: await appsService.checkHealth(app.id) }
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : `The health of ${app.name} could not be checked.`
    const next = { ...health.value }
    delete next[app.id]
    health.value = next
  }
}

async function showTips(app: ManagedApp): Promise<void> {
  closeMenus()
  tipsApp.value = app
  tips.value = ''
  tipsError.value = ''
  tipsLoading.value = true
  try {
    tips.value = await appsService.getTips(app.id)
  } catch (reason) {
    tipsError.value = reason instanceof Error ? reason.message : 'The tips did not load.'
  } finally {
    tipsLoading.value = false
  }
}

function openTerminal(app: ManagedApp): void {
  closeMenus()
  closeLogs()
  terminalApp.value = app
}

function closeTips(): void {
  tipsApp.value = null
}

function openSettings(app: ManagedApp): void {
  closeMenus()
  failure.value = ''
  settingsApp.value = app
}

function onSettingsSaved(name: string): void {
  afterAction(`The new Compose file for ${name} is being applied.`)
}

async function exportCompose(app: ManagedApp): Promise<void> {
  closeMenus()
  failure.value = ''
  try {
    downloadText(`${app.id}-docker-compose.yml`, await appsService.getComposeFile(app.id), 'application/yaml')
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : `The Compose file of ${app.name} could not be exported.`
  }
}

function onCustomInstalled(name: string): void {
  failure.value = ''
  notice.value = name ? `${name} is being installed.` : 'The custom app is being installed.'
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && (menuFor.value || addMenuOpen.value)) closeMenus()
}

useModalFocus(computed(() => Boolean(pending.value)), confirmDialog, closeConfirmation, {
  canClose: () => !working.value,
  initialFocus: '[data-modal-initial-focus]',
})
useModalFocus(computed(() => Boolean(logApp.value)), logsDialog, closeLogs, {
  initialFocus: '[data-modal-initial-focus]',
})
useModalFocus(computed(() => Boolean(tipsApp.value)), tipsDialog, closeTips, {
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(() => {
  document.addEventListener('keydown', onDocumentKeydown)
  startAppsPolling()
})
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onDocumentKeydown)
  stopAppsPolling()
})
</script>

<template>
  <main class="dashboard-page" @click="closeMenus">
    <div v-if="snapshot" class="apps-v2">
      <header class="ui-title">
        <div>
          <h1>Apps</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <!-- No Refresh button: the list reads itself again every 15 seconds. -->
          <div class="ui-menu-anchor">
            <button class="ui-button" type="button" aria-haspopup="menu" :aria-expanded="addMenuOpen" @click.stop="addMenuOpen = !addMenuOpen; menuFor = null">
              <Plus :size="15" aria-hidden="true" /> Add <ChevronDown :size="14" aria-hidden="true" />
            </button>
            <div v-if="addMenuOpen" class="ui-menu ui-menu-right" role="menu" aria-label="Add">
              <button type="button" role="menuitem" @click="closeMenus(); customInstallOpen = true"><FileText :size="15" aria-hidden="true" /> Custom app</button>
              <button type="button" role="menuitem" @click="closeMenus(); linkList?.add()"><Link :size="15" aria-hidden="true" /> Link to a web page</button>
            </div>
          </div>
          <a class="ui-button primary" href="/ui-v2/#/store"><Store :size="15" aria-hidden="true" /> Open App Store</a>
        </div>
      </header>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>
      <p v-if="failure && !pending" class="ui-banner bad" role="alert">
        <AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span>
        <button class="ui-icon-button" type="button" aria-label="Dismiss" @click="failure = ''"><X :size="14" aria-hidden="true" /></button>
      </p>
      <p v-if="notice" class="ui-banner ok" role="status">
        <span>{{ notice }}</span>
        <button class="ui-icon-button" type="button" aria-label="Dismiss" @click="notice = ''"><X :size="14" aria-hidden="true" /></button>
      </p>

      <div class="apps-toolbar-v2">
        <div class="ui-chips" role="group" aria-label="Show">
          <button v-for="item in filters" :key="item.id" type="button" :aria-pressed="filter === item.id" @click="filter = item.id">{{ item.name }} {{ counts[item.id] }}</button>
        </div>
        <label class="apps-sort">
          <span class="sr-only">Sort apps</span>
          <select v-model="sortBy">
            <option value="name">Name</option>
            <option value="state">State</option>
            <option value="resource">Most used first</option>
          </select>
        </label>
      </div>

      <div v-if="visibleApps.length" class="app-cards">
        <article v-for="app in visibleApps" :key="app.id" class="ui-card app-card" :class="{ stopped: isStopped(app) }" :aria-label="`${app.name}: ${stateOf(app).label}`">
          <div class="app-card-head">
            <span class="app-card-icon">
              <AppLogo :src="app.iconUrl" :fallback="fallback(app)" />
            </span>
            <div class="app-card-main">
              <div class="app-card-title">
                <h2 :title="app.name">{{ app.name }}</h2>
                <p>{{ isRunning(app) ? `CPU ${app.cpuPercent.toFixed(1)}% · RAM ${formatBytes(app.memoryBytes)}` : app.category }}</p>
              </div>
              <div class="app-card-marks">
                <span v-if="app.updateAvailable" class="ui-pill info" :title="`${app.updateVersion ? `Version ${app.updateVersion}` : 'A new version'} is ready. Update it from the menu.`">↑ Update</span>
                <span class="ui-pill" :class="stateOf(app).tone">{{ stateOf(app).mark }} {{ stateOf(app).label }}</span>
              </div>
            </div>
            <div v-if="app.canManage" class="ui-menu-anchor">
              <button class="ui-icon-button" type="button" aria-haspopup="menu" :aria-expanded="menuFor === app.id" :aria-label="`More for ${app.name}`" :title="`More for ${app.name}`" @click.stop="menuFor = menuFor === app.id ? null : app.id; addMenuOpen = false">
                <MoreHorizontal :size="16" aria-hidden="true" />
              </button>
              <div v-if="menuFor === app.id" class="ui-menu ui-menu-right" role="menu" :aria-label="`More for ${app.name}`">
                <button type="button" role="menuitem" :disabled="!manageable(app)" @click="showTips(app)"><Lightbulb :size="15" aria-hidden="true" /> Tips</button>
                <button type="button" role="menuitem" :disabled="!manageable(app)" @click="openSettings(app)"><Settings :size="15" aria-hidden="true" /> Settings</button>
                <button type="button" role="menuitem" :disabled="!manageable(app) || !isRunning(app)" @click="openTerminal(app)"><SquareTerminal :size="15" aria-hidden="true" /> Terminal</button>
                <button type="button" role="menuitem" :disabled="!manageable(app) || !isRunning(app)" @click="checkHealth(app)"><HeartPulse :size="15" aria-hidden="true" /> Check health</button>
                <button v-if="app.updateAvailable" type="button" role="menuitem" :disabled="!manageable(app)" @click="ask({ kind: 'update', app })"><RefreshCw :size="15" aria-hidden="true" /> Update{{ app.updateVersion ? ` to ${app.updateVersion}` : '' }}</button>
                <button type="button" role="menuitem" :disabled="!manageable(app)" @click="exportCompose(app)"><Download :size="15" aria-hidden="true" /> Export Compose file</button>
                <hr>
                <button type="button" role="menuitem" class="danger" :disabled="!manageable(app)" @click="ask({ kind: 'uninstall', app })"><Trash2 :size="15" aria-hidden="true" /> Uninstall…</button>
              </div>
            </div>
          </div>

          <p v-if="health[app.id] !== undefined" class="app-card-health" :class="{ bad: health[app.id] === false }" role="status">
            {{ health[app.id] === 'checking' ? 'Checking health…' : health[app.id] ? '✓ Health check passed' : '! Health check failed' }}
          </p>
          <p v-if="convertedTo(app)" class="app-card-note">Kept from before {{ convertedTo(app)?.name }} became an app. Delete it once the app works as it should.</p>
          <p v-else-if="!app.canManage" class="app-card-note">This is a single container. Convert it to an app to manage it here.</p>

          <div v-if="!app.canManage" class="app-card-actions">
            <button v-if="convertedTo(app)" class="ui-button" type="button" :disabled="working" @click="ask({ kind: 'removeOld', app })"><Trash2 :size="14" aria-hidden="true" /> Delete old container…</button>
            <button v-else class="ui-button" type="button" :disabled="working" @click="ask({ kind: 'convert', app })"><Boxes :size="14" aria-hidden="true" /> Convert to an app…</button>
          </div>
          <div v-else class="app-card-actions">
            <a v-if="app.launchUrl && isRunning(app)" class="ui-button primary" :href="app.launchUrl" target="_blank" rel="noopener noreferrer"><ExternalLink :size="14" aria-hidden="true" /> Open</a>
            <button v-else class="ui-button" type="button" disabled :title="isRunning(app) ? `${app.name} has no address to open` : app.status === 'restarting' ? `${app.name} is restarting` : `Start ${app.name} to open it`"><ExternalLink :size="14" aria-hidden="true" /> Open</button>
            <template v-if="isRunning(app) || app.status === 'restarting'">
              <button class="ui-button" type="button" :disabled="!manageable(app) || working" @click="ask({ kind: 'lifecycle', app, action: 'stop' })"><Square :size="13" aria-hidden="true" /> Stop</button>
              <button class="ui-button" type="button" :disabled="!manageable(app) || working" @click="ask({ kind: 'lifecycle', app, action: 'restart' })"><RotateCw :size="14" aria-hidden="true" /> Restart</button>
            </template>
            <button v-else class="ui-button" type="button" :disabled="!manageable(app) || working" @click="startApp(app)"><Play :size="14" aria-hidden="true" /> Start</button>
            <button class="ui-button" type="button" :disabled="!manageable(app)" @click="showLogs(app)"><FileText :size="14" aria-hidden="true" /> Logs</button>
          </div>
        </article>
      </div>
      <div v-else class="ui-card ui-empty">
        <strong>{{ apps.length ? 'No app matches' : 'No apps yet' }}</strong>
        <span>{{ apps.length ? 'Try another filter, or clear the search.' : 'Install one from the App Store, or add your own from the Add menu.' }}</span>
      </div>

      <AppLinks ref="linkList" :shown="filter === 'all'" :terms="terms" />
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>Apps did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshApps()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading apps…</div>

    <div v-if="pending && pendingCopy" class="ui-dialog-backdrop" role="presentation" @click.self="closeConfirmation">
      <section ref="confirmDialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="apps-confirm-title">
        <button class="ui-icon-button ui-dialog-close" type="button" aria-label="Close" :disabled="working" @click="closeConfirmation"><X :size="16" aria-hidden="true" /></button>
        <h2 id="apps-confirm-title">{{ pendingCopy.title }}</h2>
        <p>{{ pendingCopy.body }}</p>
        <label v-if="pending.kind === 'uninstall'" class="apps-delete-settings">
          <input v-model="deleteSettings" type="checkbox">
          <span>Also delete the app's data folders: every folder it uses that has <code>{{ pending.app.id }}</code> in its path, such as <code>/DATA/AppData/{{ pending.app.id }}</code>. This cannot be undone.</span>
        </label>
        <p v-if="pending.kind === 'uninstall' && !deleteSettings" class="ui-hint">Its data folders are kept, so installing the app again picks up where it left off.</p>
        <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ failure }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="working" data-modal-initial-focus @click="closeConfirmation">Cancel</button>
          <button class="ui-button" :class="pendingCopy.danger ? 'danger solid' : 'primary'" type="button" :disabled="working" @click="confirmPending">{{ working ? 'Working…' : pendingCopy.confirm }}</button>
        </div>
      </section>
    </div>

    <div v-if="logApp" class="ui-dialog-backdrop" role="presentation" @click.self="closeLogs">
      <section ref="logsDialog" class="ui-dialog apps-logs-dialog" role="dialog" aria-modal="true" aria-labelledby="apps-logs-title">
        <button class="ui-icon-button ui-dialog-close" type="button" aria-label="Close" data-modal-initial-focus @click="closeLogs"><X :size="16" aria-hidden="true" /></button>
        <h2 id="apps-logs-title">Logs · {{ logApp.name }}</h2>
        <p v-if="logsLoading" role="status">Loading the last 200 lines…</p>
        <p v-else-if="logsError" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ logsError }}</p>
        <pre v-else class="apps-logs" tabindex="0">{{ logs }}</pre>
        <div class="ui-dialog-actions">
          <button v-if="isRunning(logApp)" class="ui-button" type="button" @click="openTerminal(logApp)"><SquareTerminal :size="14" aria-hidden="true" /> Terminal</button>
          <button class="ui-button" type="button" :disabled="logsLoading" @click="showLogs(logApp)"><RefreshCw :size="14" aria-hidden="true" /> Reload</button>
          <button class="ui-button primary" type="button" @click="closeLogs">Close</button>
        </div>
      </section>
    </div>

    <div v-if="tipsApp" class="ui-dialog-backdrop" role="presentation" @click.self="closeTips">
      <section ref="tipsDialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="apps-tips-title">
        <button class="ui-icon-button ui-dialog-close" type="button" aria-label="Close" data-modal-initial-focus @click="closeTips"><X :size="16" aria-hidden="true" /></button>
        <h2 id="apps-tips-title">Tips · {{ tipsApp.name }}</h2>
        <p v-if="tipsLoading" role="status">Loading…</p>
        <p v-else-if="tipsError" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ tipsError }}</p>
        <p v-else-if="tips" class="apps-tips">{{ tips }}</p>
        <p v-else>This app has no tips. Apps from the App Store bring their own, such as the first sign-in name and password.</p>
        <div class="ui-dialog-actions"><button class="ui-button primary" type="button" @click="closeTips">Close</button></div>
      </section>
    </div>

    <AppSettingsDialog :app="settingsApp" @close="settingsApp = null" @saved="onSettingsSaved" @update="(app) => ask({ kind: 'update', app })" @uninstall="(app) => ask({ kind: 'uninstall', app })" />

    <AppTerminalDialog :app="terminalApp" @close="terminalApp = null" />

    <CustomAppInstallDialog :open="customInstallOpen" @close="customInstallOpen = false" @installed="onCustomInstalled" />
  </main>
</template>
