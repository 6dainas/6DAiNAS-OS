<script setup lang="ts">
import { computed } from 'vue'
import { logLineParts } from '@/utils/log-line'

/* Log lines with the time, level and service set apart. The level is a word in every line; colour only repeats it. */

const props = defineProps<{ lines: readonly string[] }>()

const rows = computed(() => {
  const now = new Date()
  return props.lines.map((line) => logLineParts(line, now))
})
</script>

<template>
  <div v-for="(parts, index) in rows" :key="index" class="log-line"><template v-for="(part, at) in parts" :key="at"><span v-if="part.kind !== 'text'" :class="[`log-${part.kind}`, part.level]" :title="part.title">{{ part.text }}</span><template v-else>{{ part.text }}</template></template></div>
</template>
