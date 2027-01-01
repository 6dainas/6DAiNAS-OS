<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { AlertTriangle, ExternalLink, Plus, RefreshCw, Search, Trash2, X } from '@lucide/vue'
import AppLogo from '@/components/AppLogo.vue'
import AppRiskWarning from '@/components/AppRiskWarning.vue'
import { useHomePreferences } from '@/composables/use-home-preferences'
import { useStore } from '@/composables/use-store'
import { useModalFocus } from '@/composables/use-modal-focus'
import { ComposeValidationError, type ComposeValidationIssues } from '@/services/apps'
import { storeService } from '@/services/store'
import type { InstallValidation, StoreApplication, StoreSource } from '@/types/store'
import { composeRisks, type RiskLine } from '@/utils/app-risks'

/*
 * App Store, UI 2.0 final design: every free app from the app sources on this
 * NAS. Installing is one press; the NAS still checks the app's Compose file
 * (syntax, ports) first and installs only if that passes. An app that asks for
 * more access than most is listed with that access and needs a second press.
 * Sources are added
 * and removed in their own tab. Paid products are in Marketplace, not here.
 */

type Tab = 'apps' | 'sources'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshStore } = useStore()

const tab = ref<Tab>('apps')
const category = ref('All')
const localQuery = ref('')
const compatibleOnly = ref(true)
const notice = ref('')

const selected = ref<StoreApplication | null>(null)
const phase = ref<'idle' | 'checking' | 'installing'>('idle')
const failure = ref('')
const issues = ref<ComposeValidationIssues | null>(null)
const started = ref<string[]>([])
/** The checked app waiting for the owner's yes, and the access it asks for. */
const risks = ref<RiskLine[]>([])
const awaiting = ref<InstallValidation | null>(null)
const detailDialog = ref<HTMLElement | null>(null)

const sourceAddress = ref('')
const sourceBusy = ref(false)
const sourceError = ref('')
const removing = ref<StoreSource | null>(null)
const removeDialog = ref<HTMLElement | null>(null)

const busy = computed(() => phase.value !== 'idle')
const hostArchitecture = computed(() => snapshot.value?.availability.hardware ? snapshot.value.hostArchitecture : '')

function runsHere(app: StoreApplication): boolean {
  const host = hostArchitecture.value.toLocaleLowerCase()
  return !host || !app.architectures.length || app.architectures.some((architecture) => architecture.toLocaleLowerCase() === host)
}

/** Apps this NAS can run, unless the owner asked to see the others too. */
const shelf = computed(() => (snapshot.value?.apps ?? []).filter((app) => !compatibleOnly.value || runsHere(app)))
const hiddenCount = computed(() => (snapshot.value?.apps.length ?? 0) - shelf.value.length)

const categories = computed(() => {
  const counts = new Map<string, number>()
  shelf.value.forEach((app) => counts.set(app.category, (counts.get(app.category) ?? 0) + 1))
  return [['All', shelf.value.length] as [string, number], ...[...counts.entries()].sort(([left], [right]) => left.localeCompare(right))]
})

const terms = computed(() => [props.searchQuery, localQuery.value]
  .flatMap((value) => value.trim().toLocaleLowerCase().split(/\s+/))
  .filter(Boolean))

const visibleApps = computed(() => shelf.value
  .filter((app) => category.value === 'All' || app.category === category.value)
  .filter((app) => {
    const text = `${app.title} ${app.tagline} ${app.developer} ${app.category}`.toLocaleLowerCase()
    return terms.value.every((term) => text.includes(term))
  })
  .sort((left, right) => left.title.localeCompare(right.title)))

// Settings > General > Home can take the Recommended row away.
const { preferences: homePreferences } = useHomePreferences()
const recommended = computed(() => {
  if (!homePreferences.recommendedApps || terms.value.length || category.value !== 'All') return []
  const ids = snapshot.value?.recommendedIds ?? []
  return shelf.value.filter((app) => ids.includes(app.id)).slice(0, 2)
})

const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  if (!current.availability.catalog) return t('The app catalog did not load.')
  return t('Free apps from the sources on this NAS. No account and no payment.')
})

function fallback(app: StoreApplication): string {
  return app.title.split(/[^a-z0-9]+/i).filter(Boolean).slice(0, 2).map((word) => word[0]).join('').toUpperCase() || 'AP'
}

function stateOf(app: StoreApplication): 'installed' | 'installing' | 'available' {
  if (app.installed) return 'installed'
  return started.value.includes(app.id) ? 'installing' : 'available'
}

function selectCategory(name: string): void {
  category.value = name
}

function resetAttempt(): void {
  failure.value = ''
  issues.value = null
  risks.value = []
  awaiting.value = null
}

function open(app: StoreApplication): void {
  selected.value = app
  resetAttempt()
}

function closeDetails(): void {
  if (busy.value) return
  selected.value = null
  resetAttempt()
}

const portProblems = computed(() => {
  const found = issues.value
  if (!found) return []
  return [
    found.portsInUse.tcp.length ? t('TCP ports already in use: {tcp}', { tcp: found.portsInUse.tcp.join(', ') }) : '',
    found.portsInUse.udp.length ? t('UDP ports already in use: {udp}', { udp: found.portsInUse.udp.join(', ') }) : '',
    found.portsOutOfRange.length ? t('Ports out of range: {portsOutOfRange}', { portsOutOfRange: found.portsOutOfRange.join(', ') }) : '',
  ].filter(Boolean)
})

/** The NAS checks the app first, and installs it only if the check passes and any extra access is accepted. */
async function install(): Promise<void> {
  const app = selected.value
  if (!app || busy.value || stateOf(app) !== 'available') return
  const accepted = awaiting.value
  resetAttempt()
  notice.value = ''
  try {
    phase.value = 'checking'
    // The accepted file is the one installed, not a newer one with other access.
    const validation = accepted ?? await storeService.validateInstall(app.id)
    if (!accepted) {
      risks.value = await composeRisks(validation.yaml)
      if (risks.value.length) {
        awaiting.value = validation
        return
      }
    }
    phase.value = 'installing'
    await storeService.install(validation)
    started.value = [...started.value, app.id]
    notice.value = t('{title} is being installed. It appears in Apps when it is ready.', { title: app.title })
    selected.value = null
    window.setTimeout(() => void refreshStore(true), 1_500)
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : t('{title} could not be installed.', { title: app.title })
    issues.value = reason instanceof ComposeValidationError ? reason.issues : null
  } finally {
    phase.value = 'idle'
  }
}

async function addSource(): Promise<void> {
  if (sourceBusy.value || !sourceAddress.value.trim()) return
  sourceBusy.value = true
  sourceError.value = ''
  notice.value = ''
  try {
    await storeService.addSource(sourceAddress.value)
    sourceAddress.value = ''
    notice.value = t('The source is being added. Its apps appear here when the download finishes. If they do not, check the address.')
    window.setTimeout(() => void refreshStore(true), 4_000)
  } catch (reason) {
    sourceError.value = reason instanceof Error ? reason.message : t('The source could not be added.')
  } finally {
    sourceBusy.value = false
  }
}

function closeRemove(): void {
  if (!sourceBusy.value) removing.value = null
}

async function removeSource(): Promise<void> {
  const source = removing.value
  if (!source || sourceBusy.value) return
  sourceBusy.value = true
  sourceError.value = ''
  notice.value = ''
  try {
    await storeService.removeSource(source.id)
    removing.value = null
    notice.value = t('{label} was removed.', { label: source.label })
    // the server numbers sources by their place in the list, so read it again before anything else
    await refreshStore(true)
  } catch (reason) {
    sourceError.value = reason instanceof Error ? reason.message : t('The source could not be removed.')
  } finally {
    sourceBusy.value = false
  }
}

useModalFocus(computed(() => Boolean(selected.value)), detailDialog, closeDetails, {
  canClose: () => !busy.value,
  initialFocus: '[data-modal-initial-focus]',
})
useModalFocus(computed(() => Boolean(removing.value)), removeDialog, closeRemove, {
  canClose: () => !sourceBusy.value,
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(() => void refreshStore())
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="store-v2">
      <header class="ui-title">
        <div>
          <h1>{{ t('App Store') }}</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span class="ui-pill ok">{{ t('Free to install') }}</span>
          <a class="ui-button" href="/ui-v2/#/marketplace">{{ t('Local AI models are in Marketplace') }}</a>
          <button class="ui-button" type="button" :disabled="refreshing || loading" @click="refreshStore(true)">
            <RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> {{ t('Refresh') }}
          </button>
        </div>
      </header>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>
      <p v-if="notice" class="ui-banner ok" role="status">
        <span>{{ notice }}</span>
        <a v-if="started.length" class="ui-button" href="/ui-v2/#/apps">{{ t('Open Apps') }}</a>
        <button class="ui-icon-button" type="button" :aria-label="t('Dismiss')" @click="notice = ''"><X :size="14" aria-hidden="true" /></button>
      </p>

      <div class="ui-tabs" role="tablist" :aria-label="t('App Store')">
        <button id="store-tab-apps" type="button" role="tab" :aria-selected="tab === 'apps'" aria-controls="store-panel-apps" @click="tab = 'apps'">{{ t('Apps') }}</button>
        <button id="store-tab-sources" type="button" role="tab" :aria-selected="tab === 'sources'" aria-controls="store-panel-sources" @click="tab = 'sources'">{{ t('Sources') }}</button>
      </div>

      <section v-if="tab === 'apps'" id="store-panel-apps" class="store-panel" role="tabpanel" aria-labelledby="store-tab-apps">
        <div v-if="recommended.length" class="store-recommended">
          <article v-for="app in recommended" :key="app.id" class="ui-card store-feature">
            <span class="store-icon large"><AppLogo :src="app.iconUrl" :fallback="fallback(app)" lazy /></span>
            <div class="store-feature-text">
              <span class="ui-pill ai">{{ t('Recommended') }}</span>
              <button class="store-name" type="button" @click="open(app)">{{ app.title }}</button>
              <p>{{ app.tagline }}</p>
            </div>
            <span v-if="stateOf(app) === 'installed'" class="ui-pill ok">{{ t('✓ Installed') }}</span>
            <span v-else-if="stateOf(app) === 'installing'" class="ui-pill muted">{{ t('Installing…') }}</span>
            <button v-else class="ui-button primary" type="button" :aria-label="t('Install {title}', { title: app.title })" @click="open(app)">{{ t('Install') }}</button>
          </article>
        </div>

        <div class="store-toolbar-v2">
          <div class="ui-chips" role="group" :aria-label="t('Category')">
            <button v-for="[name, count] in categories" :key="name" type="button" :aria-pressed="category === name" @click="selectCategory(name)">{{ name === 'All' ? t('All') : name }} {{ count }}</button>
          </div>
          <label class="store-search">
            <Search :size="14" aria-hidden="true" />
            <span class="sr-only">{{ t('Search apps') }}</span>
            <input v-model="localQuery" type="search" :placeholder="t('Search apps')" :disabled="!snapshot.availability.catalog">
          </label>
        </div>
        <label v-if="hostArchitecture" class="store-compatible">
          <input v-model="compatibleOnly" type="checkbox">
          <span>{{ t('Only apps that run on this NAS ({hostArchitecture})', { hostArchitecture }) }}{{ compatibleOnly && hiddenCount ? ` · ${t('{count} hidden', { count: hiddenCount })}` : '' }}</span>
        </label>

        <div v-if="visibleApps.length" class="store-grid">
          <article v-for="app in visibleApps" :key="app.id" class="ui-card store-card">
            <div class="store-card-head">
              <span class="store-icon"><AppLogo :src="app.iconUrl" :fallback="fallback(app)" lazy /></span>
              <div>
                <button class="store-name" type="button" :title="app.title" @click="open(app)">{{ app.title }}</button>
                <small>{{ app.category }}</small>
              </div>
            </div>
            <p class="store-card-tagline">{{ app.tagline }}</p>
            <div class="store-card-foot">
              <small :title="t('Made by {developer}', { developer: app.developer })">{{ app.developer }}</small>
              <span v-if="stateOf(app) === 'installed'" class="ui-pill ok">{{ t('✓ Installed') }}</span>
              <span v-else-if="stateOf(app) === 'installing'" class="ui-pill muted">{{ t('Installing…') }}</span>
              <button v-else class="ui-button primary" type="button" :aria-label="t('Install {title}', { title: app.title })" @click="open(app)">{{ t('Install') }}</button>
            </div>
          </article>
        </div>
        <div v-else class="ui-card ui-empty">
          <strong>{{ snapshot.availability.catalog ? t('No app matches') : t('The app catalog did not load') }}</strong>
          <span>{{ snapshot.availability.catalog ? t('Try another word or category.') : t('Refresh to try again.') }}</span>
        </div>
      </section>

      <section v-else id="store-panel-sources" class="store-panel" role="tabpanel" aria-labelledby="store-tab-sources">
        <article class="ui-card store-sources">
          <div class="ui-card-head"><h2>{{ t('App sources') }}</h2><span class="ui-pill muted">{{ t('{count} added', { count: snapshot.sources.length }) }}</span></div>
          <p v-if="!snapshot.availability.stores" class="ui-hint">{{ t('The list of sources did not load. Refresh to try again.') }}</p>
          <p v-else-if="!snapshot.sources.length" class="ui-hint">{{ snapshot.apps.length ? t('No source has been added. The apps come from the catalog that ships with 6DAiNAS-OS.') : t('No source has been added.') }}</p>
          <ul v-else>
            <li v-for="source in snapshot.sources" :key="`${source.id}-${source.url}`">
              <div><strong>{{ source.label }}</strong><code>{{ source.url }}</code></div>
              <button class="ui-button danger" type="button" :disabled="sourceBusy" :aria-label="t('Remove {label}', { label: source.label })" @click="sourceError = ''; removing = source"><Trash2 :size="14" aria-hidden="true" /> {{ t('Remove') }}</button>
            </li>
          </ul>

          <form class="store-add-source" @submit.prevent="addSource">
            <label for="store-source-address">{{ t('Add a source') }}</label>
            <div>
              <input id="store-source-address" v-model="sourceAddress" type="url" inputmode="url" autocomplete="off" spellcheck="false" :placeholder="t('https://github.com/owner/app-store/archive/refs/heads/main.zip')" :disabled="sourceBusy" aria-describedby="store-source-hint">
              <button class="ui-button primary" type="submit" :disabled="sourceBusy || !sourceAddress.trim()"><Plus :size="15" aria-hidden="true" /> {{ sourceBusy && !removing ? t('Adding…') : t('Add source') }}</button>
            </div>
            <p id="store-source-hint" class="ui-hint">{{ t('6DAiNAS does not check the apps of a source you add. Add only sources you trust: an app runs on this NAS with the access its Compose file asks for.') }}</p>
          </form>
          <p v-if="sourceError && !removing" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ sourceError }}</span></p>
        </article>
      </section>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('The App Store did not load') }}</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshStore()">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading the App Store…') }}</div>

    <div v-if="selected" class="ui-dialog-backdrop" role="presentation" @click.self="closeDetails">
      <section ref="detailDialog" class="ui-dialog store-dialog" role="dialog" aria-modal="true" aria-labelledby="store-dialog-title">
        <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="busy" @click="closeDetails"><X :size="16" aria-hidden="true" /></button>
        <div class="store-dialog-head">
          <span class="store-icon large"><AppLogo :src="selected.iconUrl" :fallback="fallback(selected)" /></span>
          <div>
            <h2 id="store-dialog-title">{{ selected.title }}</h2>
            <small>{{ selected.category }} · {{ selected.developer }}</small>
          </div>
        </div>
        <p>{{ selected.tagline }}</p>
        <p class="store-dialog-description">{{ selected.description }}</p>
        <dl class="store-facts">
          <div><dt>{{ t('Price') }}</dt><dd>{{ t('Free') }}</dd></div>
          <div><dt>{{ t('Runs on') }}</dt><dd>{{ selected.architectures.join(', ') || t('Any processor') }}</dd></div>
          <div v-if="hostArchitecture && !runsHere(selected)"><dt>{{ t('This NAS') }}</dt><dd class="bad">{{ t('▲ {hostArchitecture} is not in that list', { hostArchitecture }) }}</dd></div>
        </dl>
        <div v-if="failure" class="ui-banner bad store-problem" role="alert">
          <AlertTriangle :size="15" aria-hidden="true" />
          <span>
            {{ failure }}
            <ul v-if="portProblems.length"><li v-for="problem in portProblems" :key="problem">{{ problem }}</li></ul>
          </span>
        </div>
        <AppRiskWarning v-if="awaiting" :name="selected.title" :risks="risks" />
        <p v-else-if="stateOf(selected) === 'available'" class="ui-hint">{{ t('The NAS checks the app\'s ports and settings first, and installs it only if the check passes.') }}</p>
        <div class="ui-dialog-actions">
          <template v-if="stateOf(selected) === 'available'">
            <button class="ui-button" type="button" :disabled="busy" data-modal-initial-focus @click="closeDetails">{{ t('Cancel') }}</button>
            <button class="ui-button primary" type="button" :disabled="busy" @click="install">{{ phase === 'checking' ? t('Checking…') : phase === 'installing' ? t('Installing…') : awaiting ? t('Install anyway') : t('Install') }}</button>
          </template>
          <template v-else>
            <span class="ui-pill" :class="stateOf(selected) === 'installed' ? 'ok' : 'muted'">{{ stateOf(selected) === 'installed' ? `✓ ${t('Installed')}` : t('Installing…') }}</span>
            <a class="ui-button" href="/ui-v2/#/apps"><ExternalLink :size="14" aria-hidden="true" /> {{ t('Open Apps') }}</a>
            <button class="ui-button primary" type="button" data-modal-initial-focus @click="closeDetails">{{ t('Close') }}</button>
          </template>
        </div>
      </section>
    </div>

    <div v-if="removing" class="ui-dialog-backdrop" role="presentation" @click.self="closeRemove">
      <section ref="removeDialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="store-remove-title">
        <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="sourceBusy" @click="closeRemove"><X :size="16" aria-hidden="true" /></button>
        <h2 id="store-remove-title">{{ t('Remove {label}?', { label: removing.label }) }}</h2>
        <p>{{ t('Its apps leave the App Store. Apps you already installed from it stay installed, but they get no more updates from it.') }}</p>
        <p v-if="sourceError" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ sourceError }}</span></p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="sourceBusy" data-modal-initial-focus @click="closeRemove">{{ t('Cancel') }}</button>
          <button class="ui-button danger solid" type="button" :disabled="sourceBusy" @click="removeSource">{{ sourceBusy ? t('Removing…') : t('Remove source') }}</button>
        </div>
      </section>
    </div>
  </main>
</template>
