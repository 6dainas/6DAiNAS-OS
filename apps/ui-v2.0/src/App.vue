<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { RouterView } from 'vue-router'
import AiCopilotPanel from '@/components/AiCopilotPanel.vue'
import AppHeader from '@/components/AppHeader.vue'
import SideNavigation from '@/components/SideNavigation.vue'
import SystemStatusBar from '@/components/SystemStatusBar.vue'
import { dashboardService } from '@/services/dashboard'
import type { DashboardSnapshot } from '@/types/dashboard'

const navigationOpen = ref(false)
const copilotOpen = ref(
  typeof window === 'undefined'
  || typeof window.matchMedia !== 'function'
  || !window.matchMedia('(max-width: 1200px)').matches,
)
const snapshot = ref<DashboardSnapshot | null>(null)

onMounted(async () => {
  snapshot.value = await dashboardService.getSnapshot()
})
</script>

<template>
  <div class="app-shell" :class="{ 'copilot-collapsed': !copilotOpen }">
    <AppHeader
      :copilot-open="copilotOpen"
      @toggle-navigation="navigationOpen = !navigationOpen"
      @toggle-copilot="copilotOpen = !copilotOpen"
    />
    <SideNavigation
      v-if="snapshot"
      :open="navigationOpen"
      :storage-percent="snapshot.storage.percent"
      :storage-used="snapshot.storage.used"
      :storage-total="snapshot.storage.total"
      @close="navigationOpen = false"
    />
    <RouterView />
    <AiCopilotPanel
      v-if="snapshot"
      :open="copilotOpen"
      :user-name="snapshot.userName"
      :quick-actions="snapshot.quickActions"
      :system-insights="snapshot.systemInsights"
      @close="copilotOpen = false"
    />
    <SystemStatusBar v-if="snapshot" :uptime="snapshot.uptime" :lan-address="snapshot.lanAddress" />
  </div>
</template>
