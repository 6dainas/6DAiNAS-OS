<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight, LockKeyhole, UserRound } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'
import { apiRequest, ApiError } from '@/services/http'
import { authService } from '@/services/auth'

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

const redirectTarget = computed(() => {
  const target = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
  return target.startsWith('/') && !target.startsWith('//') ? target : '/'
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
    await router.replace(redirectTarget.value)
  } catch (reason) {
    error.value = reason instanceof ApiError && reason.status === 429
      ? 'Too many attempts. Wait one minute before trying again.'
      : reason instanceof Error ? reason.message : 'Unable to sign in.'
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
          <p>LOCAL ADMINISTRATION</p>
          <h1 id="login-title">Welcome back</h1>
          <span>Sign in to manage this 6DAiNAS system.</span>
        </header>

        <form @submit.prevent="submit">
          <label>
            <span>Username</span>
            <span class="login-input"><UserRound :size="17" /><input v-model="username" required autocomplete="username"></span>
          </label>
          <label>
            <span>Password</span>
            <span class="login-input"><LockKeyhole :size="17" /><input v-model="password" required type="password" autocomplete="current-password"></span>
          </label>
          <p v-if="error" class="login-error" role="alert">{{ error }}</p>
          <button class="login-submit" type="submit" :disabled="submitting">
            {{ submitting ? 'Signing in…' : 'Sign in' }} <ArrowRight v-if="!submitting" :size="17" />
          </button>
        </form>
      </template>

      <div v-else class="initialization-message">
        <h1 id="login-title">Setup required</h1>
        <p>This device has no account yet. Create the administrator account to continue.</p>
        <a href="/ui-v2/#/welcome">Open system setup <ArrowRight :size="16" /></a>
      </div>

      <footer>Credentials are sent only to this device's local gateway.</footer>
    </section>
  </main>
</template>
