<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  Cable,
  FolderOpen,
  HardDrive,
  MonitorUp,
  Network,
  Router,
  Server,
  Wifi,
  WifiOff,
} from '@lucide/vue'
import type {
  ConnectInterface,
  ConnectLocalShare,
  ConnectPeer,
  ConnectRemoteConnection,
} from '@/types/connect'

type TopologyNodeKind = 'system' | 'interface' | 'peer' | 'remote' | 'share'
type TopologyNodeTone = 'healthy' | 'inactive' | 'warning' | 'unknown'

interface TopologyNode {
  key: string
  kind: TopologyNodeKind
  label: string
  detail: string
  evidence: string
  state: string
  tone: TopologyNodeTone
}

const props = withDefaults(defineProps<{
  interfaces: ConnectInterface[]
  peers: ConnectPeer[]
  remoteConnections: ConnectRemoteConnection[]
  shares: ConnectLocalShare[]
  interfaceAvailable: boolean
  peerAvailable: boolean
  remoteAvailable: boolean
  shareAvailable: boolean
  sambaRunning?: boolean
  searchQuery?: string
}>(), { searchQuery: '' })

const normalizedQuery = computed(() => props.searchQuery.trim().toLocaleLowerCase())

function includesQuery(value: string): boolean {
  return !normalizedQuery.value || value.toLocaleLowerCase().includes(normalizedQuery.value)
}

const visibleInterfaces = computed(() => props.interfaces.filter((networkInterface) => includesQuery(
  `${networkInterface.name} ${networkInterface.state}`,
)))
const visiblePeers = computed(() => props.peers.filter((peer) => includesQuery(
  `${peer.displayName} ${peer.deviceName} ${peer.model} ${peer.address} ${peer.operatingSystem} ${peer.client}`,
)))
const visibleRemoteConnections = computed(() => props.remoteConnections.filter((connection) => includesQuery(
  `${connection.host} ${connection.port ?? ''} ${connection.username} configured`,
)))
const visibleShares = computed(() => props.shares.filter((share) => includesQuery(
  `${share.name} ${share.anonymous === true ? 'anonymous guest' : share.anonymous === false ? 'authenticated private' : 'access unknown'}`,
)))

function interfaceTone(state: string): TopologyNodeTone {
  if (state === 'up') return 'healthy'
  if (state === 'down') return 'inactive'
  return 'unknown'
}

function peerTone(online?: boolean): TopologyNodeTone {
  if (online === true) return 'healthy'
  if (online === false) return 'inactive'
  return 'unknown'
}

function peerState(online?: boolean): string {
  return online === true ? 'Online' : online === false ? 'Offline' : 'State unknown'
}

function shareTone(anonymous?: boolean): TopologyNodeTone {
  if (anonymous === true) return 'warning'
  if (anonymous === false) return 'healthy'
  return 'unknown'
}

function shareState(anonymous?: boolean): string {
  return anonymous === true ? 'Guest access' : anonymous === false ? 'Private' : 'Access unknown'
}

const systemNode: TopologyNode = {
  key: 'system:local',
  kind: 'system',
  label: 'This 6DAiNAS',
  detail: 'Local system node. Public reachability is not inferred.',
  evidence: 'Observed from the authenticated local UI session',
  state: 'Local',
  tone: 'unknown',
}

const interfaceNodes = computed<TopologyNode[]>(() => visibleInterfaces.value.map((networkInterface) => ({
  key: `interface:${networkInterface.id}`,
  kind: 'interface',
  label: networkInterface.name,
  detail: `Link state reported as ${networkInterface.state}. No address or route is inferred.`,
  evidence: 'System utilization interface record',
  state: networkInterface.state === 'up' ? 'Up' : networkInterface.state === 'down' ? 'Down' : 'State unknown',
  tone: interfaceTone(networkInterface.state),
})))

const peerNodes = computed<TopologyNode[]>(() => visiblePeers.value.map((peer) => ({
  key: `peer:${peer.id}`,
  kind: 'peer',
  label: peer.displayName,
  detail: `${peer.address} · ${peer.operatingSystem}. Registration does not prove a network route.`,
  evidence: 'Authenticated file-peer service record',
  state: peerState(peer.online),
  tone: peerTone(peer.online),
})))

const remoteNodes = computed<TopologyNode[]>(() => visibleRemoteConnections.value.map((connection) => ({
  key: `remote:${connection.id}`,
  kind: 'remote',
  label: `${connection.host}${connection.port ? `:${connection.port}` : ''}`,
  detail: `SMB configuration for user ${connection.username}. An active mount or reachable host is not reported.`,
  evidence: 'Sanitized remote Samba configuration record',
  state: 'Configured only',
  tone: 'unknown',
})))

const shareNodes = computed<TopologyNode[]>(() => visibleShares.value.map((share) => ({
  key: `share:${share.id}`,
  kind: 'share',
  label: share.name,
  detail: `${shareState(share.anonymous)} configured. SMB runtime is ${props.sambaRunning === true ? 'running' : props.sambaRunning === false ? 'stopped' : 'unknown'}; per-share client access is not reported.`,
  evidence: 'Local Samba share configuration',
  state: shareState(share.anonymous),
  tone: shareTone(share.anonymous),
})))

const allNodes = computed(() => [
  systemNode,
  ...interfaceNodes.value,
  ...peerNodes.value,
  ...remoteNodes.value,
  ...shareNodes.value,
])
const observedBranchCount = computed(() => [
  props.interfaceAvailable && props.interfaces.length > 0,
  props.peerAvailable && props.peers.length > 0,
  props.remoteAvailable && props.remoteConnections.length > 0,
  props.shareAvailable && props.shares.length > 0,
].filter(Boolean).length)
const selectedKey = ref(systemNode.key)
const selectedNode = computed(() => allNodes.value.find((node) => node.key === selectedKey.value) ?? systemNode)

watch(allNodes, (nodes) => {
  if (!nodes.some((node) => node.key === selectedKey.value)) selectedKey.value = systemNode.key
})

function selectNode(node: TopologyNode): void {
  selectedKey.value = node.key
}

function emptyLabel(noun: string): string {
  return normalizedQuery.value ? `No matching ${noun}` : `No ${noun} observed`
}
</script>

<template>
  <article class="connect-topology-card dashboard-card" aria-labelledby="connection-topology-title">
    <header class="topology-heading">
      <div>
        <h2 id="connection-topology-title"><Network :size="18" /> Connection Topology</h2>
        <div class="topology-legend" aria-label="Topology relationship legend">
          <span><i class="solid" /> Interface: observed</span>
          <span><i class="dashed" /> Peer: registered + reported state</span>
          <span><i class="configured" /> SMB/share: configured only</span>
        </div>
      </div>
      <span :class="{ unavailable: observedBranchCount === 0 }"><i aria-hidden="true" /> {{ observedBranchCount ? `${observedBranchCount} OBSERVED GROUPS` : 'NO OBSERVED GROUPS' }}</span>
    </header>

    <div class="topology-canvas">
      <svg class="topology-links" viewBox="0 0 1000 360" preserveAspectRatio="none" aria-hidden="true">
        <path v-if="interfaceAvailable && interfaces.length" class="observed" data-edge="interfaces" d="M 500 180 C 430 160, 370 92, 280 92" />
        <path v-if="peerAvailable && peers.length" class="registered" data-edge="peers" d="M 500 180 C 570 160, 630 92, 720 92" />
        <path v-if="remoteAvailable && remoteConnections.length" class="configured" data-edge="remote-connections" d="M 500 180 C 430 202, 370 268, 280 268" />
        <path v-if="shareAvailable && shares.length" class="configured" data-edge="shares" d="M 500 180 C 570 202, 630 268, 720 268" />
        <circle cx="500" cy="180" r="5" />
        <circle v-if="interfaceAvailable && interfaces.length" data-marker="interfaces" cx="280" cy="92" r="4" />
        <circle v-if="peerAvailable && peers.length" data-marker="peers" cx="720" cy="92" r="4" />
        <circle v-if="remoteAvailable && remoteConnections.length" data-marker="remote-connections" cx="280" cy="268" r="4" />
        <circle v-if="shareAvailable && shares.length" data-marker="shares" cx="720" cy="268" r="4" />
      </svg>

      <section class="topology-branch interface-branch" :class="{ unavailable: !interfaceAvailable }">
        <header><Router :size="14" /><strong>Interfaces</strong><span>{{ interfaceAvailable ? interfaces.length : '—' }}</span></header>
        <div v-if="interfaceNodes.length" class="topology-node-list">
          <button
            v-for="node in interfaceNodes"
            :key="node.key"
            type="button"
            class="topology-node"
            :class="[node.tone, { selected: selectedKey === node.key }]"
            :aria-pressed="selectedKey === node.key"
            @click="selectNode(node)"
          >
            <Router :size="14" /><span><strong>{{ node.label }}</strong><small>{{ node.state }}</small></span>
          </button>
        </div>
        <p v-else>{{ interfaceAvailable ? emptyLabel('interfaces') : 'Interface source unavailable' }}</p>
      </section>

      <button
        type="button"
        class="topology-hub"
        :class="{ selected: selectedKey === systemNode.key }"
        :aria-pressed="selectedKey === systemNode.key"
        @click="selectNode(systemNode)"
      >
        <span><Server :size="23" /></span><strong>This NAS</strong><small>Authenticated local node</small>
      </button>

      <section class="topology-branch peer-branch" :class="{ unavailable: !peerAvailable }">
        <header><MonitorUp :size="14" /><strong>Known peers</strong><span>{{ peerAvailable ? peers.length : '—' }}</span></header>
        <div v-if="peerNodes.length" class="topology-node-list">
          <button
            v-for="node in peerNodes"
            :key="node.key"
            type="button"
            class="topology-node"
            :class="[node.tone, { selected: selectedKey === node.key }]"
            :aria-pressed="selectedKey === node.key"
            @click="selectNode(node)"
          >
            <Wifi v-if="node.tone === 'healthy'" :size="14" />
            <WifiOff v-else-if="node.tone === 'inactive'" :size="14" />
            <MonitorUp v-else :size="14" />
            <span><strong>{{ node.label }}</strong><small>{{ node.state }}</small></span>
          </button>
        </div>
        <p v-else>{{ peerAvailable ? emptyLabel('file peers') : 'Peer source unavailable' }}</p>
      </section>

      <section class="topology-branch remote-branch" :class="{ unavailable: !remoteAvailable }">
        <header><HardDrive :size="14" /><strong>Remote SMB configs</strong><span>{{ remoteAvailable ? remoteConnections.length : '—' }}</span></header>
        <div v-if="remoteNodes.length" class="topology-node-list">
          <button
            v-for="node in remoteNodes"
            :key="node.key"
            type="button"
            class="topology-node unknown"
            :class="{ selected: selectedKey === node.key }"
            :aria-pressed="selectedKey === node.key"
            @click="selectNode(node)"
          >
            <Cable :size="14" /><span><strong>{{ node.label }}</strong><small>Configured · activity unverified</small></span>
          </button>
        </div>
        <p v-else>{{ remoteAvailable ? emptyLabel('remote SMB configurations') : 'SMB configuration source unavailable' }}</p>
      </section>

      <section class="topology-branch share-branch" :class="{ unavailable: !shareAvailable }">
        <header><FolderOpen :size="14" /><strong>Local shares</strong><span>{{ shareAvailable ? shares.length : '—' }}</span></header>
        <div v-if="shareNodes.length" class="topology-node-list">
          <button
            v-for="node in shareNodes"
            :key="node.key"
            type="button"
            class="topology-node"
            :class="[node.tone, { selected: selectedKey === node.key }]"
            :aria-pressed="selectedKey === node.key"
            @click="selectNode(node)"
          >
            <FolderOpen :size="14" /><span><strong>{{ node.label }}</strong><small>Configured · {{ node.state }}</small></span>
          </button>
        </div>
        <p v-else>{{ shareAvailable ? emptyLabel('local shares') : 'Share source unavailable' }}</p>
      </section>
    </div>

    <footer class="topology-evidence" aria-live="polite">
      <span :class="selectedNode.tone">
        <Server v-if="selectedNode.kind === 'system'" :size="15" />
        <Router v-else-if="selectedNode.kind === 'interface'" :size="15" />
        <MonitorUp v-else-if="selectedNode.kind === 'peer'" :size="15" />
        <Cable v-else-if="selectedNode.kind === 'remote'" :size="15" />
        <FolderOpen v-else :size="15" />
      </span>
      <div><strong>{{ selectedNode.label }} · {{ selectedNode.state }}</strong><p>{{ selectedNode.detail }}</p></div>
      <small>{{ selectedNode.evidence }}</small>
    </footer>

  </article>
</template>

<style scoped>
.connect-topology-card {
  display: grid;
  grid-template-rows: auto minmax(205px, 1fr) auto;
  gap: 8px;
  min-width: 0;
  min-height: 350px;
  padding: 15px;
  overflow: hidden;
}

.topology-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.topology-heading > div { min-width: 0; }

.topology-heading h2 {
  display: flex;
  align-items: center;
  gap: 7px;
  margin: 0;
  color: var(--color-text-soft);
  font-size: var(--font-size-section);
}

.topology-heading h2 svg { color: var(--accent); }

.topology-heading > span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: 0 0 auto;
  color: var(--ok);
  font-size: var(--font-size-caption);
  font-weight: 700;
  letter-spacing: 0.07em;
}

.topology-heading > span i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ok);
  box-shadow: 0 0 10px color-mix(in srgb, var(--ok) 68%, transparent);
}

.topology-heading > span.unavailable { color: var(--text-muted); }
.topology-heading > span.unavailable i { background: #71859a; box-shadow: none; }

.topology-canvas {
  position: relative;
  display: grid;
  grid-template-columns: minmax(150px, 1fr) 132px minmax(150px, 1fr);
  grid-template-rows: repeat(2, minmax(88px, 1fr));
  gap: 8px 24px;
  min-height: 0;
  padding: 6px;
  border: 1px solid rgba(var(--glass-rgb), 0.12);
  border-radius: 10px;
  background:
    radial-gradient(circle at 50% 42%, color-mix(in srgb, var(--accent) 15%, transparent), transparent 26%),
    linear-gradient(color-mix(in srgb, var(--accent) 3%, transparent) 1px, transparent 1px),
    linear-gradient(90deg, color-mix(in srgb, var(--accent) 3%, transparent) 1px, transparent 1px),
    color-mix(in srgb, var(--canvas) 26%, transparent);
  background-size: auto, 22px 22px, 22px 22px, auto;
}

.topology-links {
  position: absolute;
  z-index: 0;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  pointer-events: none;
}

.topology-links path {
  fill: none;
  stroke: color-mix(in srgb, var(--accent) 50%, transparent);
  stroke-width: 2;
  vector-effect: non-scaling-stroke;
}

.topology-links path.registered { stroke-dasharray: 5 5; }
.topology-links path.configured { stroke: color-mix(in srgb, var(--ai) 52%, transparent); stroke-dasharray: 2 4; }
.topology-links circle { fill: var(--accent); filter: drop-shadow(0 0 4px color-mix(in srgb, var(--accent) 90%, transparent)); color: var(--accent-ink); }

.topology-branch {
  position: relative;
  z-index: 1;
  min-width: 0;
  padding: 7px;
  overflow: hidden;
  border: 1px solid rgba(var(--glass-rgb), 0.12);
  border-radius: 8px;
  background: var(--field);
}

.interface-branch { grid-column: 1; grid-row: 1; }
.peer-branch { grid-column: 3; grid-row: 1; }
.remote-branch { grid-column: 1; grid-row: 2; }
.share-branch { grid-column: 3; grid-row: 2; }

.topology-branch > header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 5px;
  color: var(--accent);
}

.topology-branch > header strong {
  overflow: hidden;
  color: var(--color-text-soft);
  font-size: var(--font-size-caption);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.topology-branch > header span {
  min-width: 22px;
  padding: 2px 5px;
  border-radius: 999px;
  color: var(--accent);
  background: color-mix(in srgb, var(--accent) 16%, transparent);
  font-size: var(--font-size-caption);
  text-align: center;
}

.topology-branch.unavailable > header,
.topology-branch.unavailable > header strong,
.topology-branch.unavailable > header span { color: #8597a9; }

.topology-branch > p {
  display: grid;
  min-height: 68px;
  margin: 0;
  color: var(--color-text-muted);
  font-size: var(--font-size-caption);
  line-height: var(--line-height-compact);
  text-align: center;
  place-items: center;
}

.topology-node-list {
  display: grid;
  gap: 4px;
  max-height: 54px;
  margin-top: 5px;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
}

.topology-node {
  display: grid;
  grid-template-columns: 22px minmax(0, 1fr);
  align-items: center;
  gap: 5px;
  min-width: 0;
  min-height: 36px;
  padding: 4px 6px;
  border: 1px solid rgba(var(--glass-rgb), 0.12);
  border-radius: 6px;
  color: var(--text-muted);
  background: rgba(var(--glass-rgb), 0.12);
  cursor: pointer;
  text-align: left;
}

.topology-node:hover { border-color: color-mix(in srgb, var(--accent) 42%, transparent); }
.topology-node:focus-visible { outline: 2px solid var(--line-strong); outline-offset: 2px; }
.topology-node.selected { border-color: var(--accent); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 16%, transparent); }
.topology-node.healthy { color: var(--ok); }
.topology-node.inactive { color: #8b9dae; }
.topology-node.warning { color: var(--warn); }
.topology-node.unknown { color: var(--text-muted); }

.topology-node > svg { justify-self: center; }
.topology-node > span { min-width: 0; }
.topology-node strong,
.topology-node small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.topology-node strong { color: var(--color-text-soft); font-size: var(--font-size-caption); }
.topology-node small { margin-top: 1px; color: var(--color-text-muted); font-size: var(--font-size-caption); }

.topology-hub {
  position: relative;
  z-index: 2;
  display: grid;
  grid-column: 2;
  grid-row: 1 / 3;
  align-self: center;
  justify-items: center;
  min-width: 112px;
  min-height: 102px;
  padding: 9px;
  border: 1px solid color-mix(in srgb, var(--accent) 48%, transparent);
  border-radius: 12px;
  color: var(--accent);
  background: linear-gradient(145deg, rgba(var(--glass-rgb), 0.16), rgba(var(--glass-rgb), 0.12));
  box-shadow: 0 0 24px color-mix(in srgb, var(--accent) 10%, transparent);
  cursor: pointer;
}

.topology-hub:hover,
.topology-hub.selected { border-color: var(--accent); box-shadow: 0 0 26px color-mix(in srgb, var(--accent) 22%, transparent); }
.topology-hub:focus-visible { outline: 2px solid var(--line-strong); outline-offset: 3px; }
.topology-hub > span { display: grid; width: 39px; height: 39px; border-radius: 10px; background: color-mix(in srgb, var(--accent) 16%, transparent); place-items: center; }
.topology-hub strong { margin-top: 5px; color: var(--text); font-size: var(--font-size-body); }
.topology-hub small { color: var(--text-soft); font-size: var(--font-size-caption); }

.topology-evidence {
  display: grid;
  grid-template-columns: 30px minmax(0, 1fr) minmax(116px, auto);
  align-items: center;
  gap: 8px;
  min-height: 49px;
  padding: 7px 9px;
  border: 1px solid rgba(var(--glass-rgb), 0.12);
  border-radius: 8px;
  background: rgba(var(--glass-rgb), 0.12);
}

.topology-evidence > span { display: grid; width: 30px; height: 30px; border-radius: 7px; color: var(--text-muted); background: rgba(var(--glass-rgb), 0.11); place-items: center; }
.topology-evidence > span.healthy { color: var(--ok); background: color-mix(in srgb, var(--ok) 15%, transparent); }
.topology-evidence > span.inactive { color: #8b9dae; }
.topology-evidence > span.warning { color: var(--warn); background: color-mix(in srgb, var(--warn) 15%, transparent); }
.topology-evidence div { min-width: 0; }
.topology-evidence strong,
.topology-evidence p { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.topology-evidence strong { color: var(--color-text-soft); font-size: var(--font-size-caption); }
.topology-evidence p { margin: 2px 0 0; color: var(--color-text-muted); font-size: var(--font-size-caption); }
.topology-evidence > small { color: var(--text-muted); font-size: var(--font-size-caption); line-height: var(--line-height-compact); text-align: right; }

.topology-legend { display: flex; align-items: center; flex-wrap: wrap; gap: 3px 10px; min-width: 0; margin-top: 3px; color: var(--color-text-muted); font-size: var(--font-size-caption); line-height: var(--line-height-compact); }
.topology-legend span { display: inline-flex; align-items: center; gap: 5px; min-width: 0; white-space: nowrap; }
.topology-legend i { width: 20px; border-top: 2px solid color-mix(in srgb, var(--accent) 65%, transparent); }
.topology-legend i.dashed { border-top-style: dashed; }
.topology-legend i.configured { border-color: color-mix(in srgb, var(--ai) 72%, transparent); border-top-style: dotted; }

@media (max-width: 1540px) {
  :global(.app-shell.copilot-collapsed .connect-main-grid) { grid-template-columns: minmax(0, 1fr); }
  :global(.app-shell.copilot-collapsed .connect-resource-grid) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 760px) {
  :global(.app-shell.copilot-collapsed .connect-main-grid),
  :global(.app-shell.copilot-collapsed .connect-resource-grid) { grid-template-columns: minmax(0, 1fr); }
  .connect-topology-card { grid-template-rows: auto auto auto; overflow: visible; }
  .topology-heading { align-items: flex-start; flex-direction: column; }
  .topology-heading > span { order: -1; }
  .topology-canvas { grid-template-columns: 1fr; grid-template-rows: auto; gap: 8px; }
  .topology-links { display: none; }
  .interface-branch,
  .peer-branch,
  .remote-branch,
  .share-branch,
  .topology-hub { grid-column: 1; grid-row: auto; width: 100%; }
  .topology-hub { order: -1; }
  .topology-node-list { grid-auto-flow: row; max-height: 144px; overflow-x: hidden; overflow-y: auto; }
  .topology-evidence { grid-template-columns: 30px minmax(0, 1fr); }
  .topology-evidence > small { grid-column: 2; text-align: left; }
  .topology-legend { align-items: flex-start; flex-direction: column; gap: 4px; }
}
</style>
