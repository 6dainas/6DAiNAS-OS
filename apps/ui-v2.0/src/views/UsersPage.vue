<script setup lang="ts">
import { t } from '@/i18n'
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
  role: { title: (name) => t('Change the role of {name}?', { name }), text: '', action: t('Change role') },
  suspend: { title: (name) => t('Suspend {name}?', { name }), text: t('They are signed out on every device and can’t sign in until you end the suspension. Nothing is deleted.'), action: t('Suspend'), danger: true },
  reset: { title: (name) => t('Reset the password of {name}?', { name }), text: t('They get a new random password, which you see once, and are signed out on every device.'), action: t('Reset password'), danger: true },
  delete: { title: (name) => t('Delete {name}?', { name }), text: t('The account can’t sign in any more and can’t be brought back. Files and apps on the NAS stay.'), action: t('Delete account'), danger: true },
  password: { title: (name) => t('New password for {name}', { name }), text: t('It is shown only now. Pass it on safely, and ask them to change it in Settings.'), action: '' },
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
  if (step.value === 'role') worked = await page.change(() => adminService.changeAccess(account.id, { role: nextRole.value }), t('{name} is now {nextRole}.', { name, nextRole: roleName(nextRole.value) }))
  else if (step.value === 'suspend') worked = await page.change(() => adminService.changeAccess(account.id, { status: 'suspended' }), t('{name} is suspended.', { name }))
  else if (step.value === 'delete') worked = await page.change(() => adminService.deleteAccount(account.id), t('{name} is deleted.', { name }))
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
  <AdminPage :title="t('Users')" :about="t('Everyone with an account on this NAS.')" path="/admin/users" :loaded="page.loaded.value" :loading="page.loading.value" :error="page.error.value" :notice="page.notice.value" @refresh="page.load()">
    <template #actions><a class="ui-button primary" href="/ui-v2/#/admin/invitations"><UserPlus :size="14" aria-hidden="true" /> {{ t('Invite someone') }}</a></template>
    <div v-if="accounts.length > 1" class="log-toolbar">
      <label class="log-lines">{{ t('Find') }} <input v-model="search" class="admin-input" type="search" :placeholder="t('Name or role')"></label>
    </div>
    <div v-if="shown.length" class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">{{ t('Accounts') }}</caption>
        <thead><tr><th scope="col">{{ t('User') }}</th><th scope="col">{{ t('Role') }}</th><th scope="col">{{ t('Status') }}</th><th scope="col">{{ t('Last sign-in') }}</th><th scope="col">{{ t('Sessions') }}</th><th scope="col">{{ t('Actions') }}</th></tr></thead>
        <tbody>
          <tr v-for="account in shown" :key="account.id">
            <td :data-label="t('User')"><span class="admin-name"><strong>{{ account.nickname || account.username }}</strong><small>{{ account.username }}<template v-if="account.you">&nbsp;{{ t('· you') }}</template></small></span></td>
            <td :data-label="t('Role')">
              <select v-if="account.can_change" class="admin-input" :value="account.role" :aria-label="t('Role of {username}', { username: account.username })" :disabled="page.working.value" @change="askRole(account, $event)">
                <option v-for="role in roles" :key="role" :value="role">{{ roleName(role) }}</option>
              </select>
              <template v-else>{{ roleName(account.role) }}</template>
            </td>
            <td :data-label="t('Status')"><span class="ui-pill" :class="account.status === 'suspended' ? 'warn' : 'ok'">{{ account.status === 'suspended' ? t('▲ Suspended') : t('✓ Active') }}</span></td>
            <td :data-label="t('Last sign-in')">{{ shortTime(account.last_login_at) }}</td>
            <td :data-label="t('Sessions')">{{ account.sessions }}</td>
            <td :data-label="t('Actions')">
              <span v-if="account.can_change" class="admin-actions">
                <button v-if="account.status === 'suspended'" class="ui-button" type="button" :disabled="page.working.value" @click="page.change(() => adminService.changeAccess(account.id, { status: 'active' }), t('{username} can sign in again.', { username: account.username }))">{{ t('End suspension') }}</button>
                <button v-else class="ui-button" type="button" @click="ask('suspend', account)">{{ t('Suspend') }}</button>
                <button class="ui-button" type="button" @click="ask('reset', account)">{{ t('Reset password') }}</button>
                <button class="ui-button danger" type="button" :aria-label="t('Delete {username}', { username: account.username })" @click="ask('delete', account)">{{ t('Delete') }}</button>
              </span>
              <template v-else>{{ account.you ? t('Use Settings') : t('Owner only') }}</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="ui-card ui-empty">{{ t('No account matches.') }}</p>

    <AdminDialog :open="Boolean(dialog)" :title="dialog?.title(chosen?.username ?? '') ?? ''" :working="page.working.value" @close="close">
      <p v-if="step === 'role'">{{ t('From {role} to {nextRole}. It takes effect at once.', { role: roleName(chosen?.role), nextRole: roleName(nextRole) }) }} <a href="/ui-v2/#/admin/roles">{{ t('What the roles can do') }}</a></p>
      <p v-else>{{ dialog?.text }}</p>
      <output v-if="step === 'password'" class="admin-secret">{{ password }}</output>
      <template #actions>
        <template v-if="step === 'password'">
          <button class="ui-button" type="button" @click="copyPassword">{{ copied ? t('Copied') : t('Copy') }}</button>
          <button class="ui-button primary" type="button" @click="close">{{ t('Done') }}</button>
        </template>
        <template v-else>
          <button class="ui-button" type="button" :disabled="page.working.value" @click="close">{{ t('Cancel') }}</button>
          <button class="ui-button" :class="dialog?.danger ? 'danger solid' : 'primary'" type="button" :disabled="page.working.value" @click="confirm">{{ page.working.value ? t('Working…') : dialog?.action }}</button>
        </template>
      </template>
    </AdminDialog>
  </AdminPage>
</template>
