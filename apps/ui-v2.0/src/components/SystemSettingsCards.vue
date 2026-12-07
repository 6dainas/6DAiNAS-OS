<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  AlertTriangle, CheckCircle2, Download, LoaderCircle, Network, Power, PowerOff, RefreshCw, RotateCcw, ShieldAlert, Usb, X,
} from '@lucide/vue'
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
import type { PowerAction, SystemVersionInfo } from '@/types/system-settings'

type Confirmation = { kind: 'update' } | { kind: 'port'; port: number } | { kind: 'power'; action: PowerAction }

const UPDATE_POLL_MS = 2_000
const UPDATE_MAX_POLLS = 900 // 30 minutes
const PORT_PROBE_MS = 1_000
const PORT_MAX_PROBES = 30
const POWER_POLL_MS = 30_000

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
    versionError.value = message(reason, 'Unable to check for updates.')
  } finally {
    checkingVersion.value = false
  }
}

async function installUpdate(): Promise<void> {
  updateError.value = ''
  updateStatus.value = 'Starting the system update…'
  updateLog.value = ''
  updating.value = true
  try {
    await startSystemUpdate()
  } catch (reason) {
    updating.value = false
    updateStatus.value = ''
    updateError.value = message(reason, 'Unable to start the system update.')
    return
  }
  updateStatus.value = 'Installing the update. Services restart near the end; keep this page open.'
  let polls = 0
  updateTimer = every(UPDATE_POLL_MS, async () => {
    polls += 1
    if (polls > UPDATE_MAX_POLLS) {
      stop(updateTimer)
      updating.value = false
      updateStatus.value = ''
      updateError.value = 'The update did not report completion in 30 minutes. Check the NAS before retrying.'
      return
    }
    try {
      const progress = await getSystemUpdateProgress()
      updateLog.value = progress.log
      if (progress.state === 'succeeded') {
        stop(updateTimer)
        updateStatus.value = 'Update installed. Reloading 6DAiNAS-OS…'
        window.setTimeout(reloadPage, 3_000)
      } else if (progress.state === 'failed') {
        stop(updateTimer)
        updating.value = false
        updateStatus.value = ''
        updateError.value = 'The update failed. The log below shows the reason; please try again.'
      }
    } catch {
      updateStatus.value = 'Waiting for 6DAiNAS-OS services to come back…'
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
let portTimer: number | null = null

async function loadPort(): Promise<void> {
  portLoadError.value = ''
  try {
    currentPort.value = await getGatewayPort()
    portInput.value = String(currentPort.value)
  } catch (reason) {
    portLoadError.value = message(reason, 'Unable to read the Web UI port.')
  }
}

function validatePortInput(): number | null {
  // v-model on a number input yields a number once the field holds a valid value.
  const raw = String(portInput.value ?? '').trim()
  const port = /^\d+$/.test(raw) ? Number(raw) : Number.NaN
  if (!isValidPort(port)) {
    portError.value = 'Enter a whole number between 1 and 65535.'
    return null
  }
  if (port === currentPort.value) {
    portError.value = `The Web UI already uses port ${port}.`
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
      portError.value = `Port ${port} is already in use on this NAS. Choose another port.`
      return
    }
    openConfirmation({ kind: 'port', port })
  } catch (reason) {
    portError.value = message(reason, 'Unable to check whether the port is free.')
  } finally {
    portBusy.value = false
  }
}

async function applyPort(port: number): Promise<void> {
  portBusy.value = true
  portError.value = ''
  try {
    await setGatewayPort(port)
  } catch (reason) {
    portBusy.value = false
    portError.value = message(reason, 'Unable to change the Web UI port.')
    return
  }
  portStatus.value = `Port changed. Waiting for the Web UI on port ${port}…`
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
      portStatus.value = `Opening the Web UI on port ${port}…`
      navigateTo(target)
    } else if (probes >= PORT_MAX_PROBES) {
      stop(portTimer)
      portBusy.value = false
      portStatus.value = ''
      portError.value = `The Web UI did not answer on port ${port} yet. Open ${target} manually.`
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

async function loadUsb(): Promise<void> {
  usbError.value = ''
  try {
    usbAutoMount.value = await getUsbAutoMount()
  } catch (reason) {
    usbError.value = message(reason, 'Unable to read the USB auto-mount setting.')
  }
  try {
    deviceModel.value = await getDeviceModel()
  } catch {
    deviceModel.value = ''
  }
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
      usbNotice.value = 'Enabling this may cause boot failures when the Raspberry Pi boots from USB.'
    }
  } catch (reason) {
    usbError.value = message(reason, 'Unable to change USB auto-mount.')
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
    title: 'Restart the NAS?',
    effect: 'All apps, file transfers, shares and this session stop while the NAS reboots. It is usually back in about 90 seconds.',
    confirm: 'Restart now',
    progress: 'Restarting now',
    wait: 'Please wait about 90 seconds. This page reloads when the NAS is back.',
  },
  shutdown: {
    title: 'Shut down the NAS?',
    effect: 'All apps, file transfers and shares stop and the NAS powers off. It stays off until someone powers it on at the device.',
    confirm: 'Shut down',
    progress: 'Shutting down',
    wait: 'Wait about 30 seconds before cutting the power.',
  },
}

async function runPower(action: PowerAction): Promise<void> {
  powerBusy.value = true
  powerError.value = ''
  try {
    const backendMessage = await setPowerState(action)
    powerAction.value = action
    powerMessage.value = backendMessage || powerCopy[action].wait
    every(POWER_POLL_MS, async () => {
      try {
        if (await isSystemOnline()) reloadPage()
      } catch {
        /* still offline */
      }
    })
  } catch (reason) {
    powerError.value = message(reason, 'The power request failed.')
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
      title: `Install 6DAiNAS-OS ${versionInfo.value?.latestVersion ?? ''}?`,
      body: 'The update is downloaded and installed on this NAS by the backend updater. Apps and file shares may be briefly unavailable while services restart, and this page reloads when it finishes.',
      confirm: 'Install update',
      danger: false,
    }
  }
  if (value.kind === 'port') {
    return {
      title: `Move the Web UI to port ${value.port}?`,
      body: `The Web UI stops answering on port ${currentPort.value ?? 'the current port'} and this page reloads at ${urlAtPort(value.port)}. Update bookmarks and firewall rules that use the old port.`,
      confirm: 'Change port',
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

onMounted(() => {
  void checkForUpdate()
  void loadPort()
  void loadUsb()
})
</script>

<template>
  <section class="system-settings" aria-labelledby="system-settings-title">
    <header class="system-settings-heading">
      <p>NAS SYSTEM</p>
      <h2 id="system-settings-title">System</h2>
    </header>

    <div class="system-settings-grid">
      <article class="dashboard-card settings-card system-card system-update-card" :aria-busy="checkingVersion || updating">
        <div class="settings-card-heading">
          <span><Download :size="21" /></span>
          <div><h3>System update</h3><p>Official 6DAiNAS-OS releases from the update server.</p></div>
          <strong v-if="versionInfo?.updateAvailable" class="integration-status attention"><AlertTriangle :size="13" /> UPDATE AVAILABLE</strong>
          <strong v-else-if="versionInfo" class="integration-status live"><CheckCircle2 :size="13" /> UP TO DATE</strong>
        </div>

        <dl class="system-facts">
          <div><dt>Current version</dt><dd>{{ versionInfo ? `v${versionInfo.currentVersion}` : checkingVersion ? 'Checking…' : 'Not reported' }}</dd></div>
          <div><dt>Latest release</dt><dd>{{ versionInfo?.latestVersion ? `v${versionInfo.latestVersion}` : 'Not reported' }}</dd></div>
        </dl>

        <p v-if="versionError" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ versionError }}</p>
        <div class="system-update-result" role="status" aria-live="polite">
          <template v-if="updateChecked && versionInfo && !versionError">
            <p v-if="!versionInfo.updateAvailable" class="settings-message success"><CheckCircle2 :size="15" /> 6DAiNAS-OS is up to date.</p>
            <template v-else>
              <p class="settings-message attention"><AlertTriangle :size="15" /> Version {{ versionInfo.latestVersion }} is available.</p>
              <div class="system-release-notes">
                <strong>Release notes</strong>
                <pre v-if="versionInfo.releaseNotes">{{ versionInfo.releaseNotes }}</pre>
                <p v-else>No release notes were published for this version.</p>
              </div>
            </template>
          </template>
          <p v-if="updateStatus" class="settings-message"><LoaderCircle :size="15" class="spinning" /> {{ updateStatus }}</p>
        </div>
        <p v-if="updateError" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ updateError }}</p>
        <pre v-if="updateLog" class="system-update-log" aria-label="Update log" tabindex="0">{{ updateLog }}</pre>

        <div class="system-card-actions">
          <button type="button" class="system-secondary-button" :disabled="checkingVersion || updating" @click="checkForUpdate">
            <RefreshCw :size="15" :class="{ spinning: checkingVersion }" />{{ checkingVersion ? 'Checking…' : 'Check for update' }}
          </button>
          <button
            v-if="versionInfo?.updateAvailable"
            type="button"
            class="system-primary-button"
            data-action="install-update"
            :disabled="updating || checkingVersion"
            @click="openConfirmation({ kind: 'update' })"
          >
            <LoaderCircle v-if="updating" :size="15" class="spinning" /><Download v-else :size="15" />{{ updating ? 'Updating…' : 'Install update' }}
          </button>
        </div>
      </article>

      <article class="dashboard-card settings-card system-card system-port-card">
        <div class="settings-card-heading">
          <span><Network :size="21" /></span>
          <div><h3>Web UI port</h3><p>The gateway port this interface is served on.</p></div>
        </div>
        <p v-if="portLoadError" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ portLoadError }}</p>
        <dl class="system-facts"><div><dt>Current port</dt><dd>{{ currentPort ?? 'Not reported' }}</dd></div></dl>
        <form class="system-port-form" novalidate @submit.prevent="reviewPort">
          <label for="system-port-input">New port</label>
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
          <p id="system-port-help" class="system-hint">1–65535 and not used by another service. The page reloads at the new port.</p>
          <p v-if="portError" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ portError }}</p>
          <p v-if="portStatus" class="settings-message" role="status"><LoaderCircle :size="15" class="spinning" /> {{ portStatus }}</p>
          <button type="submit" class="system-primary-button" :disabled="portBusy || currentPort === null">
            <LoaderCircle v-if="portBusy" :size="15" class="spinning" />{{ portBusy ? 'Working…' : 'Change port' }}
          </button>
        </form>
      </article>

      <article class="dashboard-card settings-card system-card system-usb-card">
        <div class="settings-card-heading">
          <span><Usb :size="21" /></span>
          <div><h3 id="usb-auto-mount-label">USB auto-mount</h3><p id="usb-auto-mount-description">Mount USB drives automatically when they are plugged in.</p></div>
        </div>
        <div class="system-switch-row">
          <span>{{ usbAutoMount === null ? 'Not reported' : usbAutoMount ? 'Enabled' : 'Disabled' }}</span>
          <button
            type="button"
            role="switch"
            class="system-switch"
            :aria-checked="usbAutoMount === true"
            aria-labelledby="usb-auto-mount-label"
            aria-describedby="usb-auto-mount-description"
            :disabled="usbBusy || usbAutoMount === null"
            @click="toggleUsb"
          ><span aria-hidden="true" /></button>
        </div>
        <p v-if="usbError" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ usbError }}</p>
        <p v-if="usbNotice" class="settings-message attention" role="status"><AlertTriangle :size="15" /> {{ usbNotice }}</p>
      </article>

      <article class="dashboard-card settings-card system-card system-power-card">
        <div class="settings-card-heading">
          <span><Power :size="21" /></span>
          <div><h3>Power</h3><p>Restart or shut down this NAS. Both ask for confirmation.</p></div>
        </div>
        <p v-if="powerError" class="settings-message error" role="alert"><ShieldAlert :size="15" /> {{ powerError }}</p>
        <div class="system-card-actions">
          <button type="button" class="system-secondary-button" data-action="restart" :disabled="powerBusy" @click="openConfirmation({ kind: 'power', action: 'restart' })">
            <RotateCcw :size="15" /> Restart
          </button>
          <button type="button" class="system-danger-button" data-action="shutdown" :disabled="powerBusy" @click="openConfirmation({ kind: 'power', action: 'shutdown' })">
            <PowerOff :size="15" /> Shut down
          </button>
        </div>
      </article>
    </div>

    <div v-if="confirmation && confirmCopy" class="app-modal-backdrop" role="presentation" @click.self="closeConfirmation">
      <section
        ref="confirmDialog"
        class="app-modal dashboard-card system-confirm-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="system-confirm-title"
        aria-describedby="system-confirm-description"
        tabindex="-1"
      >
        <button class="app-modal-close" type="button" aria-label="Close confirmation" @click="closeConfirmation"><X :size="18" /></button>
        <AlertTriangle :size="26" />
        <h2 id="system-confirm-title">{{ confirmCopy.title }}</h2>
        <p id="system-confirm-description">{{ confirmCopy.body }}</p>
        <div class="app-modal-actions">
          <button type="button" data-modal-initial-focus @click="closeConfirmation">Cancel</button>
          <button type="button" :class="{ 'system-danger-confirm': confirmCopy.danger }" @click="confirmPending">{{ confirmCopy.confirm }}</button>
        </div>
      </section>
    </div>

    <div v-if="powerAction" class="app-modal-backdrop" role="presentation">
      <section
        ref="powerDialog"
        class="app-modal dashboard-card system-power-progress"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="system-power-title"
        aria-describedby="system-power-description"
        tabindex="-1"
      >
        <LoaderCircle :size="26" class="spinning" />
        <h2 id="system-power-title">{{ powerCopy[powerAction].progress }}</h2>
        <p id="system-power-description">{{ powerMessage }}</p>
      </section>
    </div>
  </section>
</template>
