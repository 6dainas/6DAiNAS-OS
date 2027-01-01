<script setup lang="ts">
import { t } from '@/i18n'

/*
 * The status line under every page: connection, version and address.
 * It says so when some live data is missing, and shows uptime only when the
 * system reports one.
 */
defineProps<{
  uptime: string
  lanAddress: string
  version: string
  healthComplete: boolean
}>()

</script>

<template>
  <footer class="status-line">
    <span class="status-line-item"><i class="status-line-dot" aria-hidden="true" />{{ t('Connected') }}</span>
    <span v-if="version" class="status-line-item">{{ t('6DAiNAS-OS {version}', { version }) }}</span>
    <span v-if="!healthComplete" class="status-line-item warn" role="status"><span aria-hidden="true">▲</span> {{ t('Some live data is missing') }}</span>
    <span class="status-line-spacer" />
    <span v-if="uptime" class="status-line-item">{{ t('Up {uptime}', { uptime }) }}</span>
    <span v-if="lanAddress" class="status-line-item">{{ lanAddress }}</span>
  </footer>
</template>
