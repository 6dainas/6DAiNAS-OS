<script setup lang="ts">
import { t } from '@/i18n'
import { HardDrive } from '@lucide/vue'
import type { DashboardSnapshot } from '@/types/dashboard'

defineProps<{
  storage: DashboardSnapshot['storage']
  restricted?: boolean
}>()
</script>

<template>
  <article class="ui-card pool-card" aria-labelledby="pool-title">
    <div class="ui-card-head">
      <h2 id="pool-title">{{ t('Storage') }}</h2>
      <a v-if="!restricted" class="ui-button" href="/ui-v2/#/storage">{{ t('Open Storage') }}</a>
    </div>
    <template v-if="storage.available">
      <p class="pool-total"><strong>{{ storage.used }}</strong> <span>{{ t('of {total}', { total: storage.total }) }}</span></p>
      <div class="ui-meter" :class="{ warn: storage.percent >= 85 }" role="img" :aria-label="t('{percent}% used', { percent: storage.percent })"><i :style="{ width: `${Math.min(100, storage.percent)}%` }" /></div>
      <p class="pool-note">{{ t('{percent}% used · {poolName}', { percent: storage.percent, poolName: storage.poolName }) }}</p>
      <ul class="pool-disks">
        <li v-for="disk in storage.disks" :key="disk.id">
          <span class="pool-disk-icon"><HardDrive :size="17" aria-hidden="true" /></span>
          <span class="pool-disk-name"><strong>{{ disk.name }}</strong><small>{{ disk.type }}</small></span>
          <!-- Health shows only when the drive reports it. -->
          <span v-if="disk.healthy === false" class="ui-pill warn">{{ t('▲ Attention') }}</span>
          <span v-else-if="disk.healthy === true" class="ui-pill ok">{{ t('✓ Healthy') }}</span>
          <span class="pool-disk-capacity">{{ disk.capacity }}</span>
        </li>
      </ul>
    </template>
    <div v-else class="ui-empty" role="status">
      <strong>{{ t('Storage data did not load') }}</strong>
      <span>{{ t('Capacity and drive health are missing. Try again before you make storage decisions.') }}</span>
    </div>
  </article>
</template>
