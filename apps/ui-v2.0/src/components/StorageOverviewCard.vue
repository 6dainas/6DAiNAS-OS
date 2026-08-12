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
      <h2>Storage Overview</h2>
      <span>{{ storage.poolName }}</span>
    </div>
    <div class="storage-total">
      <strong>{{ storage.used }}</strong><span>/ {{ storage.total }}</span>
    </div>
    <div class="storage-progress-row">
      <span>{{ storage.percent }}% used</span>
      <div class="progress-track"><i :style="{ width: `${storage.percent}%` }" /></div>
    </div>
    <ul class="disk-list">
      <li v-for="disk in storage.disks" :key="disk.id">
        <span class="disk-icon"><HardDrive :size="19" /></span>
        <span class="disk-name"><strong>{{ disk.name }}</strong><small>{{ disk.type }}</small></span>
        <span class="disk-health">Healthy</span>
        <span class="disk-capacity">{{ disk.capacity }}</span>
        <ChevronRight :size="17" aria-hidden="true" />
      </li>
    </ul>
  </article>
</template>
