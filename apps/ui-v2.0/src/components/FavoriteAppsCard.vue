<script setup lang="ts">
import type { FavoriteApp } from '@/types/dashboard'

defineProps<{
  apps: FavoriteApp[]
  filterActive?: boolean
  available: boolean
}>()
</script>

<template>
  <article class="dashboard-card favorite-apps-card">
    <div class="card-heading-row">
      <h2>Favorite Apps</h2>
      <span class="live-app-count">{{ available ? `${apps.length} shown` : 'UNAVAILABLE' }}</span>
    </div>
    <div v-if="available" class="favorite-app-grid">
      <a
        v-for="app in apps"
        :key="app.id"
        class="app-tile"
        :class="{ disabled: !app.url }"
        :href="app.url"
        :aria-disabled="!app.url"
        :tabindex="app.url ? 0 : -1"
        target="_blank"
        rel="noopener noreferrer"
        :title="app.url ? `Open ${app.name}` : `${app.name} has no launch URL`"
        @click="!app.url && $event.preventDefault()"
      >
        <span class="app-icon" :style="{ '--app-color': app.color }">
          <img v-if="app.iconUrl" :src="app.iconUrl" alt="">
          <strong v-else>{{ app.fallback }}</strong>
        </span>
        <span>{{ app.name }}</span>
      </a>
      <p v-if="filterActive && !apps.length" class="empty-app-search">No running applications match this filter.</p>
      <p v-else-if="!apps.length" class="empty-app-search">No launchable applications are currently reported.</p>
    </div>
    <div v-else class="dashboard-widget-unavailable" role="status">
      <strong>Application inventory unavailable</strong>
      <span>Favorite applications cannot be shown until the inventory request succeeds.</span>
    </div>
  </article>
</template>
