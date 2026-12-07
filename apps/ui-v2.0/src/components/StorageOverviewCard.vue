<script setup lang="ts">
import { ChevronRight, HardDrive } from '@lucide/vue'
import type { DashboardSnapshot } from '@/types/dashboard'

defineProps<{
  storage: DashboardSnapshot['storage']
}>()
</script>

<template>
  <article class="dashboard-card storage-card">
    <div class="card-heading-row">
      <h2><a class="storage-card-link" href="/ui-v2/#/storage" title="Open Storage Manager">Storage Overview</a></h2>
      <span>{{ storage.poolName }}</span>
    </div>
    <div v-if="storage.available" class="storage-total">
      <strong>{{ storage.used }}</strong><span>/ {{ storage.total }}</span>
    </div>
    <div v-if="storage.available" class="storage-progress-row">
      <span>{{ storage.percent }}% used</span>
      <div class="progress-track"><i :style="{ width: `${storage.percent}%` }" /></div>
    </div>
    <ul v-if="storage.available" class="disk-list">
      <li v-for="disk in storage.disks" :key="disk.id">
        <span class="disk-icon"><HardDrive :size="19" /></span>
        <span class="disk-name"><strong>{{ disk.name }}</strong><small>{{ disk.type }}</small></span>
        <span class="disk-health" :class="{ unknown: disk.healthy === undefined, unhealthy: disk.healthy === false }">
          {{ disk.healthy === undefined ? 'Not reported' : disk.healthy ? 'Healthy' : 'Attention' }}
        </span>
        <span class="disk-capacity">{{ disk.capacity }}</span>
        <ChevronRight :size="17" aria-hidden="true" />
      </li>
    </ul>
    <div v-else class="dashboard-widget-unavailable" role="status">
      <HardDrive :size="30" />
      <strong>Storage data unavailable</strong>
      <span>Capacity and disk health could not be loaded. Retry before making storage decisions.</span>
    </div>
  </article>
</template>
