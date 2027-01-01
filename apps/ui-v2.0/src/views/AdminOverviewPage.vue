<script setup lang="ts">
import { computed, ref } from 'vue'
import AdminPage from '@/components/AdminPage.vue'
import { useAdminPage } from '@/composables/use-admin-page'
import { adminService, type Account, type DeviceSession, type Invitation } from '@/services/admin'
import { auditService, type AuditEntry } from '@/services/audit'
import { AUDIT_RESULTS, auditAction, auditTime, auditUser } from '@/utils/audit'

const accounts = ref<Account[]>([])
const sessions = ref<DeviceSession[]>([])
const invitations = ref<Invitation[]>([])
const entries = ref<AuditEntry[]>([])

const page = useAdminPage(async () => {
  const [users, devices, invited, log] = await Promise.all([
    adminService.accounts(), adminService.sessions(), adminService.invitations(), auditService.getPage({ action: '', result: '' }),
  ])
  accounts.value = users
  sessions.value = devices
  invitations.value = invited
  entries.value = log.data.slice(0, 8)
})

const suspended = computed(() => accounts.value.filter((account) => account.status === 'suspended').length)
const waiting = computed(() => invitations.value.filter((invitation) => invitation.status === 'pending').length)
const owners = computed(() => accounts.value.filter((account) => account.role === 'owner' && account.status === 'active').length)
const cards = computed(() => [
  { name: 'Users', value: accounts.value.length, note: suspended.value ? `${suspended.value} suspended` : 'All active', href: '/ui-v2/#/admin/users' },
  { name: 'Invitations', value: waiting.value, note: 'Waiting for an answer', href: '/ui-v2/#/admin/invitations' },
  { name: 'Sessions', value: sessions.value.length, note: 'Signed in now', href: '/ui-v2/#/admin/sessions' },
])
</script>

<template>
  <AdminPage title="Admin" about="Who can use this NAS, and what they did." path="/admin" :loaded="page.loaded.value" :loading="page.loading.value" :error="page.error.value" @refresh="page.load()">
    <p v-if="owners === 1" class="ui-banner">This NAS has one owner. If that password is lost, only someone with a terminal on the NAS can reset it. A second owner avoids that.</p>
    <div class="admin-cards">
      <a v-for="card in cards" :key="card.name" class="ui-card admin-count" :href="card.href">
        <span>{{ card.name }}</span><strong>{{ card.value }}</strong><small>{{ card.note }}</small>
      </a>
    </div>
    <article class="ui-card" aria-labelledby="admin-recent">
      <div class="ui-card-head"><h2 id="admin-recent">Recent activity</h2><a class="ui-button" href="/ui-v2/#/admin/audit">Open audit log</a></div>
      <ul v-if="entries.length" class="admin-recent">
        <li v-for="entry in entries" :key="entry.id">
          <span><strong>{{ auditUser(entry) }}</strong> {{ auditAction(entry) }}<template v-if="entry.target">: {{ entry.target }}</template></span>
          <span class="ui-pill" :class="AUDIT_RESULTS[entry.result]?.tone">{{ AUDIT_RESULTS[entry.result]?.name ?? entry.result }}</span>
          <time :datetime="entry.time">{{ auditTime(entry) }}</time>
        </li>
      </ul>
      <p v-else class="ui-empty">Nothing recorded yet.</p>
    </article>
  </AdminPage>
</template>
