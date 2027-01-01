<script setup lang="ts">
import {
  Activity,
  AppWindow,
  BarChart3,
  Blocks,
  Bot,
  Box,
  BrainCircuit,
  Cloud,
  Cpu,
  FileStack,
  Gauge,
  HardDrive,
  HeartPulse,
  LayoutDashboard,
  MemoryStick,
  Network,
  ServerCog,
  ShieldAlert,
  ShieldCheck,
  ShoppingBag,
  SquareTerminal,
  Timer,
  Users,
} from '@lucide/vue'
import type { Component } from 'vue'
import type { IconName } from '@/types/dashboard'

defineProps<{
  name: IconName
  size?: number
  strokeWidth?: number
}>()

const icons: Record<IconName, Component> = {
  activity: Activity,
  admin: ServerCog,
  alert: ShieldAlert,
  analytics: BarChart3,
  apps: AppWindow,
  brain: BrainCircuit,
  cloud: Cloud,
  containers: Box,
  cpu: Cpu,
  dashboard: LayoutDashboard,
  files: FileStack,
  health: HeartPulse,
  marketplace: ShoppingBag,
  memory: MemoryStick,
  network: Network,
  security: ShieldCheck,
  storage: HardDrive,
  terminal: SquareTerminal,
  time: Timer,
  users: Users,
}
</script>

<template>
  <component :is="icons[name]" :size="size || 19" :stroke-width="strokeWidth || 1.8" aria-hidden="true" />
</template>
