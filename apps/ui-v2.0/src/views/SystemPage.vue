<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { FileText, SquareTerminal } from '@lucide/vue'
import SystemLogsPanel from '@/components/SystemLogsPanel.vue'
import SystemTerminalPanel from '@/components/SystemTerminalPanel.vue'

type SystemTab = 'terminal' | 'logs'

const tabs: { id: SystemTab; label: string; icon: typeof SquareTerminal }[] = [
  { id: 'terminal', label: 'Terminal', icon: SquareTerminal },
  { id: 'logs', label: 'Logs', icon: FileText },
]
const activeTab = ref<SystemTab>('terminal')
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
  <main class="dashboard-page system-page">
    <div class="apps-content">
      <div class="apps-page-heading">
        <div><p>SYSTEM ACCESS</p><h1>Terminal &amp; Logs</h1><span>Open an SSH shell on this NAS and review the 6DAiNAS service log.</span></div>
      </div>

      <div class="system-tabs" role="tablist" aria-label="Terminal and logs">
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
          :class="{ active: activeTab === tab.id }"
          @click="selectTab(tab.id)"
          @keydown="onTabKeydown($event, index)"
        >
          <component :is="tab.icon" :size="15" /> {{ tab.label }}
        </button>
      </div>

      <div id="system-panel-terminal" v-show="activeTab === 'terminal'" role="tabpanel" aria-labelledby="system-tab-terminal">
        <SystemTerminalPanel :active="activeTab === 'terminal'" />
      </div>
      <div id="system-panel-logs" v-show="activeTab === 'logs'" role="tabpanel" aria-labelledby="system-tab-logs">
        <SystemLogsPanel :active="activeTab === 'logs'" />
      </div>
    </div>
  </main>
</template>
