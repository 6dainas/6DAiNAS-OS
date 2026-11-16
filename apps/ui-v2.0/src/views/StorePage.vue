<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  AlertTriangle,
  Bot,
  Boxes,
  CheckCircle2,
  Layers3,
  Cpu,
  ExternalLink,
  LoaderCircle,
  RefreshCw,
  Search,
  ShieldCheck,
  Store,
  X,
} from '@lucide/vue'
import { useStore } from '@/composables/use-store'
import { useModalFocus } from '@/composables/use-modal-focus'
import { storeService } from '@/services/store'
import type { InstallValidation, StoreApplication } from '@/types/store'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, refreshing, error, refreshStore } = useStore()
const sortBy = ref<'name' | 'developer' | 'installed'>('name')
const compatibilityOnly = ref(true)
const localQuery = ref('')
const categoryFilter = ref('all')
const selected = ref<StoreApplication | null>(null)
const validation = ref<InstallValidation | null>(null)
const validating = ref(false)
const installing = ref(false)
const operationError = ref('')
const operationMessage = ref('')
const detailDialog = ref<HTMLElement | null>(null)

const searchTerms = computed(() => [props.searchQuery, localQuery.value]
  .flatMap((value) => value.trim().toLocaleLowerCase().split(/\s+/))
  .filter(Boolean))

const availableCategories = computed(() => {
  const names = new Set<string>()
  snapshot.value?.categories.forEach((category) => names.add(category.name))
  snapshot.value?.apps.forEach((app) => names.add(app.category))
  return [...names].filter(Boolean).sort((left, right) => left.localeCompare(right))
})

const filteredApps = computed(() => {
  const current = snapshot.value
  if (!current) return []
  return current.apps.filter((app) => {
    const searchable = `${app.title} ${app.tagline} ${app.developer} ${app.author} ${app.category}`.toLocaleLowerCase()
    const matchesQuery = searchTerms.value.every((term) => searchable.includes(term))
    const matchesCategory = categoryFilter.value === 'all'
      || app.category.toLocaleLowerCase() === categoryFilter.value.toLocaleLowerCase()
    const compatible = !current.availability.hardware || !compatibilityOnly.value || !app.architectures.length
      || app.architectures.some((architecture) => architecture.toLocaleLowerCase() === current.hostArchitecture.toLocaleLowerCase())
    return matchesQuery && matchesCategory && compatible
  }).sort((left, right) => {
    if (sortBy.value === 'developer') return left.developer.localeCompare(right.developer) || left.title.localeCompare(right.title)
    if (sortBy.value === 'installed') return Number(right.installed) - Number(left.installed) || left.title.localeCompare(right.title)
    return left.title.localeCompare(right.title)
  })
})

const compatibleCount = computed(() => {
  const current = snapshot.value
  if (!current) return 0
  return current.apps.filter((app) => !app.architectures.length
    || app.architectures.some((architecture) => architecture.toLocaleLowerCase() === current.hostArchitecture.toLocaleLowerCase())).length
})

const unavailableValue = '—'

function fallback(app: StoreApplication): string {
  return app.title.split(/[^a-z0-9]+/i).filter(Boolean).slice(0, 2).map((word) => word[0]).join('').toUpperCase() || 'AI'
}

function openDetails(app: StoreApplication): void {
  selected.value = app
  validation.value = null
  operationError.value = ''
}

function closeDetails(): void {
  if (validating.value || installing.value) return
  selected.value = null
  validation.value = null
  operationError.value = ''
}

async function validateSelected(): Promise<void> {
  if (!selected.value || selected.value.installed) return
  validating.value = true
  operationError.value = ''
  validation.value = null
  try {
    validation.value = await storeService.validateInstall(selected.value.id)
  } catch (reason) {
    operationError.value = reason instanceof Error ? reason.message : 'Application validation failed.'
  } finally {
    validating.value = false
  }
}

async function installSelected(): Promise<void> {
  if (!selected.value || !validation.value || validation.value.appId !== selected.value.id) return
  installing.value = true
  operationError.value = ''
  try {
    operationMessage.value = await storeService.install(validation.value)
    selected.value = null
    validation.value = null
    window.setTimeout(() => void refreshStore(true), 1_500)
  } catch (reason) {
    operationError.value = reason instanceof Error ? reason.message : 'Application installation failed.'
  } finally {
    installing.value = false
  }
}

useModalFocus(computed(() => Boolean(selected.value)), detailDialog, closeDetails, {
  canClose: () => !validating.value && !installing.value,
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(() => void refreshStore())
</script>

<template>
  <main class="dashboard-page store-page">
    <div v-if="snapshot" class="store-content">
      <header class="store-heading">
        <div><p>REGISTERED CATALOGS</p><h1><Store :size="24" /> 6D AI Store</h1><span>Discover AI applications published by the app stores configured on this NAS.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshStore(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
      </header>

      <div class="store-boundary"><ShieldCheck :size="15" /><span><template v-if="snapshot.availability.stores">Catalog metadata comes from {{ snapshot.registeredStoreCount }} registered store{{ snapshot.registeredStoreCount === 1 ? '' : 's' }}.</template><template v-else>Registered-store metadata is unavailable.</template> 6DAiNAS does not invent ratings, download counts, verification badges or personalized recommendations when the backend does not supply them.</span></div>
      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>
      <div v-if="operationMessage" class="apps-notice success"><CheckCircle2 :size="15" /> {{ operationMessage }}</div>

      <section class="store-summary-grid" aria-label="AI catalog summary">
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.catalog }"><span class="tone-blue"><Bot :size="21" /></span><div><small>AI Catalog</small><strong>{{ snapshot.availability.catalog ? snapshot.apps.length : unavailableValue }}</strong><p>{{ snapshot.availability.catalog ? 'Entries categorized as AI' : 'Catalog unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.catalog || !snapshot.availability.hardware }"><span class="tone-green"><Cpu :size="21" /></span><div><small>Compatible</small><strong>{{ snapshot.availability.catalog && snapshot.availability.hardware ? compatibleCount : unavailableValue }}</strong><p>{{ snapshot.availability.hardware ? `For ${snapshot.hostArchitecture}` : 'Architecture unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.catalog }"><span class="tone-violet"><Boxes :size="21" /></span><div><small>Installed AI Apps</small><strong>{{ snapshot.availability.catalog ? snapshot.installedCount : unavailableValue }}</strong><p>{{ snapshot.availability.catalog ? 'Matched by catalog identifier' : 'Catalog unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.stores }"><span class="tone-amber"><Store :size="21" /></span><div><small>Registered Stores</small><strong>{{ snapshot.availability.stores ? snapshot.registeredStoreCount : unavailableValue }}</strong><p>{{ snapshot.availability.stores ? 'Configured on this machine' : 'Store registry unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.categories }"><span class="tone-cyan"><Layers3 :size="21" /></span><div><small>Categories</small><strong>{{ snapshot.availability.categories ? snapshot.categories.length : unavailableValue }}</strong><p>{{ snapshot.availability.categories ? 'Reported by registered catalogs' : 'Categories unavailable' }}</p></div></article>
      </section>

      <section class="dashboard-card store-toolbar">
        <label class="store-search-control"><Search :size="15" /><span class="sr-only">Search registered applications</span><input v-model="localQuery" type="search" placeholder="Search registered apps…" :disabled="!snapshot.availability.catalog"><output aria-live="polite">{{ snapshot.availability.catalog ? `${filteredApps.length} of ${snapshot.apps.length}` : 'Unavailable' }}</output></label>
        <label class="store-category-control">Category<select v-model="categoryFilter" aria-label="Filter catalog by category" :disabled="!snapshot.availability.catalog"><option value="all">All categories</option><option v-for="category in availableCategories" :key="category" :value="category">{{ category }}</option></select></label>
        <label class="store-compatible-control"><input v-model="compatibilityOnly" type="checkbox" :disabled="!snapshot.availability.catalog || !snapshot.availability.hardware"> {{ snapshot.availability.hardware ? `Compatible with ${snapshot.hostArchitecture}` : 'Architecture unavailable' }}</label>
        <label class="store-sort-control">Sort<select v-model="sortBy" :disabled="!snapshot.availability.catalog"><option value="name">Name</option><option value="developer">Developer</option><option value="installed">Installed first</option></select></label>
        <a class="store-manage-link" href="/ui-v2/#/apps">Manage installed apps</a>
      </section>

      <section class="store-main-grid">
        <div class="store-catalog-panel">
          <div class="store-section-heading"><div><h2>AI Applications</h2><p>Real metadata from registered catalogs.</p></div><span>{{ snapshot.availability.hardware ? snapshot.hostArchitecture.toUpperCase() : 'UNAVAILABLE' }}</span></div>
          <div class="store-app-grid">
            <article v-for="app in filteredApps" :key="app.id" class="dashboard-card store-app-card" :class="{ installed: app.installed }">
              <div class="store-app-topline"><span><img v-if="app.iconUrl" :src="app.iconUrl" alt="" loading="lazy" referrerpolicy="no-referrer"><strong v-else>{{ fallback(app) }}</strong></span><div><h3>{{ app.title }}</h3><p>{{ app.developer }}</p></div><em v-if="app.installed">Installed</em></div>
              <p>{{ app.tagline }}</p>
              <dl><div><dt>Category</dt><dd>{{ app.category }}</dd></div><div><dt>Architectures</dt><dd>{{ app.architectures.join(', ') || 'Not restricted' }}</dd></div></dl>
              <button type="button" @click="openDetails(app)">{{ app.installed ? 'View Details' : 'Review Install' }}</button>
            </article>
          </div>
          <p v-if="!snapshot.availability.catalog" class="store-empty unavailable">AI catalog unavailable. Retry before interpreting application counts.</p>
          <p v-else-if="!filteredApps.length" class="store-empty">No AI catalog entry matches the current search and compatibility filters.</p>
        </div>

        <aside class="store-sidebar">
          <article class="dashboard-card store-categories-card"><div class="card-heading-row"><h2>Catalog Categories</h2><span>{{ snapshot.availability.categories ? 'ALL APPS' : 'UNAVAILABLE' }}</span></div><ul v-if="snapshot.availability.categories"><li v-for="category in snapshot.categories" :key="category.id"><span>{{ category.name }}</span><strong>{{ category.count }}</strong></li></ul><p>{{ snapshot.availability.categories ? 'The catalog entries shown here come only from registered stores.' : 'Category metadata could not be loaded.' }}</p></article>
          <article class="dashboard-card store-safety-card"><div class="card-heading-row"><h2>Install Safety</h2><span>2 STEPS</span></div><ol><li><div><strong>Validate</strong><span>Fetch registered Compose YAML and run the backend dry-run with port-conflict checks.</span></div></li><li><div><strong>Confirm</strong><span>Start installation only after a second explicit action.</span></div></li></ol><p>Image trust, signatures and vulnerability attestations are not available in the current catalog contract.</p></article>
          <article class="dashboard-card store-gates-card"><div class="card-heading-row"><h2>Unavailable Store Features</h2><span>GATED</span></div><div class="store-gated-actions"><button type="button" disabled>Personalized recommendations</button><button type="button" disabled>Ratings and reviews</button><button type="button" disabled>Paid purchases</button><button type="button" disabled>Publisher verification</button></div></article>
        </aside>
      </section>
    </div>

    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>AI catalog unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshStore()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Loading registered AI catalogs…</div>

    <div v-if="selected" class="app-modal-backdrop" role="presentation" @click.self="closeDetails">
      <section ref="detailDialog" class="app-modal store-detail-modal" role="dialog" aria-modal="true" :aria-label="`${selected.title} details`" tabindex="-1">
        <button class="app-modal-close" type="button" aria-label="Close details" :disabled="validating || installing" @click="closeDetails"><X :size="17" /></button>
        <div class="store-detail-heading"><span><img v-if="selected.iconUrl" :src="selected.iconUrl" alt="" referrerpolicy="no-referrer"><strong v-else>{{ fallback(selected) }}</strong></span><div><p>{{ selected.category }}</p><h2>{{ selected.title }}</h2><small>by {{ selected.developer }} · catalog author {{ selected.author }}</small></div></div>
        <p class="store-detail-tagline">{{ selected.tagline }}</p>
        <p class="store-detail-description">{{ selected.description }}</p>
        <dl class="store-detail-facts"><div><dt>Catalog identifier</dt><dd>{{ selected.id }}</dd></div><div><dt>Architectures</dt><dd>{{ selected.architectures.join(', ') || 'Not restricted' }}</dd></div><div><dt>Current state</dt><dd>{{ selected.installed ? 'Installed' : 'Not installed' }}</dd></div></dl>
        <div v-if="operationError" class="apps-notice error"><AlertTriangle :size="15" /> {{ operationError }}</div>
        <div v-if="validation" class="store-validation-success"><CheckCircle2 :size="16" /><div><strong>Dry-run validation passed</strong><span>{{ validation.message }}</span></div></div>
        <div v-if="selected.installed" class="store-installed-actions"><CheckCircle2 :size="17" /><span>This catalog application is already installed.</span><a href="/ui-v2/#/apps"><ExternalLink :size="14" /> Manage app</a></div>
        <div v-else class="app-modal-actions store-install-actions">
          <button type="button" data-modal-initial-focus :disabled="validating || installing" @click="closeDetails">Cancel</button>
          <button v-if="!validation" type="button" :disabled="validating" @click="validateSelected"><LoaderCircle v-if="validating" :size="14" class="spinning" /><ShieldCheck v-else :size="14" />{{ validating ? 'Validating…' : 'Validate Compatibility' }}</button>
          <button v-else type="button" :disabled="installing" @click="installSelected"><LoaderCircle v-if="installing" :size="14" class="spinning" /><Boxes v-else :size="14" />{{ installing ? 'Starting…' : `Install ${selected.title}` }}</button>
        </div>
      </section>
    </div>
  </main>
</template>
