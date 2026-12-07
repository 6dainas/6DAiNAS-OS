<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  Activity,
  AlertTriangle,
  Boxes,
  CheckCircle2,
  ExternalLink,
  FileText,
  Grid2X2,
  HeartPulse,
  List,
  LoaderCircle,
  Play,
  RefreshCw,
  RotateCw,
  Search,
  X,
} from '@lucide/vue'
import CustomAppInstallDialog from '@/components/CustomAppInstallDialog.vue'
import { useApps } from '@/composables/use-apps'
import { useModalFocus } from '@/composables/use-modal-focus'
import { appsService } from '@/services/apps'
import type { AppLifecycleAction, ManagedApp } from '@/types/apps'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshApps, startAppsPolling, stopAppsPolling } = useApps()
const statusFilter = ref('all')
const localQuery = ref('')
const sortBy = ref<'name' | 'status' | 'resource'>('name')
const viewMode = ref<'grid' | 'list'>('grid')
const operationMessage = ref('')
const operationError = ref('')
const pending = ref<{ app: ManagedApp; kind: 'lifecycle' | 'update'; action?: AppLifecycleAction } | null>(null)
const actionRunning = ref(false)
const logApp = ref<ManagedApp | null>(null)
const logs = ref('')
const logsLoading = ref(false)
const logsError = ref('')
const healthStates = ref<Record<string, boolean | 'checking'>>({})
const confirmDialog = ref<HTMLElement | null>(null)
const logsDialog = ref<HTMLElement | null>(null)
const customInstallOpen = ref(false)

function onCustomInstalled(name: string): void {
  operationError.value = ''
  operationMessage.value = name ? `${name} installation started.` : 'Custom app installation started.'
}

const searchTerms = computed(() => [props.searchQuery, localQuery.value]
  .flatMap((value) => value.trim().toLocaleLowerCase().split(/\s+/))
  .filter(Boolean))

const filteredApps = computed(() => {
  const apps = snapshot.value?.apps ?? []
  return apps.filter((app) => {
    const searchable = `${app.name} ${app.category} ${app.status} ${app.updateVersion || ''}`.toLocaleLowerCase()
    const matchesSearch = searchTerms.value.every((term) => searchable.includes(term))
    const matchesStatus = statusFilter.value === 'all'
      || statusFilter.value === 'updates' && app.updateAvailable
      || statusFilter.value === 'attention' && ['created', 'restarting', 'dead', 'unknown'].includes(app.status)
      || app.status === statusFilter.value
    return matchesSearch && matchesStatus
  }).sort((left, right) => {
    if (sortBy.value === 'status') return left.status.localeCompare(right.status) || left.name.localeCompare(right.name)
    if (sortBy.value === 'resource') {
      const rightResource = Math.max(right.cpuPercent, right.memoryPercent)
      const leftResource = Math.max(left.cpuPercent, left.memoryPercent)
      return rightResource - leftResource || left.name.localeCompare(right.name)
    }
    return left.name.localeCompare(right.name)
  })
})

const topResourceApps = computed(() => [...(snapshot.value?.apps ?? [])]
  .filter((app) => app.cpuPercent > 0 || app.memoryBytes > 0)
  .sort((left, right) => (right.memoryBytes + right.cpuPercent * 10_000_000)
    - (left.memoryBytes + left.cpuPercent * 10_000_000))
  .slice(0, 5))

const appsNeedingAttention = computed(() => (snapshot.value?.apps ?? [])
  .filter((app) => ['created', 'restarting', 'dead', 'unknown'].includes(app.status)))

const updateApps = computed(() => (snapshot.value?.apps ?? []).filter((app) => app.updateAvailable))

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1)
  return `${(value / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`
}

function statusLabel(status: string): string {
  return status ? status.charAt(0).toUpperCase() + status.slice(1) : 'Unknown'
}

function fallback(app: ManagedApp): string {
  return app.name.split(/[\s-_]+/).filter(Boolean).slice(0, 2).map((part) => part[0]).join('').toUpperCase() || 'AP'
}

function requestLifecycle(app: ManagedApp): void {
  const action: AppLifecycleAction = app.status === 'running' ? 'restart' : 'start'
  pending.value = { app, kind: 'lifecycle', action }
}

function requestUpdate(app: ManagedApp): void {
  pending.value = { app, kind: 'update' }
}

function closeConfirmation(): void {
  if (!actionRunning.value) pending.value = null
}

function closeLogs(): void {
  logApp.value = null
}

async function confirmAction(): Promise<void> {
  if (!pending.value) return
  actionRunning.value = true
  operationError.value = ''
  operationMessage.value = ''
  const action = pending.value
  try {
    if (action.kind === 'update') await appsService.updateApp(action.app.id)
    else await appsService.setLifecycle(action.app.id, action.action || 'restart')
    operationMessage.value = action.kind === 'update'
      ? `${action.app.name} update started.`
      : `${action.app.name} ${action.action} requested.`
    pending.value = null
    window.setTimeout(() => void refreshApps(true), 1_500)
  } catch (reason) {
    operationError.value = reason instanceof Error ? reason.message : 'The application action failed.'
  } finally {
    actionRunning.value = false
  }
}

async function showLogs(app: ManagedApp): Promise<void> {
  logApp.value = app
  logs.value = ''
  logsError.value = ''
  logsLoading.value = true
  try {
    logs.value = await appsService.getLogs(app.id, 200)
  } catch (reason) {
    logsError.value = reason instanceof Error ? reason.message : 'Unable to load application logs.'
  } finally {
    logsLoading.value = false
  }
}

async function checkHealth(app: ManagedApp): Promise<void> {
  healthStates.value = { ...healthStates.value, [app.id]: 'checking' }
  try {
    const healthy = await appsService.checkHealth(app.id)
    healthStates.value = { ...healthStates.value, [app.id]: healthy }
  } catch (reason) {
    operationError.value = reason instanceof Error ? reason.message : 'Unable to check application health.'
    const next = { ...healthStates.value }
    delete next[app.id]
    healthStates.value = next
  }
}

useModalFocus(computed(() => Boolean(pending.value)), confirmDialog, closeConfirmation, {
  canClose: () => !actionRunning.value,
  initialFocus: '[data-modal-initial-focus]',
})
useModalFocus(computed(() => Boolean(logApp.value)), logsDialog, closeLogs, {
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(startAppsPolling)
onBeforeUnmount(stopAppsPolling)
</script>

<template>
  <main class="dashboard-page apps-page">
    <div v-if="snapshot" class="apps-content">
      <div class="apps-page-heading">
        <div><p>APPLICATION MANAGEMENT</p><h1>Apps</h1><span>Manage installed applications, resources, health and updates.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshApps(true)">
          <RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh
        </button>
      </div>

      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>
      <div v-if="operationMessage" class="apps-notice success"><CheckCircle2 :size="15" /> {{ operationMessage }}</div>
      <div v-if="operationError" class="apps-notice error"><AlertTriangle :size="15" /> {{ operationError }}</div>

      <section class="app-summary-grid" aria-label="Application summary">
        <article class="dashboard-card"><span class="tone-blue"><Boxes :size="21" /></span><div><small>Installed Apps</small><strong>{{ snapshot.installedCount }}</strong><p>Live app inventory</p></div></article>
        <article class="dashboard-card"><span class="tone-green"><Play :size="21" /></span><div><small>Running</small><strong>{{ snapshot.runningCount }}</strong><p>{{ Math.round(snapshot.runningCount / Math.max(snapshot.installedCount, 1) * 100) }}% of installed</p></div></article>
        <article class="dashboard-card"><span class="tone-amber"><RefreshCw :size="21" /></span><div><small>Updates Available</small><strong>{{ snapshot.updateCount }}</strong><p>From registered stores</p></div></article>
        <article class="dashboard-card"><span class="tone-violet"><AlertTriangle :size="21" /></span><div><small>Needs Attention</small><strong>{{ snapshot.attentionCount }}</strong><p>Non-standard states</p></div></article>
        <article class="dashboard-card"><span class="tone-cyan"><Activity :size="21" /></span><div><small>Resource Watch</small><strong>{{ snapshot.resourceWatchCount }}</strong><p>Above 80% usage</p></div></article>
      </section>

      <section class="dashboard-card installed-apps-panel">
        <div class="apps-toolbar">
          <label class="apps-local-search">
            <Search :size="15" />
            <span class="sr-only">Search installed applications</span>
            <input v-model="localQuery" type="search" placeholder="Search installed apps…">
            <output aria-live="polite">{{ filteredApps.length }} of {{ snapshot.installedCount }} apps</output>
          </label>
          <div class="apps-status-filters" role="group" aria-label="Filter applications by status">
            <button v-for="filter in ['all', 'running', 'exited', 'attention', 'updates']" :key="filter" type="button" :class="{ active: statusFilter === filter }" @click="statusFilter = filter">
              {{ filter.charAt(0).toUpperCase() + filter.slice(1) }}
            </button>
          </div>
          <label class="apps-sort-control"><span>Sort</span><select v-model="sortBy" aria-label="Sort installed applications"><option value="name">Name</option><option value="status">Status</option><option value="resource">Resource use</option></select></label>
          <div class="apps-view-toggle" role="group" aria-label="Application view">
            <button type="button" aria-label="Grid view" :aria-pressed="viewMode === 'grid'" :class="{ active: viewMode === 'grid' }" @click="viewMode = 'grid'"><Grid2X2 :size="15" /></button>
            <button type="button" aria-label="List view" :aria-pressed="viewMode === 'list'" :class="{ active: viewMode === 'list' }" @click="viewMode = 'list'"><List :size="15" /></button>
          </div>
          <button type="button" class="apps-add-button" aria-haspopup="dialog" @click="customInstallOpen = true">+ Add App</button>
        </div>

        <div class="managed-app-grid" :class="{ 'list-view': viewMode === 'list' }">
          <article v-for="app in filteredApps" :key="app.id" class="managed-app-card">
            <div class="managed-app-topline">
              <span class="managed-app-icon"><img v-if="app.iconUrl" :src="app.iconUrl" alt=""><strong v-else>{{ fallback(app) }}</strong></span>
              <div class="managed-app-title"><strong>{{ app.name }}</strong><small>{{ app.category }}</small></div>
              <span class="managed-app-status" :class="app.status">{{ statusLabel(app.status) }}</span>
            </div>
            <div class="managed-app-usage">
              <span>CPU {{ app.cpuPercent.toFixed(1) }}%</span><i />
              <span>RAM {{ formatBytes(app.memoryBytes) }}</span>
              <em v-if="app.updateAvailable">Update {{ app.updateVersion || 'available' }}</em>
            </div>
            <div class="managed-app-actions">
              <a v-if="app.launchUrl" :href="app.launchUrl" target="_blank" rel="noopener noreferrer"><ExternalLink :size="13" /> Open</a>
              <button v-else type="button" disabled title="No web launch port is reported"><ExternalLink :size="13" /> Open</button>
              <button type="button" :disabled="!app.canManage || app.status === 'restarting'" :title="app.canManage ? undefined : 'Lifecycle control is unavailable for legacy containers'" @click="requestLifecycle(app)">
                <RotateCw v-if="app.status === 'running'" :size="13" /><Play v-else :size="13" /> {{ app.status === 'running' ? 'Restart' : 'Start' }}
              </button>
              <button type="button" :disabled="!app.canManage" :title="app.canManage ? undefined : 'Logs are unavailable for legacy containers'" @click="showLogs(app)"><FileText :size="13" /> Logs</button>
              <button v-if="app.updateAvailable" type="button" class="update-action" :disabled="!app.canManage" @click="requestUpdate(app)"><RefreshCw :size="13" /> Update</button>
              <button v-else type="button" :disabled="!app.canManage || app.status !== 'running'" @click="checkHealth(app)">
                <LoaderCircle v-if="healthStates[app.id] === 'checking'" class="spinning" :size="13" />
                <HeartPulse v-else :size="13" />
                {{ healthStates[app.id] === true ? 'Healthy' : healthStates[app.id] === false ? 'Unhealthy' : 'Health' }}
              </button>
            </div>
          </article>
          <div v-if="!filteredApps.length" class="apps-empty">No applications match the current filters.</div>
        </div>
      </section>

      <section class="apps-detail-grid">
        <article class="dashboard-card apps-detail-card">
          <div class="card-heading-row"><h2>Pending Updates</h2><span>{{ updateApps.length }}</span></div>
          <ul v-if="updateApps.length"><li v-for="app in updateApps.slice(0, 5)" :key="app.id"><strong>{{ app.name }}</strong><span>{{ app.updateVersion || 'New version' }}</span><button type="button" @click="requestUpdate(app)">Review</button></li></ul>
          <p v-else class="apps-detail-empty">All store-managed applications are up to date.</p>
        </article>
        <article class="dashboard-card apps-detail-card">
          <div class="card-heading-row"><h2>Resource Usage</h2><span>LIVE</span></div>
          <ul v-if="topResourceApps.length"><li v-for="app in topResourceApps" :key="app.id"><strong>{{ app.name }}</strong><span>CPU {{ app.cpuPercent.toFixed(1) }}% · {{ formatBytes(app.memoryBytes) }}</span><i :style="{ width: `${Math.min(100, Math.max(app.cpuPercent, app.memoryPercent))}%` }" /></li></ul>
          <p v-else class="apps-detail-empty">Container resource data is not available yet.</p>
        </article>
        <article class="dashboard-card apps-detail-card">
          <div class="card-heading-row"><h2>App Health</h2><span>{{ appsNeedingAttention.length ? 'ATTENTION' : 'STABLE' }}</span></div>
          <ul v-if="appsNeedingAttention.length"><li v-for="app in appsNeedingAttention.slice(0, 5)" :key="app.id"><strong>{{ app.name }}</strong><span>{{ statusLabel(app.status) }}</span></li></ul>
          <p v-else class="apps-detail-empty">No applications are reporting a transitional or unknown state.</p>
        </article>
      </section>
    </div>

    <div v-else-if="error" class="apps-content apps-unavailable-content">
      <div class="apps-page-heading">
        <div><p>APPLICATION MANAGEMENT</p><h1>Apps</h1><span>Manage installed applications, resources, health and updates.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshApps()"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Retry</button>
      </div>
      <div class="apps-notice error" role="alert"><AlertTriangle :size="15" /> Installed application inventory is unavailable. No zero counts or health claims are being shown.</div>

      <section class="app-summary-grid" aria-label="Unavailable application summary">
        <article v-for="item in [
          { label: 'Installed Apps', detail: 'Inventory unavailable', tone: 'tone-blue', icon: Boxes },
          { label: 'Running', detail: 'State unavailable', tone: 'tone-green', icon: Play },
          { label: 'Updates Available', detail: 'Update feed unavailable', tone: 'tone-amber', icon: RefreshCw },
          { label: 'Needs Attention', detail: 'State unavailable', tone: 'tone-violet', icon: AlertTriangle },
          { label: 'Resource Watch', detail: 'Usage unavailable', tone: 'tone-cyan', icon: Activity },
        ]" :key="item.label" class="dashboard-card unavailable">
          <span :class="item.tone"><component :is="item.icon" :size="21" /></span><div><small>{{ item.label }}</small><strong>—</strong><p>{{ item.detail }}</p></div>
        </article>
      </section>

      <section class="dashboard-card installed-apps-panel">
        <div class="apps-toolbar" aria-label="Unavailable application controls">
          <label class="apps-local-search"><Search :size="15" /><span class="sr-only">Search installed applications</span><input type="search" placeholder="Search installed apps…" disabled><output>Unavailable</output></label>
          <div class="apps-status-filters" role="group" aria-label="Application status filters"><button v-for="filter in ['All', 'Running', 'Exited', 'Attention', 'Updates']" :key="filter" type="button" disabled>{{ filter }}</button></div>
          <label class="apps-sort-control"><span>Sort</span><select aria-label="Sort installed applications" disabled><option>Name</option></select></label>
          <div class="apps-view-toggle" role="group" aria-label="Application view"><button type="button" aria-label="Grid view" disabled><Grid2X2 :size="15" /></button><button type="button" aria-label="List view" disabled><List :size="15" /></button></div>
          <button type="button" disabled title="Custom installs are unavailable until the app inventory loads">+ Add App</button>
        </div>
        <div class="apps-unavailable-panel"><AlertTriangle :size="28" /><strong>Installed app inventory unavailable</strong><span>{{ error }}</span><button type="button" @click="refreshApps()"><RefreshCw :size="14" /> Try again</button></div>
      </section>

      <section class="apps-detail-grid">
        <article v-for="item in [
          { title: 'Pending Updates', message: 'The registered update feed cannot be evaluated without the application inventory.' },
          { title: 'Resource Usage', message: 'Container CPU and memory rankings are unavailable until live sources respond.' },
          { title: 'App Health', message: 'No application health or stability claim can be made from missing inventory data.' },
        ]" :key="item.title" class="dashboard-card apps-detail-card unavailable"><div class="card-heading-row"><h2>{{ item.title }}</h2><span>UNAVAILABLE</span></div><p class="apps-detail-empty">{{ item.message }}</p></article>
      </section>
    </div>
    <div v-else class="dashboard-loading" role="status">Loading installed applications…</div>

    <div v-if="pending" class="app-modal-backdrop" @click.self="closeConfirmation">
      <section ref="confirmDialog" class="app-modal dashboard-card" role="dialog" aria-modal="true" aria-labelledby="app-confirm-title" tabindex="-1">
        <button class="app-modal-close" type="button" :disabled="actionRunning" aria-label="Close confirmation" @click="closeConfirmation"><X :size="18" /></button>
        <AlertTriangle :size="27" />
        <h2 id="app-confirm-title">{{ pending.kind === 'update' ? 'Update application?' : `${statusLabel(pending.action || '')} application?` }}</h2>
        <p v-if="pending.kind === 'update'">Update <strong>{{ pending.app.name }}</strong> from its registered app store. Its containers may be unavailable while images are replaced.</p>
        <p v-else>{{ statusLabel(pending.action || '') }} <strong>{{ pending.app.name }}</strong>. Active connections may be interrupted.</p>
        <div class="app-modal-actions"><button type="button" data-modal-initial-focus :disabled="actionRunning" @click="closeConfirmation">Cancel</button><button type="button" :disabled="actionRunning" @click="confirmAction"><LoaderCircle v-if="actionRunning" class="spinning" :size="14" /> Confirm</button></div>
      </section>
    </div>

    <div v-if="logApp" class="app-modal-backdrop" @click.self="closeLogs">
      <section ref="logsDialog" class="app-modal app-logs-modal dashboard-card" role="dialog" aria-modal="true" aria-labelledby="app-logs-title" tabindex="-1">
        <button class="app-modal-close" type="button" data-modal-initial-focus aria-label="Close logs" @click="closeLogs"><X :size="18" /></button>
        <h2 id="app-logs-title">{{ logApp.name }} logs</h2>
        <p>Latest 200 lines from the local compose service.</p>
        <div v-if="logsLoading" class="app-logs-state"><LoaderCircle class="spinning" :size="20" /> Loading logs…</div>
        <div v-else-if="logsError" class="app-logs-state error">{{ logsError }}</div>
        <pre v-else>{{ logs }}</pre>
      </section>
    </div>

    <CustomAppInstallDialog :open="customInstallOpen" @close="customInstallOpen = false" @installed="onCustomInstalled" />
  </main>
</template>
