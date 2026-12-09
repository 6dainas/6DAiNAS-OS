<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, FolderOpen, HardDrive, RefreshCw } from '@lucide/vue'
import { useConnect } from '@/composables/use-connect'
import ConnectPeers from '@/components/ConnectPeers.vue'

/*
 * Connect, UI 2.0 final design. Read only: the devices, saved SMB
 * connections and shares this NAS has on record. It is not a scan of the
 * network, and the page keeps saying what a record does and does not prove.
 */

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, refreshing, error, refreshConnect, startConnectPolling, stopConnectPolling } = useConnect()
/** The first tab is the design's page. What the NAS has on record about devices and SMB is the second. */
const tab = ref<'peers' | 'records'>('peers')
const query = computed(() => props.searchQuery.trim().toLocaleLowerCase())
const filteredConnections = computed(() => (snapshot.value?.remoteConnections ?? []).filter((connection) => !query.value
  || `${connection.host} ${connection.port ?? ''} ${connection.username}`.toLocaleLowerCase().includes(query.value)))
const filteredShares = computed(() => (snapshot.value?.localShares ?? []).filter((share) => !query.value
  || `${share.name} ${share.anonymous ? 'anonymous guest' : 'authenticated private'}`.toLocaleLowerCase().includes(query.value)))
const filteredPeers = computed(() => (snapshot.value?.peers ?? []).filter((peer) => !query.value
  || `${peer.displayName} ${peer.deviceName} ${peer.model} ${peer.operatingSystem} ${peer.client}`.toLocaleLowerCase().includes(query.value)))

function lastSeen(value?: string): string {
  if (!value || !Number.isFinite(Date.parse(value))) return 'Not reported'
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(Date.parse(value))
}

function sambaLabel(value?: boolean): string {
  return value === true ? 'Running' : value === false ? 'Stopped' : 'Unknown'
}

const summary = computed(() => {
  const current = snapshot.value
  if (!current) return ''
  const parts: string[] = []
  if (current.availability.peers) parts.push(`${current.onlinePeerCount} of ${current.peers.length} ${current.peers.length === 1 ? 'device' : 'devices'} online`)
  if (current.availability.localShares) parts.push(`${current.localShares.length} ${current.localShares.length === 1 ? 'share' : 'shares'}`)
  if (current.availability.sambaRuntime) parts.push(`SMB ${sambaLabel(current.sambaRunning).toLocaleLowerCase()}`)
  return parts.join(' · ') || 'Devices and shares were not reported'
})

onMounted(startConnectPolling)
onBeforeUnmount(stopConnectPolling)
</script>

<template>
  <main class="dashboard-page">
    <div v-if="snapshot" class="connect-v2">
      <header class="ui-title">
        <div>
          <h1>Connect</h1>
          <p>{{ summary }}</p>
        </div>
        <div class="ui-title-actions">
          <span v-if="snapshot.anonymousShareCount" class="ui-pill warn">▲ {{ snapshot.anonymousShareCount }} open to guests</span>
          <span class="ui-pill muted" title="Remote access, pairing and tunnels cannot be set up from here yet">Read only</span>
          <button class="ui-button" type="button" :disabled="refreshing" @click="refreshConnect(true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" aria-hidden="true" /> Refresh</button>
        </div>
      </header>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>

      <div class="ui-tabs" role="tablist" aria-label="Connect">
        <button id="connect-tab-peers" type="button" role="tab" :aria-selected="tab === 'peers'" aria-controls="connect-panel-peers" @click="tab = 'peers'">Peers</button>
        <button id="connect-tab-records" type="button" role="tab" :aria-selected="tab === 'records'" aria-controls="connect-panel-records" @click="tab = 'records'">Devices and shares</button>
      </div>

      <section v-show="tab === 'peers'" id="connect-panel-peers" class="connect-panel" role="tabpanel" aria-labelledby="connect-tab-peers">
        <ConnectPeers :peers="snapshot.peers" :available="snapshot.availability.peers" :search-query="searchQuery" />

        <div class="connect-pair">
          <section class="ui-card connect-card" aria-labelledby="connect-remote-access-title">
            <div class="ui-card-head"><h2 id="connect-remote-access-title">Remote access</h2></div>
            <dl class="connect-kv">
              <div><dt>Relay</dt><dd><span class="ui-pill muted">Planned</span></dd></div>
              <div><dt>Direct P2P when possible</dt><dd><span class="ui-pill muted">Planned</span></dd></div>
            </dl>
            <p class="ui-hint">Reaching this NAS from outside your network is not built yet. Mail, cloud copy and more devices will be add-ons in <a class="ui-button" href="/ui-v2/#/marketplace">Marketplace</a></p>
          </section>

          <section class="ui-card connect-card" aria-labelledby="connect-pair-title">
            <div class="ui-card-head"><h2 id="connect-pair-title">Pair a device</h2><span class="ui-pill muted">Planned</span></div>
            <p class="ui-hint">Pairing a phone or tablet by scanning a code is not built yet, so no code is shown. A device that already uses this NAS's file service appears under Peers.</p>
          </section>
        </div>

        <section class="ui-card connect-card" aria-labelledby="connect-address-title">
          <div class="ui-card-head"><h2 id="connect-address-title">Your own address</h2><span class="connect-head-note">not built yet</span></div>
          <dl class="connect-kv">
            <div><dt>Custom domain</dt><dd><span class="ui-pill muted">Planned</span></dd></div>
            <div><dt>Cloudflare Tunnel</dt><dd><span class="ui-pill muted">Planned</span></dd></div>
          </dl>
        </section>
      </section>

      <section v-show="tab === 'records'" id="connect-panel-records" class="connect-panel" role="tabpanel" aria-labelledby="connect-tab-records">
        <p class="ui-hint connect-boundary">These are records this NAS holds: registered devices, saved SMB connections and its own shares. It is not a LAN scan; peer registration does not prove a route, and configuration does not prove an active mount.</p>

        <section class="ui-card connect-card" aria-labelledby="connect-devices-title">
          <div class="ui-card-head"><h2 id="connect-devices-title">Devices</h2><span v-if="snapshot.availability.peers" class="ui-pill muted">{{ filteredPeers.length }} shown</span></div>
          <table v-if="filteredPeers.length" class="ui-table">
            <thead><tr><th scope="col">Device</th><th scope="col">Model</th><th scope="col">System</th><th scope="col">State</th><th scope="col">Last seen</th></tr></thead>
            <tbody>
              <tr v-for="peer in filteredPeers" :key="peer.id">
                <th scope="row" data-label="Device"><span class="connect-two"><strong>{{ peer.displayName }}</strong><small>{{ peer.deviceName }}</small></span></th>
                <td data-label="Model">{{ peer.model || 'Not reported' }}</td>
                <td data-label="System">{{ [peer.operatingSystem, peer.client].filter(Boolean).join(' · ') || 'Not reported' }}</td>
                <td data-label="State"><span class="ui-pill" :class="peer.online === true ? 'ok' : 'muted'">{{ peer.online === true ? '✓ Online' : peer.online === false ? '■ Offline' : 'Not reported' }}</span></td>
                <td data-label="Last seen">{{ lastSeen(peer.updatedAt) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else class="ui-empty">{{ snapshot.availability.peers ? 'No device matches.' : 'Devices were not reported.' }}</p>
        </section>

        <div class="connect-columns">
          <section class="ui-card connect-card" aria-labelledby="connect-remote-title">
            <div class="ui-card-head"><h2 id="connect-remote-title">Saved SMB connections</h2><span v-if="snapshot.availability.remoteConnections" class="ui-pill muted">{{ filteredConnections.length }} shown</span></div>
            <ul v-if="filteredConnections.length" class="connect-list">
              <li v-for="connection in filteredConnections" :key="connection.id">
                <span class="connect-icon"><HardDrive :size="16" aria-hidden="true" /></span>
                <div><strong>{{ connection.host }}<template v-if="connection.port">:{{ connection.port }}</template></strong><small>User {{ connection.username }} · record #{{ connection.id }}</small></div>
                <span class="ui-pill muted">Saved</span>
              </li>
            </ul>
            <p v-else class="ui-empty">{{ snapshot.availability.remoteConnections ? 'No saved SMB connection matches.' : 'Saved connections were not reported.' }}</p>
            <p class="ui-hint">A saved connection is a record. Whether it is mounted right now is not reported.</p>
          </section>

          <section class="ui-card connect-card" aria-labelledby="connect-shares-title">
            <div class="ui-card-head"><h2 id="connect-shares-title">Shares on this NAS</h2><span v-if="snapshot.availability.localShares" class="ui-pill muted">{{ filteredShares.length }} shown</span></div>
            <ul v-if="filteredShares.length" class="connect-list">
              <li v-for="share in filteredShares" :key="share.id">
                <span class="connect-icon"><FolderOpen :size="16" aria-hidden="true" /></span>
                <div><strong>{{ share.name }}</strong><small>Share #{{ share.id }} · {{ share.anonymous === true ? 'guest access configured' : share.anonymous === false ? 'authentication required' : 'access mode not reported' }}</small></div>
                <span class="ui-pill" :class="share.anonymous === true ? 'warn' : share.anonymous === false ? 'ok' : 'muted'">{{ share.anonymous === true ? '▲ Anonymous' : share.anonymous === false ? '✓ Private' : 'Unknown' }}</span>
              </li>
            </ul>
            <p v-else class="ui-empty">{{ snapshot.availability.localShares ? 'No share matches.' : 'Shares were not reported.' }}</p>
            <p class="ui-hint">Names only. The folder each share points to stays private.</p>
          </section>

          <section class="ui-card connect-card connect-capability-card" aria-labelledby="connect-verify-title">
            <div class="ui-card-head"><h2 id="connect-verify-title">What this page can verify</h2></div>
            <ul class="connect-list">
              <li v-for="capability in snapshot.capabilities" :key="capability.id" :class="capability.state">
                <span class="note-mark" :class="capability.state === 'observed' ? 'ok' : 'muted'" :title="capability.state === 'observed' ? 'Observed' : 'Not reported'" aria-hidden="true">{{ capability.state === 'observed' ? '✓' : '?' }}</span>
                <div><strong>{{ capability.label }}</strong><small>{{ capability.description }}</small></div>
              </li>
            </ul>
            <p class="ui-hint">Connection telemetry unsupported: the NAS records no history of who connected, synced or transferred, so none is shown.</p>
          </section>
        </div>
      </section>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>Connect did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshConnect()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading what this NAS has on record…</div>
  </main>
</template>
