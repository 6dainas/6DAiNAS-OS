<script setup lang="ts">
import { ref, watch } from 'vue'

/*
 * An app's icon, or its initials when it has none or the picture does not
 * load. Icons come from the app catalog's hosts on the internet, and a home
 * network can be cut off from them: the card must still say which app it is.
 */

const props = withDefaults(defineProps<{
  src?: string
  /** One or two letters that stand for the app. */
  fallback: string
  lazy?: boolean
}>(), { src: undefined, lazy: false })

const failed = ref(false)

watch(() => props.src, () => {
  failed.value = false
})
</script>

<template>
  <!-- No referrer: the icon host does not need this NAS's address. -->
  <img v-if="src && !failed" :src="src" alt="" :loading="lazy ? 'lazy' : undefined" referrerpolicy="no-referrer" @error="failed = true">
  <strong v-else>{{ fallback }}</strong>
</template>
