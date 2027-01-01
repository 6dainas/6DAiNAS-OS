<script setup lang="ts">
import { t } from '@/i18n'
import { AlertTriangle, RefreshCw } from '@lucide/vue'

/** The frame of the admin pages: title, links to the other pages, and the states of loading. */
defineProps<{
  title: string
  about: string
  path: string
  loaded: boolean
  loading: boolean
  error: string
  notice?: string
}>()
defineEmits<{ refresh: [] }>()

const PAGES = [
  { path: '/admin', name: t('Overview') },
  { path: '/admin/users', name: t('Users') },
  { path: '/admin/invitations', name: t('Invitations') },
  { path: '/admin/roles', name: t('Roles') },
  { path: '/admin/sessions', name: t('Sessions') },
  { path: '/admin/audit', name: t('Audit log') },
]
</script>

<template>
  <main class="dashboard-page">
    <div v-if="loaded" class="admin-v2">
      <header class="ui-title">
        <div>
          <h1>{{ title }}</h1>
          <p>{{ about }}</p>
        </div>
        <div class="ui-title-actions">
          <slot name="actions" />
          <button class="ui-button" type="button" :disabled="loading" @click="$emit('refresh')"><RefreshCw :size="14" :class="{ spinning: loading }" aria-hidden="true" /> {{ t('Refresh') }}</button>
        </div>
      </header>
      <nav class="admin-tabs" :aria-label="t('Admin pages')">
        <a v-for="page in PAGES" :key="page.path" :href="`/ui-v2/#${page.path}`" :aria-current="page.path === path ? 'page' : undefined">{{ page.name }}</a>
      </nav>
      <p v-if="error" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ error }}</p>
      <p v-if="notice" class="ui-banner ok" role="status">{{ notice }}</p>
      <slot />
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('{title} did not load', { title }) }}</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="$emit('refresh')">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading…') }}</div>
  </main>
</template>
