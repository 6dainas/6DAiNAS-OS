<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AlertTriangle, Download, RefreshCw, Trash2, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { appsService, ComposeValidationError, type ComposeValidationIssues } from '@/services/apps'
import type { ManagedApp } from '@/types/apps'
import { downloadText } from '@/utils/download'

/*
 * Settings of one installed app. The app is its Compose file, so this is where
 * the file is read, changed and exported. A change is checked on the NAS
 * first (ports, syntax) and can only be saved once that exact text passed.
 */

const props = defineProps<{ app: ManagedApp | null }>()
const emit = defineEmits<{ close: []; saved: [name: string]; update: [app: ManagedApp]; uninstall: [app: ManagedApp] }>()

const dialog = ref<HTMLElement | null>(null)
const original = ref('')
const yaml = ref('')
const loading = ref(false)
const loadError = ref('')
const phase = ref<'idle' | 'checking' | 'saving'>('idle')
const checkedYaml = ref<string | null>(null)
const failure = ref('')
const issues = ref<ComposeValidationIssues | null>(null)

const busy = computed(() => phase.value !== 'idle')
const changed = computed(() => yaml.value !== original.value)
const checked = computed(() => checkedYaml.value !== null && checkedYaml.value === yaml.value)
const portProblems = computed(() => {
  const found = issues.value
  if (!found) return []
  return [
    found.portsInUse.tcp.length ? `TCP ports already in use: ${found.portsInUse.tcp.join(', ')}` : '',
    found.portsInUse.udp.length ? `UDP ports already in use: ${found.portsInUse.udp.join(', ')}` : '',
    found.portsOutOfRange.length ? `Ports out of range: ${found.portsOutOfRange.join(', ')}` : '',
  ].filter(Boolean)
})

function clearProblem(): void {
  failure.value = ''
  issues.value = null
}

async function load(app: ManagedApp): Promise<void> {
  original.value = ''
  yaml.value = ''
  checkedYaml.value = null
  loadError.value = ''
  clearProblem()
  phase.value = 'idle'
  loading.value = true
  try {
    const text = await appsService.getComposeFile(app.id)
    if (props.app?.id !== app.id) return
    original.value = text
    yaml.value = text
  } catch (reason) {
    if (props.app?.id === app.id) loadError.value = reason instanceof Error ? reason.message : 'The Compose file did not load.'
  } finally {
    if (props.app?.id === app.id) loading.value = false
  }
}

function report(reason: unknown, fallback: string): void {
  failure.value = reason instanceof Error ? reason.message : fallback
  issues.value = reason instanceof ComposeValidationError ? reason.issues : null
}

async function check(): Promise<void> {
  if (!props.app || busy.value) return
  const text = yaml.value
  clearProblem()
  phase.value = 'checking'
  try {
    await appsService.validateSettings(props.app.id, text)
    checkedYaml.value = text
  } catch (reason) {
    checkedYaml.value = null
    report(reason, 'The file did not pass the check.')
  } finally {
    phase.value = 'idle'
  }
}

async function save(): Promise<void> {
  if (!props.app || busy.value || !checked.value) return
  const app = props.app
  clearProblem()
  phase.value = 'saving'
  try {
    await appsService.applySettings(app.id, yaml.value)
    emit('saved', app.name)
    emit('close')
  } catch (reason) {
    checkedYaml.value = null
    report(reason, 'The file was not saved.')
  } finally {
    phase.value = 'idle'
  }
}

function exportFile(): void {
  if (props.app && original.value) downloadText(`${props.app.id}-docker-compose.yml`, original.value, 'application/yaml')
}

function close(): void {
  if (!busy.value) emit('close')
}

/** Escape or a click outside closes only when there is nothing unsaved to lose. */
function dismiss(): void {
  if (!changed.value) close()
}

watch(() => props.app, (app) => {
  if (app) void load(app)
}, { immediate: true })

useModalFocus(computed(() => Boolean(props.app)), dialog, dismiss, {
  canClose: () => !busy.value && !changed.value,
  initialFocus: '[data-modal-initial-focus]',
})
</script>

<template>
  <div v-if="app" class="ui-dialog-backdrop" role="presentation" @click.self="dismiss">
    <section ref="dialog" class="ui-dialog app-settings-dialog" role="dialog" aria-modal="true" aria-labelledby="app-settings-title">
      <button class="ui-icon-button ui-dialog-close" type="button" aria-label="Close" :disabled="busy" data-modal-initial-focus @click="close"><X :size="16" aria-hidden="true" /></button>
      <h2 id="app-settings-title">Settings · {{ app.name }}</h2>

      <dl class="app-settings-facts">
        <div>
          <dt>Version</dt>
          <dd v-if="app.updateAvailable">
            <span class="ui-pill info">↑ {{ app.updateVersion ? `${app.updateVersion} is ready` : 'A new version is ready' }}</span>
            <button class="ui-button" type="button" :disabled="busy" @click="emit('update', app)"><RefreshCw :size="14" aria-hidden="true" /> Update now</button>
          </dd>
          <dd v-else><span class="ui-pill muted">No update waiting</span></dd>
        </div>
        <div>
          <dt>Type</dt>
          <dd>{{ app.category }}</dd>
        </div>
      </dl>

      <label class="app-settings-compose">
        <span>Compose file</span>
        <textarea v-model="yaml" rows="14" spellcheck="false" autocapitalize="off" autocomplete="off" :disabled="loading || busy || Boolean(loadError)" :placeholder="loading ? 'Loading the Compose file…' : ''" aria-describedby="app-settings-hint"></textarea>
      </label>
      <p id="app-settings-hint" class="ui-hint">The NAS checks the file before it can be saved. Saving pulls any new image and applies the file in the background, and the app restarts if what it runs with has changed.</p>

      <p v-if="loadError" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ loadError }}</span></p>
      <div v-if="failure" class="ui-banner bad app-settings-problem" role="alert">
        <AlertTriangle :size="15" aria-hidden="true" />
        <span>
          {{ failure }}
          <ul v-if="portProblems.length"><li v-for="problem in portProblems" :key="problem">{{ problem }}</li></ul>
        </span>
      </div>
      <p v-else-if="checked && changed" class="ui-banner ok" role="status"><span>✓ The file passed the check. It is ready to save.</span></p>

      <div class="ui-dialog-actions app-settings-actions">
        <button class="ui-button" type="button" :disabled="!original" @click="exportFile"><Download :size="14" aria-hidden="true" /> Export Compose file</button>
        <button class="ui-button danger" type="button" :disabled="busy" @click="emit('uninstall', app)"><Trash2 :size="14" aria-hidden="true" /> Uninstall…</button>
        <span class="app-settings-spacer"></span>
        <button class="ui-button" type="button" :disabled="busy" @click="close">{{ changed ? 'Discard and close' : 'Close' }}</button>
        <button v-if="checked && changed" class="ui-button primary" type="button" :disabled="busy" @click="save">{{ phase === 'saving' ? 'Saving…' : 'Save and apply' }}</button>
        <button v-else class="ui-button primary" type="button" :disabled="busy || !changed || !yaml.trim()" @click="check">{{ phase === 'checking' ? 'Checking…' : 'Check file' }}</button>
      </div>
    </section>
  </div>
</template>
