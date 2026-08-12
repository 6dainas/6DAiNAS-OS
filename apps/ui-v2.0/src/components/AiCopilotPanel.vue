<script setup lang="ts">
import { ChevronRight, ChevronUp, Send, Sparkles, X } from '@lucide/vue'
import AppIcon from './AppIcon.vue'
import type { QuickAction, SystemInsight } from '@/types/dashboard'

defineProps<{
  open: boolean
  userName: string
  quickActions: QuickAction[]
  systemInsights: SystemInsight[]
}>()

const emit = defineEmits<{
  close: []
}>()
</script>

<template>
  <aside class="copilot-panel glass-panel" :class="{ open }" aria-label="6D AI Copilot">
    <div class="copilot-heading">
      <div class="copilot-brand"><Sparkles :size="17" /><strong>6D AI Copilot</strong><span>BETA</span></div>
      <button class="icon-button desktop-collapse" type="button" aria-label="Collapse AI Copilot" @click="emit('close')"><ChevronUp :size="17" /></button>
      <button class="icon-button mobile-copilot-close" type="button" aria-label="Close AI Copilot" @click="emit('close')"><X :size="19" /></button>
    </div>

    <div class="copilot-welcome">
      <div class="copilot-orb"><Sparkles :size="25" /></div>
      <h2>Hello, {{ userName }}! 👋</h2>
      <p>I'm your AI copilot. Ask me anything about your system.</p>
    </div>

    <label class="copilot-prompt">
      <span class="sr-only">Ask the AI Copilot about your NAS</span>
      <textarea rows="3" placeholder="Ask me about your NAS..." />
      <button type="button" aria-label="Send question"><Send :size="17" /></button>
    </label>

    <div class="quick-actions">
      <button v-for="action in quickActions" :key="action.label" type="button">
        <AppIcon :name="action.icon" :size="17" />
        <span>{{ action.label }}</span>
        <ChevronRight :size="16" />
      </button>
    </div>

    <div class="system-insights">
      <h3>System Insight</h3>
      <article v-for="insight in systemInsights" :key="insight.title">
        <span class="system-insight-icon" :class="`tone-${insight.tone}`"><AppIcon :name="insight.icon" :size="18" /></span>
        <div><strong>{{ insight.title }}</strong><p>{{ insight.description }}</p></div>
      </article>
    </div>
  </aside>
</template>
