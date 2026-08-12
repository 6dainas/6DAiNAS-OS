<script setup lang="ts">
import { Grid2X2, LayoutGrid, Pencil, Plus } from '@lucide/vue'
import type { FavoriteApp } from '@/types/dashboard'

defineProps<{
  apps: FavoriteApp[]
}>()
</script>

<template>
  <article class="dashboard-card favorite-apps-card">
    <div class="card-heading-row">
      <h2>Favorite Apps</h2>
      <div class="compact-actions">
        <button type="button"><Pencil :size="13" /> Edit</button>
        <button type="button" aria-label="Compact grid"><Grid2X2 :size="16" /></button>
        <button type="button" aria-label="Comfortable grid"><LayoutGrid :size="16" /></button>
      </div>
    </div>
    <div class="favorite-app-grid">
      <button v-for="app in apps" :key="app.id" class="app-tile" type="button">
        <span class="app-icon" :style="{ '--app-color': app.color }">
          <img v-if="app.iconUrl" :src="app.iconUrl" alt="">
          <strong v-else>{{ app.fallback }}</strong>
        </span>
        <span>{{ app.name }}</span>
      </button>
      <button class="app-tile add-app-tile" type="button">
        <span class="app-icon"><Plus :size="27" /></span>
        <span>Add App</span>
      </button>
    </div>
  </article>
</template>
