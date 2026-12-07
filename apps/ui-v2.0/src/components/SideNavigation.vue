<script setup lang="ts">
import { X } from '@lucide/vue'
import AppIcon from './AppIcon.vue'
import { aiNavigation, primaryNavigation } from '@/data/navigation'

defineProps<{
  open: boolean
  currentPath: string
  systemHealthStatus: string
  storageAvailable: boolean
  storagePercent: number
  storageUsed: string
  storageTotal: string
}>()

const emit = defineEmits<{
  close: []
}>()
</script>

<template>
  <div class="navigation-roots">
    <button v-if="open" class="navigation-backdrop" type="button" aria-label="Close navigation" @click="emit('close')" />
    <aside class="side-navigation glass-panel" :class="{ open }" aria-label="Main navigation">
      <div class="mobile-nav-heading">
        <strong>Navigation</strong>
        <button class="icon-button" type="button" aria-label="Close navigation" @click="emit('close')">
          <X :size="20" />
        </button>
      </div>

      <nav>
        <component
          v-for="item in primaryNavigation"
          :key="item.label"
          :is="item.disabled ? 'button' : 'a'"
          :href="item.href"
          :type="item.disabled ? 'button' : undefined"
          class="navigation-item"
          :class="{ active: item.href?.endsWith(`#${currentPath}`), disabled: item.disabled }"
          :aria-current="item.href?.endsWith(`#${currentPath}`) ? 'page' : undefined"
          :aria-disabled="item.disabled || undefined"
          :title="item.disabled ? `${item.label} is planned for a later milestone` : item.label"
        >
          <AppIcon :name="item.icon" :size="19" />
          <span>{{ item.label }}</span>
        </component>

        <div class="navigation-divider" />

        <component
          v-for="item in aiNavigation"
          :key="item.label"
          :is="item.disabled ? 'button' : 'a'"
          :href="item.href"
          :type="item.disabled ? 'button' : undefined"
          class="navigation-item"
          :class="{ active: item.href?.endsWith(`#${currentPath}`), disabled: item.disabled }"
          :aria-current="item.href?.endsWith(`#${currentPath}`) ? 'page' : undefined"
          :aria-disabled="item.disabled || undefined"
          :title="item.disabled ? `${item.label} requires a configured backend service` : item.label"
        >
          <AppIcon :name="item.icon" :size="19" />
          <span>{{ item.label }}</span>
        </component>
      </nav>

      <div class="navigation-summary">
        <a class="mini-status-card storage-summary storage-summary-link" href="/ui-v2/#/storage" title="Open Storage Manager">
          <div class="summary-heading">
            <span class="summary-icon"><AppIcon name="storage" :size="22" /></span>
            <div>
              <small>Main Storage Pool</small>
              <strong>{{ storageAvailable ? `${storagePercent}%` : '—' }}</strong>
            </div>
          </div>
          <p>{{ storageAvailable ? `Used ${storageUsed} / ${storageTotal}` : 'Capacity unavailable' }}</p>
          <div class="progress-track" :class="{ unavailable: !storageAvailable }"><span :style="{ width: storageAvailable ? `${storagePercent}%` : '0%' }" /></div>
        </a>

        <article class="mini-status-card operational-summary" :class="systemHealthStatus.toLowerCase()">
          <span class="status-shield"><AppIcon name="security" :size="19" /></span>
          <div>
            <strong>System Status</strong>
            <p>{{ systemHealthStatus }}</p>
          </div>
        </article>
      </div>
    </aside>
  </div>
</template>
