<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { Activity, Bell, Command, KeyRound, LogOut, Menu, Moon, PanelRightOpen, Search, Settings, UserRoundPen } from '@lucide/vue'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'

const props = defineProps<{
  copilotOpen: boolean
  notificationCount: number
  searchEnabled: boolean
  searchPlaceholder: string
  searchQuery: string
  userName: string
  accountUsername?: string
  avatarUrl?: string | null
}>()

const initial = computed(() => props.userName.trim().charAt(0).toUpperCase() || 'A')
const searchInput = ref<HTMLInputElement | null>(null)
const accountMenuOpen = ref(false)
const accountMenu = ref<HTMLElement | null>(null)
const accountButton = ref<HTMLButtonElement | null>(null)

const emit = defineEmits<{
  toggleNavigation: []
  toggleCopilot: []
  'update:searchQuery': [value: string]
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
      <button class="icon-button mobile-menu" type="button" aria-label="Open navigation" @click="emit('toggleNavigation')">
        <Menu :size="21" />
      </button>
      <a class="brand-lockup" href="/ui-v2/#/" aria-label="6DAiNAS-OS dashboard">
        <img :src="logoUrl" alt="" class="brand-logo">
        <strong>6DAiNAS-OS</strong>
      </a>
    </div>

    <label class="global-search">
      <Search :size="18" aria-hidden="true" />
      <span class="sr-only">Filter running applications</span>
      <input
        ref="searchInput"
        type="search"
        :disabled="!searchEnabled"
        :value="searchQuery"
        :placeholder="searchPlaceholder"
        @input="emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
      >
      <span v-if="searchEnabled" class="search-shortcut"><Command :size="12" /> K</span>
    </label>

    <div class="header-actions">
      <button class="icon-button notification-button" type="button" aria-label="Notifications" disabled title="Notification center is planned">
        <Bell :size="20" />
        <span v-if="notificationCount" class="notification-badge">{{ Math.min(notificationCount, 99) }}</span>
      </button>
      <button class="icon-button optional-action" type="button" aria-label="Use light theme" disabled title="Theme switching is planned">
        <Moon :size="20" />
      </button>
      <button class="icon-button optional-action" type="button" aria-label="System activity" disabled title="Activity history is planned">
        <Activity :size="20" />
      </button>
      <a class="icon-button settings-link" href="/ui-v2/#/settings" aria-label="Settings" title="Settings">
        <Settings :size="20" />
      </a>
      <button class="icon-button copilot-toggle" type="button" :aria-pressed="copilotOpen" aria-label="Toggle AI Copilot" @click="emit('toggleCopilot')">
        <PanelRightOpen :size="20" />
      </button>
      <div ref="accountMenu" class="account-menu" @keydown="handleAccountKeydown" @focusout="handleAccountFocusOut">
        <button
          ref="accountButton"
          class="avatar-button"
          :class="{ 'has-image': Boolean(avatarUrl) }"
          type="button"
          :aria-label="`Account menu for ${userName}`"
          :aria-expanded="accountMenuOpen"
          aria-controls="account-menu-panel"
          title="Account"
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
          <ul aria-label="Account">
            <li><button type="button" @click="chooseAccountAction('editProfile')"><UserRoundPen :size="17" aria-hidden="true" /> Edit profile</button></li>
            <li><button type="button" @click="chooseAccountAction('changePassword')"><KeyRound :size="17" aria-hidden="true" /> Change password</button></li>
            <li><button type="button" class="account-menu-signout" @click="chooseAccountAction('logout')"><LogOut :size="17" aria-hidden="true" /> Sign out</button></li>
          </ul>
        </div>
      </div>
    </div>
  </header>
</template>
