<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onBeforeUnmount, ref, toRef, watch } from 'vue'
import { ImageUp, LoaderCircle, UserRoundPen, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { imageFileToAvatarPng, updateProfile, uploadAvatar, type AccountProfile } from '@/services/account'
import { validateUsername } from '@/services/setup'

const props = defineProps<{
  open: boolean
  profile: AccountProfile | null
  avatarUrl: string | null
}>()

const emit = defineEmits<{
  close: []
  updated: [profile: AccountProfile, avatarChanged: boolean]
}>()

const dialog = ref<HTMLElement | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const nickname = ref('')
const username = ref('')
const pendingAvatar = ref<string | null>(null)
const preparingImage = ref(false)
const saving = ref(false)
const error = ref('')
const imageError = ref('')

const initial = computed(() => (nickname.value || username.value || props.profile?.username || 'A').trim().charAt(0).toUpperCase())
const previewUrl = computed(() => pendingAvatar.value || props.avatarUrl)
const nicknameCleared = computed(() => Boolean(props.profile?.nickname) && !nickname.value.trim())
const usernameError = computed(() => validateUsername(username.value))
const changed = computed(() => Boolean(props.profile) && (
  Boolean(pendingAvatar.value)
  || nickname.value.trim() !== props.profile!.nickname
  || username.value.trim() !== props.profile!.username
))

function reset(): void {
  nickname.value = props.profile?.nickname ?? ''
  username.value = props.profile?.username ?? ''
  pendingAvatar.value = null
  error.value = ''
  imageError.value = ''
}

watch(() => [props.open, props.profile?.id] as const, ([open]) => { if (open) reset() }, { immediate: true })

function close(): void {
  if (saving.value) return
  emit('close')
}

useModalFocus(toRef(props, 'open'), dialog, close, { canClose: () => !saving.value, initialFocus: '[data-modal-initial-focus]' })

async function chooseFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  imageError.value = ''
  preparingImage.value = true
  try {
    pendingAvatar.value = await imageFileToAvatarPng(file)
  } catch (reason) {
    imageError.value = reason instanceof Error ? reason.message : t('That image could not be used.')
  } finally {
    preparingImage.value = false
  }
}

async function save(): Promise<void> {
  error.value = ''
  if (!props.profile) return
  if (usernameError.value) {
    error.value = t('Username: {usernameError}', { usernameError: usernameError.value })
    return
  }
  if (nicknameCleared.value) {
    error.value = t('The display name can be changed but not removed.')
    return
  }

  saving.value = true
  let latest: AccountProfile = props.profile
  const avatarChanged = Boolean(pendingAvatar.value)
  try {
    if (pendingAvatar.value) latest = await uploadAvatar(pendingAvatar.value)
    const nextNickname = nickname.value.trim()
    const nextUsername = username.value.trim()
    const changes = {
      nickname: nextNickname !== props.profile.nickname ? nextNickname : undefined,
      username: nextUsername !== props.profile.username ? nextUsername : undefined,
    }
    if (changes.nickname || changes.username) latest = await updateProfile(changes)
    emit('updated', latest, avatarChanged)
    saving.value = false
    emit('close')
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : t('Unable to save the profile.')
    if (latest !== props.profile) {
      // The avatar was saved before the profile request failed.
      pendingAvatar.value = null
      emit('updated', latest, true)
    }
  } finally {
    saving.value = false
  }
}

onBeforeUnmount(() => { pendingAvatar.value = null })
</script>

<template>
  <div v-if="open" class="app-modal-backdrop" role="presentation" @click.self="close">
    <section
      ref="dialog"
      class="app-modal dashboard-card profile-dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="profile-dialog-title"
      tabindex="-1"
    >
      <button class="app-modal-close" type="button" :aria-label="t('Close dialog')" :disabled="saving" @click="close"><X :size="17" /></button>
      <header class="profile-dialog-heading">
        <UserRoundPen :size="22" aria-hidden="true" />
        <div><p>{{ t('YOUR ACCOUNT') }}</p><h2 id="profile-dialog-title">{{ t('Edit profile') }}</h2></div>
      </header>

      <p v-if="!profile" class="profile-hint" role="status">{{ t('Loading your account details… If this doesn\'t finish, close the dialog and try again.') }}</p>
      <form v-else class="profile-dialog-form" novalidate @submit.prevent="save">
        <div class="profile-avatar-row">
          <span class="profile-avatar-preview" aria-hidden="true">
            <img v-if="previewUrl" :src="previewUrl" alt="">
            <span v-else>{{ initial }}</span>
          </span>
          <div>
            <input
              ref="fileInput"
              class="sr-only"
              type="file"
              accept="image/png,image/jpeg,image/gif,image/webp"
              :aria-label="t('Avatar image file')"
              tabindex="-1"
              @change="chooseFile"
            >
            <button class="profile-upload-button" type="button" :disabled="saving || preparingImage" @click="fileInput?.click()">
              <LoaderCircle v-if="preparingImage" :size="15" class="spinning" aria-hidden="true" /><ImageUp v-else :size="15" aria-hidden="true" />
              {{ pendingAvatar ? t('Choose another image') : t('Upload avatar') }}
            </button>
            <p class="profile-hint">{{ pendingAvatar ? t('Preview: saved when you select Save.') : t('PNG, JPEG, GIF or WebP up to 5 MB. Cropped to a square.') }}</p>
            <p v-if="imageError" class="profile-error" role="alert">{{ imageError }}</p>
          </div>
        </div>

        <label>
          <span>{{ t('Display name') }}</span>
          <input v-model="nickname" data-modal-initial-focus type="text" maxlength="64" autocomplete="nickname" :disabled="saving">
        </label>
        <label>
          <span>{{ t('Username') }}</span>
          <input
            v-model="username"
            type="text"
            maxlength="64"
            autocomplete="username"
            autocapitalize="none"
            spellcheck="false"
            :disabled="saving"
            :aria-invalid="Boolean(usernameError)"
            aria-describedby="profile-username-hint"
          >
          <small id="profile-username-hint" class="profile-hint">{{ t('Used to sign in. A new username takes effect at your next sign-in.') }}</small>
        </label>

        <p v-if="error" class="profile-error" role="alert">{{ error }}</p>

        <footer class="app-modal-actions">
          <button type="button" :disabled="saving" @click="close">{{ t('Cancel') }}</button>
          <button type="submit" :disabled="saving || preparingImage || !changed">
            <LoaderCircle v-if="saving" :size="14" class="spinning" aria-hidden="true" />{{ saving ? t('Saving…') : t('Save') }}
          </button>
        </footer>
      </form>
    </section>
  </div>
</template>
