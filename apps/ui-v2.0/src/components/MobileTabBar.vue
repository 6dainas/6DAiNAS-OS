<script setup lang="ts">
import { t } from '@/i18n'
import { computed } from 'vue'
import { Menu } from '@lucide/vue'
import AppIcon from './AppIcon.vue'
import type { IconName } from '@/types/dashboard'

const props = defineProps<{
  currentPath: string
  alertCount: number
  moreOpen: boolean
  /** A member or guest, who has only the first tab. */
  restricted?: boolean
}>()

const emit = defineEmits<{
  more: []
}>()

const allTabs: { label: string, icon: IconName, path: string }[] = [
  { label: t('Home'), icon: 'dashboard', path: '/' },
  { label: t('Files'), icon: 'files', path: '/files' },
  { label: t('Apps'), icon: 'apps', path: '/apps' },
  { label: t('Alerts'), icon: 'alert', path: '/alerts' },
]

const tabs = computed(() => (props.restricted ? allTabs.slice(0, 1) : allTabs))

/** The App Store is the second page of Apps, as in the sidebar, so the Apps tab stays lit there. */
function isOn(path: string): boolean {
  return path === props.currentPath || (path === '/apps' && props.currentPath === '/store')
}

const onTab = computed(() => tabs.value.some((tab) => isOn(tab.path)))
</script>

<template>
  <nav class="mobile-tab-bar" :aria-label="t('Primary')">
    <a
      v-for="tab in tabs"
      :key="tab.path"
      class="mobile-tab"
      :class="{ active: isOn(tab.path) }"
      :href="`/ui-v2/#${tab.path}`"
      :aria-current="tab.path === currentPath ? 'page' : undefined"
    >
      <span class="mobile-tab-icon">
        <AppIcon :name="tab.icon" :size="20" />
        <b v-if="tab.path === '/alerts' && alertCount > 0" class="mobile-tab-badge" aria-hidden="true">{{ alertCount > 9 ? '9+' : alertCount }}</b>
      </span>
      <span>{{ tab.label }}</span>
      <span v-if="tab.path === '/alerts' && alertCount > 0" class="sr-only">{{ t(', {alertCount} new', { alertCount }) }}</span>
    </a>
    <button
      class="mobile-tab"
      :class="{ active: !onTab || moreOpen }"
      type="button"
      :aria-expanded="moreOpen"
      :aria-label="t('More pages')"
      @click="emit('more')"
    >
      <span class="mobile-tab-icon"><Menu :size="20" /></span>
      <span aria-hidden="true">{{ t('More') }}</span>
    </button>
  </nav>
</template>
