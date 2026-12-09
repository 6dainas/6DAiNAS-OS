<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, RefreshCw } from '@lucide/vue'
import FavoriteAppsCard from '@/components/FavoriteAppsCard.vue'
import MetricCard from '@/components/MetricCard.vue'
import NeedsAttentionCard from '@/components/NeedsAttentionCard.vue'
import StorageOverviewCard from '@/components/StorageOverviewCard.vue'
import SystemHealthCard from '@/components/SystemHealthCard.vue'
import { useDashboard } from '@/composables/use-dashboard'
import { attentionItems, dashboardSummary, greetingFor } from '@/utils/attention'

/*
 * Dashboard, UI 2.0 final design: one summary line, the live numbers, then
 * what needs the owner, storage, health and favourite apps. It shows only
 * what the snapshot really carries: no uptime, forecast or 7-day comparison
 * until the backend has them.
 */

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshDashboard } = useDashboard()
const now = ref(new Date())
let clockTimer: ReturnType<typeof setInterval> | undefined

const clock = computed(() => `${new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }).format(now.value)} · ${new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' }).format(now.value)}`)
const items = computed(() => (snapshot.value ? attentionItems(snapshot.value) : []))
const summary = computed(() => (snapshot.value ? dashboardSummary(snapshot.value, items.value.length) : ''))
const updated = computed(() => (snapshot.value ? new Date(snapshot.value.refreshedAt).toLocaleTimeString() : ''))

const filteredApps = computed(() => {
  const apps = snapshot.value?.favoriteApps ?? []
  const query = props.searchQuery.trim().toLocaleLowerCase()
  return query ? apps.filter((app) => app.name.toLocaleLowerCase().includes(query)) : apps
})

onMounted(() => {
  if (!snapshot.value && !loading.value) void refreshDashboard()
  clockTimer = setInterval(() => {
    now.value = new Date()
  }, 30_000)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
})
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="dash">
      <header class="ui-title">
        <div>
          <h1>{{ greetingFor(now) }}, {{ snapshot.userName }}</h1>
          <p role="status">{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span class="ui-pill muted">{{ clock }}</span>
          <button class="ui-button" type="button" :disabled="refreshing" :title="`Updated ${updated}`" @click="refreshDashboard(true)">
            <RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> Refresh
          </button>
        </div>
      </header>

      <section class="dash-kpis" aria-label="Live numbers">
        <MetricCard v-for="metric in snapshot.metrics" :key="metric.id" :metric="metric" />
      </section>

      <!-- Two stacks, so a short card never leaves a hole beside a tall one. -->
      <section class="dash-columns">
        <div class="dash-column">
          <NeedsAttentionCard :items="items" :refreshing="refreshing" @refresh="refreshDashboard(true)" />
          <SystemHealthCard :health="snapshot.health" />
        </div>
        <div class="dash-column">
          <StorageOverviewCard :storage="snapshot.storage" />
          <FavoriteAppsCard :apps="filteredApps" :available="snapshot.favoriteAppsAvailable" :filter-active="Boolean(searchQuery.trim())" />
        </div>
      </section>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>The dashboard did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshDashboard()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading live system data…</div>
  </main>
</template>
