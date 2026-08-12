<script setup lang="ts">
import { X } from '@lucide/vue'
import AppIcon from './AppIcon.vue'
import { aiNavigation, primaryNavigation } from '@/data/dashboard.fixture'

defineProps<{
  open: boolean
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
        <a
          v-for="item in primaryNavigation"
          :key="item.label"
          href="#"
          class="navigation-item"
          :class="{ active: item.active }"
          :aria-current="item.active ? 'page' : undefined"
          @click.prevent
        >
          <AppIcon :name="item.icon" :size="19" />
          <span>{{ item.label }}</span>
        </a>

        <div class="navigation-divider" />

        <a v-for="item in aiNavigation" :key="item.label" href="#" class="navigation-item" @click.prevent>
          <AppIcon :name="item.icon" :size="19" />
          <span>{{ item.label }}</span>
        </a>
      </nav>

      <div class="navigation-summary">
        <article class="mini-status-card storage-summary">
          <div class="summary-heading">
            <span class="summary-icon"><AppIcon name="storage" :size="22" /></span>
            <div>
              <small>Main Storage Pool</small>
              <strong>{{ storagePercent }}%</strong>
            </div>
          </div>
          <p>Used {{ storageUsed }} / {{ storageTotal }}</p>
          <div class="progress-track"><span :style="{ width: `${storagePercent}%` }" /></div>
        </article>

        <article class="mini-status-card operational-summary">
          <span class="status-shield"><AppIcon name="security" :size="19" /></span>
          <div>
            <strong>System Status</strong>
            <p>All systems operational</p>
          </div>
        </article>
      </div>
    </aside>
  </div>
</template>
