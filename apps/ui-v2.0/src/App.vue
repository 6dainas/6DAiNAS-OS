<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import AiCopilotPanel from '@/components/AiCopilotPanel.vue'
import AppHeader from '@/components/AppHeader.vue'
import MobileTabBar from '@/components/MobileTabBar.vue'
import ProfileDialog from '@/components/ProfileDialog.vue'
import SideNavigation from '@/components/SideNavigation.vue'
import SystemStatusBar from '@/components/SystemStatusBar.vue'
import { useAccount } from '@/composables/use-account'
import { useAppearance } from '@/composables/use-appearance'
import { useAlertReadState } from '@/composables/use-alert-read-state'
import { useAlerts } from '@/composables/use-alerts'
import { useDashboard } from '@/composables/use-dashboard'
import { useRole } from '@/composables/use-role'
import { authService } from '@/services/auth'
import { syncLanguage } from '@/services/language'
import { reloadPage } from '@/services/system-settings'

const route = useRoute()
const router = useRouter()
const navigationOpen = ref(false)
const searchQuery = ref('')
// 6D AI is a drawer: it opens from Ask 6D AI and starts closed at every width.
const copilotOpen = ref(false)
const { appearance, update: updateAppearance } = useAppearance()
// 901px and up: the sidebar follows the saved choice. 681 to 900px: always the icon rail.
// Below that it is a slide-in drawer that always shows its labels.
const canMatch = typeof window !== 'undefined' && typeof window.matchMedia === 'function'
const wideQuery = canMatch ? window.matchMedia('(min-width: 901px)') : null
const railQuery = canMatch ? window.matchMedia('(min-width: 681px) and (max-width: 900px)') : null
const wideLayout = ref(wideQuery ? wideQuery.matches : true)
const railLayout = ref(railQuery ? railQuery.matches : false)
// Up to 680px: the slide-in drawer.
const drawerLayout = computed(() => !wideLayout.value && !railLayout.value)
const navigationCollapsed = computed(() => railLayout.value || (appearance.sidebar === 'icons' && wideLayout.value))
function syncWideLayout(event: MediaQueryListEvent): void { wideLayout.value = event.matches }
function syncRailLayout(event: MediaQueryListEvent): void { railLayout.value = event.matches }
function toggleSidebar(): void { updateAppearance({ sidebar: appearance.sidebar === 'icons' ? 'expanded' : 'icons' }) }
const shellVisible = computed(() => route.meta.shell === true)
const searchEnabled = computed(() => ['dashboard', 'files', 'apps', 'alerts', 'network', 'security', 'store', 'connect'].includes(String(route.name)))
const searchPlaceholder = computed(() => route.name === 'apps'
  ? t('Filter installed applications...')
  : route.name === 'files' ? t('Filter files and folders in this directory...')
  : route.name === 'alerts' ? t('Filter alerts and notifications...')
    : route.name === 'network' ? t('Filter adapters, services or ports...')
      : route.name === 'security' ? t('Filter controls, events or services...')
        : route.name === 'store' ? t('Search the App Store...')
            : route.name === 'connect' ? t('Filter peers, connections, shares or events...')
    : route.name === 'dashboard' ? t('Filter running applications...') : t('Search is unavailable on this page'))
const { snapshot, startDashboardPolling, stopDashboardPolling, resetDashboard } = useDashboard()

// The bell and the phone tab bar count unread alerts. The Alerts page polls
// faster while it is open; everywhere else once a minute is enough.
const { snapshot: alertsSnapshot, refreshAlerts } = useAlerts()
const alertReadState = useAlertReadState()
const notifications = computed(() => alertsSnapshot.value?.alerts ?? [])
const unreadNotificationIds = computed(() => alertReadState.unreadOf(notifications.value).map((alert) => alert.id))
let alertsTimer: ReturnType<typeof setInterval> | undefined

function startAlertWatch(): void {
  if (alertsTimer) return
  void refreshAlerts(Boolean(alertsSnapshot.value))
  alertsTimer = setInterval(() => {
    if (document.visibilityState === 'visible') void refreshAlerts(true)
  }, 60_000)
}

function stopAlertWatch(): void {
  if (alertsTimer) clearInterval(alertsTimer)
  alertsTimer = undefined
}

watch(alertsSnapshot, (current) => {
  if (current) alertReadState.forgetCleared(current.alerts.map((alert) => alert.id), current.countsComplete)
})

const account = useAccount()
const { role, restricted } = useRole()
const profileDialogOpen = ref(false)
const headerUserName = computed(() => account.displayName.value || snapshot.value?.userName || t('Administrator'))

function signOut(): void {
  authService.logout()
  resetDashboard()
  account.resetAccount()
  void router.replace({ name: 'login' })
}

function sessionExpired(): void {
  resetDashboard()
  account.resetAccount()
  void router.replace({ name: 'login', query: { reason: 'expired' } })
}

async function openProfileDialog(): Promise<void> {
  // From the phone drawer: let it close and hand focus back first, so the two do not both hold the keyboard.
  if (navigationOpen.value) {
    navigationOpen.value = false
    await nextTick()
    await nextTick()
  }
  profileDialogOpen.value = true
  if (!account.profile.value) void account.loadAccount()
}

/** Settings > Profile and sign-in, with the password form unfolded and its first field focused. */
async function openPasswordSettings(): Promise<void> {
  await router.push({ name: 'settings', query: { tab: 'profile', change: 'password' } })
  await nextTick()
  const field = document.getElementById('reset-password-current')
  field?.scrollIntoView?.({ block: 'center', behavior: 'smooth' })
  field?.focus({ preventScroll: true })
}

watch(() => route.fullPath, () => { navigationOpen.value = false })
// Each page filters its own list, so a word typed on one page must not carry over
// and quietly hide everything on the next (it emptied the App Store). A tab change
// within a page keeps the same route name and keeps the text.
watch(() => route.name, (current, previous) => { if (current !== previous) searchQuery.value = '' })

watch(shellVisible, (visible) => {
  if (visible) {
    startDashboardPolling()
    if (!restricted.value) startAlertWatch()
    void account.loadAccount()
    // The language is kept with the account, so another browser's choice applies here too.
    void syncLanguage().then((changed) => { if (changed) reloadPage() }, () => {})
  } else {
    stopDashboardPolling()
    stopAlertWatch()
  }
}, { immediate: true })

// A member or guest: no alerts, and only the pages marked for everyone.
watch([restricted, () => route.name], () => {
  if (!restricted.value) return
  stopAlertWatch()
  if (shellVisible.value && !route.meta.everyone) void router.replace({ name: 'dashboard' })
}, { immediate: true })

onMounted(() => {
  window.addEventListener('6dainas:session-expired', sessionExpired)
  window.addEventListener('6dainas:edit-profile', openProfileDialog)
  wideQuery?.addEventListener?.('change', syncWideLayout)
  railQuery?.addEventListener?.('change', syncRailLayout)
})
onBeforeUnmount(() => {
  stopDashboardPolling()
  stopAlertWatch()
  window.removeEventListener('6dainas:session-expired', sessionExpired)
  window.removeEventListener('6dainas:edit-profile', openProfileDialog)
  wideQuery?.removeEventListener?.('change', syncWideLayout)
  railQuery?.removeEventListener?.('change', syncRailLayout)
})
</script>

<template>
  <div v-if="shellVisible" class="app-shell shell-v2 copilot-collapsed" :class="{ 'nav-collapsed': navigationCollapsed }">
    <AppHeader
      :copilot-open="copilotOpen"
      :notifications="notifications"
      :unread-notification-ids="unreadNotificationIds"
      :notifications-complete="alertsSnapshot?.countsComplete ?? true"
      :search-enabled="searchEnabled"
      :search-placeholder="searchPlaceholder"
      :search-query="searchQuery"
      :user-name="headerUserName"
      :account-username="account.profile.value?.username"
      :avatar-url="account.avatarUrl.value"
      :restricted="restricted"
      @toggle-navigation="navigationOpen = !navigationOpen"
      @toggle-copilot="copilotOpen = !copilotOpen"
      @read-notifications="alertReadState.markRead($event)"
      @update:search-query="searchQuery = $event"
      @logout="signOut"
      @edit-profile="openProfileDialog"
      @change-password="openPasswordSettings"
    />
    <ProfileDialog
      :open="profileDialogOpen"
      :profile="account.profile.value"
      :avatar-url="account.avatarUrl.value"
      @close="profileDialogOpen = false"
      @updated="(profile, avatarChanged) => account.applyProfile(profile, avatarChanged)"
    />
    <SideNavigation
      :open="navigationOpen"
      :drawer="drawerLayout"
      :current-path="route.path"
      :current-tab="typeof route.query.tab === 'string' ? route.query.tab : undefined"
      :collapsed="navigationCollapsed"
      :user-name="headerUserName"
      :user-role="role"
      :avatar-url="account.avatarUrl.value"
      :lan-address="snapshot?.lanAddress"
      :version="snapshot?.version"
      @close="navigationOpen = false"
      @toggle-collapse="toggleSidebar"
      @edit-profile="openProfileDialog"
      @logout="signOut"
    />
    <RouterView v-slot="{ Component }">
      <component :is="Component" v-bind="searchEnabled ? { searchQuery } : {}" />
    </RouterView>
    <AiCopilotPanel
      v-if="snapshot && !restricted"
      :open="copilotOpen"
      :user-name="snapshot.userName"
      :quick-actions="snapshot.quickActions"
      :system-insights="snapshot.systemInsights"
      @close="copilotOpen = false"
    />
    <MobileTabBar
      :current-path="route.path"
      :alert-count="unreadNotificationIds.length"
      :more-open="navigationOpen"
      :restricted="restricted"
      @more="navigationOpen = !navigationOpen"
    />
    <SystemStatusBar
      v-if="snapshot"
      :uptime="snapshot.uptime"
      :lan-address="snapshot.lanAddress"
      :version="snapshot.version"
      :health-complete="snapshot.health.complete"
    />
  </div>
  <RouterView v-else />
</template>
