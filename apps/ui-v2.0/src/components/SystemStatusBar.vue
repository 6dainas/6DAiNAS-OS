<script setup lang="ts">
import { computed } from 'vue'

/*
 * The status line under every page: connection, version and address.
 * It says so when some live data is missing, and shows uptime only when the
 * system reports one.
 */
const props = defineProps<{
  uptime: string
  lanAddress: string
  version: string
  healthComplete: boolean
}>()

const uptimeKnown = computed(() => Boolean(props.uptime) && !/not reported|unavailable/i.test(props.uptime))
const versionKnown = computed(() => Boolean(props.version) && !/unavailable/i.test(props.version))
</script>

<template>
  <footer class="status-line">
    <span class="status-line-item"><i class="status-line-dot" aria-hidden="true" />Connected</span>
    <span v-if="versionKnown" class="status-line-item">6DAiNAS-OS {{ version }}</span>
    <span v-if="!healthComplete" class="status-line-item warn" role="status"><span aria-hidden="true">▲</span> Some live data is missing</span>
    <span class="status-line-spacer" />
    <span v-if="uptimeKnown" class="status-line-item">Up {{ uptime }}</span>
    <span v-if="lanAddress" class="status-line-item">{{ lanAddress }}</span>
  </footer>
</template>
