<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import {
  AlertTriangle,
  Activity,
  Cable,
  CheckCircle2,
  CircleHelp,
  FolderOpen,
  HardDrive,
  Link2,
  LockKeyhole,
  Network,
  RefreshCw,
  Server,
  ShieldCheck,
  UserPlus,
  Wifi,
} from '@lucide/vue'
import { useConnect } from '@/composables/use-connect'
import ConnectTopology from '@/components/ConnectTopology.vue'

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, refreshing, error, refreshConnect, startConnectPolling, stopConnectPolling } = useConnect()
const query = computed(() => props.searchQuery.trim().toLocaleLowerCase())
const filteredConnections = computed(() => (snapshot.value?.remoteConnections ?? []).filter((connection) => !query.value
  || `${connection.host} ${connection.port ?? ''} ${connection.username}`.toLocaleLowerCase().includes(query.value)))
const filteredShares = computed(() => (snapshot.value?.localShares ?? []).filter((share) => !query.value
  || `${share.name} ${share.anonymous ? 'anonymous guest' : 'authenticated private'}`.toLocaleLowerCase().includes(query.value)))
function formatTime(value?: string): string {
  if (!value || !Number.isFinite(Date.parse(value))) return 'Not reported'
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(Date.parse(value))
}

function sambaLabel(value?: boolean): string {
  return value === true ? 'Running' : value === false ? 'Stopped' : 'Unknown'
}

function availableValue(available: boolean, value: string | number): string | number {
  return available ? value : '—'
}

onMounted(startConnectPolling)
onBeforeUnmount(stopConnectPolling)
</script>

<template>
  <main class="dashboard-page connect-page">
    <div v-if="snapshot" class="connect-content">
      <header class="connect-heading">
        <div><p>LOCAL CONNECTION CONSOLE</p><h1><Network :size="24" /> 6D AI Connect</h1><span>Live, read-only visibility into file peers and SMB resources known to this NAS.</span></div>
        <button type="button" :disabled="refreshing" @click="refreshConnect(true)"><RefreshCw :size="15" :class="{ spinning: refreshing }" /> Refresh</button>
      </header>

      <div class="connect-boundary"><ShieldCheck :size="15" /><span>Observation mode: topology uses local interface, registered peer, remote SMB configuration and local share records. It is not a LAN scan; peer registration does not prove a route, and configuration does not prove an active mount.</span></div>
      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>

      <section class="connect-summary-grid" aria-label="Connection summary">
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.peers }"><span class="tone-green"><Wifi :size="21" /></span><div><small>Online File Peers</small><strong>{{ availableValue(snapshot.availability.peers, snapshot.onlinePeerCount) }}</strong><p>{{ snapshot.availability.peers ? `of ${snapshot.peers.length} known peers` : 'Peer data unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.remoteConnections }"><span class="tone-blue"><Cable :size="21" /></span><div><small>Remote SMB Configs</small><strong>{{ availableValue(snapshot.availability.remoteConnections, snapshot.remoteConnections.length) }}</strong><p>{{ snapshot.availability.remoteConnections ? 'Configuration records only' : 'Configuration unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.localShares }"><span class="tone-violet"><FolderOpen :size="21" /></span><div><small>Local Shares</small><strong>{{ availableValue(snapshot.availability.localShares, snapshot.localShares.length) }}</strong><p>{{ snapshot.availability.localShares ? `${snapshot.anonymousShareCount} permit guest access` : 'Share data unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !snapshot.availability.sambaRuntime }"><span class="tone-amber"><Server :size="21" /></span><div><small>SMB Runtime</small><strong>{{ snapshot.availability.sambaRuntime ? sambaLabel(snapshot.sambaRunning) : 'Unavailable' }}</strong><p>{{ snapshot.availability.sambaRuntime ? 'Core service observation' : 'Runtime unavailable' }}</p></div></article>
        <article class="dashboard-card unavailable"><span class="tone-cyan"><Activity :size="21" /></span><div><small>Connection Events</small><strong>—</strong><p>{{ snapshot.availability.eventStore ? 'Unsupported by local-storage feed' : 'Event store unavailable' }}</p></div></article>
      </section>

      <section class="connect-main-grid">
        <ConnectTopology
          :interfaces="snapshot.interfaces"
          :peers="snapshot.peers"
          :remote-connections="snapshot.remoteConnections"
          :shares="snapshot.localShares"
          :interface-available="snapshot.availability.interfaces"
          :peer-available="snapshot.availability.peers"
          :remote-available="snapshot.availability.remoteConnections"
          :share-available="snapshot.availability.localShares"
          :samba-running="snapshot.sambaRunning"
          :search-query="searchQuery"
        />

        <aside class="connect-capability-card dashboard-card">
          <div class="card-heading-row"><div><h2>Capability Boundary</h2><p>What the current OS can verify.</p></div><span>EXPLICIT</span></div>
          <ul><li v-for="capability in snapshot.capabilities" :key="capability.id" :class="capability.state"><CheckCircle2 v-if="capability.state === 'observed'" :size="15" /><CircleHelp v-else :size="15" /><span><strong>{{ capability.label }}</strong>{{ capability.description }}</span></li></ul>
        </aside>
      </section>

      <section class="connect-resource-grid">
        <article class="dashboard-card connect-resource-card">
          <div class="card-heading-row"><div><h2>Remote SMB Configurations</h2><p>Sanitized connection records; mount activity is not reported.</p></div><span>{{ snapshot.availability.remoteConnections ? `${filteredConnections.length} SHOWN` : 'UNAVAILABLE' }}</span></div>
          <ul v-if="filteredConnections.length"><li v-for="connection in filteredConnections" :key="connection.id"><span><HardDrive :size="17" /></span><div><strong>{{ connection.host }}<template v-if="connection.port">:{{ connection.port }}</template></strong><p>User {{ connection.username }} · record #{{ connection.id }}</p></div><em>Configured</em></li></ul>
          <div v-else class="connect-empty compact" :class="{ unavailable: !snapshot.availability.remoteConnections }"><Cable :size="22" /><strong>{{ snapshot.availability.remoteConnections ? 'No matching remote configurations' : 'Remote configuration unavailable' }}</strong><span>{{ snapshot.availability.remoteConnections ? 'No SMB connection records are currently visible.' : 'The remote SMB configuration service could not be read.' }}</span></div>
        </article>

        <article class="dashboard-card connect-resource-card">
          <div class="card-heading-row"><div><h2>Local SMB Shares</h2><p>Safe display names; absolute share paths remain private.</p></div><span>{{ snapshot.availability.localShares ? `${filteredShares.length} SHOWN` : 'UNAVAILABLE' }}</span></div>
          <ul v-if="filteredShares.length"><li v-for="share in filteredShares" :key="share.id"><span><FolderOpen :size="17" /></span><div><strong>{{ share.name }}</strong><p>Share #{{ share.id }} · {{ share.anonymous === true ? 'guest access configured' : share.anonymous === false ? 'authentication required' : 'access mode not reported' }}</p></div><em :class="{ warning: share.anonymous === true }">{{ share.anonymous === true ? 'Anonymous' : share.anonymous === false ? 'Private' : 'Unknown' }}</em></li></ul>
          <div v-else class="connect-empty compact" :class="{ unavailable: !snapshot.availability.localShares }"><FolderOpen :size="22" /><strong>{{ snapshot.availability.localShares ? 'No matching local shares' : 'Local shares unavailable' }}</strong><span>{{ snapshot.availability.localShares ? 'No SMB share records are currently visible.' : 'The local SMB share service could not be read.' }}</span></div>
        </article>

        <article class="dashboard-card connect-events-card">
          <div class="card-heading-row"><div><h2>Connection Events</h2><p>The legacy stored-event endpoint subscribes only to local-storage events.</p></div><span>{{ snapshot.availability.eventStore ? 'UNSUPPORTED' : 'UNAVAILABLE' }}</span></div>
          <div class="connect-empty compact unavailable"><Link2 :size="22" /><strong>{{ snapshot.availability.eventStore ? 'Connection telemetry unsupported' : 'Stored-event feed unavailable' }}</strong><span>{{ snapshot.availability.eventStore ? 'This endpoint cannot prove peer, share, sync or transfer activity.' : 'The limited stored-event feed could not be read.' }}</span></div>
        </article>
      </section>

      <section class="dashboard-card connect-operations-card">
        <div><p>FUTURE CONNECTION OPERATIONS</p><h2>Write controls remain gated</h2><span>The current mockup actions need narrowly scoped authorization, validation, audit history and revocation contracts before they can be production controls.</span></div>
        <section><button type="button" disabled><UserPlus :size="14" /> Invite user</button><button type="button" disabled><Link2 :size="14" /> Create secure link</button><button type="button" disabled><Network :size="14" /> Configure tunnel</button><button type="button" disabled><LockKeyhole :size="14" /> Revoke remote session</button></section>
      </section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>Connection console unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshConnect()">Try again</button></div>
    <div v-else class="dashboard-loading" role="status">Loading connection observations…</div>
  </main>
</template>
