<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle } from '@lucide/vue'
import FavoriteAppsCard from '@/components/FavoriteAppsCard.vue'
import MetricCard from '@/components/MetricCard.vue'
import NeedsAttentionCard from '@/components/NeedsAttentionCard.vue'
import RecentActivityCard from '@/components/RecentActivityCard.vue'
import StorageOverviewCard from '@/components/StorageOverviewCard.vue'
import SystemHealthCard from '@/components/SystemHealthCard.vue'
import { useAlerts } from '@/composables/use-alerts'
import { useDashboard } from '@/composables/use-dashboard'
import { useDashboardCards } from '@/composables/use-dashboard-cards'
import { attentionItems, dashboardSummary, greetingFor } from '@/utils/attention'

/*
 * Dashboard, UI 2.0 final design: one summary line, four live numbers, then
 * a row with what needs the owner and storage, and a row with health,
 * favourite apps and recent activity. A hidden card gives its room to its
 * neighbours. It shows only what the NAS really reports: no uptime, forecast
 * or 7-day comparison until the backend has them.
 */

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshDashboard } = useDashboard()
const { snapshot: alertsSnapshot, refreshAlerts } = useAlerts()
const { cards, isShown, setShown } = useDashboardCards()
const now = ref(new Date())
const customiseOpen = ref(false)
let clockTimer: ReturnType<typeof setInterval> | undefined

const clock = computed(() => `${new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }).format(now.value)} · ${new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' }).format(now.value)}`)
const items = computed(() => (snapshot.value ? attentionItems(snapshot.value) : []))
const summary = computed(() => (snapshot.value ? dashboardSummary(snapshot.value, items.value.length) : ''))
const hiddenCount = computed(() => cards.filter((card) => !isShown(card.id)).length)

const filteredApps = computed(() => {
  const apps = snapshot.value?.favoriteApps ?? []
  const query = props.searchQuery.trim().toLocaleLowerCase()
  return query ? apps.filter((app) => app.name.toLocaleLowerCase().includes(query)) : apps
})

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') customiseOpen.value = false
}

onMounted(() => {
  if (!snapshot.value && !loading.value) void refreshDashboard()
  // The shell keeps alerts fresh; this covers a dashboard shown before its first answer.
  if (!alertsSnapshot.value) void refreshAlerts()
  clockTimer = setInterval(() => {
    now.value = new Date()
  }, 30_000)
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
  document.removeEventListener('keydown', onDocumentKeydown)
})
</script>

<template>
  <main class="dashboard-page" @click="customiseOpen = false">
    <div v-if="snapshot" class="dash">
      <header class="ui-title">
        <div>
          <h1>{{ greetingFor(now) }}, {{ snapshot.userName }}</h1>
          <p role="status">{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span class="ui-pill muted">{{ clock }}</span>
          <div class="ui-menu-anchor">
            <button class="ui-button" type="button" aria-haspopup="menu" :aria-expanded="customiseOpen" @click.stop="customiseOpen = !customiseOpen">Customise</button>
            <div v-if="customiseOpen" class="ui-menu ui-menu-right" role="menu" aria-label="Dashboard cards" @click.stop>
              <button
                v-for="card in cards"
                :key="card.id"
                type="button"
                role="menuitemcheckbox"
                :aria-checked="isShown(card.id)"
                @click="setShown(card.id, !isShown(card.id))"
              >
                {{ card.label }}<span>{{ isShown(card.id) ? '✓ Shown' : 'Hidden' }}</span>
              </button>
            </div>
          </div>
        </div>
      </header>

      <section class="dash-kpis" aria-label="Live numbers">
        <MetricCard v-for="metric in snapshot.metrics" :key="metric.id" :metric="metric" />
      </section>

      <section v-if="isShown('attention') || isShown('storage')" class="dash-row">
        <NeedsAttentionCard v-if="isShown('attention')" :items="items" :refreshing="refreshing" @refresh="refreshDashboard(true)" />
        <StorageOverviewCard v-if="isShown('storage')" :storage="snapshot.storage" />
      </section>
      <section v-if="isShown('health') || isShown('apps') || isShown('activity')" class="dash-row">
        <SystemHealthCard v-if="isShown('health')" :health="snapshot.health" />
        <FavoriteAppsCard v-if="isShown('apps')" :apps="filteredApps" :available="snapshot.favoriteAppsAvailable" :filter-active="Boolean(searchQuery.trim())" />
        <RecentActivityCard v-if="isShown('activity')" :alerts="alertsSnapshot?.alerts ?? []" :available="alertsSnapshot?.availability.storedEvents ?? false" />
      </section>
      <p v-if="hiddenCount === cards.length" class="ui-empty">Every card is hidden. Use Customise to bring one back.</p>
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
