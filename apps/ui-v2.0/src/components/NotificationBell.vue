<script setup lang="ts">
import { t } from '@/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { Bell, CheckCheck } from '@lucide/vue'
import type { SystemAlert } from '@/types/alerts'
import { SEVERITY, alertDestination, alertWhen } from '@/utils/alerts'

/*
 * The bell in the header: how many alerts are unread, and a short list of
 * them. The whole list, the filters and Dismiss are on the Alerts page.
 */

const SHOWN = 6

const props = defineProps<{ alerts: SystemAlert[]; unreadIds: string[]; complete: boolean }>()
const emit = defineEmits<{ read: [ids: string[]] }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const button = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)

const unread = computed(() => new Set(props.unreadIds))
const unreadCount = computed(() => props.alerts.filter((alert) => unread.value.has(alert.id)).length)
/** Unread first, then the rest, each in the order the page was given (newest first). */
const shown = computed(() => [
  ...props.alerts.filter((alert) => unread.value.has(alert.id)),
  ...props.alerts.filter((alert) => !unread.value.has(alert.id)),
].slice(0, SHOWN))
const label = computed(() => unreadCount.value ? t('Notifications, {unreadCount} unread', { unreadCount: unreadCount.value }) : t('Notifications'))

async function toggle(): Promise<void> {
  open.value = !open.value
  if (!open.value) return
  await nextTick()
  panel.value?.focus({ preventScroll: true })
}

function close(returnFocus = false): void {
  if (!open.value) return
  open.value = false
  if (returnFocus) button.value?.focus({ preventScroll: true })
}

function follow(alert: SystemAlert): void {
  emit('read', [alert.id])
  close()
}

function markAll(): void {
  emit('read', props.alerts.map((alert) => alert.id))
}

function onDocumentPointer(event: Event): void {
  if (open.value && root.value && !root.value.contains(event.target as Node)) close()
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Escape' || !open.value) return
  event.stopPropagation()
  close(true)
}

onMounted(() => document.addEventListener('pointerdown', onDocumentPointer))
onBeforeUnmount(() => document.removeEventListener('pointerdown', onDocumentPointer))
</script>

<template>
  <div ref="root" class="notify" @keydown="onKeydown">
    <button ref="button" class="icon-button notification-button" type="button" :aria-label="label" :title="label" aria-haspopup="dialog" :aria-expanded="open" @click="toggle">
      <Bell :size="20" aria-hidden="true" />
      <span v-if="unreadCount" class="notification-badge" aria-hidden="true">{{ unreadCount > 99 ? '99+' : unreadCount }}</span>
    </button>

    <section v-if="open" ref="panel" class="notify-panel" role="dialog" :aria-label="t('Notifications')" tabindex="-1">
      <header>
        <h2>{{ t('Notifications') }}</h2>
        <button class="ui-button" type="button" :disabled="!unreadCount" @click="markAll"><CheckCheck :size="14" aria-hidden="true" /> {{ t('Mark all read') }}</button>
      </header>
      <p v-if="!complete" class="notify-partial">{{ t('▲ Some sources did not answer, so this list may be incomplete.') }}</p>
      <ul v-if="shown.length">
        <li v-for="alert in shown" :key="alert.id" :class="{ unread: unread.has(alert.id) }">
          <a :href="alertDestination(alert)?.href ?? '/ui-v2/#/alerts'" @click="follow(alert)">
            <span class="note-mark" :class="SEVERITY[alert.severity].tone" :title="SEVERITY[alert.severity].name" aria-hidden="true">{{ SEVERITY[alert.severity].mark }}</span>
            <span class="notify-text">
              <strong>{{ alert.title }}</strong>
              <small>{{ SEVERITY[alert.severity].name }} · {{ alertWhen(alert) }}{{ unread.has(alert.id) ? t(' · unread') : '' }}</small>
            </span>
          </a>
        </li>
      </ul>
      <p v-else class="notify-empty">{{ complete ? t('No alerts. Nothing needs you right now.') : t('No alerts were reported.') }}</p>
      <footer><a class="ui-button" href="/ui-v2/#/alerts" @click="close()">{{ t('See all alerts') }}{{ alerts.length > shown.length ? ` (${alerts.length})` : '' }}</a></footer>
    </section>
  </div>
</template>
