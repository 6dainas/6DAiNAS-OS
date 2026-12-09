<script setup lang="ts">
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
import { useDashboard } from '@/composables/use-dashboard'
import { authService } from '@/services/auth'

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
const navigationCollapsed = computed(() => railLayout.value || (appearance.sidebar === 'icons' && wideLayout.value))
function syncWideLayout(event: MediaQueryListEvent): void { wideLayout.value = event.matches }
function syncRailLayout(event: MediaQueryListEvent): void { railLayout.value = event.matches }
function toggleSidebar(): void { updateAppearance({ sidebar: appearance.sidebar === 'icons' ? 'expanded' : 'icons' }) }
const shellVisible = computed(() => route.meta.shell === true)
const searchEnabled = computed(() => ['dashboard', 'files', 'apps', 'alerts', 'network', 'security', 'store', 'marketplace', 'connect'].includes(String(route.name)))
const searchPlaceholder = computed(() => route.name === 'apps'
  ? 'Filter installed applications...'
  : route.name === 'files' ? 'Filter files and folders in this directory...'
  : route.name === 'alerts' ? 'Filter alerts and notifications...'
    : route.name === 'network' ? 'Filter adapters, services or ports...'
      : route.name === 'security' ? 'Filter controls, events or services...'
        : route.name === 'store' ? 'Search registered AI catalogs...'
          : route.name === 'marketplace' ? 'Search marketplace applications...'
            : route.name === 'connect' ? 'Filter peers, connections, shares or events...'
    : route.name === 'dashboard' ? 'Filter running applications...' : 'Search is unavailable on this page')
const { snapshot, startDashboardPolling, stopDashboardPolling, resetDashboard } = useDashboard()

const account = useAccount()
const profileDialogOpen = ref(false)
const headerUserName = computed(() => account.displayName.value || snapshot.value?.userName || 'Administrator')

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

function openProfileDialog(): void {
  profileDialogOpen.value = true
  if (!account.profile.value) void account.loadAccount()
}

async function openPasswordSettings(): Promise<void> {
  if (route.name !== 'settings') await router.push({ name: 'settings' })
  await nextTick()
  const field = document.getElementById('reset-password-current')
  field?.scrollIntoView?.({ block: 'center', behavior: 'smooth' })
  field?.focus({ preventScroll: true })
}

watch(() => route.fullPath, () => { navigationOpen.value = false })

watch(shellVisible, (visible) => {
  if (visible) {
    startDashboardPolling()
    void account.loadAccount()
  } else stopDashboardPolling()
}, { immediate: true })

onMounted(() => {
  window.addEventListener('6dainas:session-expired', sessionExpired)
  wideQuery?.addEventListener?.('change', syncWideLayout)
  railQuery?.addEventListener?.('change', syncRailLayout)
})
onBeforeUnmount(() => {
  stopDashboardPolling()
  window.removeEventListener('6dainas:session-expired', sessionExpired)
  wideQuery?.removeEventListener?.('change', syncWideLayout)
  railQuery?.removeEventListener?.('change', syncRailLayout)
})
</script>

<template>
  <div v-if="shellVisible" class="app-shell shell-v2 copilot-collapsed" :class="{ 'nav-collapsed': navigationCollapsed }">
    <AppHeader
      :copilot-open="copilotOpen"
      :notification-count="snapshot?.notificationCount ?? 0"
      :search-enabled="searchEnabled"
      :search-placeholder="searchPlaceholder"
      :search-query="searchQuery"
      :user-name="headerUserName"
      :account-username="account.profile.value?.username"
      :avatar-url="account.avatarUrl.value"
      @toggle-navigation="navigationOpen = !navigationOpen"
      @toggle-copilot="copilotOpen = !copilotOpen"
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
      :current-path="route.path"
      :collapsed="navigationCollapsed"
      :user-name="headerUserName"
      user-role="Admin"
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
      v-if="snapshot"
      :open="copilotOpen"
      :user-name="snapshot.userName"
      :quick-actions="snapshot.quickActions"
      :system-insights="snapshot.systemInsights"
      @close="copilotOpen = false"
    />
    <MobileTabBar
      :current-path="route.path"
      :alert-count="snapshot?.notificationCount ?? 0"
      :more-open="navigationOpen"
      @more="navigationOpen = !navigationOpen"
    />
    <SystemStatusBar
      v-if="snapshot"
      :uptime="snapshot.uptime"
      :lan-address="snapshot.lanAddress"
      :version="snapshot.version"
      :health-status="snapshot.health.status"
      :health-complete="snapshot.health.complete"
    />
  </div>
  <RouterView v-else />
</template>
