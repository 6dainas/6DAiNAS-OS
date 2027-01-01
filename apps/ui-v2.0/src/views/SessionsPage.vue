<script setup lang="ts">
import { t } from '@/i18n'
import { ref } from 'vue'
import AdminPage from '@/components/AdminPage.vue'
import { useAdminPage } from '@/composables/use-admin-page'
import { adminService, type DeviceSession } from '@/services/admin'
import { deviceName, shortTime } from '@/utils/admin'

const sessions = ref<DeviceSession[]>([])
const page = useAdminPage(async () => {
  sessions.value = await adminService.sessions()
})
</script>

<template>
  <AdminPage :title="t('Sessions')" :about="t('Every browser and app that is signed in.')" path="/admin/sessions" :loaded="page.loaded.value" :loading="page.loading.value" :error="page.error.value" :notice="page.notice.value" @refresh="page.load()">
    <div v-if="sessions.length" class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">{{ t('Signed-in sessions, last seen first') }}</caption>
        <thead><tr><th scope="col">{{ t('User') }}</th><th scope="col">{{ t('Device') }}</th><th scope="col">{{ t('Address') }}</th><th scope="col">{{ t('Signed in') }}</th><th scope="col">{{ t('Last seen') }}</th><th scope="col">{{ t('Actions') }}</th></tr></thead>
        <tbody>
          <tr v-for="session in sessions" :key="session.id">
            <td :data-label="t('User')">{{ session.username }}</td>
            <td :data-label="t('Device')" :title="session.client">{{ deviceName(session.client) }}</td>
            <td :data-label="t('Address')">{{ session.address }}</td>
            <td :data-label="t('Signed in')">{{ shortTime(session.signed_in_at) }}</td>
            <td :data-label="t('Last seen')">{{ shortTime(session.last_seen_at) }}</td>
            <td :data-label="t('Actions')">
              <span v-if="session.current" class="ui-pill info">{{ t('This device') }}</span>
              <button v-else-if="session.can_revoke" class="ui-button danger" type="button" :disabled="page.working.value" :aria-label="t('Sign out {username} on {client}', { username: session.username, client: deviceName(session.client) })" @click="page.change(() => adminService.revokeSession(session.id), t('{username} is signed out on that device.', { username: session.username }))">{{ t('Sign out') }}</button>
              <template v-else>{{ t('Owner only') }}</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="ui-card ui-empty">{{ t('Nobody is signed in.') }}</p>
  </AdminPage>
</template>
