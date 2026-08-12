<script setup lang="ts">
import { CloudDownload, Settings, TimerReset, Usb } from '@lucide/vue'

defineProps<{
  uptime: string
  lanAddress: string
}>()
</script>

<template>
  <footer class="system-status-bar">
    <div class="status-left">
      <span class="online-dot" />
      <span>System Online</span>
      <i />
      <span>6DAiNAS-OS&nbsp; v1.0.0</span>
      <strong>Stable</strong>
    </div>
    <div class="status-right">
      <span>Uptime: {{ uptime }}</span>
      <span>LAN: {{ lanAddress }}</span>
      <i />
      <button type="button" aria-label="Cloud downloads"><CloudDownload :size="17" /></button>
      <button type="button" aria-label="Scheduled tasks"><TimerReset :size="17" /></button>
      <button type="button" aria-label="USB devices"><Usb :size="17" /></button>
      <button type="button" aria-label="Settings"><Settings :size="17" /></button>
    </div>
  </footer>
</template>
