<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { AlertTriangle, FolderOpen, HardDrive, Plus, RefreshCw, X } from '@lucide/vue'
import { useConnect } from '@/composables/use-connect'
import ConnectPeers from '@/components/ConnectPeers.vue'
import NetworkShareDialog from '@/components/NetworkShareDialog.vue'
import { connectService } from '@/services/connect'
import type { ConnectRemoteConnection } from '@/types/connect'

/*
 * Connect, UI 2.0 final design: the devices, SMB connections and shares this
 * NAS has on record. Only the connections to other computers can be changed. It is not a scan of the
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

const adding = ref(false)
const working = ref(false)
const removing = ref<ConnectRemoteConnection | null>(null)
const result = ref<{ tone: 'ok' | 'bad'; message: string } | null>(null)

function folders(connection: ConnectRemoteConnection): string {
  return `${connection.shares.length} shared ${connection.shares.length === 1 ? 'folder' : 'folders'}`
}

function filesLink(connection: ConnectRemoteConnection): string {
  return `/ui-v2/#/files?path=${encodeURIComponent(`/mnt/${connection.host}`)}`
}

function onConnected(connection: ConnectRemoteConnection): void {
  adding.value = false
  result.value = { tone: 'ok', message: `Connected to ${connection.host}. Its shared folders are in Files.` }
  void refreshConnect(true)
}

async function change(work: () => Promise<void>, done: string): Promise<void> {
  working.value = true
  result.value = null
  try {
    await work()
    result.value = { tone: 'ok', message: done }
  } catch (reason) {
    result.value = { tone: 'bad', message: reason instanceof Error ? reason.message : 'The connection could not be changed.' }
  } finally {
    working.value = false
    removing.value = null
  }
  await refreshConnect(true)
}

const reconnect = (connection: ConnectRemoteConnection) =>
  change(() => connectService.reconnect(connection), `Connected to ${connection.host}.`)
const remove = (connection: ConnectRemoteConnection) =>
  change(() => connectService.removeRemoteConnection(connection), `${connection.host} was removed. Its files were not changed.`)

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
        <p class="ui-hint connect-boundary">These are records this NAS holds: registered devices, connections to other computers and its own shares. It is not a LAN scan, and peer registration does not prove a route.</p>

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
            <div class="ui-card-head"><h2 id="connect-remote-title">Other computers</h2><button class="ui-button" type="button" :disabled="working" @click="adding = true"><Plus :size="14" aria-hidden="true" /> Connect</button></div>
            <p v-if="result" class="ui-banner" :class="result.tone" :role="result.tone === 'bad' ? 'alert' : 'status'">
              <span>{{ result.message }}</span>
              <button class="ui-icon-button" type="button" aria-label="Dismiss" @click="result = null"><X :size="14" aria-hidden="true" /></button>
            </p>
            <ul v-if="filteredConnections.length" class="connect-list connect-computers">
              <li v-for="connection in filteredConnections" :key="connection.id" :data-connection="connection.host">
                <span class="connect-icon"><HardDrive :size="16" aria-hidden="true" /></span>
                <div><strong>{{ connection.host }}<template v-if="connection.port && connection.port !== 445">:{{ connection.port }}</template></strong><small>User {{ connection.username }} · {{ connection.shares.length ? folders(connection) : 'not connected' }}</small></div>
                <span v-if="removing?.id === connection.id" class="connect-computer-actions">
                  <small>Remove? Files there are kept.</small>
                  <button class="ui-button" type="button" :disabled="working" @click="removing = null">Cancel</button>
                  <button class="ui-button danger" type="button" :disabled="working" :aria-label="`Confirm removing ${connection.host}`" @click="remove(connection)">Remove</button>
                </span>
                <span v-else class="connect-computer-actions">
                  <a v-if="connection.shares.length" class="ui-button" :href="filesLink(connection)" :aria-label="`Open ${connection.host} in Files`">Open</a>
                  <button v-else class="ui-button" type="button" :disabled="working" :aria-label="`Connect to ${connection.host} again`" @click="reconnect(connection)">{{ working ? 'Working…' : 'Connect again' }}</button>
                  <button class="ui-button danger" type="button" :disabled="working" :aria-label="`Remove ${connection.host}`" @click="removing = connection">Remove</button>
                </span>
              </li>
            </ul>
            <p v-else class="ui-empty">{{ !snapshot.availability.remoteConnections ? 'Connections were not reported.' : query ? 'No connection matches.' : 'Not connected to another computer yet.' }}</p>
            <p class="ui-hint">Shared folders (SMB) of other computers that open in Files on this NAS.</p>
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
    <NetworkShareDialog v-if="adding" @close="adding = false" @connected="onConnected" />
  </main>
</template>
