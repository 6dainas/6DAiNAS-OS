<script setup lang="ts">
import { t } from '@/i18n'
import type { AttentionItem } from '@/utils/attention'

defineProps<{
  items: AttentionItem[]
  refreshing: boolean
}>()

const emit = defineEmits<{
  refresh: []
}>()
</script>

<template>
  <article class="ui-card attention-card" aria-labelledby="attention-title">
    <div class="ui-card-head">
      <h2 id="attention-title">{{ t('Needs attention') }}</h2>
      <a class="ui-button" href="/ui-v2/#/alerts">{{ t('All alerts') }}</a>
    </div>
    <ul v-if="items.length" class="attention-list">
      <li v-for="item in items" :key="item.id" class="attention-item" :class="item.level">
        <span class="attention-mark" aria-hidden="true">{{ item.level === 'bad' ? '!' : '▲' }}</span>
        <div class="attention-copy">
          <strong>{{ item.title }}</strong>
          <small>{{ item.level === 'bad' ? t('Critical') : t('Warning') }}<template v-if="item.detail"> · {{ item.detail }}</template></small>
        </div>
        <button v-if="item.action.refresh" class="ui-button" type="button" :disabled="refreshing" @click="emit('refresh')">{{ refreshing ? t('Loading…') : item.action.label }}</button>
        <a v-else class="ui-button" :href="item.action.href">{{ item.action.label }}</a>
      </li>
    </ul>
    <p v-else class="ui-empty">{{ t('Nothing is waiting for you.') }}</p>
  </article>
</template>
