<script setup lang="ts">
import { t } from '@/i18n'
import type { DashboardSnapshot, HealthCheck } from '@/types/dashboard'

defineProps<{
  health: DashboardSnapshot['health']
}>()

// State as a shape and a word, never colour alone.
const tone = (check: HealthCheck) => (!check.available ? 'muted' : check.healthy ? 'ok' : 'warn')
const mark = (check: HealthCheck) => (!check.available ? '?' : check.healthy ? '✓' : '▲')
const reading = (check: HealthCheck) => check.value ?? (!check.available ? t('Did not load') : check.healthy ? t('Good') : t('Needs a look'))
</script>

<template>
  <article class="ui-card health-card-v2" aria-labelledby="health-title">
    <div class="ui-card-head">
      <h2 id="health-title">{{ t('System health') }}</h2>
    </div>
    <dl class="ui-kv">
      <div v-for="check in health.checks" :key="check.name ?? check.label">
        <dt>{{ check.name ?? check.label }}</dt>
        <dd><span class="ui-pill" :class="tone(check)">{{ mark(check) }} {{ reading(check) }}</span></dd>
      </div>
    </dl>
    <p v-if="!health.complete" class="ui-hint">{{ t('Some checks did not load. The card covers only the ones that did.') }}</p>
  </article>
</template>
