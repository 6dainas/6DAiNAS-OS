<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
import { computed, inject, nextTick, onMounted, ref, watch } from 'vue'
import { routeLocationKey, routerKey } from 'vue-router'
import { AlertTriangle, Combine, Eject, Eraser, HardDrive, Plus, RefreshCw, Trash2, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { useStorage } from '@/composables/use-storage'
import { appsService } from '@/services/apps'
import { STORAGE_NAME_PATTERN, storageService } from '@/services/storage'
import type { RaidPool, StorageDrive, StorageVolume } from '@/types/storage'

type StorageTab = 'storage' | 'drives'
type DialogState =
  | { kind: 'create' }
  | { kind: 'format'; volume: StorageVolume }
  | { kind: 'remove'; volume: StorageVolume }
  | { kind: 'eject'; drive: StorageDrive }
  | { kind: 'merge' }

/*
 * Storage, UI 2.0 final design: pools as cards, drives and their health in a
 * second tab. Everything that erases or unmounts still needs the name typed
 * exactly, and a merge still stops the running apps first.
 */

const MERGE_PHRASE = 'I AM SURE'

const { snapshot, loading, refreshing, error, refreshStorage } = useStorage()
/*
 * The sidebar's "Storage pools" and "Drives and health" open a tab through
 * ?tab=, and picking a tab here keeps the address in step. The router is
 * optional, so the page also works on its own.
 */
const router = inject(routerKey, null)
const route = inject(routeLocationKey, null)
const tabFromAddress = (value: unknown): StorageTab => (value === 'drives' ? 'drives' : 'storage')
const activeTab = ref<StorageTab>(tabFromAddress(route?.query.tab))
watch(() => route?.query.tab, (tab) => {
  activeTab.value = tabFromAddress(tab)
})
watch(activeTab, (tab) => {
  const wanted = tab === 'drives' ? 'drives' : 'pools'
  if (!router || !route || route.query.tab === wanted) return
  void router.replace({ query: { ...route.query, tab: wanted } })
})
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
  if (!snapshot.value?.drivesAvailable) return t('Drive inventory is unavailable. Refresh before creating storage.')
  if (!unusedDrives.value.length) return t('Insert an unused drive to create storage.')
  return ''
})
const mergeDisabledReason = computed(() => {
  if (!snapshot.value?.storageAvailable) return t('Storage volumes are unavailable. Refresh before merging.')
  if (!merge.value?.enabled) return merge.value?.unavailableReason || t('Merging is unavailable.')
  if (!mergeEligible.value.length && !merge.value.sourceUuids.length) return t('Create at least one extra storage before merging.')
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
/** The USB drive a storage is on, when that drive can be unplugged. */
function usbDrive(volume: StorageVolume): StorageDrive | undefined {
  return snapshot.value?.drives.find((drive) => drive.path === volume.diskPath && canEject(drive))
}

function canEject(drive: StorageDrive): boolean {
  return (drive.diskType === 'USB' || drive.interface === 'USB') && !drive.isSystem
}

const ejectVolumes = computed(() => {
  const state = dialog.value
  return state?.kind === 'eject' ? volumes.value.filter((volume) => volume.diskPath === state.drive.path).map((volume) => volume.name) : []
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

/** One line under the title, from what was really reported. */
const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  const parts: string[] = []
  if (current.storageAvailable && current.totals.size) parts.push(t('{used} used of {size}', { used: formatBytes(current.totals.used), size: formatBytes(current.totals.size) }))
  if (current.drivesAvailable) {
    parts.push(current.drives.length === 1 ? t('1 drive') : t('{count} drives', { count: current.drives.length }))
    if (current.unusedDrives.length) parts.push(t('{count} unused', { count: current.unusedDrives.length }))
    const raidTrouble = current.raidPools.filter((pool) => pool.state !== 'healthy').length
    if (raidTrouble) parts.push(raidTrouble === 1 ? t('1 RAID pool needs attention') : t('{raidTrouble} RAID pools need attention', { raidTrouble }))
    const damaged = current.drives.filter(isDamaged).length
    if (damaged) parts.push(t('{damaged} damaged', { damaged }))
    const attention = current.drives.filter((drive) => drive.healthProblem && !isDamaged(drive)).length
    if (attention) parts.push(attention === 1 ? t('1 needs attention') : t('{attention} need attention', { attention }))
  }
  return parts.join(' · ') || t('Pools, drives and their health')
})

function isDamaged(drive: StorageDrive): boolean {
  return drive.healthy === false || drive.healthProblem?.severity === 'critical'
}

function healthTone(drive: StorageDrive): string {
  if (isDamaged(drive)) return 'bad'
  if (drive.healthProblem) return 'warn'
  return drive.healthy ? 'ok' : 'muted'
}

function healthMark(drive: StorageDrive): string {
  return isDamaged(drive) || drive.healthProblem ? '! ' : drive.healthy ? '✓ ' : ''
}

const raidLabels: Record<RaidPool['state'], { text: string; tone: string }> = {
  healthy: { text: `✓ ${t('Healthy')}`, tone: 'ok' },
  degraded: { text: `! ${t('Degraded')}`, tone: 'bad' },
  rebuilding: { text: t('Rebuilding'), tone: 'warn' },
  errors: { text: `! ${t('Errors found')}`, tone: 'warn' },
  failed: { text: `! ${t('Failed')}`, tone: 'bad' },
}

function raidProgress(pool: RaidPool): string {
  if (pool.progress === undefined) return ''
  return pool.state === 'rebuilding' ? t('Rebuild: {progress}% done', { progress: pool.progress.toFixed(1) }) : t('Check: {progress}% done', { progress: pool.progress.toFixed(1) })
}

function checkedLabel(drive: StorageDrive): string {
  const time = Date.parse(drive.healthCheckedAt ?? '')
  return Number.isFinite(time) ? t('Checked {time}', { time: new Date(time).toLocaleString(dateLocale(), { dateStyle: 'medium', timeStyle: 'short' }) }) : ''
}

function temperatureLabel(drive: StorageDrive): string {
  if (drive.temperatureC === undefined) return 'N/A'
  return `${drive.temperatureC}°C / ${Math.round(drive.temperatureC * 9 / 5 + 32)}°F`
}

function healthLabel(drive: StorageDrive): string {
  if (isDamaged(drive)) return t('Damaged')
  if (drive.healthProblem) return t('Needs attention')
  return drive.healthy ? t('Healthy') : t('Not reported')
}

function driveStatus(drive: StorageDrive): string {
  if (drive.isSystem) return t('System')
  return drive.unused ? t('Unused') : t('In use')
}

function driveInterface(drive: StorageDrive): string {
  return [drive.interface, drive.diskType !== drive.interface ? drive.diskType : ''].filter(Boolean).join(' · ') || t('Not reported')
}

function volumeActionReason(volume: StorageVolume): string {
  if (volume.isSystem) return t('The OS storage cannot be formatted or removed.')
  if (volume.merged) return t('Remove this storage from the merge first.')
  return ''
}

function volumeHintId(volume: StorageVolume): string {
  return `storage-action-hint-${volume.id.replace(/[^A-Za-z0-9_-]/g, '-')}`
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
  operationStep.value = t('Checking running apps…')
  const apps = await appsService.getSnapshot()
  const running = apps.apps.filter((app) => app.status === 'running')
  const legacy = running.filter((app) => !app.canManage)
  if (legacy.length) {
    throw new Error(t('Stop {name} before merging. Legacy containers cannot be stopped from here.', { name: legacy.map((app) => app.name).join(', ') }))
  }
  const stopped: string[] = []
  try {
    for (const app of running) {
      operationStep.value = t('Stopping {name}…', { name: app.name })
      await appsService.setLifecycle(app.id, 'stop')
      stopped.push(app.id)
    }
    operationStep.value = t('Merging storages…')
    await storageService.mergeStorages(mergeSelection.value)
  } finally {
    for (const id of stopped) {
      operationStep.value = t('Restarting apps…')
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
      operationStep.value = createErases.value ? t('Formatting and creating storage…') : t('Creating storage…')
      await storageService.createStorage({ drivePath: createDrivePath.value, name: createName.value.trim(), format: createErases.value })
      operationMessage.value = t('{createName} was created.', { createName: createName.value.trim() })
    } else if (state.kind === 'format') {
      operationStep.value = t('Formatting storage…')
      await storageService.formatStorage(state.volume)
      operationMessage.value = t('{name} was formatted.', { name: state.volume.name })
    } else if (state.kind === 'remove') {
      operationStep.value = t('Removing storage…')
      await storageService.removeStorage(state.volume)
      operationMessage.value = t('{name} was removed. Its drive can be safely disconnected.', { name: state.volume.name })
    } else if (state.kind === 'eject') {
      operationStep.value = t('Ejecting. Unplug the drive only when this is done.')
      await storageService.ejectDrive(state.drive)
      operationMessage.value = t('{model} was ejected. You can unplug it now.', { model: state.drive.model })
    } else {
      await runMerge()
      operationMessage.value = mergeSelection.value.length ? t('Storages were merged into /DATA.') : t('Storages were removed from the merge.')
    }
    operating.value = false
    dialog.value = null
    await refreshStorage(true)
  } catch (reason) {
    dialogError.value = reason instanceof Error ? reason.message : t('The storage operation failed.')
    // Part of the drive may be unmounted already.
    if (state.kind === 'eject') void refreshStorage(true)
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
  <main class="dashboard-page">
    <div v-if="snapshot" class="storage-v2">
      <header class="ui-title">
        <div>
          <h1>{{ t('Storage') }}</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <button class="ui-button" type="button" :disabled="refreshing || loading" @click="refreshStorage(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> {{ t('Refresh') }}</button>
          <button class="ui-button" type="button" :disabled="Boolean(mergeDisabledReason)" :title="mergeDisabledReason || t('Join storages into /DATA with mergerfs (beta)')" @click="openDialog({ kind: 'merge' })"><Combine :size="15" aria-hidden="true" /> {{ t('Merge') }} <span class="ui-pill muted">{{ t('Beta') }}</span></button>
          <button class="ui-button primary" type="button" :disabled="Boolean(createDisabledReason)" :title="createDisabledReason || undefined" @click="openDialog({ kind: 'create' })"><Plus :size="15" aria-hidden="true" /> {{ t('Create Storage') }}</button>
        </div>
      </header>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>
      <p v-if="operationMessage" class="ui-banner ok" role="status">
        <span>✓ {{ operationMessage }}</span>
        <button class="ui-icon-button" type="button" :aria-label="t('Dismiss')" @click="operationMessage = ''"><X :size="14" aria-hidden="true" /></button>
      </p>

      <div class="ui-tabs" role="tablist" :aria-label="t('Storage')">
        <button id="storage-tab-storage" type="button" role="tab" :aria-selected="activeTab === 'storage'" aria-controls="storage-panel-storage" :tabindex="activeTab === 'storage' ? 0 : -1" @click="activeTab = 'storage'" @keydown="onTabKeydown">{{ t('Storage pools') }}{{ snapshot.storageAvailable ? ` ${standaloneVolumes.length + (mergedVolumes.length ? 1 : 0)}` : '' }}</button>
        <button id="storage-tab-drives" type="button" role="tab" :aria-selected="activeTab === 'drives'" aria-controls="storage-panel-drives" :tabindex="activeTab === 'drives' ? 0 : -1" @click="activeTab = 'drives'" @keydown="onTabKeydown">{{ t('Drives and health') }}{{ snapshot.drivesAvailable ? ` ${snapshot.drives.length}` : '' }}</button>
      </div>

      <section v-show="activeTab === 'storage'" id="storage-panel-storage" role="tabpanel" aria-labelledby="storage-tab-storage" class="storage-panel-v2">
        <div v-if="!snapshot.storageAvailable" class="ui-card ui-empty">
          <strong>{{ t('Storage volumes unavailable') }}</strong>
          <span>{{ t('No capacity or format claims are being shown. Refresh to try again.') }}</span>
          <button class="ui-button" type="button" @click="refreshStorage(true)"><RefreshCw :size="14" aria-hidden="true" /> {{ t('Try again') }}</button>
        </div>
        <template v-else>
          <div class="storage-pools">
            <article v-if="mergedVolumes.length || merge?.missingUuids.length" class="ui-card storage-volume merged">
              <div class="ui-card-head">
                <h2>{{ t('Main storage pool') }}</h2>
                <span class="ui-pill muted">{{ t('mergerfs · Beta') }}</span>
              </div>
              <p class="storage-figure"><strong>{{ formatBytes(mergedTotals.used) }}</strong> {{ t('of {size} · {percent}%', { size: formatBytes(mergedTotals.size), percent: mergedTotals.percent }) }}</p>
              <div class="ui-meter storage-usage-bar" :class="[usageTone(mergedTotals.percent), { warn: mergedTotals.percent >= 80 }]" role="progressbar" :aria-label="t('Main storage pool usage')" :aria-valuenow="mergedTotals.percent" aria-valuemin="0" aria-valuemax="100"><i :style="{ width: `${mergedTotals.percent}%` }" /></div>
              <p class="storage-note">{{ mergedVolumes.length === 1 ? t('1 storage joined at {mountPoint}', { mountPoint: merge?.mountPoint }) : t('{count} storages joined at {mountPoint}', { count: mergedVolumes.length, mountPoint: merge?.mountPoint }) }} · {{ t('{available} free', { available: formatBytes(mergedTotals.available) }) }}<template v-if="merge?.missingUuids.length"> · <strong class="storage-missing">{{ t('▲ {count} missing', { count: merge.missingUuids.length }) }}</strong></template></p>
              <ul class="storage-members">
                <li v-for="volume in mergedVolumes" :key="volume.id"><strong>{{ volume.name }}</strong><span>{{ t('{diskModel} · {used} of {size}', { diskModel: volume.diskModel || t('Unknown drive'), used: formatBytes(volume.used), size: formatBytes(volume.size) }) }}</span></li>
              </ul>
              <div class="storage-actions"><button class="ui-button" type="button" :disabled="Boolean(mergeDisabledReason)" :title="mergeDisabledReason || undefined" @click="openDialog({ kind: 'merge' })"><Combine :size="14" aria-hidden="true" /> {{ t('Edit merge') }}</button></div>
            </article>

            <article v-for="volume in standaloneVolumes" :key="volume.id" class="ui-card storage-volume" :data-storage="volume.name">
              <div class="ui-card-head">
                <h2>{{ volume.name }}</h2>
                <span v-if="volume.isSystem" class="ui-pill muted storage-tag">{{ t('OS') }}</span>
              </div>
              <p class="storage-figure"><strong>{{ formatBytes(volume.used) }}</strong> {{ t('of {size} · {percent}%', { size: formatBytes(volume.size), percent: volume.percent }) }}</p>
              <div class="ui-meter storage-usage-bar" :class="[usageTone(volume.percent), { warn: volume.percent >= 80 }]" role="progressbar" :aria-label="t('{name} usage', { name: volume.name })" :aria-valuenow="volume.percent" aria-valuemin="0" aria-valuemax="100" :aria-valuetext="t('{percent}% used', { percent: volume.percent })"><i :style="{ width: `${volume.percent}%` }" /></div>
              <p class="storage-note">{{ t('{available} free ·', { available: formatBytes(volume.available) }) }} <span class="storage-fs">{{ volume.fsType || 'unknown' }}</span> · {{ volume.mountPoint }}<template v-if="volume.fsType.toLowerCase() === 'ext4'"> {{ t('· EXT4 reserves about 1% of space') }}</template></p>
              <p class="storage-note muted">{{ volume.diskModel || t('Unknown drive') }}<template v-if="volume.deviceName"> ({{ volume.deviceName }})</template><template v-if="volume.isSystem"> {{ t('· Holds 6DAiNAS-OS and app data.') }}</template></p>
              <div class="storage-actions">
                <!-- A disabled button gets no hover events in some browsers, so the tooltip sits on a wrapper. -->
                <span class="storage-action-wrap" :title="volumeActionReason(volume) || undefined">
                  <button class="ui-button" type="button" :disabled="Boolean(volumeActionReason(volume))" :aria-label="t('Format {name}', { name: volume.name })" :aria-describedby="volumeActionReason(volume) ? volumeHintId(volume) : undefined" @click="openDialog({ kind: 'format', volume })"><Eraser :size="14" aria-hidden="true" /> {{ t('Format') }}</button>
                </span>
                <span class="storage-action-wrap" :title="volumeActionReason(volume) || undefined">
                  <button class="ui-button danger" type="button" :disabled="Boolean(volumeActionReason(volume))" :aria-label="t('Remove {name}', { name: volume.name })" :aria-describedby="volumeActionReason(volume) ? volumeHintId(volume) : undefined" @click="openDialog({ kind: 'remove', volume })"><Trash2 :size="14" aria-hidden="true" /> {{ t('Remove') }}</button>
                </span>
                <button v-if="usbDrive(volume)" class="ui-button" type="button" :aria-label="t('Eject {name}', { name: volume.name })" @click="openDialog({ kind: 'eject', drive: usbDrive(volume)! })"><Eject :size="14" aria-hidden="true" /> {{ t('Eject') }}</button>
              </div>
              <p v-if="volumeActionReason(volume)" :id="volumeHintId(volume)" class="storage-action-hint">{{ volumeActionReason(volume) }}</p>
            </article>
          </div>

          <div v-if="!snapshot.volumes.length && !merge?.missingUuids.length" class="ui-card ui-empty">
            <strong>{{ t('No storage is mounted yet') }}</strong>
            <span>{{ unusedDrives.length ? t('Create storage from an unused drive to start storing data.') : t('Insert a drive, then create storage from it.') }}</span>
          </div>
        </template>
      </section>

      <section v-show="activeTab === 'drives'" id="storage-panel-drives" role="tabpanel" aria-labelledby="storage-tab-drives" class="storage-panel-v2">
        <div v-if="snapshot.raidPools.length" class="ui-card storage-drives">
          <table class="ui-table">
            <thead><tr><th scope="col">{{ t('RAID and pools') }}</th><th scope="col">{{ t('Type') }}</th><th scope="col">{{ t('Disks working') }}</th><th scope="col">{{ t('State') }}</th></tr></thead>
            <tbody>
              <tr v-for="pool in snapshot.raidPools" :key="pool.id" :data-raid="pool.name">
                <th scope="row" :data-label="t('Name')"><span class="storage-drive-name"><Combine :size="15" aria-hidden="true" /><strong>{{ pool.name }}</strong></span></th>
                <td :data-label="t('Type')">{{ pool.kind }}</td>
                <td :data-label="t('Disks working')">{{ pool.disksTotal ? t('{disksWorking} of {disksTotal}', { disksWorking: pool.disksWorking, disksTotal: pool.disksTotal }) : t('Not reported') }}</td>
                <td :data-label="t('State')"><div class="storage-health"><span class="ui-pill" :class="raidLabels[pool.state].tone">{{ raidLabels[pool.state].text }}</span><small v-if="raidProgress(pool)" class="storage-health-note">{{ raidProgress(pool) }}</small><small v-if="pool.message" class="storage-health-note">{{ pool.message }}</small></div></td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="!snapshot.drivesAvailable" class="ui-card ui-empty">
          <strong>{{ t('Drive inventory unavailable') }}</strong>
          <span>{{ t('Drive health and temperature cannot be shown. Refresh to try again.') }}</span>
          <button class="ui-button" type="button" @click="refreshStorage(true)"><RefreshCw :size="14" aria-hidden="true" /> {{ t('Try again') }}</button>
        </div>
        <template v-else>
          <div v-if="unusedDrives.length" class="ui-banner storage-unused">
            <span><strong>{{ unusedDrives.length === 1 ? t('1 unused drive') : t('{count} unused drives', { count: unusedDrives.length }) }}</strong> · {{ unusedDrives.map((drive) => `${drive.name} (${drive.model}, ${formatBytes(drive.size)})`).join(', ') }}</span>
            <button class="ui-button" type="button" @click="openDialog({ kind: 'create' })"><Plus :size="14" aria-hidden="true" /> {{ t('Create Storage') }}</button>
          </div>
          <div v-if="snapshot.drives.length" class="ui-card storage-drives">
            <table class="ui-table">
              <thead><tr><th scope="col">{{ t('Drive') }}</th><th scope="col">{{ t('Type') }}</th><th scope="col">{{ t('Size') }}</th><th scope="col">{{ t('Health (SMART)') }}</th><th scope="col">{{ t('Temperature') }}</th><th scope="col">{{ t('Status') }}</th></tr></thead>
              <tbody>
                <tr v-for="drive in snapshot.drives" :key="drive.id" :data-drive="drive.name">
                  <th scope="row" :data-label="t('Drive')"><span class="storage-drive-name"><HardDrive :size="15" aria-hidden="true" /><span><strong>{{ drive.model }}</strong><code>{{ drive.path }}</code></span></span></th>
                  <td :data-label="t('Type')">{{ driveInterface(drive) }}</td>
                  <td :data-label="t('Size')">{{ formatBytes(drive.size) }}</td>
                  <td :data-label="t('Health (SMART)')"><div class="storage-health"><span class="ui-pill" :class="healthTone(drive)">{{ healthMark(drive) }}{{ healthLabel(drive) }}</span><small v-if="drive.healthProblem" class="storage-health-note">{{ drive.healthProblem.message }}</small><small v-if="checkedLabel(drive)" class="storage-health-note muted">{{ checkedLabel(drive) }}</small></div></td>
                  <td :data-label="t('Temperature')">{{ temperatureLabel(drive) }}</td>
                  <td :data-label="t('Status')"><span class="ui-pill" :class="drive.unused ? 'info' : 'muted'">{{ driveStatus(drive) }}</span>&nbsp; <button v-if="canEject(drive)" class="ui-button" type="button" :aria-label="t('Eject {model}', { model: drive.model })" @click="openDialog({ kind: 'eject', drive })"><Eject :size="14" aria-hidden="true" /> {{ t('Eject') }}</button></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-else class="ui-card ui-empty"><strong>{{ t('No drives reported') }}</strong><span>{{ t('The storage service did not report any drives.') }}</span></div>
        </template>
      </section>
    </div>

    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('Storage did not load') }}</h1>
      <p>{{ t('Storage information is unavailable. No capacity, health or format claims are being shown.') }}</p>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" :disabled="loading" @click="refreshStorage()">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading storage and drives…') }}</div>

    <div v-if="dialog" class="ui-dialog-backdrop" role="presentation" @click.self="closeDialog">
      <section ref="dialogElement" class="ui-dialog storage-dialog" role="dialog" aria-modal="true" aria-labelledby="storage-dialog-title" aria-describedby="storage-dialog-description">
        <button class="ui-icon-button ui-dialog-close" type="button" :disabled="operating" :aria-label="t('Close')" @click="closeDialog"><X :size="16" aria-hidden="true" /></button>
        <h2 id="storage-dialog-title">{{ dialog.kind === 'create' ? t('Create Storage') : dialog.kind === 'format' ? t('Format {name}?', { name: dialog.volume.name }) : dialog.kind === 'remove' ? t('Remove {name}?', { name: dialog.volume.name }) : dialog.kind === 'eject' ? t('Eject {model}?', { model: dialog.drive.model }) : t('Merge Storages (Beta)') }}</h2>

        <template v-if="dialog.kind === 'create'">
          <p id="storage-dialog-description">{{ t('Choose an unused drive and name the new storage. It is mounted under /media.') }}</p>
          <label class="storage-field"><span>{{ t('Drive') }}</span>
            <select v-model="createDrivePath" data-modal-initial-focus :disabled="operating">
              <option v-for="drive in unusedDrives" :key="drive.path" :value="drive.path">{{ drive.name }} ({{ drive.model }} – {{ formatBytes(drive.size) }})</option>
            </select>
          </label>
          <label class="storage-field"><span>{{ t('Storage name') }}</span><input v-model="createName" type="text" maxlength="32" autocomplete="off" :disabled="operating" :aria-invalid="!createNameValid || createNameTaken" aria-describedby="storage-name-hint"></label>
          <small id="storage-name-hint" class="storage-field-hint" :class="{ invalid: !createNameValid || createNameTaken }">{{ createNameTaken ? t('A storage with this name already exists.') : t('Letters, numbers and underscores, up to 32 characters.') }}</small>
          <fieldset class="storage-choice" :disabled="operating || selectedDrive?.needsFormat">
            <legend class="sr-only">{{ t('Format option') }}</legend>
            <label><input v-model="createFormat" type="radio" :value="true"> <span><strong>{{ t('Format and create') }}</strong><small>{{ t('Erases everything on the drive and creates a fresh filesystem.') }}</small></span></label>
            <label><input v-model="createFormat" type="radio" :value="false"> <span><strong>{{ t('Use existing filesystem') }}</strong><small>{{ t('Mounts the drive as it is. Existing files are kept.') }}</small></span></label>
          </fieldset>
          <div v-if="createErases" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('All data on') }} <strong>{{ selectedDrive?.name || t('the selected drive') }}</strong> {{ t('will be erased. Back up anything you need first.') }}</span></div>
        </template>

        <template v-else-if="dialog.kind === 'format'">
          <p id="storage-dialog-description">{{ t('Formatting erases every file on') }} <strong>{{ dialog.volume.name }}</strong> {{ t('({path}, {used} used). Apps and shares that use it will lose their data.', { path: dialog.volume.path, used: formatBytes(dialog.volume.used) }) }}</p>
          <div class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('All data on this storage will be erased. This cannot be undone.') }}</span></div>
        </template>

        <template v-else-if="dialog.kind === 'remove'">
          <p id="storage-dialog-description">{{ t('Removing unmounts') }} <strong>{{ dialog.volume.name }}</strong> {{ t('and removes its shares so the drive ({diskPath}) can be disconnected. Files on the drive are not deleted, but apps using this storage will stop working.', { diskPath: dialog.volume.diskPath }) }}</p>
          <div v-if="removeSiblings.length" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('{name} on the same drive will also be removed.', { name: removeSiblings.map((volume) => volume.name).join(', ') }) }}</span></div>
        </template>

        <template v-else-if="dialog.kind === 'eject'">
          <p id="storage-dialog-description">{{ t('This finishes writing to the drive ({path}) and turns it off so you can unplug it.', { path: dialog.drive.path }) }}{{ ejectVolumes.length ? ` ${t('{names} will not be available until you plug it in again.', { names: ejectVolumes.join(', ') })}` : '' }} {{ t('Files on it are kept.') }}</p>
        </template>

        <template v-else>
          <p id="storage-dialog-description">{{ t('Checked storages are pooled into {mountPoint} with mergerfs. Running apps are stopped during the merge and started again afterwards.', { mountPoint: merge?.mountPoint || '/DATA' }) }}</p>
          <div class="ui-banner warn" role="note"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('A pool is not a backup. Each file is on one disk only, so when a disk fails, the files on it are gone.') }}</span></div>
          <fieldset class="storage-choice" :disabled="operating">
            <legend class="sr-only">{{ t('Storages to merge') }}</legend>
            <label v-for="volume in mergeEligible" :key="volume.uuid"><input v-model="mergeSelection" type="checkbox" :value="volume.uuid" :data-modal-initial-focus="volume === mergeEligible[0] || undefined"> <span><strong>{{ volume.name }}</strong><small>{{ formatBytes(volume.used) }} / {{ formatBytes(volume.size) }}</small></span></label>
            <label v-for="uuid in merge?.missingUuids ?? []" :key="uuid" class="missing"><input v-model="mergeSelection" type="checkbox" :value="uuid"> <span><strong>{{ t('Missing storage') }}</strong><small>{{ uuid }}</small></span></label>
            <p v-if="!mergeEligible.length" class="storage-field-hint">{{ t('No storage created by 6DAiNAS-OS is available to merge. The OS storage always stays part of /DATA.') }}</p>
          </fieldset>
          <div class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('Beta: merging may clear personal data and break installed apps. Back up first and prefer doing this on a new system.') }}<template v-if="mergeSplits"> {{ t('Storages you uncheck leave the pool and their data no longer appears in /DATA.') }}</template></span></div>
        </template>

        <label v-if="requiredPhrase" class="storage-field storage-confirm-field"><span>{{ t('Type') }} <strong>{{ requiredPhrase }}</strong> {{ t('to confirm') }}</span><input v-model="confirmText" type="text" autocomplete="off" spellcheck="false" :disabled="operating" :data-modal-initial-focus="dialog.kind === 'format' || dialog.kind === 'remove' || undefined" @keyup.enter="confirmDialog"></label>
        <p v-if="dialogError" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ dialogError }}</span></p>
        <p v-if="operating && operationStep" class="storage-step" role="status">{{ operationStep }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="operating" @click="closeDialog">{{ t('Cancel') }}</button>
          <button class="ui-button storage-confirm" :class="requiredPhrase ? 'danger solid' : 'primary'" type="button" :disabled="!confirmReady" @click="confirmDialog">
            {{ operating ? t('Working…') : dialog.kind === 'create' ? (createErases ? t('Format and Create') : t('Create')) : dialog.kind === 'format' ? t('Format') : dialog.kind === 'remove' ? t('Remove') : dialog.kind === 'eject' ? t('Eject') : t('Merge') }}
          </button>
        </div>
      </section>
    </div>
  </main>
</template>
