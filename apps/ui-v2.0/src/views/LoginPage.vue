<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight, Eye, EyeOff, LockKeyhole, UserRound } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'
import { apiRequest, ApiError } from '@/services/http'
import { authService } from '@/services/auth'
import { forgetUpdate, updateStartedRecently } from '@/services/update-session'

interface StatusResponse {
  data?: { initialized?: boolean }
}

const route = useRoute()
const router = useRouter()
const username = ref('')
const password = ref('')
const submitting = ref(false)
const error = ref('')
const initialized = ref(true)
const showPassword = ref(false)
/** The address this page was opened at: the only name for the NAS that the sign-in page can know. */
const host = typeof window === 'undefined' ? '' : window.location.host

const redirectTarget = computed(() => {
  const target = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
  return target.startsWith('/') && !target.startsWith('//') ? target : '/'
})

/** Why the person is here, when it was not their own choice. */
const notice = computed(() => {
  if (route.query.reason !== 'expired') return ''
  return updateStartedRecently()
    ? t('6DAiNAS-OS restarted its services for the update. Sign in again, then check the version under Settings, System.')
    : t('Your session ended. Sign in again to continue.')
})

onMounted(async () => {
  try {
    const status = await apiRequest<StatusResponse>('/v1/users/status', { auth: false })
    initialized.value = status.data?.initialized !== false
  } catch {
    // Login remains available when the optional initialization check is unavailable.
  }
})

async function submit(): Promise<void> {
  error.value = ''
  submitting.value = true
  try {
    await authService.login(username.value.trim(), password.value)
    password.value = ''
    showPassword.value = false
    forgetUpdate()
    await router.replace(redirectTarget.value)
  } catch (reason) {
    error.value = reason instanceof ApiError && reason.status === 429
      ? t('Too many attempts. Wait one minute before trying again.')
      : reason instanceof Error ? reason.message : t('Unable to sign in.')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-card glass-panel" aria-labelledby="login-title">
      <div class="login-brand">
        <img :src="logoUrl" alt="">
        <div><strong>6DAiNAS-OS</strong><span>UI 2.0</span></div>
      </div>

      <template v-if="initialized">
        <header>
          <h1 id="login-title">{{ t('Sign in to this NAS') }}</h1>
          <span v-if="host" class="ui-pill muted login-host">{{ host }}</span>
        </header>

        <p v-if="notice && !error" class="login-notice" role="status">{{ notice }}</p>

        <form @submit.prevent="submit">
          <label>
            <span>{{ t('Username') }}</span>
            <span class="login-input"><UserRound :size="17" aria-hidden="true" /><input v-model="username" required autocomplete="username"></span>
          </label>
          <label>
            <span>{{ t('Password') }}</span>
            <span class="login-input">
              <LockKeyhole :size="17" aria-hidden="true" />
              <input v-model="password" required :type="showPassword ? 'text' : 'password'" autocomplete="current-password">
              <button class="password-toggle" type="button" :aria-label="showPassword ? t('Hide password') : t('Show password')" :aria-pressed="showPassword" @click="showPassword = !showPassword">
                <EyeOff v-if="showPassword" :size="17" aria-hidden="true" /><Eye v-else :size="17" aria-hidden="true" />
              </button>
            </span>
          </label>
          <p v-if="error" class="login-error" role="alert">{{ error }}</p>
          <button class="login-submit" type="submit" :disabled="submitting">
            {{ submitting ? t('Signing in…') : t('Sign in') }} <ArrowRight v-if="!submitting" :size="17" />
          </button>
        </form>
      </template>

      <div v-else class="initialization-message">
        <h1 id="login-title">{{ t('Setup required') }}</h1>
        <p>{{ t('This device has no account yet. Create the administrator account to continue.') }}</p>
        <a href="/ui-v2/#/welcome">{{ t('Open system setup') }} <ArrowRight :size="16" /></a>
      </div>

      <footer>{{ t('Credentials are sent only to this device\'s local gateway.') }}</footer>
    </section>
  </main>
</template>
