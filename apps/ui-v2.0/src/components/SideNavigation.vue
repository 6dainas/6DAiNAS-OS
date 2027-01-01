<script setup lang="ts">
import { t } from '@/i18n'
import { roleName } from '@/utils/roles'
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, LogOut, PanelLeftClose, PanelLeftOpen, Settings, X } from '@lucide/vue'
import AppIcon from './AppIcon.vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { useHomePreferences } from '@/composables/use-home-preferences'
import { navigationPath, navigationTab, visibleNavigationGroups, type NavigationChild, type NavigationEntry } from '@/data/navigation'
import logoUrl from '../../../../docs/6DAINAS-Assets/Logo/logo/6dainas-white.svg'

/*
 * The curved glass sidebar of the UI 2.0 final design. Expanded it is a bent
 * sheet with the brand, the profile, grouped links with tree sub-menus, a
 * notice card and the account links. Collapsed it is an icon rail that pinches
 * on both sides and names each icon in a tooltip. Below 901px it is the same
 * panel as a slide-in drawer.
 */

const props = defineProps<{
  open: boolean
  /** Phone width: the panel slides in over the page, and is off-screen while closed. */
  drawer?: boolean
  currentPath: string
  /** The page's ?tab=, for sub-items that open one tab of a page. */
  currentTab?: string
  collapsed: boolean
  userName: string
  userRole?: string
  avatarUrl?: string | null
  lanAddress?: string
  version?: string
}>()

const emit = defineEmits<{
  close: []
  toggleCollapse: []
  editProfile: []
  logout: []
}>()

// As a drawer it takes the keyboard while open (Esc closes it, focus goes back to the opener)
// and is inert while closed, because it is only moved off-screen.
const panel = ref<HTMLElement | null>(null)
useModalFocus(computed(() => props.open && props.drawer === true), panel, () => emit('close'), { initialFocus: '.nav-close' })

// Outlines in objectBoundingBox units, so they stretch with the panel.
const CURVE = 'M .07 .012 L .9 0 Q .995 0 .985 .035 C .91 .29 .88 .58 .985 .965 Q .995 1 .9 1 L .07 .988 Q 0 .988 0 .962 V .038 Q 0 .012 .07 .012 Z'
const CURVE_RAIL = 'M .24 .006 H .76 Q 1 .006 .965 .04 C .86 .3 .86 .7 .965 .96 Q 1 .994 .76 .994 H .24 Q 0 .994 .035 .96 C .14 .7 .14 .3 .035 .04 Q 0 .006 .24 .006 Z'

const initial = computed(() => props.userName.trim().charAt(0).toUpperCase() || 'A')
// Settings > General > Home can take the notice card away.
const { preferences: homePreferences } = useHomePreferences()
const outline = computed(() => (props.collapsed ? CURVE_RAIL : CURVE))

// The Admin group shows only to an administrator.
const groups = computed(() => visibleNavigationGroups(props.userRole))

/** An entry with a tree is lit when one of its sub-items is, so a tree over tabs of other pages lights only for those tabs. */
function entryActive(entry: NavigationEntry): boolean {
  if (entry.children) return entry.children.some((child) => childActive(entry, child))
  return navigationPath(entry.href) === props.currentPath
}

/**
 * A sub-item is lit for its page, and when it names a tab, for that tab. In a tree over the tabs
 * of one page (Storage), no tab in the address means the first; a tree over several pages has no such default.
 */
function childActive(entry: NavigationEntry, child: NavigationChild): boolean {
  if (navigationPath(child.href) !== props.currentPath) return false
  const tab = navigationTab(child.href)
  if (!tab) return true
  if (props.currentTab) return tab === props.currentTab
  const children = entry.children ?? []
  const onePage = children.every((other) => navigationPath(other.href) === navigationPath(children[0]!.href))
  return onePage && tab === navigationTab(children[0]!.href)
}

// A sub-menu opens by itself for the page you are on; after that it stays as you leave it.
const openEntry = ref<string | null>(null)
watch(() => props.currentPath, () => {
  const owner = groups.value.flatMap((group) => group.items).find((entry) => entry.children && entryActive(entry))
  if (owner) openEntry.value = owner.label
}, { immediate: true })

function toggleEntry(entry: NavigationEntry): void {
  openEntry.value = openEntry.value === entry.label ? null : entry.label
}
</script>

<template>
  <div class="navigation-roots">
    <button v-if="open" class="navigation-backdrop" type="button" :aria-label="t('Close navigation')" @click="emit('close')" />
    <aside ref="panel" class="side-navigation curved-nav" :class="{ open, collapsed }" :aria-label="t('Main navigation')" :inert="drawer && !open ? true : undefined">
      <svg class="curved-nav-defs" width="0" height="0" aria-hidden="true">
        <defs>
          <clipPath id="nav-curve" clipPathUnits="objectBoundingBox"><path :d="CURVE" /></clipPath>
          <clipPath id="nav-curve-rail" clipPathUnits="objectBoundingBox"><path :d="CURVE_RAIL" /></clipPath>
        </defs>
      </svg>
      <div class="curved-nav-surface" />
      <svg class="curved-nav-outline" viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <linearGradient id="nav-rim" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" class="rim-bright" />
            <stop offset=".3" class="rim-faint" />
            <stop offset=".62" class="rim-tint" />
            <stop offset="1" class="rim-bright" />
          </linearGradient>
        </defs>
        <path :d="outline" />
      </svg>

      <div class="curved-nav-content">
        <div class="curved-nav-top">
          <a class="nav-home" href="/ui-v2/#/" :aria-label="t('6DAINAS dashboard')">
            <span class="nav-chip nav-logo" aria-hidden="true"><img :src="logoUrl" alt=""></span>
            <strong class="nav-brand nav-label" aria-hidden="true">{{ t('6DAINAS') }}</strong>
          </a>
          <button
            class="nav-chip nav-toggle"
            type="button"
            :aria-label="collapsed ? t('Expand sidebar') : t('Collapse sidebar')"
            :aria-expanded="!collapsed"
            :data-tip="collapsed ? t('Expand') : undefined"
            :title="collapsed ? undefined : t('Collapse')"
            @click="emit('toggleCollapse')"
          >
            <PanelLeftOpen v-if="collapsed" :size="17" aria-hidden="true" />
            <PanelLeftClose v-else :size="17" aria-hidden="true" />
          </button>
          <button class="nav-chip nav-close" type="button" :aria-label="t('Close navigation')" @click="emit('close')">
            <X :size="17" aria-hidden="true" />
          </button>
        </div>

        <button
          class="nav-profile"
          type="button"
          :aria-label="collapsed ? t('{userName}. Edit profile', { userName }) : undefined"
          :data-tip="collapsed ? userName : undefined"
          @click="emit('editProfile')"
        >
          <span class="nav-avatar" aria-hidden="true">
            <img v-if="avatarUrl" :src="avatarUrl" alt="">
            <template v-else>{{ initial }}</template>
          </span>
          <span class="nav-label nav-identity">
            <span class="nav-name"><span class="nav-name-text">{{ userName }}</span><i v-if="userRole" class="nav-badge">{{ roleName(userRole) }}</i></span>
            <small v-if="lanAddress">{{ lanAddress }}</small>
          </span>
          <span v-if="!collapsed" class="sr-only">{{ t('Edit profile') }}</span>
        </button>

        <nav class="curved-nav-list">
          <template v-for="group in groups" :key="group.label">
            <div class="nav-group-label"><span>{{ group.label }}</span></div>
            <template v-for="entry in group.items" :key="entry.label">
              <button
                v-if="entry.children && !collapsed"
                type="button"
                class="navigation-item nav-item"
                :class="{ active: entryActive(entry), parent: openEntry === entry.label }"
                :aria-expanded="openEntry === entry.label"
                @click="toggleEntry(entry)"
              >
                <span class="nav-chip"><AppIcon :name="entry.icon" :size="17" /></span>
                <span class="nav-label">{{ entry.label }}</span>
                <ChevronDown v-if="openEntry === entry.label" class="nav-caret" :size="15" aria-hidden="true" />
                <ChevronRight v-else class="nav-caret" :size="15" aria-hidden="true" />
              </button>
              <a
                v-else
                :href="entry.href"
                class="navigation-item nav-item"
                :class="{ active: entryActive(entry) }"
                :aria-current="entryActive(entry) ? 'page' : undefined"
                :aria-label="collapsed ? entry.label : undefined"
                :data-tip="collapsed ? entry.label : undefined"
              >
                <span class="nav-chip"><AppIcon :name="entry.icon" :size="17" /></span>
                <span class="nav-label">{{ entry.label }}</span>
              </a>
              <div v-if="entry.children && !collapsed && openEntry === entry.label" class="nav-tree">
                <a
                  v-for="child in entry.children"
                  :key="child.label"
                  :href="child.href"
                  :class="{ active: childActive(entry, child) }"
                  :aria-current="childActive(entry, child) ? 'page' : undefined"
                >{{ child.label }}</a>
              </div>
            </template>
          </template>
        </nav>

        <div class="curved-nav-bottom">
          <a
            v-if="homePreferences.sidebarNotice"
            class="nav-notice"
            href="/ui-v2/#/settings?tab=system"
            :aria-label="collapsed ? t('UI 2.0 is in preview. Open settings') : undefined"
            :data-tip="collapsed ? t('UI 2.0 is in preview') : undefined"
          >
            <span class="nav-notice-text nav-label">
              <small>{{ version || '6DAiNAS-OS' }}</small>
              <b>{{ t('NOTICE') }}</b>
              <small>{{ t('UI 2.0 preview') }}</small>
              <u>{{ t('Open settings') }}</u>
            </span>
            <span class="nav-notice-art" aria-hidden="true">
              <svg viewBox="0 0 60 80">
                <defs>
                  <linearGradient id="nav-gem" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0" stop-color="#f2fbff" /><stop offset=".45" stop-color="#8fb6ff" /><stop offset="1" stop-color="#6b4fd9" />
                  </linearGradient>
                </defs>
                <ellipse cx="30" cy="48" rx="27" ry="7" fill="none" stroke="rgba(255,255,255,.28)" stroke-width=".7" transform="rotate(-16 30 48)" />
                <polygon points="30,6 45,38 30,74 15,38" fill="url(#nav-gem)" />
                <polygon points="30,6 30,74 15,38" fill="rgba(255,255,255,.22)" />
                <polygon points="30,6 45,38 30,45 15,38" fill="rgba(255,255,255,.38)" />
                <path d="M15 38l15 7 15-7M30 45v29" fill="none" stroke="rgba(255,255,255,.75)" stroke-width=".6" />
                <circle cx="8" cy="14" r=".9" fill="#fff" /><circle cx="52" cy="22" r=".7" fill="#fff" /><circle cx="50" cy="66" r=".8" fill="#fff" />
              </svg>
            </span>
          </a>
          <a
            href="/ui-v2/#/settings"
            class="navigation-item nav-item"
            :class="{ active: currentPath === '/settings' }"
            :aria-current="currentPath === '/settings' ? 'page' : undefined"
            :aria-label="collapsed ? t('Settings') : undefined"
            :data-tip="collapsed ? t('Settings') : undefined"
          >
            <span class="nav-chip"><Settings :size="17" aria-hidden="true" /></span>
            <span class="nav-label">{{ t('Settings') }}</span>
          </a>
          <button
            type="button"
            class="navigation-item nav-item"
            :aria-label="collapsed ? t('Sign out') : undefined"
            :data-tip="collapsed ? t('Sign out') : undefined"
            @click="emit('logout')"
          >
            <span class="nav-chip"><LogOut :size="17" aria-hidden="true" /></span>
            <span class="nav-label">{{ t('Sign out') }}</span>
          </button>
        </div>
      </div>
    </aside>
  </div>
</template>
