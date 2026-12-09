<script setup lang="ts">
import type { FavoriteApp } from '@/types/dashboard'

defineProps<{
  apps: FavoriteApp[]
  available: boolean
  filterActive: boolean
}>()
</script>

<template>
  <article class="ui-card apps-card" aria-labelledby="apps-title">
    <div class="ui-card-head">
      <h2 id="apps-title">Favourite apps</h2>
      <a class="ui-button" href="/ui-v2/#/apps">All apps</a>
    </div>
    <div v-if="available && apps.length" class="app-tiles">
      <a
        v-for="app in apps"
        :key="app.id"
        class="app-tile-v2"
        :class="{ disabled: !app.url }"
        :href="app.url"
        :aria-disabled="!app.url"
        :tabindex="app.url ? 0 : -1"
        target="_blank"
        rel="noopener noreferrer"
        :title="app.url ? `Open ${app.name}` : `${app.name} has no address to open`"
        @click="!app.url && $event.preventDefault()"
      >
        <span class="app-tile-icon" :style="{ '--app-color': app.color }">
          <img v-if="app.iconUrl" :src="app.iconUrl" alt="">
          <strong v-else>{{ app.fallback }}</strong>
        </span>
        <span class="app-tile-name">{{ app.name }}</span>
      </a>
    </div>
    <p v-else-if="available" class="ui-empty">{{ filterActive ? 'No running app matches this filter.' : 'No app is running yet. Install one from the App Store.' }}</p>
    <div v-else class="ui-empty" role="status">
      <strong>The app list did not load</strong>
      <span>Favourite apps appear here once it does.</span>
    </div>
  </article>
</template>
