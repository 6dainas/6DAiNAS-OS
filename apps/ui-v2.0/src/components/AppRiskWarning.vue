<script setup lang="ts">
import { t } from '@/i18n'
import { AlertTriangle } from '@lucide/vue'
import type { RiskLine } from '@/utils/app-risks'

/** Lists the extra access an app asks for, shown before it is installed (#38). */
defineProps<{ name: string; risks: RiskLine[] }>()
</script>

<template>
  <div class="ui-banner warn app-risks" role="alert">
    <AlertTriangle :size="15" aria-hidden="true" />
    <span>
      <strong>{{ t('{name} asks for more access than most apps.', { name }) }}</strong>
      <ul>
        <li v-for="risk in risks" :key="risk.code">{{ risk.text }}<template v-if="risk.details.length">: <code>{{ risk.details.join(', ') }}</code></template></li>
      </ul>
      {{ t('Install it only if you trust its maker. A fault in the app, or an attacker who gets into it, could reach the rest of this NAS.') }}
    </span>
  </div>
</template>

<style scoped>
.app-risks { align-items: flex-start; text-align: var(--start); }
.app-risks ul { margin: 6px 0; padding-inline-start: 18px; }
.app-risks code { overflow-wrap: anywhere; }
</style>
