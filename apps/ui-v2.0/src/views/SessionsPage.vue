<script setup lang="ts">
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
  <AdminPage title="Sessions" about="Every browser and app that is signed in." path="/admin/sessions" :loaded="page.loaded.value" :loading="page.loading.value" :error="page.error.value" :notice="page.notice.value" @refresh="page.load()">
    <div v-if="sessions.length" class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">Signed-in sessions, last seen first</caption>
        <thead><tr><th scope="col">User</th><th scope="col">Device</th><th scope="col">Address</th><th scope="col">Signed in</th><th scope="col">Last seen</th><th scope="col">Actions</th></tr></thead>
        <tbody>
          <tr v-for="session in sessions" :key="session.id">
            <td data-label="User">{{ session.username }}</td>
            <td data-label="Device" :title="session.client">{{ deviceName(session.client) }}</td>
            <td data-label="Address">{{ session.address }}</td>
            <td data-label="Signed in">{{ shortTime(session.signed_in_at) }}</td>
            <td data-label="Last seen">{{ shortTime(session.last_seen_at) }}</td>
            <td data-label="Actions">
              <span v-if="session.current" class="ui-pill info">This device</span>
              <button v-else-if="session.can_revoke" class="ui-button danger" type="button" :disabled="page.working.value" :aria-label="`Sign out ${session.username} on ${deviceName(session.client)}`" @click="page.change(() => adminService.revokeSession(session.id), `${session.username} is signed out on that device.`)">Sign out</button>
              <template v-else>Owner only</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="ui-card ui-empty">Nobody is signed in.</p>
  </AdminPage>
</template>
