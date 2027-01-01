<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { LoaderCircle, LockKeyhole, UserRound } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'
import { adminService, type InvitationPreview } from '@/services/admin'
import { authService } from '@/services/auth'
import { PASSWORD_MIN_LENGTH, validateNewAccount, type NewAccountErrors } from '@/services/setup'
import { messageOf, shortTime } from '@/utils/admin'
import { roleName } from '@/utils/roles'

/* Where an invitation link leads: the person picks a name and password and is signed in. */

const route = useRoute()
const router = useRouter()
const token = String(route.params.token ?? '')
const invitation = ref<InvitationPreview | null>(null)
const checking = ref(true)
const invalid = ref('')
const form = reactive({ username: '', password: '', confirmation: '' })
const attempted = ref(false)
const submitting = ref(false)
const formError = ref('')
const created = ref(false)
const errors = computed<NewAccountErrors>(() => (attempted.value ? validateNewAccount(form) : {}))

async function check(): Promise<void> {
  checking.value = true
  invalid.value = ''
  try {
    invitation.value = await adminService.previewInvitation(token)
  } catch (reason) {
    invalid.value = messageOf(reason, 'The NAS did not answer.')
  } finally {
    checking.value = false
  }
}

async function submit(): Promise<void> {
  attempted.value = true
  formError.value = ''
  if (Object.keys(errors.value).length) return
  submitting.value = true
  const username = form.username.trim()
  try {
    await adminService.acceptInvitation(token, username, form.password)
    created.value = true
    // Whoever was signed in here before makes room for the new account.
    authService.logout()
    await authService.login(username, form.password)
    await router.replace({ name: 'dashboard' })
  } catch (reason) {
    formError.value = messageOf(reason, 'The account could not be made.')
  } finally {
    submitting.value = false
  }
}

onMounted(check)
</script>

<template>
  <main class="login-page welcome-page">
    <section class="login-card glass-panel welcome-card" aria-labelledby="invite-title" :aria-busy="checking || submitting">
      <div class="login-brand"><img :src="logoUrl" alt=""><div><strong>6DAiNAS-OS</strong><span>INVITATION</span></div></div>

      <div v-if="checking" class="welcome-status" role="status">
        <LoaderCircle :size="18" class="spinning" aria-hidden="true" />
        <h1 id="invite-title">Checking your invitation…</h1>
      </div>
      <div v-else-if="!invitation" class="welcome-status">
        <h1 id="invite-title">This invitation can’t be used</h1>
        <p class="login-error" role="alert">{{ invalid }}</p>
        <button class="login-submit" type="button" @click="check">Try again</button>
      </div>
      <div v-else-if="created && formError" class="welcome-status">
        <h1 id="invite-title">Your account is ready</h1>
        <p class="login-error" role="alert">Signing in did not work: {{ formError }}</p>
        <a class="login-submit" href="/ui-v2/#/login">Go to sign-in</a>
      </div>
      <template v-else>
        <header>
          <p>INVITATION</p>
          <h1 id="invite-title">Create your account</h1>
          <span>{{ invitation.invited_by }} invited you to this NAS as {{ roleName(invitation.role) }}. The invitation works until {{ shortTime(invitation.expires_at) }}.</span>
        </header>
        <form class="welcome-form" novalidate @submit.prevent="submit">
          <label>
            <span>Username</span>
            <span class="login-input"><UserRound :size="17" aria-hidden="true" /><input v-model="form.username" name="username" autocomplete="username" autocapitalize="none" spellcheck="false" required :aria-invalid="Boolean(errors.username)" aria-describedby="invite-username-error"></span>
          </label>
          <p v-if="errors.username" id="invite-username-error" class="login-error" role="alert">{{ errors.username }}</p>
          <label>
            <span>Password, at least {{ PASSWORD_MIN_LENGTH }} characters</span>
            <span class="login-input"><LockKeyhole :size="17" aria-hidden="true" /><input v-model="form.password" name="new-password" type="password" autocomplete="new-password" required :aria-invalid="Boolean(errors.password)" aria-describedby="invite-password-error"></span>
          </label>
          <p v-if="errors.password" id="invite-password-error" class="login-error" role="alert">{{ errors.password }}</p>
          <label>
            <span>Confirm password</span>
            <span class="login-input"><LockKeyhole :size="17" aria-hidden="true" /><input v-model="form.confirmation" name="confirm-password" type="password" autocomplete="new-password" required :aria-invalid="Boolean(errors.confirmation)" aria-describedby="invite-confirmation-error"></span>
          </label>
          <p v-if="errors.confirmation" id="invite-confirmation-error" class="login-error" role="alert">{{ errors.confirmation }}</p>
          <p v-if="formError" class="login-error" role="alert">{{ formError }}</p>
          <button class="login-submit" type="submit" :disabled="submitting">{{ submitting ? 'Creating your account…' : 'Create account' }}</button>
        </form>
      </template>
    </section>
  </main>
</template>
