<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle,
  CheckCircle2,
  Combine,
  Database,
  Eraser,
  HardDrive,
  HardDriveDownload,
  LoaderCircle,
  Plus,
  RefreshCw,
  Thermometer,
  Trash2,
  X,
} from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { useStorage } from '@/composables/use-storage'
import { appsService } from '@/services/apps'
import { STORAGE_NAME_PATTERN, storageService } from '@/services/storage'
import type { StorageDrive, StorageVolume } from '@/types/storage'

type StorageTab = 'storage' | 'drives'
type DialogState =
  | { kind: 'create' }
  | { kind: 'format'; volume: StorageVolume }
  | { kind: 'remove'; volume: StorageVolume }
  | { kind: 'merge' }

const MERGE_PHRASE = 'I AM SURE'

const { snapshot, loading, refreshing, error, refreshStorage } = useStorage()
const activeTab = ref<StorageTab>('storage')
const dialog = ref<DialogState | null>(null)
const dialogElement = ref<HTMLElement | null>(null)
const confirmText = ref('')
const createDrivePath = ref('')
const createName = ref('')
const createFormat = ref(true)
const mergeSelection = ref<string[]>([])
const operating = ref(false)
const operationStep = ref('')
const dialogError = ref('')
const operationMessage = ref('')

const volumes = computed(() => snapshot.value?.volumes ?? [])
const standaloneVolumes = computed(() => volumes.value.filter((volume) => !volume.merged))
const mergedVolumes = computed(() => volumes.value.filter((volume) => volume.merged))
const unusedDrives = computed(() => snapshot.value?.unusedDrives ?? [])
const mergeEligible = computed(() => volumes.value.filter((volume) => !volume.isSystem && volume.uuid && volume.persistedIn === 'casaos'))
const merge = computed(() => snapshot.value?.merge)
const mergedTotals = computed(() => {
  const size = mergedVolumes.value.reduce((sum, volume) => sum + volume.size, 0)
  const used = mergedVolumes.value.reduce((sum, volume) => sum + volume.used, 0)
  return { size, used, available: Math.max(0, size - used), percent: size ? Math.min(100, Math.round((used / size) * 100)) : 0 }
})

const createDisabledReason = computed(() => {
  if (!snapshot.value?.drivesAvailable) return 'Drive inventory is unavailable. Refresh before creating storage.'
  if (!unusedDrives.value.length) return 'Insert an unused drive to create storage.'
  return ''
})
const mergeDisabledReason = computed(() => {
  if (!snapshot.value?.storageAvailable) return 'Storage volumes are unavailable. Refresh before merging.'
  if (!merge.value?.enabled) return merge.value?.unavailableReason || 'Merging is unavailable.'
  if (!mergeEligible.value.length && !merge.value.sourceUuids.length) return 'Create at least one extra storage before merging.'
  return ''
})

const selectedDrive = computed(() => unusedDrives.value.find((drive) => drive.path === createDrivePath.value))
const createNameValid = computed(() => STORAGE_NAME_PATTERN.test(createName.value.trim()))
const createNameTaken = computed(() => volumes.value.some((volume) => volume.name.toLocaleLowerCase() === createName.value.trim().toLocaleLowerCase()))
const createErases = computed(() => createFormat.value || Boolean(selectedDrive.value?.needsFormat))
const requiredPhrase = computed(() => {
  const state = dialog.value
  if (!state) return ''
  if (state.kind === 'format' || state.kind === 'remove') return state.volume.name
  if (state.kind === 'merge') return MERGE_PHRASE
  return createErases.value ? createName.value.trim() : ''
})
const mergeChanged = computed(() => {
  const current = [...(merge.value?.sourceUuids ?? [])].sort().join('|')
  return [...mergeSelection.value].sort().join('|') !== current
})
const mergeSplits = computed(() => (merge.value?.sourceUuids ?? []).some((uuid) => !mergeSelection.value.includes(uuid)))
const confirmReady = computed(() => {
  const state = dialog.value
  if (!state || operating.value) return false
  if (state.kind === 'create') {
    if (!selectedDrive.value || !createNameValid.value || createNameTaken.value) return false
  }
  if (state.kind === 'merge' && !mergeChanged.value) return false
  return !requiredPhrase.value || confirmText.value === requiredPhrase.value
})
const removeSiblings = computed(() => {
  const state = dialog.value
  if (state?.kind !== 'remove') return []
  return volumes.value.filter((volume) => volume.diskPath === state.volume.diskPath && volume.id !== state.volume.id)
})

function formatBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const index = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1)
  return `${(value / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`
}

function usageTone(percent: number): string {
  return percent >= 90 ? 'critical' : percent >= 80 ? 'warning' : ''
}

function temperatureLabel(drive: StorageDrive): string {
  if (drive.temperatureC === undefined) return 'N/A'
  return `${drive.temperatureC}°C / ${Math.round(drive.temperatureC * 9 / 5 + 32)}°F`
}

function healthLabel(drive: StorageDrive): string {
  return drive.healthy === undefined ? 'Not reported' : drive.healthy ? 'Healthy' : 'Damaged'
}

function driveStatus(drive: StorageDrive): string {
  if (drive.isSystem) return 'System'
  return drive.unused ? 'Unused' : 'In use'
}

function driveInterface(drive: StorageDrive): string {
  return [drive.interface, drive.diskType !== drive.interface ? drive.diskType : ''].filter(Boolean).join(' · ') || 'Not reported'
}

function volumeActionReason(volume: StorageVolume): string {
  if (volume.isSystem) return 'The OS storage cannot be formatted or removed.'
  if (volume.merged) return 'Remove this storage from the merge first.'
  return ''
}

function nextStorageName(): string {
  const numbers = volumes.value
    .map((volume) => /^Storage(\d+)$/.exec(volume.name)?.[1])
    .map((value) => value ? Number(value) : 0)
  return `Storage${Math.max(0, ...numbers) + 1}`
}

function openDialog(state: DialogState): void {
  dialogError.value = ''
  confirmText.value = ''
  operationStep.value = ''
  if (state.kind === 'create') {
    createDrivePath.value = unusedDrives.value[0]?.path ?? ''
    createName.value = nextStorageName()
    createFormat.value = true
  }
  if (state.kind === 'merge') {
    const known = new Set(mergeEligible.value.map((volume) => volume.uuid))
    mergeSelection.value = (merge.value?.sourceUuids ?? []).filter((uuid) => known.has(uuid) || merge.value?.missingUuids.includes(uuid))
  }
  dialog.value = state
}

function closeDialog(): void {
  if (operating.value) return
  dialog.value = null
}

watch(createErases, () => { confirmText.value = '' })

async function runMerge(): Promise<void> {
  operationStep.value = 'Checking running apps…'
  const apps = await appsService.getSnapshot()
  const running = apps.apps.filter((app) => app.status === 'running')
  const legacy = running.filter((app) => !app.canManage)
  if (legacy.length) {
    throw new Error(`Stop ${legacy.map((app) => app.name).join(', ')} before merging. Legacy containers cannot be stopped from here.`)
  }
  const stopped: string[] = []
  try {
    for (const app of running) {
      operationStep.value = `Stopping ${app.name}…`
      await appsService.setLifecycle(app.id, 'stop')
      stopped.push(app.id)
    }
    operationStep.value = 'Merging storages…'
    await storageService.mergeStorages(mergeSelection.value)
  } finally {
    for (const id of stopped) {
      operationStep.value = 'Restarting apps…'
      await appsService.setLifecycle(id, 'start').catch(() => undefined)
    }
  }
}

async function confirmDialog(): Promise<void> {
  const state = dialog.value
  if (!state || !confirmReady.value) return
  operating.value = true
  dialogError.value = ''
  operationMessage.value = ''
  try {
    if (state.kind === 'create') {
      operationStep.value = createErases.value ? 'Formatting and creating storage…' : 'Creating storage…'
      await storageService.createStorage({ drivePath: createDrivePath.value, name: createName.value.trim(), format: createErases.value })
      operationMessage.value = `${createName.value.trim()} was created.`
    } else if (state.kind === 'format') {
      operationStep.value = 'Formatting storage…'
      await storageService.formatStorage(state.volume)
      operationMessage.value = `${state.volume.name} was formatted.`
    } else if (state.kind === 'remove') {
      operationStep.value = 'Removing storage…'
      await storageService.removeStorage(state.volume)
      operationMessage.value = `${state.volume.name} was removed. Its drive can be safely disconnected.`
    } else {
      await runMerge()
      operationMessage.value = mergeSelection.value.length ? 'Storages were merged into /DATA.' : 'Storages were removed from the merge.'
    }
    operating.value = false
    dialog.value = null
    await refreshStorage(true)
  } catch (reason) {
    dialogError.value = reason instanceof Error ? reason.message : 'The storage operation failed.'
  } finally {
    operating.value = false
    operationStep.value = ''
  }
}

const tabOrder: StorageTab[] = ['storage', 'drives']
async function onTabKeydown(event: KeyboardEvent): Promise<void> {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const index = tabOrder.indexOf(activeTab.value)
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? tabOrder.length - 1
    : (index + (event.key === 'ArrowRight' ? 1 : -1) + tabOrder.length) % tabOrder.length
  activeTab.value = tabOrder[next]
  await nextTick()
  document.getElementById(`storage-tab-${tabOrder[next]}`)?.focus()
}

useModalFocus(computed(() => Boolean(dialog.value)), dialogElement, closeDialog, {
  canClose: () => !operating.value,
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(() => { void refreshStorage(Boolean(snapshot.value)) })
</script>

<template>
  <main class="dashboard-page storage-page">
    <div v-if="snapshot" class="apps-content storage-content">
      <div class="apps-page-heading storage-heading">
        <div><p>STORAGE MANAGEMENT</p><h1>Storage</h1><span>Create, format, remove and merge local storage, and check drive health.</span></div>
        <div class="storage-heading-actions">
          <button type="button" :disabled="refreshing || loading" @click="refreshStorage(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
          <button type="button" :disabled="Boolean(mergeDisabledReason)" :title="mergeDisabledReason || 'Merge storages into /DATA with mergerfs (beta)'" @click="openDialog({ kind: 'merge' })"><Combine :size="15" /> Merge <em>Beta</em></button>
          <button type="button" class="primary" :disabled="Boolean(createDisabledReason)" :title="createDisabledReason || undefined" @click="openDialog({ kind: 'create' })"><Plus :size="15" /> Create Storage</button>
        </div>
      </div>

      <div v-if="snapshot.warnings.length" class="apps-notice warning" role="status"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>
      <div v-if="operationMessage" class="apps-notice success" role="status"><CheckCircle2 :size="15" /> {{ operationMessage }}</div>

      <section class="app-summary-grid storage-summary-grid" aria-label="Storage summary">
        <article class="dashboard-card" :class="{ unavailable: !snapshot.storageAvailable }"><span class="tone-blue"><Database :size="21" /></span><div><small>Total Capacity</small><strong>{{ snapshot.storageAvailable ? formatBytes(snapshot.totals.size) : '—' }}</strong><p>{{ snapshot.storageAvailable ? `${snapshot.volumes.length} mounted ${snapshot.volumes.length === 1 ? 'storage' : 'storages'}` : 'Volumes unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.storageAvailable }"><span class="tone-violet"><HardDrive :size="21" /></span><div><small>Used</small><strong>{{ snapshot.storageAvailable ? formatBytes(snapshot.totals.used) : '—' }}</strong><p>{{ snapshot.storageAvailable ? `${snapshot.totals.percent}% of capacity` : 'Usage unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.storageAvailable }"><span class="tone-green"><CheckCircle2 :size="21" /></span><div><small>Available</small><strong>{{ snapshot.storageAvailable ? formatBytes(snapshot.totals.available) : '—' }}</strong><p>Free across all storages</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.drivesAvailable }"><span class="tone-cyan"><HardDriveDownload :size="21" /></span><div><small>Drives</small><strong>{{ snapshot.drivesAvailable ? snapshot.drives.length : '—' }}</strong><p>{{ snapshot.drivesAvailable ? `${snapshot.unusedDrives.length} unused` : 'Inventory unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.drivesAvailable }"><span class="tone-amber"><AlertTriangle :size="21" /></span><div><small>Drive Health</small><strong>{{ snapshot.drivesAvailable ? snapshot.drives.filter((drive) => drive.healthy === false).length : '—' }}</strong><p>{{ snapshot.drivesAvailable ? 'Drives reporting damage' : 'Health unavailable' }}</p></div></article>
      </section>

      <section class="dashboard-card storage-panel">
        <div class="storage-tabs" role="tablist" aria-label="Storage Manager views">
          <button id="storage-tab-storage" type="button" role="tab" :aria-selected="activeTab === 'storage'" aria-controls="storage-panel-storage" :tabindex="activeTab === 'storage' ? 0 : -1" :class="{ active: activeTab === 'storage' }" @click="activeTab = 'storage'" @keydown="onTabKeydown">Storage <span>{{ snapshot.storageAvailable ? snapshot.volumes.length : '—' }}</span></button>
          <button id="storage-tab-drives" type="button" role="tab" :aria-selected="activeTab === 'drives'" aria-controls="storage-panel-drives" :tabindex="activeTab === 'drives' ? 0 : -1" :class="{ active: activeTab === 'drives' }" @click="activeTab = 'drives'" @keydown="onTabKeydown">Drives <span>{{ snapshot.drivesAvailable ? snapshot.drives.length : '—' }}</span></button>
        </div>

        <div v-show="activeTab === 'storage'" id="storage-panel-storage" role="tabpanel" aria-labelledby="storage-tab-storage" class="storage-tabpanel">
          <div v-if="!snapshot.storageAvailable" class="apps-unavailable-panel"><AlertTriangle :size="28" /><strong>Storage volumes unavailable</strong><span>No capacity or format claims are being shown. Refresh to try again.</span><button type="button" @click="refreshStorage(true)"><RefreshCw :size="14" /> Try again</button></div>
          <template v-else>
            <article v-if="mergedVolumes.length || merge?.missingUuids.length" class="storage-volume merged">
              <div class="storage-volume-main">
                <span class="storage-volume-icon"><Combine :size="22" /></span>
                <div class="storage-volume-title">
                  <h2>Merged Storage <em class="storage-tag beta">BETA</em></h2>
                  <p>mergerfs · mounted at {{ merge?.mountPoint }} · {{ mergedVolumes.length }} {{ mergedVolumes.length === 1 ? 'storage' : 'storages' }}<template v-if="merge?.missingUuids.length">, <strong class="storage-missing">{{ merge.missingUuids.length }} missing</strong></template></p>
                  <p>{{ formatBytes(mergedTotals.available) }} available of {{ formatBytes(mergedTotals.size) }}</p>
                </div>
                <div class="storage-volume-actions"><button type="button" :disabled="Boolean(mergeDisabledReason)" :title="mergeDisabledReason || undefined" @click="openDialog({ kind: 'merge' })"><Combine :size="13" /> Edit merge</button></div>
              </div>
              <div class="storage-usage-bar" :class="usageTone(mergedTotals.percent)" role="progressbar" aria-label="Merged storage usage" :aria-valuenow="mergedTotals.percent" aria-valuemin="0" aria-valuemax="100"><i :style="{ width: `${mergedTotals.percent}%` }" /></div>
              <ul class="storage-merge-members">
                <li v-for="volume in mergedVolumes" :key="volume.id"><strong>{{ volume.name }}</strong><span>{{ volume.diskModel || 'Unknown drive' }} · {{ formatBytes(volume.used) }} / {{ formatBytes(volume.size) }}</span></li>
              </ul>
            </article>

            <article v-for="volume in standaloneVolumes" :key="volume.id" class="storage-volume" :data-storage="volume.name">
              <div class="storage-volume-main">
                <span class="storage-volume-icon"><Database :size="22" /></span>
                <div class="storage-volume-title">
                  <h2>{{ volume.name }} <em v-if="volume.isSystem" class="storage-tag">OS</em></h2>
                  <p>Single drive storage · <span class="storage-fs">{{ volume.fsType || 'unknown' }}</span> · {{ volume.mountPoint }}</p>
                  <p>{{ volume.diskModel || 'Unknown drive' }}<template v-if="volume.deviceName"> ({{ volume.deviceName }})</template></p>
                </div>
                <dl class="storage-volume-figures">
                  <div><dt>Used</dt><dd>{{ formatBytes(volume.used) }}</dd></div>
                  <div><dt>Available</dt><dd>{{ formatBytes(volume.available) }}</dd></div>
                  <div><dt>Total</dt><dd>{{ formatBytes(volume.size) }}</dd></div>
                </dl>
                <div class="storage-volume-actions">
                  <button type="button" :disabled="Boolean(volumeActionReason(volume))" :title="volumeActionReason(volume) || undefined" :aria-label="`Format ${volume.name}`" @click="openDialog({ kind: 'format', volume })"><Eraser :size="13" /> Format</button>
                  <button type="button" class="danger" :disabled="Boolean(volumeActionReason(volume))" :title="volumeActionReason(volume) || undefined" :aria-label="`Remove ${volume.name}`" @click="openDialog({ kind: 'remove', volume })"><Trash2 :size="13" /> Remove</button>
                </div>
              </div>
              <div class="storage-usage-bar" :class="usageTone(volume.percent)" role="progressbar" :aria-label="`${volume.name} usage`" :aria-valuenow="volume.percent" aria-valuemin="0" aria-valuemax="100" :aria-valuetext="`${volume.percent}% used`"><i :style="{ width: `${volume.percent}%` }" /></div>
              <small class="storage-usage-caption">{{ volume.percent }}% used<template v-if="volume.fsType.toLowerCase() === 'ext4'"> · EXT4 reserves about 1% of space</template></small>
            </article>

            <div v-if="!snapshot.volumes.length && !merge?.missingUuids.length" class="storage-empty"><Database :size="28" /><strong>No storage is mounted yet</strong><span>{{ unusedDrives.length ? 'Create storage from an unused drive to start storing data.' : 'Insert a drive, then create storage from it.' }}</span></div>
          </template>
        </div>

        <div v-show="activeTab === 'drives'" id="storage-panel-drives" role="tabpanel" aria-labelledby="storage-tab-drives" class="storage-tabpanel">
          <div v-if="!snapshot.drivesAvailable" class="apps-unavailable-panel"><AlertTriangle :size="28" /><strong>Drive inventory unavailable</strong><span>Drive health and temperature cannot be shown. Refresh to try again.</span><button type="button" @click="refreshStorage(true)"><RefreshCw :size="14" /> Try again</button></div>
          <template v-else>
            <div v-if="unusedDrives.length" class="storage-unused">
              <div><strong>{{ unusedDrives.length }} unused {{ unusedDrives.length === 1 ? 'drive' : 'drives' }}</strong><span>{{ unusedDrives.map((drive) => `${drive.name} (${drive.model}, ${formatBytes(drive.size)})`).join(', ') }}</span></div>
              <button type="button" @click="openDialog({ kind: 'create' })"><Plus :size="13" /> Create Storage</button>
            </div>
            <div v-if="snapshot.drives.length" class="storage-table-scroll">
              <table class="storage-drive-table">
                <thead><tr><th scope="col">Device</th><th scope="col">Model</th><th scope="col">Size</th><th scope="col">Interface</th><th scope="col">Health</th><th scope="col">Temperature</th><th scope="col">Status</th></tr></thead>
                <tbody>
                  <tr v-for="drive in snapshot.drives" :key="drive.id" :data-drive="drive.name">
                    <th scope="row" data-label="Device"><span class="storage-drive-device"><HardDrive :size="15" aria-hidden="true" /><span><strong>{{ drive.name }}</strong><small>{{ drive.path }}</small></span></span></th>
                    <td data-label="Model">{{ drive.model }}</td>
                    <td data-label="Size">{{ formatBytes(drive.size) }}</td>
                    <td data-label="Interface">{{ driveInterface(drive) }}</td>
                    <td data-label="Health"><span class="storage-health" :class="{ unhealthy: drive.healthy === false, unknown: drive.healthy === undefined }">{{ healthLabel(drive) }}</span></td>
                    <td data-label="Temperature"><span class="storage-temperature"><Thermometer :size="13" aria-hidden="true" />{{ temperatureLabel(drive) }}</span></td>
                    <td data-label="Status"><span class="storage-drive-status" :class="driveStatus(drive).toLowerCase().replace(' ', '-')">{{ driveStatus(drive) }}</span></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="storage-empty"><HardDrive :size="28" /><strong>No drives reported</strong><span>The storage service did not report any drives.</span></div>
          </template>
        </div>
      </section>
    </div>

    <div v-else-if="error" class="apps-content storage-content">
      <div class="apps-page-heading storage-heading">
        <div><p>STORAGE MANAGEMENT</p><h1>Storage</h1><span>Create, format, remove and merge local storage, and check drive health.</span></div>
        <div class="storage-heading-actions"><button type="button" :disabled="loading" @click="refreshStorage()"><RefreshCw :size="15" :class="{ spinning: loading }" /> Retry</button></div>
      </div>
      <div class="apps-notice error" role="alert"><AlertTriangle :size="15" /> Storage information is unavailable. No capacity, health or format claims are being shown.</div>
      <section class="dashboard-card storage-panel">
        <div class="apps-unavailable-panel"><AlertTriangle :size="28" /><strong>Storage Manager unavailable</strong><span>{{ error }}</span><button type="button" @click="refreshStorage()"><RefreshCw :size="14" /> Try again</button></div>
      </section>
    </div>
    <div v-else class="dashboard-loading" role="status">Loading storage and drives…</div>

    <div v-if="dialog" class="app-modal-backdrop" role="presentation" @click.self="closeDialog">
      <section ref="dialogElement" class="app-modal dashboard-card storage-dialog" role="dialog" aria-modal="true" aria-labelledby="storage-dialog-title" aria-describedby="storage-dialog-description" tabindex="-1">
        <button class="app-modal-close" type="button" :disabled="operating" aria-label="Close dialog" @click="closeDialog"><X :size="17" /></button>
        <header>
          <Plus v-if="dialog.kind === 'create'" :size="22" />
          <Eraser v-else-if="dialog.kind === 'format'" :size="22" />
          <Trash2 v-else-if="dialog.kind === 'remove'" :size="22" />
          <Combine v-else :size="22" />
          <div>
            <p>{{ dialog.kind === 'create' && !createErases ? 'STORAGE SETUP' : 'DESTRUCTIVE ACTION' }}</p>
            <h2 id="storage-dialog-title">{{ dialog.kind === 'create' ? 'Create Storage' : dialog.kind === 'format' ? `Format ${dialog.volume.name}?` : dialog.kind === 'remove' ? `Remove ${dialog.volume.name}?` : 'Merge Storages (Beta)' }}</h2>
          </div>
        </header>

        <template v-if="dialog.kind === 'create'">
          <p id="storage-dialog-description">Choose an unused drive and name the new storage. It is mounted under /media.</p>
          <label><span>Drive</span>
            <select v-model="createDrivePath" data-modal-initial-focus :disabled="operating">
              <option v-for="drive in unusedDrives" :key="drive.path" :value="drive.path">{{ drive.name }} ({{ drive.model }} – {{ formatBytes(drive.size) }})</option>
            </select>
          </label>
          <label><span>Storage name</span><input v-model="createName" type="text" maxlength="32" autocomplete="off" :disabled="operating" :aria-invalid="!createNameValid || createNameTaken" aria-describedby="storage-name-hint"></label>
          <small id="storage-name-hint" class="storage-field-hint" :class="{ invalid: !createNameValid || createNameTaken }">{{ createNameTaken ? 'A storage with this name already exists.' : 'Letters, numbers and underscores, up to 32 characters.' }}</small>
          <fieldset class="storage-format-choice" :disabled="operating || selectedDrive?.needsFormat">
            <legend class="sr-only">Format option</legend>
            <label><input v-model="createFormat" type="radio" :value="true"> <span><strong>Format and create</strong><small>Erases everything on the drive and creates a fresh filesystem.</small></span></label>
            <label><input v-model="createFormat" type="radio" :value="false"> <span><strong>Use existing filesystem</strong><small>Mounts the drive as it is. Existing files are kept.</small></span></label>
          </fieldset>
          <div v-if="createErases" class="storage-danger-callout" role="alert"><AlertTriangle :size="15" /> <span>All data on <strong>{{ selectedDrive?.name || 'the selected drive' }}</strong> will be erased. Back up anything you need first.</span></div>
        </template>

        <template v-else-if="dialog.kind === 'format'">
          <p id="storage-dialog-description">Formatting erases every file on <strong>{{ dialog.volume.name }}</strong> ({{ dialog.volume.path }}, {{ formatBytes(dialog.volume.used) }} used). Apps and shares that use it will lose their data.</p>
          <div class="storage-danger-callout" role="alert"><AlertTriangle :size="15" /> <span>All data on this storage will be erased. This cannot be undone.</span></div>
        </template>

        <template v-else-if="dialog.kind === 'remove'">
          <p id="storage-dialog-description">Removing unmounts <strong>{{ dialog.volume.name }}</strong> and removes its shares so the drive ({{ dialog.volume.diskPath }}) can be disconnected. Files on the drive are not deleted, but apps using this storage will stop working.</p>
          <div v-if="removeSiblings.length" class="storage-danger-callout" role="alert"><AlertTriangle :size="15" /> <span>{{ removeSiblings.map((volume) => volume.name).join(', ') }} on the same drive will also be removed.</span></div>
        </template>

        <template v-else>
          <p id="storage-dialog-description">Checked storages are pooled into {{ merge?.mountPoint || '/DATA' }} with mergerfs. Running apps are stopped during the merge and started again afterwards.</p>
          <fieldset class="storage-merge-list" :disabled="operating">
            <legend class="sr-only">Storages to merge</legend>
            <label v-for="volume in mergeEligible" :key="volume.uuid"><input v-model="mergeSelection" type="checkbox" :value="volume.uuid" :data-modal-initial-focus="volume === mergeEligible[0] || undefined"> <span><strong>{{ volume.name }}</strong><small>{{ formatBytes(volume.used) }} / {{ formatBytes(volume.size) }}</small></span></label>
            <label v-for="uuid in merge?.missingUuids ?? []" :key="uuid" class="missing"><input v-model="mergeSelection" type="checkbox" :value="uuid"> <span><strong>Missing storage</strong><small>{{ uuid }}</small></span></label>
            <p v-if="!mergeEligible.length" class="storage-field-hint">No storage created by 6DAiNAS-OS is available to merge. The OS storage always stays part of /DATA.</p>
          </fieldset>
          <div class="storage-danger-callout" role="alert"><AlertTriangle :size="15" /> <span>Beta: merging may clear personal data and break installed apps. Back up first and prefer doing this on a new system.<template v-if="mergeSplits"> Storages you uncheck leave the pool and their data no longer appears in /DATA.</template></span></div>
        </template>

        <label v-if="requiredPhrase" class="storage-confirm-field"><span>Type <strong>{{ requiredPhrase }}</strong> to confirm</span><input v-model="confirmText" type="text" autocomplete="off" spellcheck="false" :disabled="operating" :data-modal-initial-focus="dialog.kind === 'format' || dialog.kind === 'remove' || undefined" @keyup.enter="confirmDialog"></label>
        <div v-if="dialogError" class="apps-notice error" role="alert"><AlertTriangle :size="14" /> {{ dialogError }}</div>
        <p v-if="operating && operationStep" class="storage-operation-step" role="status"><LoaderCircle :size="14" class="spinning" /> {{ operationStep }}</p>
        <footer>
          <button type="button" :disabled="operating" @click="closeDialog">Cancel</button>
          <button type="button" class="storage-confirm" :class="{ danger: Boolean(requiredPhrase) }" :disabled="!confirmReady" @click="confirmDialog">
            <LoaderCircle v-if="operating" :size="14" class="spinning" />
            {{ operating ? 'Working…' : dialog.kind === 'create' ? (createErases ? 'Format and Create' : 'Create') : dialog.kind === 'format' ? 'Format' : dialog.kind === 'remove' ? 'Remove' : 'Merge' }}
          </button>
        </footer>
      </section>
    </div>
  </main>
</template>
