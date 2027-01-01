<script setup lang="ts">
import { t } from '@/i18n'
import { computed } from 'vue'
import type { SystemAlert } from '@/types/alerts'
import { alertWhen } from '@/utils/alerts'

/*
 * The newest events this NAS recorded (an app installed, a drive added…).
 * Conditions that hold right now are not activity; they are under
 * "Needs attention".
 */

const props = defineProps<{
  alerts: readonly SystemAlert[]
  /** False until the event list has answered. */
  available: boolean
}>()

const SHOWN = 5

const events = computed(() => props.alerts
  .filter((alert) => alert.source === 'stored-event')
  .slice()
  .sort((a, b) => Date.parse(b.timestamp) - Date.parse(a.timestamp))
  .slice(0, SHOWN))
</script>

<template>
  <article class="ui-card activity-card" aria-labelledby="activity-title">
    <div class="ui-card-head">
      <h2 id="activity-title">{{ t('Recent activity') }}</h2>
    </div>
    <dl v-if="available && events.length" class="ui-kv activity-list">
      <div v-for="event in events" :key="event.id">
        <dt :title="event.message">{{ event.title }}</dt>
        <dd>{{ alertWhen(event) }}</dd>
      </div>
    </dl>
    <p v-else-if="available" class="ui-empty">{{ t('No events recorded yet.') }}</p>
    <div v-else class="ui-empty" role="status">
      <strong>{{ t('The event list did not load') }}</strong>
      <span>{{ t('Recent activity appears here once it does.') }}</span>
    </div>
  </article>
</template>
