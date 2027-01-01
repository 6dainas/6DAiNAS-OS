<script setup lang="ts">
import { t } from '@/i18n'
import { computed, ref } from 'vue'
import { X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'

const props = defineProps<{ open: boolean; title: string; working?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const dialog = ref<HTMLElement | null>(null)
function close(): void {
  if (!props.working) emit('close')
}
useModalFocus(computed(() => props.open), dialog, close, { canClose: () => !props.working })
</script>

<template>
  <div v-if="open" class="ui-dialog-backdrop" role="presentation">
    <section ref="dialog" class="ui-dialog admin-dialog" role="dialog" aria-modal="true" aria-labelledby="admin-dialog-title" tabindex="-1">
      <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="working" @click="close"><X :size="16" aria-hidden="true" /></button>
      <h2 id="admin-dialog-title">{{ title }}</h2>
      <slot />
      <div class="ui-dialog-actions"><slot name="actions" /></div>
    </section>
  </div>
</template>
