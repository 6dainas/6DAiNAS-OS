<script setup lang="ts">
import { t } from '@/i18n'
import { computed, reactive, ref } from 'vue'
import { UserPlus } from '@lucide/vue'
import AdminDialog from '@/components/AdminDialog.vue'
import AdminPage from '@/components/AdminPage.vue'
import QrCode from '@/components/QrCode.vue'
import { useAdminPage } from '@/composables/use-admin-page'
import { adminService, type Invitation } from '@/services/admin'
import { INVITATION_STATES, invitationLink, shortTime } from '@/utils/admin'
import { roleName } from '@/utils/roles'

const invitations = ref<Invitation[]>([])
const page = useAdminPage(async () => {
  invitations.value = await adminService.invitations()
})

const TIMES = [{ hours: 24, name: t('24 hours') }, { hours: 168, name: t('7 days') }, { hours: 720, name: t('30 days') }]
const form = reactive({ note: '', role: 'member', hours: 168 })
const step = ref<'new' | 'link' | null>(null)
const link = ref('')
const copied = ref(false)
const dialogError = ref('')
const dialogTitle = computed(() => (step.value === 'link' ? t('Invitation link') : t('Invite someone')))

function start(): void {
  Object.assign(form, { note: '', role: 'member', hours: 168 })
  dialogError.value = ''
  step.value = 'new'
}

function close(): void {
  step.value = null
  link.value = ''
  copied.value = false
}

async function create(): Promise<void> {
  const worked = await page.change(async () => { link.value = invitationLink((await adminService.invite({ ...form })).token) })
  if (worked) step.value = 'link'
  else dialogError.value = page.error.value
}

async function renew(invitation: Invitation): Promise<void> {
  if (await page.change(async () => { link.value = invitationLink((await adminService.renewInvitation(invitation.id)).token) })) step.value = 'link'
}

async function copyLink(): Promise<void> {
  try {
    await navigator.clipboard.writeText(link.value)
    copied.value = true
  } catch { /* On plain HTTP browsers refuse; the link can be selected. */ }
}
</script>

<template>
  <AdminPage :title="t('Invitations')" :about="t('A link lets someone make their own account, once.')" path="/admin/invitations" :loaded="page.loaded.value" :loading="page.loading.value" :error="step === 'new' ? '' : page.error.value" :notice="page.notice.value" @refresh="page.load()">
    <template #actions><button class="ui-button primary" type="button" @click="start"><UserPlus :size="14" aria-hidden="true" /> {{ t('Invite someone') }}</button></template>
    <div v-if="invitations.length" class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">{{ t('Invitations, newest first') }}</caption>
        <thead><tr><th scope="col">{{ t('For') }}</th><th scope="col">{{ t('Role') }}</th><th scope="col">{{ t('State') }}</th><th scope="col">{{ t('Made') }}</th><th scope="col">{{ t('Runs out') }}</th><th scope="col">{{ t('Actions') }}</th></tr></thead>
        <tbody>
          <tr v-for="invitation in invitations" :key="invitation.id">
            <td :data-label="t('For')">{{ invitation.note || t('Not named') }}</td>
            <td :data-label="t('Role')">{{ roleName(invitation.role) }}</td>
            <td :data-label="t('State')"><span class="ui-pill" :class="INVITATION_STATES[invitation.status]?.tone">{{ INVITATION_STATES[invitation.status]?.name ?? invitation.status }}</span></td>
            <td :data-label="t('Made')">{{ shortTime(invitation.created_at) }}</td>
            <td :data-label="t('Runs out')">{{ shortTime(invitation.expires_at) }}</td>
            <td :data-label="t('Actions')">
              <span v-if="invitation.status === 'pending' || invitation.status === 'expired'" class="admin-actions">
                <button class="ui-button" type="button" :disabled="page.working.value" @click="renew(invitation)">{{ t('New link') }}</button>
                <button class="ui-button danger" type="button" :disabled="page.working.value" @click="page.change(() => adminService.revokeInvitation(invitation.id), t('The invitation is revoked. Its link no longer works.'))">{{ t('Revoke') }}</button>
              </span>
              <template v-else>–</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="ui-card ui-empty"><strong>{{ t('No invitations yet') }}</strong><span>{{ t('Invite someone to give them their own account.') }}</span></div>

    <AdminDialog :open="step !== null" :title="dialogTitle" :working="page.working.value" @close="close">
      <form v-if="step === 'new'" id="invite-form" class="admin-form" @submit.prevent="create">
        <label for="invite-note">{{ t('Who is it for? (optional)') }}</label>
        <input id="invite-note" v-model="form.note" class="admin-input" maxlength="80" autocomplete="off">
        <label for="invite-role">{{ t('Role') }}</label>
        <select id="invite-role" v-model="form.role" class="admin-input">
          <option value="member">{{ t('Member: sees the dashboard and opens apps') }}</option>
          <option value="guest">{{ t('Guest: today the same as a member') }}</option>
          <option value="admin">{{ t('Admin: manages everything except owners') }}</option>
        </select>
        <label for="invite-hours">{{ t('The link works for') }}</label>
        <select id="invite-hours" v-model.number="form.hours" class="admin-input">
          <option v-for="time in TIMES" :key="time.hours" :value="time.hours">{{ time.name }}</option>
        </select>
        <p v-if="dialogError" class="ui-banner bad" role="alert">{{ dialogError }}</p>
      </form>
      <template v-else>
        <p>{{ t('Send this link to the person, or let them scan the code. It works once and is shown only now. Anyone who has it can use it.') }}</p>
        <output class="admin-secret">{{ link }}</output>
        <QrCode :text="link" :label="t('QR code of the invitation link')" />
        <p class="ui-hint">{{ t('They must be able to reach this NAS at the address in the link.') }}</p>
      </template>
      <template #actions>
        <template v-if="step === 'new'">
          <button class="ui-button" type="button" :disabled="page.working.value" @click="close">{{ t('Cancel') }}</button>
          <button class="ui-button primary" type="submit" form="invite-form" :disabled="page.working.value">{{ page.working.value ? t('Working…') : t('Make the link') }}</button>
        </template>
        <template v-else>
          <button class="ui-button" type="button" @click="copyLink">{{ copied ? t('Copied') : t('Copy link') }}</button>
          <button class="ui-button primary" type="button" @click="close">{{ t('Done') }}</button>
        </template>
      </template>
    </AdminDialog>
  </AdminPage>
</template>
