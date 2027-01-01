<script setup lang="ts">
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

const TIMES = [{ hours: 24, name: '24 hours' }, { hours: 168, name: '7 days' }, { hours: 720, name: '30 days' }]
const form = reactive({ note: '', role: 'member', hours: 168 })
const step = ref<'new' | 'link' | null>(null)
const link = ref('')
const copied = ref(false)
const dialogError = ref('')
const dialogTitle = computed(() => (step.value === 'link' ? 'Invitation link' : 'Invite someone'))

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
  <AdminPage title="Invitations" about="A link lets someone make their own account, once." path="/admin/invitations" :loaded="page.loaded.value" :loading="page.loading.value" :error="step === 'new' ? '' : page.error.value" :notice="page.notice.value" @refresh="page.load()">
    <template #actions><button class="ui-button primary" type="button" @click="start"><UserPlus :size="14" aria-hidden="true" /> Invite someone</button></template>
    <div v-if="invitations.length" class="ui-card admin-table-card">
      <table class="ui-table">
        <caption class="sr-only">Invitations, newest first</caption>
        <thead><tr><th scope="col">For</th><th scope="col">Role</th><th scope="col">State</th><th scope="col">Made</th><th scope="col">Runs out</th><th scope="col">Actions</th></tr></thead>
        <tbody>
          <tr v-for="invitation in invitations" :key="invitation.id">
            <td data-label="For">{{ invitation.note || 'Not named' }}</td>
            <td data-label="Role">{{ roleName(invitation.role) }}</td>
            <td data-label="State"><span class="ui-pill" :class="INVITATION_STATES[invitation.status]?.tone">{{ INVITATION_STATES[invitation.status]?.name ?? invitation.status }}</span></td>
            <td data-label="Made">{{ shortTime(invitation.created_at) }}</td>
            <td data-label="Runs out">{{ shortTime(invitation.expires_at) }}</td>
            <td data-label="Actions">
              <span v-if="invitation.status === 'pending' || invitation.status === 'expired'" class="admin-actions">
                <button class="ui-button" type="button" :disabled="page.working.value" @click="renew(invitation)">New link</button>
                <button class="ui-button danger" type="button" :disabled="page.working.value" @click="page.change(() => adminService.revokeInvitation(invitation.id), 'The invitation is revoked. Its link no longer works.')">Revoke</button>
              </span>
              <template v-else>–</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="ui-card ui-empty"><strong>No invitations yet</strong><span>Invite someone to give them their own account.</span></div>

    <AdminDialog :open="step !== null" :title="dialogTitle" :working="page.working.value" @close="close">
      <form v-if="step === 'new'" id="invite-form" class="admin-form" @submit.prevent="create">
        <label for="invite-note">Who is it for? (optional)</label>
        <input id="invite-note" v-model="form.note" class="admin-input" maxlength="80" autocomplete="off">
        <label for="invite-role">Role</label>
        <select id="invite-role" v-model="form.role" class="admin-input">
          <option value="member">Member: sees the dashboard and opens apps</option>
          <option value="guest">Guest: today the same as a member</option>
          <option value="admin">Admin: manages everything except owners</option>
        </select>
        <label for="invite-hours">The link works for</label>
        <select id="invite-hours" v-model.number="form.hours" class="admin-input">
          <option v-for="time in TIMES" :key="time.hours" :value="time.hours">{{ time.name }}</option>
        </select>
        <p v-if="dialogError" class="ui-banner bad" role="alert">{{ dialogError }}</p>
      </form>
      <template v-else>
        <p>Send this link to the person, or let them scan the code. It works once and is shown only now. Anyone who has it can use it.</p>
        <output class="admin-secret">{{ link }}</output>
        <QrCode :text="link" label="QR code of the invitation link" />
        <p class="ui-hint">They must be able to reach this NAS at the address in the link.</p>
      </template>
      <template #actions>
        <template v-if="step === 'new'">
          <button class="ui-button" type="button" :disabled="page.working.value" @click="close">Cancel</button>
          <button class="ui-button primary" type="submit" form="invite-form" :disabled="page.working.value">{{ page.working.value ? 'Working…' : 'Make the link' }}</button>
        </template>
        <template v-else>
          <button class="ui-button" type="button" @click="copyLink">{{ copied ? 'Copied' : 'Copy link' }}</button>
          <button class="ui-button primary" type="button" @click="close">Done</button>
        </template>
      </template>
    </AdminDialog>
  </AdminPage>
</template>
