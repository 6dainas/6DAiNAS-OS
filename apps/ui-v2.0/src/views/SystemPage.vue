<script setup lang="ts">
import { nextTick, ref } from 'vue'
import AppLogsPanel from '@/components/AppLogsPanel.vue'
import SystemLogsPanel from '@/components/SystemLogsPanel.vue'
import SystemTerminalPanel from '@/components/SystemTerminalPanel.vue'

/* Logs, UI 2.0 final design: the service log, the log of each app, and a terminal. */

type SystemTab = 'logs' | 'apps' | 'terminal'

const tabs: { id: SystemTab; label: string }[] = [
  { id: 'logs', label: 'System logs' },
  { id: 'apps', label: 'App logs' },
  { id: 'terminal', label: 'Terminal' },
]
const activeTab = ref<SystemTab>('logs')
const tabButtons = ref<HTMLButtonElement[]>([])

function selectTab(id: SystemTab): void {
  activeTab.value = id
}

async function onTabKeydown(event: KeyboardEvent, index: number): Promise<void> {
  const keys: Record<string, number> = {
    ArrowRight: (index + 1) % tabs.length,
    ArrowLeft: (index - 1 + tabs.length) % tabs.length,
    Home: 0,
    End: tabs.length - 1,
  }
  const next = keys[event.key]
  if (next === undefined) return
  event.preventDefault()
  selectTab(tabs[next]!.id)
  await nextTick()
  tabButtons.value[next]?.focus()
}
</script>

<template>
  <main class="dashboard-page">
    <div class="logs-v2">
      <header class="ui-title">
        <div>
          <h1>Logs</h1>
          <p>Service logs, app logs and a terminal</p>
        </div>
      </header>

      <div class="ui-tabs" role="tablist" aria-label="Logs">
        <button
          v-for="(tab, index) in tabs"
          :id="`system-tab-${tab.id}`"
          :key="tab.id"
          ref="tabButtons"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.id"
          :aria-controls="`system-panel-${tab.id}`"
          :tabindex="activeTab === tab.id ? 0 : -1"
          @click="selectTab(tab.id)"
          @keydown="onTabKeydown($event, index)"
        >{{ tab.label }}</button>
      </div>

      <div v-show="activeTab === 'logs'" id="system-panel-logs" class="logs-tabpanel" role="tabpanel" aria-labelledby="system-tab-logs">
        <SystemLogsPanel :active="activeTab === 'logs'" />
      </div>
      <div v-show="activeTab === 'apps'" id="system-panel-apps" class="logs-tabpanel" role="tabpanel" aria-labelledby="system-tab-apps">
        <AppLogsPanel :active="activeTab === 'apps'" />
      </div>
      <div v-show="activeTab === 'terminal'" id="system-panel-terminal" class="logs-tabpanel" role="tabpanel" aria-labelledby="system-tab-terminal">
        <SystemTerminalPanel :active="activeTab === 'terminal'" />
      </div>
    </div>
  </main>
</template>
