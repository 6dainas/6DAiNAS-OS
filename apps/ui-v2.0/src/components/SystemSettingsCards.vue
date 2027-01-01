<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, Download, LoaderCircle, PowerOff, RefreshCw, RotateCcw, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import {
  getDeviceModel,
  getGatewayPort,
  getSystemUpdateProgress,
  getSystemVersion,
  getUsbAutoMount,
  isPortAvailable,
  isSystemOnline,
  isValidPort,
  navigateTo,
  probeGatewayPort,
  reloadPage,
  setGatewayPort,
  setPowerState,
  setUsbAutoMount,
  startSystemUpdate,
  urlAtPort,
} from '@/services/system-settings'
import { forgetUpdate, rememberUpdateStarted } from '@/services/update-session'
import type { PowerAction, SystemVersionInfo } from '@/types/system-settings'

/*
 * The settings that act on the NAS itself, drawn as the final design places
 * them: "access" is the Access card of Settings > General (Web port, USB
 * mounting); "system" is Updates, Power and About of Settings > System.
 * Each part reads only what it shows.
 */
const props = defineProps<{ section: 'access' | 'system' }>()

type Confirmation = { kind: 'update' } | { kind: 'port'; port: number } | { kind: 'power'; action: PowerAction }

const UPDATE_POLL_MS = 2_000
const UPDATE_MAX_POLLS = 900 // 30 minutes
const PORT_PROBE_MS = 1_000
const PORT_MAX_PROBES = 30
const POWER_POLL_MS = 30_000
/** Still answering after this many polls (3 minutes) without ever going offline: the power action did not happen. */
const POWER_MAX_ONLINE_POLLS = 6

function message(reason: unknown, fallback: string): string {
  return reason instanceof Error && reason.message ? reason.message : fallback
}

const timers = new Set<number>()
function every(ms: number, callback: () => void): number {
  const id = window.setInterval(callback, ms)
  timers.add(id)
  return id
}
function stop(id: number | null): void {
  if (id === null) return
  window.clearInterval(id)
  timers.delete(id)
}
onBeforeUnmount(() => {
  timers.forEach((id) => window.clearInterval(id))
  timers.clear()
})

/* ---------------- System update ---------------- */
const versionInfo = ref<SystemVersionInfo | null>(null)
const checkingVersion = ref(false)
const versionError = ref('')
const updateChecked = ref(false)
const updating = ref(false)
const updateLog = ref('')
const updateStatus = ref('')
const updateError = ref('')
let updateTimer: number | null = null

async function checkForUpdate(): Promise<void> {
  if (checkingVersion.value) return
  checkingVersion.value = true
  versionError.value = ''
  try {
    versionInfo.value = await getSystemVersion()
    updateChecked.value = true
  } catch (reason) {
    versionError.value = message(reason, t('Unable to check for updates.'))
  } finally {
    checkingVersion.value = false
  }
}

async function installUpdate(): Promise<void> {
  updateError.value = ''
  updateStatus.value = t('Starting the system update…')
  updateLog.value = ''
  updating.value = true
  try {
    await startSystemUpdate()
  } catch (reason) {
    updating.value = false
    updateStatus.value = ''
    updateError.value = message(reason, t('Unable to start the system update.'))
    return
  }
  rememberUpdateStarted()
  updateStatus.value = t('Installing the update. Services restart near the end, and you may have to sign in again.')
  let polls = 0
  updateTimer = every(UPDATE_POLL_MS, async () => {
    polls += 1
    if (polls > UPDATE_MAX_POLLS) {
      stop(updateTimer)
      updating.value = false
      updateStatus.value = ''
      updateError.value = t('The update did not report completion in 30 minutes. Check the NAS before retrying.')
      return
    }
    try {
      const progress = await getSystemUpdateProgress()
      updateLog.value = progress.log
      if (progress.state === 'succeeded') {
        stop(updateTimer)
        updateStatus.value = t('Update installed. Reloading 6DAiNAS-OS…')
        window.setTimeout(reloadPage, 3_000)
      } else if (progress.state === 'failed') {
        stop(updateTimer)
        updating.value = false
        updateStatus.value = ''
        forgetUpdate()
        updateError.value = t('The update failed. The log below shows the reason; please try again.')
      }
    } catch {
      updateStatus.value = t('Waiting for 6DAiNAS-OS services to come back…')
    }
  })
}

/* ---------------- Web UI port ---------------- */
const currentPort = ref<number | null>(null)
const portInput = ref<string | number>('')
const portError = ref('')
const portStatus = ref('')
const portBusy = ref(false)
const portLoadError = ref('')
/** The port form stays folded until "Change" is pressed, as in the design. */
const portFormOpen = ref(false)
let portTimer: number | null = null

async function loadPort(): Promise<void> {
  portLoadError.value = ''
  try {
    currentPort.value = await getGatewayPort()
    portInput.value = String(currentPort.value)
  } catch (reason) {
    portLoadError.value = message(reason, t('Unable to read the Web UI port.'))
  }
}

function validatePortInput(): number | null {
  // v-model on a number input yields a number once the field holds a valid value.
  const raw = String(portInput.value ?? '').trim()
  const port = /^\d+$/.test(raw) ? Number(raw) : Number.NaN
  if (!isValidPort(port)) {
    portError.value = t('Enter a whole number between 1 and 65535.')
    return null
  }
  if (port === currentPort.value) {
    portError.value = t('The Web UI already uses port {port}.', { port })
    return null
  }
  portError.value = ''
  return port
}

async function reviewPort(): Promise<void> {
  portStatus.value = ''
  const port = validatePortInput()
  if (port === null) return
  portBusy.value = true
  try {
    if (!await isPortAvailable(port)) {
      portError.value = t('Port {port} is already in use on this NAS. Choose another port.', { port })
      return
    }
    openConfirmation({ kind: 'port', port })
  } catch (reason) {
    portError.value = message(reason, t('Unable to check whether the port is free.'))
  } finally {
    portBusy.value = false
  }
}

/** The setting is the plain HTTP port: a page opened over HTTPS stays where it is. */
function overHttps(): boolean {
  return window.location.protocol === 'https:'
}

async function applyPort(port: number): Promise<void> {
  portBusy.value = true
  portError.value = ''
  try {
    await setGatewayPort(port)
  } catch (reason) {
    portBusy.value = false
    portError.value = message(reason, t('Unable to change the Web UI port.'))
    return
  }
  if (overHttps()) {
    portBusy.value = false
    currentPort.value = port
    portStatus.value = t('HTTP port changed to {port}. This page uses HTTPS and keeps its address.', { port })
    return
  }
  portStatus.value = t('Port changed. Waiting for the Web UI on port {port}…', { port })
  const target = urlAtPort(port)
  let probes = 0
  let probing = false
  portTimer = every(PORT_PROBE_MS, async () => {
    if (probing) return
    probing = true
    probes += 1
    const ready = await probeGatewayPort(port)
    probing = false
    if (ready) {
      stop(portTimer)
      portStatus.value = t('Opening the Web UI on port {port}…', { port })
      navigateTo(target)
    } else if (probes >= PORT_MAX_PROBES) {
      stop(portTimer)
      portBusy.value = false
      portStatus.value = ''
      portError.value = t('The Web UI did not answer on port {port} yet. Open {target} manually.', { port, target })
    }
  })
}

/* ---------------- USB auto-mount ---------------- */
const usbAutoMount = ref<boolean | null>(null)
const usbBusy = ref(false)
const usbError = ref('')
const usbNotice = ref('')
const deviceModel = ref('')
const isRaspberryPi = computed(() => deviceModel.value.toLowerCase().includes('raspberry'))

async function loadDeviceModel(): Promise<void> {
  try {
    deviceModel.value = await getDeviceModel()
  } catch {
    deviceModel.value = ''
  }
}

async function loadUsb(): Promise<void> {
  usbError.value = ''
  try {
    usbAutoMount.value = await getUsbAutoMount()
  } catch (reason) {
    usbError.value = message(reason, t('Unable to read the USB auto-mount setting.'))
  }
  await loadDeviceModel()
}

async function toggleUsb(): Promise<void> {
  if (usbBusy.value || usbAutoMount.value === null) return
  const next = !usbAutoMount.value
  usbBusy.value = true
  usbError.value = ''
  usbNotice.value = ''
  try {
    await setUsbAutoMount(next)
    usbAutoMount.value = next
    if (next && isRaspberryPi.value) {
      usbNotice.value = t('Enabling this may cause boot failures when the Raspberry Pi boots from USB.')
    }
  } catch (reason) {
    usbError.value = message(reason, t('Unable to change USB auto-mount.'))
  } finally {
    usbBusy.value = false
  }
}

/* ---------------- Power ---------------- */
const powerAction = ref<PowerAction | null>(null)
const powerMessage = ref('')
const powerError = ref('')
const powerBusy = ref(false)

const powerCopy: Record<PowerAction, { title: string; effect: string; confirm: string; progress: string; wait: string }> = {
  restart: {
    title: t('Restart the NAS?'),
    effect: t('All apps, file transfers, shares and this session stop while the NAS reboots. It is usually back in about 90 seconds.'),
    confirm: t('Restart now'),
    progress: t('Restarting now'),
    wait: t('Please wait about 90 seconds. This page reloads when the NAS is back.'),
  },
  shutdown: {
    title: t('Shut down the NAS?'),
    effect: t('All apps, file transfers and shares stop and the NAS powers off. It stays off until someone powers it on at the device.'),
    confirm: t('Shut down'),
    progress: t('Shutting down'),
    wait: t('Wait about 30 seconds before cutting the power.'),
  },
}

async function runPower(action: PowerAction): Promise<void> {
  powerBusy.value = true
  powerError.value = ''
  try {
    const backendMessage = await setPowerState(action)
    powerAction.value = action
    powerMessage.value = backendMessage || powerCopy[action].wait
    // Reload only once the NAS has gone away and come back. A NAS that is
    // still answering has not restarted (or shut down) yet, and one that
    // keeps answering never did: say so instead of reloading as if it had.
    let wentOffline = false
    let onlinePolls = 0
    const poll = every(POWER_POLL_MS, async () => {
      let online = false
      try {
        online = await isSystemOnline()
      } catch {
        online = false
      }
      if (!online) {
        wentOffline = true
        return
      }
      if (wentOffline) {
        reloadPage()
        return
      }
      onlinePolls += 1
      if (onlinePolls >= POWER_MAX_ONLINE_POLLS) {
        stop(poll)
        powerAction.value = null
        powerError.value = action === 'restart'
          ? t('The NAS did not restart: it kept answering for 3 minutes. Restart it from the device or its host.')
          : t('The NAS did not shut down: it kept answering for 3 minutes. Shut it down from the device or its host.')
      }
    })
  } catch (reason) {
    powerError.value = message(reason, t('The power request failed.'))
  } finally {
    powerBusy.value = false
  }
}

/* ---------------- Confirmation dialog ---------------- */
const confirmation = ref<Confirmation | null>(null)
const confirmDialog = ref<HTMLElement | null>(null)
const confirmOpen = computed(() => Boolean(confirmation.value))

function openConfirmation(value: Confirmation): void {
  confirmation.value = value
}
function closeConfirmation(): void {
  confirmation.value = null
}
useModalFocus(confirmOpen, confirmDialog, closeConfirmation, { initialFocus: '[data-modal-initial-focus]' })

const confirmCopy = computed(() => {
  const value = confirmation.value
  if (!value) return null
  if (value.kind === 'update') {
    return {
      title: t('Install 6DAiNAS-OS {latestVersion}?', { latestVersion: versionInfo.value?.latestVersion ?? '' }),
      body: t('The update is downloaded and installed on this NAS by the backend updater. Apps and file shares may be briefly unavailable while services restart, and this page reloads when it finishes.'),
      confirm: t('Install update'),
      danger: false,
    }
  }
  if (value.kind === 'port') {
    return {
      title: t('Move the Web UI to port {port}?', { port: value.port }),
      body: overHttps()
        ? t('The Web UI stops answering over HTTP on port {currentPort}. This page uses HTTPS and keeps its address. Update bookmarks and firewall rules that use the old port.', { currentPort: currentPort.value ?? t('the current port') })
        : t('The Web UI stops answering on port {currentPort} and this page reloads at {port}. Update bookmarks and firewall rules that use the old port.', { currentPort: currentPort.value ?? t('the current port'), port: urlAtPort(value.port) }),
      confirm: t('Change port'),
      danger: false,
    }
  }
  return { title: powerCopy[value.action].title, body: powerCopy[value.action].effect, confirm: powerCopy[value.action].confirm, danger: true }
})

function confirmPending(): void {
  const value = confirmation.value
  if (!value) return
  confirmation.value = null
  if (value.kind === 'update') void installUpdate()
  else if (value.kind === 'port') void applyPort(value.port)
  else void runPower(value.action)
}

/* Power progress is a blocking status dialog: the NAS is going away. */
const powerDialog = ref<HTMLElement | null>(null)
useModalFocus(computed(() => Boolean(powerAction.value)), powerDialog, () => undefined, { canClose: () => false })

const host = typeof window === 'undefined' ? '' : window.location.hostname

onMounted(() => {
  if (props.section === 'system') {
    void checkForUpdate()
    void loadDeviceModel()
  } else {
    void loadPort()
    void loadUsb()
  }
})
</script>

<template>
  <div class="settings-system">
    <article v-if="section === 'access'" class="ui-card settings-access-card" aria-labelledby="settings-access-title">
      <div class="ui-card-head"><h2 id="settings-access-title">{{ t('Access') }}</h2></div>
      <dl class="ui-kv">
        <div>
          <dt>{{ t('Web port') }}</dt>
          <dd class="settings-value">
            <code>{{ currentPort ?? t('Not reported') }}</code>
            <button class="ui-button" type="button" :aria-expanded="portFormOpen" aria-controls="system-port-form" :disabled="currentPort === null" @click="portFormOpen = !portFormOpen">{{ portFormOpen ? t('Cancel') : t('Change') }}</button>
          </dd>
        </div>
      </dl>
      <p v-if="portLoadError" class="ui-banner bad" role="alert">{{ portLoadError }}</p>
      <form v-show="portFormOpen" id="system-port-form" class="settings-form" novalidate @submit.prevent="reviewPort">
        <label for="system-port-input">{{ t('New port') }}</label>
        <input
          id="system-port-input"
          v-model="portInput"
          type="number"
          inputmode="numeric"
          min="1"
          max="65535"
          step="1"
          required
          :disabled="portBusy || currentPort === null"
          :aria-invalid="Boolean(portError)"
          aria-describedby="system-port-help"
        >
        <p id="system-port-help" class="ui-hint">{{ t('1–65535 and not used by another service. The page reloads at the new port.') }}</p>
        <p v-if="portError" class="ui-banner bad" role="alert">{{ portError }}</p>
        <p v-if="portStatus" class="ui-banner" role="status"><LoaderCircle :size="15" class="spinning" aria-hidden="true" /> {{ portStatus }}</p>
        <button type="submit" class="ui-button primary" :disabled="portBusy || currentPort === null">
          <LoaderCircle v-if="portBusy" :size="15" class="spinning" aria-hidden="true" />{{ portBusy ? t('Working…') : t('Change port') }}
        </button>
      </form>
      <dl class="ui-kv">
        <div>
          <dt id="usb-auto-mount-label">{{ t('Mount USB drives when they are plugged in') }}</dt>
          <dd class="settings-value">
            <span>{{ usbAutoMount === null ? t('Not reported') : usbAutoMount ? t('on') : t('off') }}</span>
            <button
              type="button"
              role="switch"
              class="ui-switch"
              :aria-checked="usbAutoMount === true"
              aria-labelledby="usb-auto-mount-label"
              :disabled="usbBusy || usbAutoMount === null"
              @click="toggleUsb"
            ><span aria-hidden="true" /></button>
          </dd>
        </div>
      </dl>
      <p v-if="usbError" class="ui-banner bad" role="alert">{{ usbError }}</p>
      <p v-if="usbNotice" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ usbNotice }}</p>
    </article>

    <template v-else>
      <div class="settings-grid two">
        <article class="ui-card settings-update-card" :aria-busy="checkingVersion || updating" aria-labelledby="settings-update-title">
          <div class="ui-card-head">
            <h2 id="settings-update-title">{{ t('Updates') }}</h2>
            <span v-if="versionInfo?.updateAvailable" class="ui-card-note">{{ t('1 update') }}</span>
          </div>
          <dl class="ui-kv">
            <div>
              <dt>{{ versionInfo ? t('6DAiNAS-OS v{currentVersion} is installed', { currentVersion: versionInfo.currentVersion }) : t('Installed version') }}</dt>
              <dd>
                <span v-if="versionInfo?.updateAvailable" class="ui-pill info">{{ t('↑ v{latestVersion} is ready', { latestVersion: versionInfo.latestVersion }) }}</span>
                <span v-else-if="versionInfo" class="ui-pill ok">{{ t('✓ Up to date') }}</span>
                <span v-else class="ui-pill muted">{{ checkingVersion ? t('Checking…') : t('Not reported') }}</span>
              </dd>
            </div>
          </dl>
          <p v-if="versionError" class="ui-banner bad" role="alert">{{ versionError }}</p>
          <div role="status" aria-live="polite">
            <template v-if="updateChecked && versionInfo && !versionError">
              <p v-if="!versionInfo.updateAvailable" class="ui-hint">{{ t('6DAiNAS-OS is up to date.') }}</p>
              <div v-else class="settings-release-notes">
                <strong>{{ t('Version {latestVersion} is available. What is new', { latestVersion: versionInfo.latestVersion }) }}</strong>
                <pre v-if="versionInfo.releaseNotes">{{ versionInfo.releaseNotes }}</pre>
                <p v-else>{{ t('No release notes were published for this version.') }}</p>
              </div>
            </template>
            <p v-if="updateStatus" class="ui-banner"><LoaderCircle :size="15" class="spinning" aria-hidden="true" /> {{ updateStatus }}</p>
          </div>
          <p v-if="updateError" class="ui-banner bad" role="alert">{{ updateError }}</p>
          <pre v-if="updateLog" class="settings-update-log" :aria-label="t('Update log')" tabindex="0">{{ updateLog }}</pre>
          <div class="settings-actions">
            <button
              v-if="versionInfo?.updateAvailable"
              type="button"
              class="ui-button primary"
              data-action="install-update"
              :disabled="updating || checkingVersion"
              @click="openConfirmation({ kind: 'update' })"
            >
              <LoaderCircle v-if="updating" :size="15" class="spinning" aria-hidden="true" /><Download v-else :size="15" aria-hidden="true" />{{ updating ? t('Updating…') : t('Update now') }}
            </button>
            <button type="button" class="ui-button" data-action="check-update" :disabled="checkingVersion || updating" @click="checkForUpdate">
              <RefreshCw :size="15" :class="{ spinning: checkingVersion }" aria-hidden="true" />{{ checkingVersion ? t('Checking…') : t('Check now') }}
            </button>
          </div>
        </article>

        <article class="ui-card settings-power-card" aria-labelledby="settings-power-title">
          <div class="ui-card-head"><h2 id="settings-power-title">{{ t('Power') }}</h2></div>
          <p class="ui-hint settings-lead">{{ t('Both stop every app and end this session. Shut down needs someone at the NAS to switch it on again.') }}</p>
          <p v-if="powerError" class="ui-banner bad" role="alert">{{ powerError }}</p>
          <div class="settings-actions">
            <button type="button" class="ui-button" data-action="restart" :disabled="powerBusy" @click="openConfirmation({ kind: 'power', action: 'restart' })">
              <RotateCcw :size="15" aria-hidden="true" /> {{ t('Restart') }}
            </button>
            <button type="button" class="ui-button danger" data-action="shutdown" :disabled="powerBusy" @click="openConfirmation({ kind: 'power', action: 'shutdown' })">
              <PowerOff :size="15" aria-hidden="true" /> {{ t('Shut down') }}
            </button>
          </div>
        </article>
      </div>

      <slot />

      <article class="ui-card settings-about-card" aria-labelledby="settings-about-title">
        <div class="ui-card-head"><h2 id="settings-about-title">{{ t('About') }}</h2></div>
        <dl class="ui-kv">
          <div><dt>{{ t('Device') }}</dt><dd>{{ [deviceModel, host].filter(Boolean).join(' · ') || t('Not reported') }}</dd></div>
          <div><dt>{{ t('Version') }}</dt><dd>{{ versionInfo ? `6DAiNAS-OS v${versionInfo.currentVersion}` : checkingVersion ? t('Checking…') : t('Not reported') }}</dd></div>
        </dl>
      </article>
    </template>

    <div v-if="confirmation && confirmCopy" class="ui-dialog-backdrop" role="presentation" @click.self="closeConfirmation">
      <section
        ref="confirmDialog"
        class="ui-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="system-confirm-title"
        aria-describedby="system-confirm-description"
        tabindex="-1"
      >
        <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close confirmation')" @click="closeConfirmation"><X :size="16" aria-hidden="true" /></button>
        <h2 id="system-confirm-title">{{ confirmCopy.title }}</h2>
        <p id="system-confirm-description">{{ confirmCopy.body }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" data-modal-initial-focus @click="closeConfirmation">{{ t('Cancel') }}</button>
          <button class="ui-button" :class="confirmCopy.danger ? 'danger solid' : 'primary'" type="button" @click="confirmPending">{{ confirmCopy.confirm }}</button>
        </div>
      </section>
    </div>

    <div v-if="powerAction" class="ui-dialog-backdrop" role="presentation">
      <section
        ref="powerDialog"
        class="ui-dialog"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="system-power-title"
        aria-describedby="system-power-description"
        tabindex="-1"
      >
        <h2 id="system-power-title"><LoaderCircle :size="18" class="spinning" aria-hidden="true" /> {{ powerCopy[powerAction].progress }}</h2>
        <p id="system-power-description">{{ powerMessage }}</p>
      </section>
    </div>
  </div>
</template>
