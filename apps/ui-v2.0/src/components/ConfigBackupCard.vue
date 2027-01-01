<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, Archive, Download, LoaderCircle, RotateCcw, Upload, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import {
  downloadBackup,
  getBackupOverview,
  saveBackupSettings,
  startBackup,
  startRestore,
  uploadBackup,
  type BackupOverview,
  type BackupSettings,
  type ConfigBackup,
} from '@/services/config-backup'
import { ApiError } from '@/services/http'
import { reloadPage } from '@/services/system-settings'
import { downloadBlob } from '@/utils/download'

/* Configuration backups: the nightly schedule, where they go, and the list to download or restore (#199). */

const POLL_MS = 2_000
const SHOWN = 5
const KEEP_CHOICES = [3, 7, 14, 30, 90]

const overview = ref<BackupOverview | null>(null)
const loadError = ref('')
const error = ref('')
const notice = ref('')
const busy = ref(false)
const restoring = ref(false)
const showAll = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)
let timer: number | undefined

function message(reason: unknown, fallback: string): string {
  return reason instanceof Error && reason.message ? reason.message : fallback
}

async function load(): Promise<void> {
  window.clearTimeout(timer)
  const before = overview.value?.running
  try {
    const next = await getBackupOverview()
    overview.value = next
    loadError.value = ''
    if (restoring.value && next.running !== 'restore') {
      restoring.value = false
      if (next.lastRestore.result === 'ok') {
        reloadPage()
        return
      }
    }
    if (next.running === 'restore') restoring.value = true
    if (before === 'backup' && !next.running && next.lastBackup.result === 'ok') notice.value = t('Backup finished.')
  } catch (reason) {
    // A restore restarts the services, so no answer is expected for a while. Being signed out ends it.
    const signedOut = reason instanceof ApiError && reason.status === 401
    if (!restoring.value || signedOut) {
      restoring.value = false
      loadError.value = message(reason, t('Unable to read the backups.'))
      return
    }
  }
  if (restoring.value || overview.value?.running) timer = window.setTimeout(load, POLL_MS)
}

async function act(action: () => Promise<void>, fallback: string): Promise<boolean> {
  if (busy.value) return false
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
    return true
  } catch (reason) {
    error.value = message(reason, fallback)
    return false
  } finally {
    busy.value = false
  }
}

async function change(part: Partial<BackupSettings>): Promise<void> {
  if (!overview.value) return
  const settings = { ...overview.value.settings, ...part }
  await act(() => saveBackupSettings(settings), t('Unable to save the backup settings.'))
  // Also after a failure: the controls go back to what the NAS has.
  await load()
}

async function backUpNow(): Promise<void> {
  if (await act(startBackup, t('Unable to start the backup.'))) await load()
}

async function download(backup: ConfigBackup): Promise<void> {
  await act(async () => downloadBlob(backup.name, await downloadBackup(backup.id)), t('Unable to download the backup.'))
}

async function upload(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (await act(() => uploadBackup(file), t('Unable to upload the file.'))) {
    await load()
    notice.value = t('File uploaded. Choose Restore next to it to use it.')
  }
}

/* ---------------- Restore ---------------- */
const selected = ref<ConfigBackup | null>(null)
const dialog = ref<HTMLElement | null>(null)
useModalFocus(computed(() => Boolean(selected.value)), dialog, () => { selected.value = null }, { initialFocus: '[data-modal-initial-focus]' })

async function restore(): Promise<void> {
  const backup = selected.value
  selected.value = null
  if (!backup) return
  if (await act(() => startRestore(backup.id), t('Unable to start the restore.'))) {
    restoring.value = true
    await load()
  }
}

/* ---------------- What is shown ---------------- */
const working = computed(() => busy.value || restoring.value || Boolean(overview.value?.running))
const keepChoices = computed(() => [...new Set([...KEEP_CHOICES, overview.value?.settings.keep ?? 7])].sort((a, b) => a - b))
const destinations = computed(() => {
  const disks = (overview.value?.disks ?? []).map((disk) => ({ path: disk.path, label: t('{disk} ({size} free)', { disk: disk.path, size: size(disk.available) }) }))
  const current = overview.value?.settings.destination
  if (current && !disks.some((disk) => disk.path === current)) disks.push({ path: current, label: t('{disk} (not connected)', { disk: current }) })
  return disks
})
const shownBackups = computed(() => (showAll.value ? overview.value?.backups : overview.value?.backups.slice(0, SHOWN)) ?? [])
const status = computed<{ label: string; tone: 'ok' | 'bad' | 'info' | 'muted' }>(() => {
  if (!overview.value) return { label: loadError.value ? t('Not reported') : t('Checking…'), tone: 'muted' }
  if (overview.value.running === 'backup') return { label: t('Backing up…'), tone: 'info' }
  if (overview.value.lastBackup.result === 'failed') return { label: `! ${t('Last backup failed')}`, tone: 'bad' }
  if (overview.value.lastBackup.result === 'ok') return { label: `✓ ${t('Backed up')}`, tone: 'ok' }
  return { label: t('No backup yet'), tone: 'muted' }
})

function size(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const step = bytes > 0 ? Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024))) : 0
  return `${(bytes / 1024 ** step).toFixed(step > 1 ? 1 : 0)} ${units[step]}`
}

function when(seconds: number): string {
  return new Date(seconds * 1000).toLocaleString(dateLocale(), { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })
}

onMounted(load)
onBeforeUnmount(() => window.clearTimeout(timer))
</script>

<template>
  <article class="ui-card settings-backup-card" aria-labelledby="settings-backup-title" :aria-busy="working">
    <div class="ui-card-head">
      <h2 id="settings-backup-title">{{ t('Configuration backups') }}</h2>
      <span class="ui-pill" :class="status.tone">{{ status.label }}</span>
    </div>
    <p class="ui-hint settings-lead">{{ t('Accounts, settings and your list of apps. Your files and what apps store are not included.') }}</p>
    <p v-if="loadError" class="ui-banner bad" role="alert">{{ loadError }}</p>

    <template v-if="overview">
      <p v-if="overview.lastBackup.result === 'failed'" class="ui-banner bad">
        <AlertTriangle :size="15" aria-hidden="true" />
        <span>{{ overview.lastBackup.message }}<template v-if="overview.lastBackup.lastSuccess"> {{ t('The last good backup is from {lastSuccess}.', { lastSuccess: when(overview.lastBackup.lastSuccess) }) }}</template></span>
      </p>
      <p v-if="overview.lastRestore.result === 'failed'" class="ui-banner bad">
        <AlertTriangle :size="15" aria-hidden="true" />
        <span>{{ t('The last restore ({finishedAt}) failed. {message}', { finishedAt: when(overview.lastRestore.finishedAt), message: overview.lastRestore.message }) }}</span>
      </p>

      <dl class="ui-kv">
        <div>
          <dt id="backup-enabled-label">{{ t('Back up every night, around 03:30') }}</dt>
          <dd class="settings-value">
            <span>{{ overview.settings.enabled ? t('on') : t('off') }}</span>
            <button type="button" role="switch" class="ui-switch" :aria-checked="overview.settings.enabled" aria-labelledby="backup-enabled-label" :disabled="working" @click="change({ enabled: !overview.settings.enabled })"><span aria-hidden="true" /></button>
          </dd>
        </div>
        <div>
          <dt><label for="backup-destination">{{ t('Save to') }}</label></dt>
          <dd>
            <select id="backup-destination" class="settings-select" :value="overview.settings.destination" :disabled="working" @change="change({ destination: ($event.target as HTMLSelectElement).value })">
              <option value="">{{ t('System disk') }}</option>
              <option v-for="disk in destinations" :key="disk.path" :value="disk.path">{{ disk.label }}</option>
            </select>
          </dd>
        </div>
        <div>
          <dt><label for="backup-keep">{{ t('Backups to keep') }}</label></dt>
          <dd>
            <select id="backup-keep" class="settings-select" :value="overview.settings.keep" :disabled="working" @change="change({ keep: Number(($event.target as HTMLSelectElement).value) })">
              <option v-for="choice in keepChoices" :key="choice" :value="choice">{{ choice }}</option>
            </select>
          </dd>
        </div>
      </dl>
      <p v-if="!overview.settings.destination" class="ui-hint">{{ overview.disks.length ? t('If the system disk fails, backups on it are lost too. Choose another disk, or download a copy now and then.') : t('If the system disk fails, backups on it are lost too. Download a copy now and then, or add another disk.') }}</p>

      <ul v-if="shownBackups.length" class="settings-backups" :aria-label="t('Backups')">
        <li v-for="backup in shownBackups" :key="backup.id">
          <div>
            <strong>{{ when(backup.createdAt) }}</strong>
            <small>{{ size(backup.size) }} · {{ backup.uploaded ? t('uploaded file') : backup.onDisk ? overview.settings.destination : t('system disk') }}</small>
          </div>
          <button type="button" class="ui-button" :aria-label="t('Download the backup of {createdAt}', { createdAt: when(backup.createdAt) })" :disabled="working" @click="download(backup)"><Download :size="14" aria-hidden="true" />{{ t('Download') }}</button>
          <button type="button" class="ui-button" :aria-label="t('Restore the backup of {createdAt}', { createdAt: when(backup.createdAt) })" :disabled="working" @click="selected = backup"><RotateCcw :size="14" aria-hidden="true" />{{ t('Restore') }}</button>
        </li>
      </ul>
      <p v-else class="ui-empty">{{ t('No backups yet.') }}</p>

      <p v-if="error" class="ui-banner bad" role="alert">{{ error }}</p>
      <p v-if="restoring" class="ui-banner" role="status"><LoaderCircle :size="15" class="spinning" aria-hidden="true" /><span>{{ t('Restoring. The NAS services restart, and you will have to sign in again with an account from the backup.') }}</span></p>
      <p v-else-if="notice" class="ui-banner ok" role="status">{{ notice }}</p>

      <div class="settings-actions">
        <button type="button" class="ui-button primary" data-action="backup-now" :disabled="working" @click="backUpNow">
          <LoaderCircle v-if="overview.running === 'backup'" :size="15" class="spinning" aria-hidden="true" /><Archive v-else :size="15" aria-hidden="true" />{{ overview.running === 'backup' ? t('Backing up…') : t('Back up now') }}
        </button>
        <button type="button" class="ui-button" data-action="backup-upload" :disabled="working" @click="fileInput?.click()"><Upload :size="15" aria-hidden="true" />{{ t('Upload a backup') }}</button>
        <input ref="fileInput" type="file" accept=".gz,application/gzip" hidden @change="upload">
        <button v-if="overview.backups.length > SHOWN" type="button" class="ui-button" :aria-expanded="showAll" @click="showAll = !showAll">{{ showAll ? t('Show fewer') : t('Show all {count}', { count: overview.backups.length }) }}</button>
      </div>
    </template>

    <Teleport to="body">
      <div v-if="selected" class="ui-dialog-backdrop" role="presentation" @click.self="selected = null">
        <section ref="dialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="backup-restore-title" aria-describedby="backup-restore-description" tabindex="-1">
          <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close confirmation')" @click="selected = null"><X :size="16" aria-hidden="true" /></button>
          <h2 id="backup-restore-title">{{ t('Restore the backup of {createdAt}?', { createdAt: when(selected.createdAt) }) }}</h2>
          <p id="backup-restore-description">{{ t('Accounts, passwords, settings and the web port go back to this backup. Apps in it that are missing here are installed again. The NAS saves its current configuration first, then restarts its services, and everyone has to sign in again.') }}</p>
          <div class="ui-dialog-actions">
            <button class="ui-button" type="button" data-modal-initial-focus @click="selected = null">{{ t('Cancel') }}</button>
            <button class="ui-button danger solid" type="button" data-action="confirm-restore" @click="restore">{{ t('Restore') }}</button>
          </div>
        </section>
      </div>
    </Teleport>
  </article>
</template>
