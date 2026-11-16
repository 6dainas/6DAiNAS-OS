<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle,
  Boxes,
  CheckCircle2,
  Cpu,
  Layers3,
  LoaderCircle,
  RefreshCw,
  Search,
  ShieldCheck,
  ShoppingBag,
  Store,
  X,
} from '@lucide/vue'
import { useMarketplace } from '@/composables/use-marketplace'
import { storeService } from '@/services/store'
import type { InstallValidation, StoreApplication } from '@/types/store'

const PAGE_SIZE = 24
const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, refreshing, error, refreshMarketplace } = useMarketplace()
const category = ref('All')
const compatibleOnly = ref(true)
const installationFilter = ref<'all' | 'installed' | 'available'>('all')
const sortBy = ref<'name' | 'developer' | 'category'>('name')
const localQuery = ref('')
const visibleCount = ref(PAGE_SIZE)
const selected = ref<StoreApplication | null>(null)
const validation = ref<InstallValidation | null>(null)
const validating = ref(false)
const installing = ref(false)
const operationError = ref('')
const operationMessage = ref('')
const detailsDialog = ref<HTMLElement | null>(null)
const detailsCloseButton = ref<HTMLButtonElement | null>(null)
let focusReturnTarget: HTMLElement | null = null

const filteredApps = computed(() => {
  const current = snapshot.value
  if (!current) return []
  const query = localQuery.value.trim().toLocaleLowerCase()
  return current.apps.filter((app) => {
    const matchesCategory = category.value === 'All' || app.category === category.value
    const matchesQuery = !query || `${app.title} ${app.tagline} ${app.developer} ${app.author} ${app.category}`.toLocaleLowerCase().includes(query)
    const compatible = !current.availability.hardware || !compatibleOnly.value || !app.architectures.length
      || app.architectures.some((architecture) => architecture.toLocaleLowerCase() === current.hostArchitecture.toLocaleLowerCase())
    const matchesInstallation = installationFilter.value === 'all'
      || installationFilter.value === 'installed' && app.installed
      || installationFilter.value === 'available' && !app.installed
    return matchesCategory && matchesQuery && compatible && matchesInstallation
  }).sort((left, right) => {
    if (sortBy.value === 'developer') return left.developer.localeCompare(right.developer) || left.title.localeCompare(right.title)
    if (sortBy.value === 'category') return left.category.localeCompare(right.category) || left.title.localeCompare(right.title)
    return left.title.localeCompare(right.title)
  })
})
const visibleApps = computed(() => filteredApps.value.slice(0, visibleCount.value))
const categoryList = computed(() => snapshot.value?.categories.filter((entry) => entry.count > 0) ?? [])
const unavailableValue = '—'

watch(() => props.searchQuery, (value) => { localQuery.value = value }, { immediate: true })
watch([category, compatibleOnly, installationFilter, sortBy, localQuery], () => { visibleCount.value = PAGE_SIZE })

function fallback(app: StoreApplication): string {
  return app.title.split(/[^a-z0-9]+/i).filter(Boolean).slice(0, 2).map((word) => word[0]).join('').toUpperCase() || 'AP'
}

function openDetails(app: StoreApplication): void {
  focusReturnTarget = document.activeElement instanceof HTMLElement ? document.activeElement : null
  selected.value = app
  validation.value = null
  operationError.value = ''
  void nextTick(() => detailsCloseButton.value?.focus())
}

function closeDetails(): void {
  if (validating.value || installing.value) return
  selected.value = null
  validation.value = null
  operationError.value = ''
  const target = focusReturnTarget
  focusReturnTarget = null
  void nextTick(() => {
    if (target?.isConnected) target.focus()
  })
}

function handleDialogKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeDetails()
    return
  }
  if (event.key !== 'Tab' || !detailsDialog.value) return

  const focusable = Array.from(detailsDialog.value.querySelectorAll<HTMLElement>(
    'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
  ))
  if (!focusable.length) {
    event.preventDefault()
    detailsDialog.value.focus()
    return
  }
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

async function validateSelected(): Promise<void> {
  if (!selected.value || selected.value.installed) return
  validating.value = true
  operationError.value = ''
  try { validation.value = await storeService.validateInstall(selected.value.id) }
  catch (reason) { operationError.value = reason instanceof Error ? reason.message : 'Application validation failed.' }
  finally { validating.value = false }
}

async function installSelected(): Promise<void> {
  if (!selected.value || !validation.value || selected.value.id !== validation.value.appId) return
  installing.value = true
  operationError.value = ''
  let completed = false
  try {
    operationMessage.value = await storeService.install(validation.value)
    completed = true
    window.setTimeout(() => void refreshMarketplace(true), 1_500)
  } catch (reason) { operationError.value = reason instanceof Error ? reason.message : 'Application installation failed.' }
  finally {
    installing.value = false
    if (completed) closeDetails()
  }
}

onMounted(() => void refreshMarketplace())
onBeforeUnmount(() => {
  if (focusReturnTarget?.isConnected) focusReturnTarget.focus()
})
</script>

<template>
  <main class="dashboard-page marketplace-page">
    <div v-if="snapshot" class="marketplace-content">
      <header class="marketplace-heading"><div><p>REGISTERED APPLICATION MARKETPLACE</p><h1><ShoppingBag :size="24" /> 6D AI Marketplace</h1><span>Browse applications and automation tools from every catalog registered on this NAS.</span></div><button type="button" :disabled="refreshing" @click="refreshMarketplace(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button></header>
      <div class="marketplace-boundary"><ShieldCheck :size="15" /><span>This is a self-hosted catalog browser—not a paid marketplace. Prices, credits, ratings, creator verification and purchases remain unavailable because the backend supplies none of those contracts.</span></div>
      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>
      <div v-if="operationMessage" class="apps-notice success"><CheckCircle2 :size="15" /> {{ operationMessage }}</div>

      <section class="marketplace-summary-grid">
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.catalog }"><span class="tone-blue"><Boxes :size="21" /></span><div><small>Catalog Applications</small><strong>{{ snapshot.availability.catalog ? snapshot.apps.length : unavailableValue }}</strong><p>{{ snapshot.availability.catalog ? 'Registered catalog entries' : 'Catalog unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.categories }"><span class="tone-violet"><Layers3 :size="21" /></span><div><small>Categories</small><strong>{{ snapshot.availability.categories ? categoryList.length : unavailableValue }}</strong><p>{{ snapshot.availability.categories ? 'With available entries' : 'Categories unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.catalog }"><span class="tone-green"><CheckCircle2 :size="21" /></span><div><small>Installed</small><strong>{{ snapshot.availability.catalog ? snapshot.installedCount : unavailableValue }}</strong><p>{{ snapshot.availability.catalog ? 'Matched catalog identifiers' : 'Catalog unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.stores }"><span class="tone-amber"><Store :size="21" /></span><div><small>Registered Stores</small><strong>{{ snapshot.availability.stores ? snapshot.registeredStoreCount : unavailableValue }}</strong><p>{{ snapshot.availability.stores ? 'Machine-local configuration' : 'Store registry unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.catalog }"><span class="tone-cyan"><ShoppingBag :size="21" /></span><div><small>Available to Install</small><strong>{{ snapshot.availability.catalog ? Math.max(snapshot.apps.length - snapshot.installedCount, 0) : unavailableValue }}</strong><p>{{ snapshot.availability.catalog ? 'Catalog entries not installed' : 'Catalog unavailable' }}</p></div></article>
      </section>

      <section class="dashboard-card marketplace-category-strip"><p v-if="!snapshot.availability.categories" class="store-empty unavailable">Category metadata unavailable.</p><button v-for="entry in categoryList" :key="entry.id" type="button" :class="{ active: category === entry.name }" @click="category = entry.name"><span>{{ entry.name }}</span><strong>{{ entry.count }}</strong></button></section>
      <section class="dashboard-card marketplace-toolbar" aria-label="Marketplace search and filters">
        <label class="marketplace-search"><Search :size="15" aria-hidden="true" /><span class="sr-only">Search marketplace applications</span><input v-model="localQuery" type="search" placeholder="Search apps, publishers or categories…" aria-label="Search marketplace applications" :disabled="!snapshot.availability.catalog"></label>
        <div class="marketplace-result-count" aria-live="polite">{{ snapshot.availability.catalog ? `${filteredApps.length} matching applications` : 'Catalog unavailable' }}</div>
        <label class="marketplace-compatible"><input v-model="compatibleOnly" type="checkbox" :disabled="!snapshot.availability.catalog || !snapshot.availability.hardware"> {{ snapshot.availability.hardware ? `${snapshot.hostArchitecture} compatible` : 'Architecture unavailable' }}</label>
        <label>State<select v-model="installationFilter" aria-label="Filter marketplace by install state" :disabled="!snapshot.availability.catalog"><option value="all">All</option><option value="available">Available</option><option value="installed">Installed</option></select></label>
        <label>Sort<select v-model="sortBy" aria-label="Sort marketplace applications" :disabled="!snapshot.availability.catalog"><option value="name">Name</option><option value="developer">Developer</option><option value="category">Category</option></select></label>
      </section>

      <section class="marketplace-body-grid">
        <div class="marketplace-catalog">
          <div class="store-section-heading"><div><h2>{{ category }} applications</h2><p>Bounded to {{ PAGE_SIZE }} cards per batch for responsive rendering.</p></div><span>{{ snapshot.availability.catalog ? `${visibleApps.length} / ${filteredApps.length}` : 'UNAVAILABLE' }}</span></div>
          <div class="marketplace-app-grid"><article v-for="app in visibleApps" :key="app.id" class="dashboard-card marketplace-app-card" :class="{ installed: app.installed }"><div><span><img v-if="app.iconUrl" :src="app.iconUrl" alt="" loading="lazy" referrerpolicy="no-referrer"><strong v-else>{{ fallback(app) }}</strong></span><section><h3>{{ app.title }}</h3><p>{{ app.developer }}</p></section><em v-if="app.installed">Installed</em></div><p>{{ app.tagline }}</p><footer><span>{{ app.category }}</span><span>{{ app.architectures.join(', ') || 'All architectures' }}</span><button type="button" @click="openDetails(app)">{{ app.installed ? 'Details' : 'Review Install' }}</button></footer></article></div>
          <button v-if="visibleApps.length < filteredApps.length" class="marketplace-load-more" type="button" @click="visibleCount += PAGE_SIZE">Load {{ Math.min(PAGE_SIZE, filteredApps.length - visibleApps.length) }} more applications</button>
          <p v-if="!snapshot.availability.catalog" class="store-empty unavailable">Marketplace catalog unavailable. Retry before interpreting application counts.</p>
          <p v-else-if="!filteredApps.length" class="store-empty">No catalog application matches the current filters.</p>
        </div>
        <aside class="marketplace-sidebar"><article class="dashboard-card"><div class="card-heading-row"><h2>Catalog Trust Boundary</h2><span>{{ snapshot.availability.catalog && snapshot.availability.stores ? 'LOCAL' : 'UNAVAILABLE' }}</span></div><ul><li :class="{ unavailable: !snapshot.availability.stores }"><ShieldCheck :size="15" /><span><strong>{{ snapshot.availability.stores ? 'Registered sources only' : 'Source registry unavailable' }}</strong>{{ snapshot.availability.stores ? 'Catalogs were configured on this NAS.' : 'Registered sources could not be verified.' }}</span></li><li :class="{ unavailable: !snapshot.availability.catalog || !snapshot.availability.hardware }"><Cpu :size="15" /><span><strong>{{ snapshot.availability.catalog && snapshot.availability.hardware ? 'Architecture filtered' : 'Compatibility unavailable' }}</strong>{{ snapshot.availability.catalog && snapshot.availability.hardware ? 'Catalog entries use reported architecture metadata.' : 'Catalog or hardware metadata could not be loaded.' }}</span></li><li><CheckCircle2 :size="15" /><span><strong>Dry-run required</strong>Port conflicts are checked before confirmation.</span></li></ul></article><article class="dashboard-card"><div class="card-heading-row"><h2>Commercial Features</h2><span>GATED</span></div><div class="marketplace-gated"><button type="button" disabled>Marketplace credits</button><button type="button" disabled>Purchases</button><button type="button" disabled>Publish an item</button><button type="button" disabled>Ratings and reviews</button><button type="button" disabled>Creator verification</button><button type="button" disabled>Paid entitlements</button></div></article></aside>
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>Marketplace unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshMarketplace()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Loading the registered application marketplace…</div>

    <div v-if="selected" class="app-modal-backdrop" role="presentation" @click.self="closeDetails"><section ref="detailsDialog" class="app-modal store-detail-modal" role="dialog" aria-modal="true" aria-labelledby="marketplace-dialog-title" aria-describedby="marketplace-dialog-description" tabindex="-1" @keydown="handleDialogKeydown"><button ref="detailsCloseButton" class="app-modal-close" type="button" aria-label="Close details" :disabled="validating || installing" @click="closeDetails"><X :size="17" /></button><div class="store-detail-heading"><span><img v-if="selected.iconUrl" :src="selected.iconUrl" alt="" referrerpolicy="no-referrer"><strong v-else>{{ fallback(selected) }}</strong></span><div><p>{{ selected.category }}</p><h2 id="marketplace-dialog-title">{{ selected.title }}</h2><small>by {{ selected.developer }} · catalog author {{ selected.author }}</small></div></div><p class="store-detail-tagline">{{ selected.tagline }}</p><p id="marketplace-dialog-description" class="store-detail-description">{{ selected.description }}</p><dl class="store-detail-facts"><div><dt>Catalog identifier</dt><dd>{{ selected.id }}</dd></div><div><dt>Architectures</dt><dd>{{ selected.architectures.join(', ') || 'Not restricted' }}</dd></div><div><dt>Current state</dt><dd>{{ selected.installed ? 'Installed' : 'Not installed' }}</dd></div></dl><div v-if="operationError" class="apps-notice error"><AlertTriangle :size="15" /> {{ operationError }}</div><div v-if="validation" class="store-validation-success"><CheckCircle2 :size="16" /><div><strong>Dry-run validation passed</strong><span>{{ validation.message }}</span></div></div><div v-if="selected.installed" class="store-installed-actions"><CheckCircle2 :size="17" /><span>This catalog application is already installed.</span><a href="/ui-v2/#/apps">Manage app</a></div><div v-else class="app-modal-actions store-install-actions"><button type="button" :disabled="validating || installing" @click="closeDetails">Cancel</button><button v-if="!validation" type="button" :disabled="validating" @click="validateSelected"><LoaderCircle v-if="validating" :size="14" class="spinning" /><ShieldCheck v-else :size="14" />{{ validating ? 'Validating…' : 'Validate Compatibility' }}</button><button v-else type="button" :disabled="installing" @click="installSelected"><LoaderCircle v-if="installing" :size="14" class="spinning" /><Boxes v-else :size="14" />{{ installing ? 'Starting…' : `Install ${selected.title}` }}</button></div></section></div>
  </main>
</template>
