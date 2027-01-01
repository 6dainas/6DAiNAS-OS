<script setup lang="ts">
import AppLogo from './AppLogo.vue'
import type { FavoriteApp } from '@/types/dashboard'

defineProps<{
  apps: FavoriteApp[]
  available: boolean
  filterActive: boolean
  /** A member or guest: every app is here, and there is no Apps page. */
  restricted?: boolean
}>()
</script>

<template>
  <article class="ui-card apps-card" aria-labelledby="apps-title">
    <div class="ui-card-head">
      <h2 id="apps-title">{{ restricted ? 'Apps' : 'Favourite apps' }}</h2>
      <a v-if="!restricted" class="ui-button" href="/ui-v2/#/apps">All apps</a>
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
          <AppLogo :src="app.iconUrl" :fallback="app.fallback" />
        </span>
        <span class="app-tile-name">{{ app.name }}</span>
      </a>
    </div>
    <p v-else-if="available" class="ui-empty">{{ filterActive ? 'No running app matches this filter.' : restricted ? 'No app is running yet.' : 'No app is running yet. Install one from the App Store.' }}</p>
    <div v-else class="ui-empty" role="status">
      <strong>The app list did not load</strong>
      <span>Favourite apps appear here once it does.</span>
    </div>
  </article>
</template>
