<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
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
import { useRole } from '@/composables/use-role'
import { attentionItems, dashboardSummary, greetingFor } from '@/utils/attention'

/*
 * Dashboard, UI 2.0 final design: one summary line, four live numbers, then
 * a row with what needs the owner and storage, and a row with health,
 * favourite apps and recent activity. Customise opens Settings > General,
 * where each card can be hidden; a hidden card gives its room to its
 * neighbours. It shows only what the NAS really reports: no uptime, forecast
 * or 7-day comparison until the backend has them.
 */

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshDashboard } = useDashboard()
const { snapshot: alertsSnapshot, refreshAlerts } = useAlerts()
const { cards, isShown: isChosen } = useDashboardCards()
const { restricted } = useRole()
// Members and guests have no alerts, and nothing that needs attention is theirs to fix.
const isShown = (id: Parameters<typeof isChosen>[0]): boolean => (restricted.value ? id !== 'attention' && id !== 'activity' : isChosen(id))
/** The card shows two rows of three. Members and guests have no Apps page, so they get every app. */
const FAVOURITE_APPS_SHOWN = 6
const now = ref(new Date())
let clockTimer: ReturnType<typeof setInterval> | undefined

const clock = computed(() => `${new Intl.DateTimeFormat(dateLocale('en-GB'), { weekday: 'short', day: 'numeric', month: 'short' }).format(now.value)} · ${new Intl.DateTimeFormat(dateLocale('en-GB'), { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(now.value)}`)
const items = computed(() => (snapshot.value && !restricted.value ? attentionItems(snapshot.value) : []))
const summary = computed(() => (snapshot.value ? dashboardSummary(snapshot.value, items.value.length) : ''))
const hiddenCount = computed(() => cards.filter((card) => !isShown(card.id)).length)

const filteredApps = computed(() => {
  const all = snapshot.value?.favoriteApps ?? []
  const apps = restricted.value ? all : all.slice(0, FAVOURITE_APPS_SHOWN)
  const query = props.searchQuery.trim().toLocaleLowerCase()
  return query ? apps.filter((app) => app.name.toLocaleLowerCase().includes(query)) : apps
})

onMounted(() => {
  if (!snapshot.value && !loading.value) void refreshDashboard()
  // The shell keeps alerts fresh; this covers a dashboard shown before its first answer.
  if (!alertsSnapshot.value && !restricted.value) void refreshAlerts()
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
          <a v-if="!restricted" class="ui-button" href="/ui-v2/#/settings?tab=general">{{ t('Customise') }}</a>
        </div>
      </header>

      <section class="dash-kpis" :aria-label="t('Live numbers')">
        <MetricCard v-for="metric in snapshot.metrics" :key="metric.id" :metric="metric" />
      </section>

      <section v-if="isShown('attention') || isShown('storage')" class="dash-row">
        <NeedsAttentionCard v-if="isShown('attention')" :items="items" :refreshing="refreshing" @refresh="refreshDashboard(true)" />
        <StorageOverviewCard v-if="isShown('storage')" :storage="snapshot.storage" :restricted="restricted" />
      </section>
      <section v-if="isShown('health') || isShown('apps') || isShown('activity')" class="dash-row">
        <SystemHealthCard v-if="isShown('health')" :health="snapshot.health" />
        <FavoriteAppsCard v-if="isShown('apps')" :apps="filteredApps" :available="snapshot.favoriteAppsAvailable" :filter-active="Boolean(searchQuery.trim())" :restricted="restricted" />
        <RecentActivityCard v-if="isShown('activity')" :alerts="alertsSnapshot?.alerts ?? []" :available="alertsSnapshot?.availability.storedEvents ?? false" />
      </section>
      <p v-if="hiddenCount === cards.length" class="ui-empty">{{ t('Every card is hidden. Customise brings them back.') }}</p>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('The dashboard did not load') }}</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshDashboard()">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading live system data…') }}</div>
  </main>
</template>
