<script setup lang="ts">
import { CloudDownload, Settings, TimerReset, Usb } from '@lucide/vue'

defineProps<{
  uptime: string
  lanAddress: string
  version: string
  healthStatus: string
  healthComplete: boolean
}>()
</script>

<template>
  <footer class="system-status-bar">
    <div class="status-left">
      <span class="online-dot" />
      <span>Gateway connected</span>
      <i />
      <span>6DAiNAS-OS&nbsp; {{ version }}</span>
      <strong :class="{ incomplete: !healthComplete }">{{ healthComplete ? healthStatus : 'Telemetry incomplete' }}</strong>
    </div>
    <div class="status-right">
      <span>Uptime: {{ uptime }}</span>
      <span>LAN: {{ lanAddress }}</span>
      <i />
      <button type="button" aria-label="Cloud downloads" disabled title="Cloud downloads are planned"><CloudDownload :size="17" /></button>
      <button type="button" aria-label="Scheduled tasks" disabled title="Scheduled tasks are planned"><TimerReset :size="17" /></button>
      <button type="button" aria-label="USB devices" disabled title="USB management is planned"><Usb :size="17" /></button>
      <a class="status-settings-link" href="/ui-v2/#/settings" aria-label="Settings" title="Settings"><Settings :size="17" /></a>
    </div>
  </footer>
</template>
