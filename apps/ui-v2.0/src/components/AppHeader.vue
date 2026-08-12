<script setup lang="ts">
import { Activity, Bell, Command, Menu, Moon, PanelRightOpen, Search } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'

defineProps<{
  copilotOpen: boolean
}>()

const emit = defineEmits<{
  toggleNavigation: []
  toggleCopilot: []
}>()
</script>

<template>
  <header class="app-header">
    <div class="brand-area">
      <button class="icon-button mobile-menu" type="button" aria-label="Open navigation" @click="emit('toggleNavigation')">
        <Menu :size="21" />
      </button>
      <a class="brand-lockup" href="/ui-v2/" aria-label="6DAiNAS-OS dashboard">
        <img :src="logoUrl" alt="" class="brand-logo">
        <strong>6DAiNAS-OS</strong>
      </a>
    </div>

    <label class="global-search">
      <Search :size="18" aria-hidden="true" />
      <span class="sr-only">Search apps, files, and settings</span>
      <input type="search" placeholder="Search apps, files, settings or ask 6D AI...">
      <span class="search-shortcut"><Command :size="12" /> K</span>
    </label>

    <div class="header-actions">
      <button class="icon-button notification-button" type="button" aria-label="Notifications">
        <Bell :size="20" />
        <span class="notification-badge">3</span>
      </button>
      <button class="icon-button optional-action" type="button" aria-label="Use light theme">
        <Moon :size="20" />
      </button>
      <button class="icon-button optional-action" type="button" aria-label="System activity">
        <Activity :size="20" />
      </button>
      <button class="icon-button copilot-toggle" type="button" :aria-pressed="copilotOpen" aria-label="Toggle AI Copilot" @click="emit('toggleCopilot')">
        <PanelRightOpen :size="20" />
      </button>
      <button class="avatar-button" type="button" aria-label="Open administrator account">
        <span>A</span>
        <i aria-hidden="true" />
      </button>
    </div>
  </header>
</template>
