<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Activity, Bell, Command, Menu, Moon, PanelRightOpen, Search, Settings } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'

const props = defineProps<{
  copilotOpen: boolean
  notificationCount: number
  searchEnabled: boolean
  searchPlaceholder: string
  searchQuery: string
  userName: string
}>()

const initial = computed(() => props.userName.trim().charAt(0).toUpperCase() || 'A')
const searchInput = ref<HTMLInputElement | null>(null)

const emit = defineEmits<{
  toggleNavigation: []
  toggleCopilot: []
  'update:searchQuery': [value: string]
  logout: []
}>()

function handleShortcut(event: KeyboardEvent): void {
  if (props.searchEnabled && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    searchInput.value?.focus()
  }
}

onMounted(() => window.addEventListener('keydown', handleShortcut))
onBeforeUnmount(() => window.removeEventListener('keydown', handleShortcut))
</script>

<template>
  <header class="app-header">
    <div class="brand-area">
      <button class="icon-button mobile-menu" type="button" aria-label="Open navigation" @click="emit('toggleNavigation')">
        <Menu :size="21" />
      </button>
      <a class="brand-lockup" href="/ui-v2/#/" aria-label="6DAiNAS-OS dashboard">
        <img :src="logoUrl" alt="" class="brand-logo">
        <strong>6DAiNAS-OS</strong>
      </a>
    </div>

    <label class="global-search">
      <Search :size="18" aria-hidden="true" />
      <span class="sr-only">Filter running applications</span>
      <input
        ref="searchInput"
        type="search"
        :disabled="!searchEnabled"
        :value="searchQuery"
        :placeholder="searchPlaceholder"
        @input="emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
      >
      <span v-if="searchEnabled" class="search-shortcut"><Command :size="12" /> K</span>
    </label>

    <div class="header-actions">
      <button class="icon-button notification-button" type="button" aria-label="Notifications" disabled title="Notification center is planned">
        <Bell :size="20" />
        <span v-if="notificationCount" class="notification-badge">{{ Math.min(notificationCount, 99) }}</span>
      </button>
      <button class="icon-button optional-action" type="button" aria-label="Use light theme" disabled title="Theme switching is planned">
        <Moon :size="20" />
      </button>
      <button class="icon-button optional-action" type="button" aria-label="System activity" disabled title="Activity history is planned">
        <Activity :size="20" />
      </button>
      <a class="icon-button settings-link" href="/ui-v2/#/settings" aria-label="Settings" title="Settings">
        <Settings :size="20" />
      </a>
      <button class="icon-button copilot-toggle" type="button" :aria-pressed="copilotOpen" aria-label="Toggle AI Copilot" @click="emit('toggleCopilot')">
        <PanelRightOpen :size="20" />
      </button>
      <button class="avatar-button" type="button" :aria-label="`Sign out ${userName}`" title="Sign out" @click="emit('logout')">
        <span>{{ initial }}</span>
        <i aria-hidden="true" />
      </button>
    </div>
  </header>
</template>
