<script setup lang="ts">
import { computed } from 'vue'
import type { DashboardSnapshot } from '@/types/dashboard'

const props = defineProps<{
  health: DashboardSnapshot['health']
}>()

const failing = computed(() => props.health.checks.filter((check) => check.available && !check.healthy).length)
const tone = computed(() => (failing.value ? 'warn' : props.health.complete ? 'ok' : 'muted'))
const mark = computed(() => (failing.value ? '▲' : props.health.complete ? '✓' : '?'))
</script>

<template>
  <article class="ui-card health-card-v2" aria-labelledby="health-title">
    <div class="ui-card-head">
      <h2 id="health-title">System health</h2>
      <span class="ui-pill" :class="tone">{{ mark }} {{ health.status }}</span>
    </div>
    <ul class="health-list">
      <li v-for="check in health.checks" :key="check.label" :class="{ failing: check.available && !check.healthy, unknown: !check.available }">
        <span class="health-mark" aria-hidden="true">{{ !check.available ? '?' : check.healthy ? '✓' : '✕' }}</span>
        <span>{{ check.label }}</span>
      </li>
    </ul>
    <p v-if="!health.complete" class="ui-hint">Some checks did not load. The status covers only the ones that did.</p>
  </article>
</template>
