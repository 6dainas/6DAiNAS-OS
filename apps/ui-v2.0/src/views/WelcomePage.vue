<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, ArrowRight, Check, Circle, Eye, EyeOff, LoaderCircle, LockKeyhole, UserRound } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'
import { authService } from '@/services/auth'
import { ApiError } from '@/services/http'
import {
  cachedSetupStatus,
  markSetupComplete,
  passwordStrength,
  PASSWORD_MIN_LENGTH,
  refreshSetupStatus,
  registerFirstAccount,
  validateNewAccount,
  type NewAccountErrors,
} from '@/services/setup'

const router = useRouter()

const step = ref<'intro' | 'account'>('intro')
const checking = ref(true)
const setupKey = ref('')
const statusError = ref('')
const alreadySetUp = ref(false)

const form = reactive({ username: '', password: '', confirmation: '' })
const showPassword = ref(false)
const showConfirmation = ref(false)
const attempted = ref(false)
const submitting = ref(false)
const formError = ref('')
const signInFailed = ref(false)
const usernameInput = ref<HTMLInputElement | null>(null)

const errors = computed<NewAccountErrors>(() => validateNewAccount(form))
const visibleErrors = computed<NewAccountErrors>(() => attempted.value ? errors.value : {})
const strength = computed(() => passwordStrength(form.password))
const rules = computed(() => [
  { id: 'length', label: t('At least {PASSWORD_MIN_LENGTH} characters', { PASSWORD_MIN_LENGTH }), met: form.password.length >= PASSWORD_MIN_LENGTH },
  { id: 'match', label: t('Both passwords match'), met: Boolean(form.confirmation) && form.password === form.confirmation },
])

async function loadStatus(fresh = false): Promise<void> {
  checking.value = true
  statusError.value = ''
  try {
    const status = fresh ? await refreshSetupStatus() : (await cachedSetupStatus()) ?? await refreshSetupStatus()
    if (status.initialized) {
      alreadySetUp.value = true
      await router.replace({ name: 'login' })
      return
    }
    setupKey.value = status.key
  } catch (reason) {
    statusError.value = reason instanceof Error ? reason.message : t('The device could not be reached.')
  } finally {
    checking.value = false
  }
}

async function begin(): Promise<void> {
  step.value = 'account'
  await nextTick()
  usernameInput.value?.focus()
}

async function submit(): Promise<void> {
  attempted.value = true
  formError.value = ''
  if (Object.keys(errors.value).length) {
    await nextTick()
    document.querySelector<HTMLInputElement>('.welcome-form [aria-invalid="true"]')?.focus()
    return
  }

  submitting.value = true
  const username = form.username.trim()
  try {
    await registerFirstAccount(username, form.password, setupKey.value)
  } catch (reason) {
    formError.value = reason instanceof Error ? reason.message : t('Unable to create the account.')
    // Keys are single-use and expire: fetch a new one for the next try.
    try {
      const status = await refreshSetupStatus()
      if (status.initialized) alreadySetUp.value = true
      else setupKey.value = status.key
    } catch { /* the next submit reports the problem */ }
    submitting.value = false
    return
  }

  markSetupComplete()
  try {
    await authService.login(username, form.password)
    form.password = ''
    form.confirmation = ''
    await router.replace({ name: 'dashboard' })
  } catch (reason) {
    signInFailed.value = true
    formError.value = reason instanceof ApiError && reason.status === 429
      ? t('Your account was created. Too many sign-in attempts: wait a minute, then sign in.')
      : t('Your account was created, but signing in automatically failed. Sign in to continue.')
  } finally {
    submitting.value = false
  }
}

onMounted(() => { void loadStatus() })
</script>

<template>
  <main class="login-page welcome-page">
    <section class="login-card glass-panel welcome-card" aria-labelledby="welcome-title" :aria-busy="checking">
      <div class="login-brand">
        <img :src="logoUrl" alt="">
        <div><strong>6DAiNAS-OS</strong><span>{{ t('FIRST-RUN SETUP') }}</span></div>
      </div>

      <div v-if="checking" class="welcome-status" role="status">
        <LoaderCircle :size="18" class="spinning" aria-hidden="true" />
        <h1 id="welcome-title">{{ t('Checking this device…') }}</h1>
      </div>

      <div v-else-if="statusError" class="welcome-status">
        <h1 id="welcome-title">{{ t('Can\'t reach the device') }}</h1>
        <p class="login-error" role="alert">{{ statusError }}</p>
        <button class="login-submit" type="button" @click="loadStatus(true)">{{ t('Try again') }}</button>
      </div>

      <template v-else-if="step === 'intro'">
        <div class="welcome-intro">
          <img :src="logoUrl" alt="" class="welcome-logo">
          <h1 id="welcome-title">{{ t('Welcome to 6DAiNAS-OS') }}</h1>
          <p>{{ t('Let\'s create the administrator account for this device. It takes less than a minute.') }}</p>
          <button class="login-submit" type="button" @click="begin">
            {{ t('Get started') }} <ArrowRight :size="17" aria-hidden="true" />
          </button>
        </div>
      </template>

      <template v-else>
        <header>
          <p>{{ t('ADMINISTRATOR ACCOUNT') }}</p>
          <h1 id="welcome-title">{{ t('Create your account') }}</h1>
          <span>{{ t('This account manages the whole device. Keep the password somewhere safe.') }}</span>
        </header>

        <form class="welcome-form" novalidate @submit.prevent="submit">
          <label>
            <span>{{ t('Username') }}</span>
            <span class="login-input">
              <UserRound :size="17" aria-hidden="true" />
              <input
                ref="usernameInput"
                v-model="form.username"
                name="username"
                autocomplete="username"
                autocapitalize="none"
                spellcheck="false"
                required
                :aria-invalid="Boolean(visibleErrors.username)"
                :aria-describedby="visibleErrors.username ? 'welcome-username-error' : undefined"
              >
            </span>
          </label>
          <p v-if="visibleErrors.username" id="welcome-username-error" class="login-error" role="alert">{{ visibleErrors.username }}</p>

          <label>
            <span>{{ t('Password') }}</span>
            <span class="login-input">
              <LockKeyhole :size="17" aria-hidden="true" />
              <input
                v-model="form.password"
                name="new-password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="new-password"
                required
                :minlength="PASSWORD_MIN_LENGTH"
                :aria-invalid="Boolean(visibleErrors.password)"
                :aria-describedby="visibleErrors.password ? 'welcome-password-rules welcome-password-error' : 'welcome-password-rules'"
              >
              <button
                class="password-toggle"
                type="button"
                :aria-label="showPassword ? t('Hide password') : t('Show password')"
                :aria-pressed="showPassword"
                @click="showPassword = !showPassword"
              >
                <EyeOff v-if="showPassword" :size="17" aria-hidden="true" /><Eye v-else :size="17" aria-hidden="true" />
              </button>
            </span>
          </label>
          <p v-if="visibleErrors.password" id="welcome-password-error" class="login-error" role="alert">{{ visibleErrors.password }}</p>

          <label>
            <span>{{ t('Confirm password') }}</span>
            <span class="login-input">
              <LockKeyhole :size="17" aria-hidden="true" />
              <input
                v-model="form.confirmation"
                name="confirm-password"
                :type="showConfirmation ? 'text' : 'password'"
                autocomplete="new-password"
                required
                :aria-invalid="Boolean(visibleErrors.confirmation)"
                :aria-describedby="visibleErrors.confirmation ? 'welcome-confirmation-error' : undefined"
              >
              <button
                class="password-toggle"
                type="button"
                :aria-label="showConfirmation ? t('Hide password confirmation') : t('Show password confirmation')"
                :aria-pressed="showConfirmation"
                @click="showConfirmation = !showConfirmation"
              >
                <EyeOff v-if="showConfirmation" :size="17" aria-hidden="true" /><Eye v-else :size="17" aria-hidden="true" />
              </button>
            </span>
          </label>
          <p v-if="visibleErrors.confirmation" id="welcome-confirmation-error" class="login-error" role="alert">{{ visibleErrors.confirmation }}</p>

          <div id="welcome-password-rules" class="password-rules">
            <ul>
              <li v-for="rule in rules" :key="rule.id" :class="{ met: rule.met }">
                <Check v-if="rule.met" :size="14" aria-hidden="true" /><Circle v-else :size="14" aria-hidden="true" />
                {{ rule.label }}<span class="sr-only">{{ rule.met ? ' (done)' : t(' (not yet)') }}</span>
              </li>
            </ul>
            <p v-if="form.password" class="password-strength" :data-strength="strength">
              {{ t('Strength:') }} <strong>{{ strength }}</strong>
              <span v-if="strength !== 'strong'"> {{ t('· longer, with mixed letters, numbers and symbols, is stronger') }}</span>
            </p>
          </div>

          <div v-if="formError" class="welcome-form-error" role="alert">
            <p class="login-error">{{ formError }}</p>
            <RouterLink v-if="signInFailed || alreadySetUp" :to="{ name: 'login' }">{{ t('Go to sign in') }}</RouterLink>
          </div>

          <div class="welcome-actions">
            <button class="welcome-back" type="button" :disabled="submitting" @click="step = 'intro'">
              <ArrowLeft :size="16" aria-hidden="true" /> {{ t('Back') }}
            </button>
            <button class="login-submit" type="submit" :disabled="submitting || signInFailed || alreadySetUp">
              <LoaderCircle v-if="submitting" :size="16" class="spinning" aria-hidden="true" />
              {{ submitting ? t('Creating account…') : t('Create account') }}
            </button>
          </div>
        </form>
      </template>

      <footer>{{ t('Setup happens only between this browser and the device\'s local gateway.') }}</footer>
    </section>
  </main>
</template>
