<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onBeforeUnmount, ref, toRef, watch } from 'vue'
import { AlertTriangle, CheckCircle2, LoaderCircle, PackagePlus, ShieldCheck, Upload, X } from '@lucide/vue'
import AppRiskWarning from '@/components/AppRiskWarning.vue'
import { useApps } from '@/composables/use-apps'
import { useModalFocus } from '@/composables/use-modal-focus'
import { appsService, ComposeValidationError, MAX_COMPOSE_BYTES, type ComposeValidationIssues } from '@/services/apps'
import { composeRisks, type RiskLine } from '@/utils/app-risks'
import { composeFromDockerRun } from '@/utils/docker-run'
import { composeAppName, hasServicesSection, publishedPorts } from '@/utils/compose'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; installed: [name: string] }>()

type Phase = 'edit' | 'validating' | 'installing' | 'tracking' | 'done' | 'background'

const POLL_INTERVAL_MS = 4_000
const POLL_TIMEOUT_MS = 5 * 60_000

const { snapshot, refreshApps } = useApps()
const dialog = ref<HTMLElement | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const yaml = ref('')
const source = ref<'compose' | 'command'>('compose')
const command = ref('')
const notes = ref<string[]>([])
const reading = ref(false)
const phase = ref<Phase>('edit')
const error = ref('')
const issues = ref<ComposeValidationIssues | null>(null)
const validatedYaml = ref<string | null>(null)
const validationMessage = ref('')
const risks = ref<RiskLine[]>([])
const trackedName = ref('')
let pollTimer: ReturnType<typeof setInterval> | undefined
let pollStarted = 0

const byteSize = computed(() => new TextEncoder().encode(yaml.value).length)
const tooLarge = computed(() => byteSize.value > MAX_COMPOSE_BYTES)
const appName = computed(() => composeAppName(yaml.value))
const ports = computed(() => publishedPorts(yaml.value))
const isValidated = computed(() => validatedYaml.value !== null && validatedYaml.value === yaml.value)
const busy = computed(() => phase.value === 'validating' || phase.value === 'installing')
const localProblem = computed(() => {
  if (!yaml.value.trim()) return ''
  if (tooLarge.value) return t('The compose file is {size} KiB; the limit is {limit} KiB.', { size: (byteSize.value / 1024).toFixed(0), limit: MAX_COMPOSE_BYTES / 1024 })
  if (!hasServicesSection(yaml.value)) return t('The file has no top-level `services:` section.')
  return ''
})
const canValidate = computed(() => Boolean(yaml.value.trim()) && !localProblem.value && !busy.value && phase.value === 'edit')
const trackedApp = computed(() => (snapshot.value?.apps ?? []).find((app) => app.id === trackedName.value))
const hasIssues = computed(() => Boolean(issues.value && (
  issues.value.portsInUse.tcp.length || issues.value.portsInUse.udp.length || issues.value.portsOutOfRange.length)))

function stopPolling(): void {
  if (pollTimer) clearInterval(pollTimer)
  pollTimer = undefined
}

function reset(): void {
  stopPolling()
  yaml.value = ''
  source.value = 'compose'
  command.value = ''
  notes.value = []
  phase.value = 'edit'
  error.value = ''
  issues.value = null
  validatedYaml.value = null
  validationMessage.value = ''
  risks.value = []
  trackedName.value = ''
}

function close(): void {
  if (busy.value) return
  stopPolling()
  emit('close')
}

function choose(next: 'compose' | 'command'): void {
  source.value = next
  error.value = ''
  issues.value = null
}

/** Shows the command as a Compose file, to review and then install like any other (#223). */
async function readCommand(): Promise<void> {
  if (!command.value.trim() || reading.value) return
  reading.value = true
  error.value = ''
  issues.value = null
  try {
    const result = await composeFromDockerRun(command.value, (snapshot.value?.apps ?? []).map((app) => app.id))
    yaml.value = result.yaml
    notes.value = result.notes
    source.value = 'compose'
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : t('The command could not be read.')
  } finally {
    reading.value = false
  }
}

async function onFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  error.value = ''
  if (file.size > MAX_COMPOSE_BYTES) {
    error.value = t('{name} is larger than {MAX_COMPOSE_BYTES} KiB.', { name: file.name, MAX_COMPOSE_BYTES: MAX_COMPOSE_BYTES / 1024 })
    return
  }
  try {
    yaml.value = await file.text()
    notes.value = []
  } catch {
    error.value = t('Unable to read {name}.', { name: file.name })
  }
}

function describeError(reason: unknown, fallback: string): void {
  issues.value = reason instanceof ComposeValidationError ? reason.issues : null
  error.value = reason instanceof Error && reason.message ? reason.message : fallback
}

async function validate(): Promise<void> {
  if (!canValidate.value) return
  const content = yaml.value
  phase.value = 'validating'
  error.value = ''
  issues.value = null
  validatedYaml.value = null
  try {
    validationMessage.value = await appsService.validateCompose(content)
    risks.value = await composeRisks(content)
    validatedYaml.value = content
  } catch (reason) {
    describeError(reason, t('The compose file did not pass validation.'))
  } finally {
    phase.value = 'edit'
  }
}

function checkTracked(): void {
  if (trackedApp.value) {
    stopPolling()
    phase.value = 'done'
  } else if (Date.now() - pollStarted > POLL_TIMEOUT_MS) {
    stopPolling()
    phase.value = 'background'
  }
}

async function install(): Promise<void> {
  if (!isValidated.value || busy.value) return
  const content = yaml.value
  phase.value = 'installing'
  error.value = ''
  issues.value = null
  try {
    await appsService.installCompose(content)
  } catch (reason) {
    describeError(reason, t('The installation could not be started.'))
    validatedYaml.value = null
    phase.value = 'edit'
    return
  }

  const name = composeAppName(content) ?? ''
  trackedName.value = name
  emit('installed', name)
  if (!name) {
    void refreshApps(true)
    phase.value = 'background'
    return
  }
  phase.value = 'tracking'
  pollStarted = Date.now()
  await refreshApps(true)
  checkTracked()
  if (phase.value !== 'tracking') return
  pollTimer = setInterval(() => {
    void refreshApps(true).then(checkTracked)
  }, POLL_INTERVAL_MS)
}

watch(yaml, () => {
  if (phase.value === 'edit' && !isValidated.value) {
    issues.value = null
    validationMessage.value = ''
  }
})
watch(() => props.open, (open) => {
  if (open) reset()
  else stopPolling()
})

useModalFocus(toRef(props, 'open'), dialog, close, {
  canClose: () => !busy.value,
  initialFocus: '[data-modal-initial-focus]',
})
onBeforeUnmount(stopPolling)
</script>

<template>
  <div v-if="open" class="app-modal-backdrop" @click.self="close">
    <section
      ref="dialog"
      class="app-modal custom-install-modal dashboard-card"
      role="dialog"
      aria-modal="true"
      aria-labelledby="custom-install-title"
      aria-describedby="custom-install-description"
      tabindex="-1"
    >
      <button class="app-modal-close" type="button" :disabled="busy" :aria-label="t('Close custom app installation')" @click="close"><X :size="18" /></button>
      <PackagePlus :size="27" class="custom-install-icon" />
      <h2 id="custom-install-title">{{ t('Install a custom app') }}</h2>
      <p id="custom-install-description">{{ t('Paste or upload a Docker Compose file, or paste a docker run command. It is validated on the NAS (including a port-conflict check) before it can be installed. Only install images you trust: containers can be given access to your files and network.') }}</p>

      <template v-if="phase === 'tracking' || phase === 'done' || phase === 'background'">
        <div class="custom-install-progress" role="status" aria-live="polite">
          <template v-if="phase === 'tracking'">
            <LoaderCircle class="spinning" :size="20" />
            <div><strong>{{ t('Installing {trackedName}…', { trackedName }) }}</strong><span>{{ t('Images are being pulled and containers created. This can take several minutes.') }}</span></div>
          </template>
          <template v-else-if="phase === 'done'">
            <CheckCircle2 :size="20" />
            <div><strong>{{ t('{trackedName} is installed', { trackedName: trackedApp?.name || trackedName }) }}</strong><span>{{ t('Status: {status}', { status: trackedApp?.status || 'unknown' }) }}</span></div>
          </template>
          <template v-else>
            <CheckCircle2 :size="20" />
            <div><strong>{{ t('Installation started') }}</strong><span>{{ t('It continues in the background and the app appears in the list once its containers are created.') }}</span></div>
          </template>
        </div>
        <div class="app-modal-actions">
          <button type="button" data-modal-initial-focus @click="close">{{ phase === 'tracking' ? t('Continue in background') : t('Done') }}</button>
        </div>
      </template>

      <template v-else>
        <div class="ui-chips custom-install-source" role="group" :aria-label="t('Install from')">
          <button type="button" :aria-pressed="source === 'compose'" :disabled="busy" @click="choose('compose')">{{ t('Compose file') }}</button>
          <button type="button" :aria-pressed="source === 'command'" :disabled="busy" @click="choose('command')">{{ t('docker run command') }}</button>
        </div>
        <div v-if="source === 'command'" class="custom-install-editor">
          <div class="custom-install-editor-heading"><label for="custom-install-command">{{ t('docker run command') }}</label></div>
          <textarea
            id="custom-install-command"
            v-model="command"
            spellcheck="false"
            autocapitalize="off"
            :placeholder="t('docker run -d --name my-app -p 8080:80 -v /DATA/AppData/my-app:/data nginx:stable')"
          />
          <small>{{ t('It becomes a Compose file that you can check and change before it is installed.') }}</small>
        </div>
        <div v-else class="custom-install-editor">
          <div class="custom-install-editor-heading">
            <label for="custom-install-yaml">{{ t('Docker Compose YAML') }}</label>
            <button type="button" :disabled="busy" @click="fileInput?.click()"><Upload :size="14" /> {{ t('Upload file') }}</button>
            <input ref="fileInput" class="sr-only" type="file" accept=".yml,.yaml,application/yaml,text/yaml,text/plain" tabindex="-1" aria-hidden="true" @change="onFile">
          </div>
          <textarea
            id="custom-install-yaml"
            v-model="yaml"
            data-modal-initial-focus
            spellcheck="false"
            autocapitalize="off"
            :readonly="busy"
            :aria-invalid="Boolean(localProblem || error) || undefined"
            aria-describedby="custom-install-size"
            placeholder="name: my-app&#10;services:&#10;  web:&#10;    image: nginx:stable&#10;    ports:&#10;      - &quot;8080:80&quot;"
          />
          <small id="custom-install-size" :class="{ over: tooLarge }">{{ t('{byteSize} / {MAX_COMPOSE_BYTES} KiB', { byteSize: (byteSize / 1024).toFixed(1), MAX_COMPOSE_BYTES: MAX_COMPOSE_BYTES / 1024 }) }}<template v-if="appName"> {{ t('· app') }} <code>{{ appName }}</code></template><template v-if="ports.length"> {{ t('· ports {ports}', { ports: ports.join(', ') }) }}</template></small>
        </div>

        <div v-if="source === 'compose' && notes.length" class="apps-notice warning" role="status">
          <AlertTriangle :size="15" />
          <ul class="custom-install-notes"><li v-for="note in notes" :key="note">{{ note }}</li></ul>
        </div>
        <p v-if="source === 'compose' && localProblem" class="apps-notice warning" role="alert"><AlertTriangle :size="15" /> {{ localProblem }}</p>
        <div v-if="error" class="apps-notice error custom-install-error" role="alert">
          <AlertTriangle :size="15" />
          <div>
            <strong>{{ error }}</strong>
            <ul v-if="hasIssues && issues">
              <li v-if="issues.portsInUse.tcp.length">{{ t('TCP ports already in use: {tcp}', { tcp: issues.portsInUse.tcp.join(', ') }) }}</li>
              <li v-if="issues.portsInUse.udp.length">{{ t('UDP ports already in use: {udp}', { udp: issues.portsInUse.udp.join(', ') }) }}</li>
              <li v-if="issues.portsOutOfRange.length">{{ t('Ports out of range: {portsOutOfRange}', { portsOutOfRange: issues.portsOutOfRange.join(', ') }) }}</li>
            </ul>
          </div>
        </div>
        <p v-if="source === 'compose' && isValidated && !error" class="apps-notice success" role="status">
          <ShieldCheck :size="15" /> {{ t('Validation passed') }}<template v-if="ports.length">{{ t('; host ports {ports} are free', { ports: ports.join(', ') }) }}</template>.
        </p>

        <AppRiskWarning v-if="source === 'compose' && isValidated && !error && risks.length" :name="appName || t('This app')" :risks="risks" />

        <div class="app-modal-actions">
          <button type="button" :disabled="busy" @click="close">{{ t('Cancel') }}</button>
          <button v-if="source === 'command'" type="button" class="custom-install-submit" :disabled="!command.trim() || reading" @click="readCommand">
            <LoaderCircle v-if="reading" class="spinning" :size="14" /> {{ t('Make a Compose file') }}
          </button>
          <template v-else>
          <button type="button" class="custom-install-validate" :disabled="!canValidate" @click="validate">
            <LoaderCircle v-if="phase === 'validating'" class="spinning" :size="14" /><ShieldCheck v-else :size="14" /> {{ t('Validate') }}
          </button>
          <button
            type="button"
            class="custom-install-submit"
            :disabled="!isValidated || busy"
            :title="isValidated ? undefined : t('Validate the current file before installing')"
            @click="install"
          >
            <LoaderCircle v-if="phase === 'installing'" class="spinning" :size="14" /><PackagePlus v-else :size="14" /> {{ isValidated && risks.length ? t('Install anyway') : t('Install') }}
          </button>
          </template>
        </div>
      </template>
    </section>
  </div>
</template>
