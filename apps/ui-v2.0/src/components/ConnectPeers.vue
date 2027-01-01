<script setup lang="ts">
import { t } from '@/i18n'
import { computed } from 'vue'
import type { ConnectPeer } from '@/types/connect'

/*
 * The Peers card of the final design: this NAS in the middle, the devices
 * registered with its file service around it. A line is a registration,
 * not a measured route: green and dashed for a device that reports itself
 * online, grey and dotted for one that does not.
 */

const MAX_DRAWN = 8
const CENTER = { x: 200, y: 96 }
const RADIUS = { x: 150, y: 62 }

const props = withDefaults(defineProps<{ peers: ConnectPeer[]; available: boolean; searchQuery?: string }>(), { searchQuery: '' })

const query = computed(() => props.searchQuery.trim().toLocaleLowerCase())
const matching = computed(() => props.peers
  .filter((peer) => !query.value || `${peer.displayName} ${peer.deviceName} ${peer.model} ${peer.operatingSystem} ${peer.client}`.toLocaleLowerCase().includes(query.value))
  .sort((left, right) => Number(right.online === true) - Number(left.online === true) || left.displayName.localeCompare(right.displayName)))
const onlineCount = computed(() => props.peers.filter((peer) => peer.online === true).length)

function shortName(peer: ConnectPeer): string {
  const name = peer.displayName || peer.deviceName || t('Device')
  return name.length > 18 ? `${name.slice(0, 17)}…` : name
}

const nodes = computed(() => {
  const drawn = matching.value.slice(0, MAX_DRAWN)
  const count = drawn.length
  return drawn.map((peer, index) => {
    // an even number sits on the corners, as in the design; an odd one starts at the top
    const angle = (2 * Math.PI * index) / count + (count % 2 === 0 ? Math.PI / count : 0) - Math.PI / 2
    return {
      peer,
      x: CENTER.x + RADIUS.x * Math.cos(angle),
      y: CENTER.y + RADIUS.y * Math.sin(angle),
      online: peer.online === true,
      label: shortName(peer),
      detail: [peer.displayName, peer.model, peer.operatingSystem, peer.online === true ? t('online') : peer.online === false ? t('offline') : t('state not reported')].filter(Boolean).join(' · '),
    }
  })
})
const notDrawn = computed(() => Math.max(0, matching.value.length - MAX_DRAWN))
</script>

<template>
  <section class="ui-card peers-card" aria-labelledby="connect-peers-title">
    <div class="ui-card-head">
      <h2 id="connect-peers-title">{{ t('Peers') }}</h2>
      <span v-if="available" class="ui-pill" :class="onlineCount ? 'ok' : 'muted'">{{ t('{onlineCount} online', { onlineCount }) }}</span>
    </div>

    <p v-if="!available" class="ui-empty">{{ t('Devices were not reported.') }}</p>
    <p v-else-if="!peers.length" class="ui-empty"><strong>{{ t('No device has registered yet') }}</strong><span>{{ t('A device appears here once it has used this NAS\'s file service.') }}</span></p>
    <p v-else-if="!matching.length" class="ui-empty">{{ t('No device matches the search.') }}</p>
    <template v-else>
      <svg class="peers-map" viewBox="0 0 400 192" role="img" :aria-label="matching.length === 1 ? t('1 device registered with this NAS, {onlineCount} online', { onlineCount }) : t('{count} devices registered with this NAS, {onlineCount} online', { count: matching.length, onlineCount })">
        <line v-for="node in nodes" :key="`line-${node.peer.id}`" :x1="CENTER.x" :y1="CENTER.y" :x2="node.x" :y2="node.y" :class="node.online ? 'online' : 'offline'" />
        <circle class="peers-nas" :cx="CENTER.x" :cy="CENTER.y" r="26" />
        <text class="peers-nas-label" :x="CENTER.x" :y="CENTER.y + 4" text-anchor="middle">NAS</text>
        <g v-for="node in nodes" :key="node.peer.id" :class="['peers-node', node.online ? 'online' : 'offline']">
          <title>{{ node.detail }}</title>
          <circle :cx="node.x" :cy="node.y" r="15" />
          <text :x="node.x" :y="node.y + 29" text-anchor="middle">{{ node.label }}</text>
        </g>
      </svg>
      <ul class="sr-only">
        <li v-for="peer in matching" :key="peer.id">{{ peer.displayName }}: {{ peer.online === true ? t('online') : peer.online === false ? t('offline') : t('state not reported') }}</li>
      </ul>
      <p class="peers-legend"><span class="online">{{ t('Online') }}</span><span class="offline">{{ t('Not online') }}</span><span v-if="notDrawn">{{ t('and {notDrawn} more in Devices and shares', { notDrawn }) }}</span></p>
    </template>
  </section>
</template>

<style scoped>
.peers-card { display: flex; flex-direction: column; gap: 6px; padding: 16px; }
.peers-card .ui-card-head { margin-bottom: 0; }
.peers-map { display: block; width: 100%; height: 210px; }
.peers-map line { stroke-width: 1.2; vector-effect: non-scaling-stroke; }
.peers-map line.online { stroke: var(--ok); stroke-dasharray: 5 5; }
.peers-map line.offline { stroke: var(--text-muted); stroke-dasharray: 1 5; opacity: 0.7; }
.peers-nas { fill: var(--field); stroke: var(--accent); stroke-width: 2; vector-effect: non-scaling-stroke; }
.peers-nas-label { fill: var(--text); font-size: 11px; font-weight: 650; }
.peers-node circle { fill: var(--field); stroke-width: 1.4; vector-effect: non-scaling-stroke; }
.peers-node.online circle { stroke: var(--ok); }
.peers-node.offline circle { stroke: var(--text-muted); stroke-dasharray: 2 3; }
.peers-node text { fill: var(--text-soft); font-size: 10px; }
.peers-node.offline text { fill: var(--text-muted); }
.peers-legend { display: flex; flex-wrap: wrap; justify-content: center; gap: 4px 16px; margin: 0; color: var(--text-muted); font-size: var(--font-size-caption); }
.peers-legend span { display: inline-flex; align-items: center; gap: 6px; }
.peers-legend .online::before, .peers-legend .offline::before { content: ''; width: 16px; border-top: 2px dashed var(--ok); }
.peers-legend .offline::before { border-top: 2px dotted var(--text-muted); }
</style>
