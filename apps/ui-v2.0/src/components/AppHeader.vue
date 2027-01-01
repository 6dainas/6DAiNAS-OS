<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { Command, KeyRound, LogOut, Menu, Power, Search, Sparkles, UserRoundPen, X } from '@lucide/vue'
import NotificationBell from './NotificationBell.vue'
import type { SystemAlert } from '@/types/alerts'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'

const props = defineProps<{
  copilotOpen: boolean
  /** Alerts for the bell, newest first, the ids of those not read yet, and whether every source answered. */
  notifications?: SystemAlert[]
  unreadNotificationIds?: string[]
  notificationsComplete?: boolean
  searchEnabled: boolean
  searchPlaceholder: string
  searchQuery: string
  userName: string
  accountUsername?: string
  avatarUrl?: string | null
  /** A member or guest, who has no 6D AI and no alerts. */
  restricted?: boolean
}>()

const initial = computed(() => props.userName.trim().charAt(0).toUpperCase() || 'A')
const searchInput = ref<HTMLInputElement | null>(null)

function clearSearch() {
  emit('update:searchQuery', '')
  searchInput.value?.focus()
}
const accountMenuOpen = ref(false)
const accountMenu = ref<HTMLElement | null>(null)
const accountButton = ref<HTMLButtonElement | null>(null)

const emit = defineEmits<{
  toggleNavigation: []
  toggleCopilot: []
  'update:searchQuery': [value: string]
  readNotifications: [ids: string[]]
  logout: []
  editProfile: []
  changePassword: []
}>()

async function toggleAccountMenu(): Promise<void> {
  accountMenuOpen.value = !accountMenuOpen.value
  if (!accountMenuOpen.value) return
  await nextTick()
  accountMenu.value?.querySelector<HTMLButtonElement>('.account-menu-panel button')?.focus()
}

function closeAccountMenu(returnFocus = false): void {
  if (!accountMenuOpen.value) return
  accountMenuOpen.value = false
  if (returnFocus) accountButton.value?.focus()
}

function chooseAccountAction(action: 'editProfile' | 'changePassword' | 'logout'): void {
  closeAccountMenu()
  if (action === 'editProfile') emit('editProfile')
  else if (action === 'changePassword') emit('changePassword')
  else emit('logout')
}

function handleDocumentPointer(event: Event): void {
  if (accountMenuOpen.value && !accountMenu.value?.contains(event.target as Node)) closeAccountMenu()
}

function handleAccountKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && accountMenuOpen.value) {
    event.preventDefault()
    closeAccountMenu(true)
  }
}

function handleAccountFocusOut(event: FocusEvent): void {
  const next = event.relatedTarget as Node | null
  if (next && !accountMenu.value?.contains(next)) closeAccountMenu()
}

function handleShortcut(event: KeyboardEvent): void {
  if (props.searchEnabled && (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    searchInput.value?.focus()
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleShortcut)
  document.addEventListener('pointerdown', handleDocumentPointer)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleShortcut)
  document.removeEventListener('pointerdown', handleDocumentPointer)
})
</script>

<template>
  <header class="app-header">
    <div class="brand-area">
      <button class="icon-button mobile-menu" type="button" :aria-label="t('Open navigation')" @click="emit('toggleNavigation')">
        <Menu :size="21" />
      </button>
      <a class="brand-lockup" href="/ui-v2/#/" :aria-label="t('6DAiNAS-OS dashboard')">
        <img :src="logoUrl" alt="" class="brand-logo">
        <strong>6DAiNAS-OS</strong>
      </a>
    </div>

    <label class="global-search" :class="{ filled: Boolean(searchQuery), unavailable: !searchEnabled }">
      <Search :size="18" aria-hidden="true" />
      <span class="sr-only">{{ t('Filter running applications') }}</span>
      <input
        ref="searchInput"
        type="search"
        :disabled="!searchEnabled"
        :value="searchQuery"
        :placeholder="searchPlaceholder"
        @input="emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
      >
      <!-- The browser's own clear button shows only while the box has focus, so a word left in it
           (hiding every app) had no visible way out. This one stays while there is text. -->
      <button
        v-if="searchEnabled && searchQuery"
        class="search-clear"
        type="button"
        :aria-label="t('Clear search')"
        @click.prevent="clearSearch"
      >
        <X :size="15" aria-hidden="true" />
      </button>
      <span v-if="searchEnabled" class="search-shortcut"><Command :size="12" /> K</span>
    </label>

    <div class="header-actions">
      <button v-if="!restricted" class="ask-ai-button" type="button" :aria-label="t('Ask 6D AI')" :aria-expanded="copilotOpen" @click="emit('toggleCopilot')">
        <Sparkles :size="17" aria-hidden="true" /><span>{{ t('Ask 6D AI') }}</span>
      </button>
      <NotificationBell v-if="!restricted" :alerts="notifications ?? []" :unread-ids="unreadNotificationIds ?? []" :complete="notificationsComplete ?? true" @read="emit('readNotifications', $event)" />
      <!-- Power, where the design has it. It opens Settings > System: restart and shut down ask there before they act. -->
      <a v-if="!restricted" class="icon-button power-button" href="/ui-v2/#/settings?tab=system" :aria-label="t('Power: restart or shut down')" :title="t('Power')"><Power :size="18" aria-hidden="true" /></a>
      <div ref="accountMenu" class="account-menu" @keydown="handleAccountKeydown" @focusout="handleAccountFocusOut">
        <button
          ref="accountButton"
          class="avatar-button"
          :class="{ 'has-image': Boolean(avatarUrl) }"
          type="button"
          :aria-label="t('Account menu for {userName}', { userName })"
          :aria-expanded="accountMenuOpen"
          aria-controls="account-menu-panel"
          :title="t('Account')"
          @click="toggleAccountMenu"
        >
          <img v-if="avatarUrl" :src="avatarUrl" alt="" class="avatar-image">
          <span v-else>{{ initial }}</span>
          <i aria-hidden="true" />
        </button>
        <div v-show="accountMenuOpen" id="account-menu-panel" class="account-menu-panel glass-panel">
          <div class="account-menu-identity">
            <span class="account-menu-avatar" aria-hidden="true">
              <img v-if="avatarUrl" :src="avatarUrl" alt="">
              <span v-else>{{ initial }}</span>
            </span>
            <div>
              <strong>{{ userName }}</strong>
              <span v-if="accountUsername && accountUsername !== userName">@{{ accountUsername }}</span>
            </div>
          </div>
          <ul :aria-label="t('Account')">
            <li><button type="button" @click="chooseAccountAction('editProfile')"><UserRoundPen :size="17" aria-hidden="true" /> {{ t('Edit profile') }}</button></li>
            <li><button type="button" @click="chooseAccountAction('changePassword')"><KeyRound :size="17" aria-hidden="true" /> {{ t('Change password') }}</button></li>
            <li><button type="button" class="account-menu-signout" @click="chooseAccountAction('logout')"><LogOut :size="17" aria-hidden="true" /> {{ t('Sign out') }}</button></li>
          </ul>
        </div>
      </div>
    </div>
  </header>
</template>
