<script setup lang="ts">
import { computed, ref } from 'vue'
import { UserPlus } from '@lucide/vue'
import AdminDialog from '@/components/AdminDialog.vue'
import AdminPage from '@/components/AdminPage.vue'
import { useAdminPage } from '@/composables/use-admin-page'
import { useRole } from '@/composables/use-role'
import { adminService, type Account } from '@/services/admin'
import { shortTime } from '@/utils/admin'
import { roleName } from '@/utils/roles'

const accounts = ref<Account[]>([])
const page = useAdminPage(async () => {
  accounts.value = await adminService.accounts()
})
const { role: myRole } = useRole()
// Only an owner may make someone an owner; the NAS checks it too.
const roles = computed(() => (myRole.value === 'owner' ? ['owner', 'admin', 'member', 'guest'] : ['admin', 'member', 'guest']))

const search = ref('')
const shown = computed(() => {
  const query = search.value.trim().toLocaleLowerCase()
  return accounts.value.filter((account) => `${account.username} ${account.nickname ?? ''} ${roleName(account.role)}`.toLocaleLowerCase().includes(query))
})

type Step = 'role' | 'suspend' | 'reset' | 'delete' | 'password'
const step = ref<Step | null>(null)
const chosen = ref<Account | null>(null)
const nextRole = ref('')
const password = ref('')
const copied = ref(false)

const DIALOGS: Record<Step, { title: (name: string) => string; text: string; action: string; danger?: boolean }> = {
  role: { title: (name) => `Change the role of ${name}?`, text: '', action: 'Change role' },
  suspend: { title: (name) => `Suspend ${name}?`, text: 'They are signed out on every device and can’t sign in until you end the suspension. Nothing is deleted.', action: 'Suspend', danger: true },
  reset: { title: (name) => `Reset the password of ${name}?`, text: 'They get a new random password, which you see once, and are signed out on every device.', action: 'Reset password', danger: true },
  delete: { title: (name) => `Delete ${name}?`, text: 'The account can’t sign in any more and can’t be brought back. Files and apps on the NAS stay.', action: 'Delete account', danger: true },
  password: { title: (name) => `New password for ${name}`, text: 'It is shown only now. Pass it on safely, and ask them to change it in Settings.', action: '' },
}
const dialog = computed(() => (step.value ? DIALOGS[step.value] : null))

function ask(next: Step, account: Account): void {
  chosen.value = account
  step.value = next
}

function askRole(account: Account, event: Event): void {
  const select = event.target as HTMLSelectElement
  nextRole.value = select.value
  // The list shows the role the account has until the change is made.
  select.value = account.role
  ask('role', account)
}

function close(): void {
  step.value = null
  password.value = ''
  copied.value = false
}

async function confirm(): Promise<void> {
  const account = chosen.value
  if (!account || !step.value) return
  const name = account.username
  let worked = false
  if (step.value === 'role') worked = await page.change(() => adminService.changeAccess(account.id, { role: nextRole.value }), `${name} is now ${roleName(nextRole.value)}.`)
  else if (step.value === 'suspend') worked = await page.change(() => adminService.changeAccess(account.id, { status: 'suspended' }), `${name} is suspended.`)
  else if (step.value === 'delete') worked = await page.change(() => adminService.deleteAccount(account.id), `${name} is deleted.`)
  else if (step.value === 'reset') {
    worked = await page.change(async () => { password.value = (await adminService.resetPassword(account.id)).password })
    if (worked) {
      step.value = 'password'
      return
    }
  }
  close()
}

async function copyPassword(): Promise<void> {
  try {
    await navigator.clipboard.writeText(password.value)
    copied.value = true
  } catch { /* On plain HTTP browsers refuse; the password can be selected. */ }
}
</script>

<template>
  <AdminPage title="Users" about="Everyone with an account on this NAS." path="/admin/users" :loaded="page.loaded.value" :loading="page.loading.value" :error="page.error.value" :notice="page.notice.value" @refresh="page.load()">
    <template #actions><a class="ui-button primary" href="/ui-v2/#/admin/invitations"><UserPlus :size="14" aria-hidden="true" /> Invite someone</a></template>
    <div v-if="accounts.length > 1" class="log-toolbar">
      <label class="log-lines">Find <input v-model="search" class="admin-input" type="search" placeholder="Name or role"></label>
    </div>
    <div v-if="shown.length" class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">Accounts</caption>
        <thead><tr><th scope="col">User</th><th scope="col">Role</th><th scope="col">Status</th><th scope="col">Last sign-in</th><th scope="col">Sessions</th><th scope="col">Actions</th></tr></thead>
        <tbody>
          <tr v-for="account in shown" :key="account.id">
            <td data-label="User"><span class="admin-name"><strong>{{ account.nickname || account.username }}</strong><small>{{ account.username }}<template v-if="account.you"> · you</template></small></span></td>
            <td data-label="Role">
              <select v-if="account.can_change" class="admin-input" :value="account.role" :aria-label="`Role of ${account.username}`" :disabled="page.working.value" @change="askRole(account, $event)">
                <option v-for="role in roles" :key="role" :value="role">{{ roleName(role) }}</option>
              </select>
              <template v-else>{{ roleName(account.role) }}</template>
            </td>
            <td data-label="Status"><span class="ui-pill" :class="account.status === 'suspended' ? 'warn' : 'ok'">{{ account.status === 'suspended' ? '▲ Suspended' : '✓ Active' }}</span></td>
            <td data-label="Last sign-in">{{ shortTime(account.last_login_at) }}</td>
            <td data-label="Sessions">{{ account.sessions }}</td>
            <td data-label="Actions">
              <span v-if="account.can_change" class="admin-actions">
                <button v-if="account.status === 'suspended'" class="ui-button" type="button" :disabled="page.working.value" @click="page.change(() => adminService.changeAccess(account.id, { status: 'active' }), `${account.username} can sign in again.`)">End suspension</button>
                <button v-else class="ui-button" type="button" @click="ask('suspend', account)">Suspend</button>
                <button class="ui-button" type="button" @click="ask('reset', account)">Reset password</button>
                <button class="ui-button danger" type="button" :aria-label="`Delete ${account.username}`" @click="ask('delete', account)">Delete</button>
              </span>
              <template v-else>{{ account.you ? 'Use Settings' : 'Owner only' }}</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="ui-card ui-empty">No account matches.</p>

    <AdminDialog :open="Boolean(dialog)" :title="dialog?.title(chosen?.username ?? '') ?? ''" :working="page.working.value" @close="close">
      <p v-if="step === 'role'">From {{ roleName(chosen?.role) }} to {{ roleName(nextRole) }}. It takes effect at once. <a href="/ui-v2/#/admin/roles">What the roles can do</a></p>
      <p v-else>{{ dialog?.text }}</p>
      <output v-if="step === 'password'" class="admin-secret">{{ password }}</output>
      <template #actions>
        <template v-if="step === 'password'">
          <button class="ui-button" type="button" @click="copyPassword">{{ copied ? 'Copied' : 'Copy' }}</button>
          <button class="ui-button primary" type="button" @click="close">Done</button>
        </template>
        <template v-else>
          <button class="ui-button" type="button" :disabled="page.working.value" @click="close">Cancel</button>
          <button class="ui-button" :class="dialog?.danger ? 'danger solid' : 'primary'" type="button" :disabled="page.working.value" @click="confirm">{{ page.working.value ? 'Working…' : dialog?.action }}</button>
        </template>
      </template>
    </AdminDialog>
  </AdminPage>
</template>
