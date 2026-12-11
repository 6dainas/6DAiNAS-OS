<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { getCopilotStatus } from '@/services/copilot'
import type { CopilotStatus } from '@/types/copilot'

/*
 * Marketplace, UI 2.0 final design: 6D AI, plans, add-ons and device apps
 * from 6DAiNAS. None of it is on sale yet. The page keeps the design's
 * shape and the design's own figures so the owner can see what is coming,
 * and it is plain about it: every item that cannot be had today says
 * "Planned", no price is set, the limits are marked as able to change, and
 * there is no button that buys.
 * What is real is the Local AI on this NAS, read from its own service.
 * Apps are in the App Store, which is free.
 */

type MarketTab = 'ai' | 'addons' | 'devices' | 'purchases'
const TABS: Array<{ id: MarketTab; name: string }> = [
  { id: 'ai', name: '6D AI' },
  { id: 'addons', name: 'Add-ons' },
  { id: 'devices', name: 'Device apps' },
  { id: 'purchases', name: 'Purchases' },
]
const TAB_IDS = TABS.map((tab) => tab.id)
const activeTab = ref<MarketTab>('ai')

async function onTabKeydown(event: KeyboardEvent): Promise<void> {
  if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return
  event.preventDefault()
  const index = TAB_IDS.indexOf(activeTab.value)
  const next = event.key === 'Home' ? 0 : event.key === 'End' ? TAB_IDS.length - 1
    : (index + (event.key === 'ArrowRight' ? 1 : -1) + TAB_IDS.length) % TAB_IDS.length
  activeTab.value = TAB_IDS[next]
  await nextTick()
  document.getElementById(`market-tab-${TAB_IDS[next]}`)?.focus()
}

/*
 * The plans and add-ons as the final design lays them out. They are a plan,
 * not an offer: none can be bought, no price is set, and the page says the
 * limits can change. "now" is what the owner really has today; "planned" is
 * what the design gives the plan once the hosted service exists.
 */
const PLANS: Array<{ id: string; name: string; current?: boolean; model: string; now?: string[]; planned: string[] }> = [
  {
    id: 'free', name: 'Free', current: true, model: 'Local AI only',
    now: ['6D AI answers from the model on this NAS', 'Every feature of 6DAiNAS-OS'],
    planned: ['About 50 cloud messages to try it', '2 sync devices', '3 users'],
  },
  { id: 'plus', name: 'Plus', model: 'Haiku 5.5', planned: ['About 3,000 messages a month', '5 sync devices', '10 users', 'Remote access relay'] },
  { id: 'pro', name: 'Pro', model: 'Haiku and Sonnet 5.5', planned: ['About 500 Sonnet messages a month', '15 sync devices', '25 users', 'Access levels and sync control'] },
  { id: 'max', name: 'Max', model: 'Adds Opus 5.5', planned: ['About 300 Opus messages a month', 'Unlimited sync devices', 'Unlimited users', 'Priority support'] },
]

const ADDONS: Array<{ name: string; what: string; included?: string }> = [
  { name: 'Access levels pack', what: 'Custom roles, per-folder permissions and guest links that expire.', included: 'Pro and up' },
  { name: 'Sync control', what: 'Selective sync, schedules, bandwidth limits and file version history.', included: 'Pro and up' },
  { name: 'Extra sync devices', what: 'Five more devices that can sync with this NAS.' },
  { name: 'Connect Mail', what: 'Send and receive mail in the built-in mail app through the 6DAiNAS relay.' },
  { name: 'Connect Cloud', what: 'Encrypted off-site copy of the folders you choose, and two-way links to cloud drives.' },
  { name: 'Connect Remote access', what: 'Reach the NAS away from home without opening ports.', included: 'Plus and up' },
]

const PLATFORMS: Array<{ name: string; what: string }> = [
  { name: 'Windows', what: 'Sync folders, mount the NAS as a drive, tray status' },
  { name: 'Linux', what: 'Sync folders, mount the NAS, top-bar indicator' },
  { name: 'Android', what: 'Photo backup, file sync, push notifications' },
  { name: 'iPhone and iPad', what: 'Photo backup, Files app, push notifications' },
]

const status = ref<CopilotStatus | null>(null)
const loading = ref(false)
const error = ref('')

const models = computed(() => status.value?.availableModels ?? [])
const answersWith = computed(() => {
  if (!status.value) return loading.value ? 'Checking…' : 'Not reported'
  if (!status.value.ready) return 'Local AI is not ready'
  return status.value.configuredModel || 'Local AI'
})

function modelSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return ''
  const gigabytes = bytes / (1024 ** 3)
  return gigabytes >= 1 ? `${gigabytes.toFixed(1)} GB` : `${(bytes / (1024 ** 2)).toFixed(0)} MB`
}

const modelLine = (model: CopilotStatus['availableModels'][number]) => [model.parameterSize, modelSize(model.sizeBytes)].filter(Boolean).join(' · ')

async function refresh(): Promise<void> {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    status.value = await getCopilotStatus()
  } catch (reason) {
    status.value = null
    error.value = reason instanceof Error ? reason.message : 'The Local AI service did not answer.'
  } finally {
    loading.value = false
  }
}

onMounted(() => void refresh())
</script>

<template>
  <main class="dashboard-page">
    <div class="market-v2">
      <header class="ui-title">
        <div>
          <h1>Marketplace</h1>
          <p>6D AI, plans and add-ons from 6DAiNAS</p>
        </div>
        <div class="ui-title-actions">
          <span class="ui-pill muted">Nothing is on sale yet</span>
          <a class="ui-button" href="/ui-v2/#/store">Apps are in the App Store</a>
        </div>
      </header>

      <section class="ui-card market-strip" aria-label="Your plan">
        <div class="market-strip-plan">
          <strong>Your plan: Free</strong>
          <span>Everything on this NAS is free to use. There is no account and no payment.</span>
        </div>
        <dl class="ui-kv market-strip-facts">
          <div><dt>6D AI answers with</dt><dd>{{ answersWith }}</dd></div>
        </dl>
        <span class="ui-pill muted">Prices are not set</span>
      </section>

      <div class="ui-tabs" role="tablist" aria-label="Marketplace">
        <button
          v-for="tab in TABS"
          :id="`market-tab-${tab.id}`"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.id"
          :aria-controls="`market-panel-${tab.id}`"
          :tabindex="activeTab === tab.id ? 0 : -1"
          @click="activeTab = tab.id"
          @keydown="onTabKeydown"
        >{{ tab.name }}</button>
      </div>

      <section v-show="activeTab === 'ai'" id="market-panel-ai" role="tabpanel" aria-labelledby="market-tab-ai" class="market-panel" :aria-busy="loading">
        <article class="ui-card" aria-labelledby="market-local-title">
          <div class="ui-card-head"><h2 id="market-local-title">Local AI · runs on this NAS</h2><span class="ui-card-note">free</span></div>
          <p class="ui-hint market-lead">Local models are free, and nothing leaves the NAS.</p>
          <p v-if="error" class="ui-banner bad" role="alert">
            <span>{{ error }}</span>
            <button class="ui-button" type="button" :disabled="loading" @click="refresh">Try again</button>
          </p>
          <dl v-else class="ui-kv">
            <div v-for="model in models" :key="model.name">
              <dt><strong>{{ model.name }}</strong><span v-if="modelLine(model)" class="market-muted">{{ ` · ${modelLine(model)}` }}</span></dt>
              <dd><span class="ui-pill ok">✓ Installed{{ status?.ready && model.name === status.configuredModel ? ' · in use' : '' }}</span></dd>
            </div>
            <div v-if="status && !models.length"><dt>No local model is installed yet</dt><dd><a class="ui-button" href="/ui-v2/#/settings?tab=ai">See its status</a></dd></div>
            <div v-if="!status && loading"><dt>Checking the Local AI service…</dt><dd /></div>
            <div><dt>More local models to choose from</dt><dd><span class="ui-pill muted">Planned</span></dd></div>
          </dl>
        </article>

        <div class="market-section-head">
          <h2>6D AI NAS plan</h2>
          <span>A bigger model than this NAS can run, with more devices and users.</span>
        </div>
        <div class="market-plans">
          <article v-for="plan in PLANS" :key="plan.id" class="ui-card market-plan" :class="{ current: plan.current }" :aria-label="`${plan.name} plan`">
            <div class="market-plan-head">
              <strong>{{ plan.name }}</strong>
              <span v-if="plan.current" class="ui-pill ok">✓ Current</span>
              <span v-else class="ui-pill muted">Planned</span>
            </div>
            <span class="market-price">{{ plan.current ? 'Free' : 'Price not set' }}</span>
            <span class="ui-pill ai">{{ plan.model }}</span>
            <ul v-if="plan.now"><li v-for="point in plan.now" :key="point">{{ point }}</li></ul>
            <!-- On the plan you have, what is not there yet is set apart from what is. -->
            <small v-if="plan.now" class="market-later">When the plans arrive</small>
            <ul :class="{ later: plan.now }"><li v-for="point in plan.planned" :key="point">{{ point }}</li></ul>
          </article>
        </div>
        <div class="market-foot">
          <span>This is the plan, not an offer: the paid plans are not built, and their limits and prices can change before they go on sale. Buying one will not move 6D AI to the cloud by itself: you choose where it runs.</span>
          <a class="ui-button" href="/ui-v2/#/settings?tab=ai">Settings › 6D AI</a>
        </div>
      </section>

      <section v-show="activeTab === 'addons'" id="market-panel-addons" role="tabpanel" aria-labelledby="market-tab-addons" class="market-panel">
        <p class="ui-hint market-lead">Add-ons as planned. None can be added yet, and what each includes can change.</p>
        <div class="market-addons">
          <article v-for="addon in ADDONS" :key="addon.name" class="ui-card market-plan">
            <div class="market-plan-head"><strong>{{ addon.name }}</strong><span class="ui-pill muted">Planned</span></div>
            <p>{{ addon.what }}</p>
            <div class="market-addon-foot">
              <span class="ui-pill" :class="addon.included ? 'ai' : 'muted'">{{ addon.included ? `Included in ${addon.included}` : 'Monthly add-on' }}</span>
              <span class="market-price">Price not set</span>
            </div>
          </article>
        </div>
      </section>

      <section v-show="activeTab === 'devices'" id="market-panel-devices" role="tabpanel" aria-labelledby="market-tab-devices" class="market-panel">
        <div class="market-two">
          <article class="ui-card" aria-labelledby="market-devices-title">
            <div class="ui-card-head"><h2 id="market-devices-title">Devices that sync with this NAS</h2><span class="ui-pill muted">Planned</span></div>
            <p class="ui-hint market-lead">Sync needs the device apps, which are not built. Today a device reaches this NAS over the network, as a shared folder or in the browser.</p>
            <div class="market-actions"><a class="ui-button" href="/ui-v2/#/connect">Open Connect</a></div>
          </article>
          <article class="ui-card" aria-labelledby="market-apps-title">
            <div class="ui-card-head"><h2 id="market-apps-title">Get the apps</h2><span class="ui-card-note">free to install</span></div>
            <dl class="ui-kv">
              <div v-for="platform in PLATFORMS" :key="platform.name">
                <dt><strong>{{ platform.name }}</strong><small>{{ platform.what }}</small></dt>
                <dd><span class="ui-pill muted">Planned</span></dd>
              </div>
            </dl>
          </article>
        </div>
      </section>

      <section v-show="activeTab === 'purchases'" id="market-panel-purchases" role="tabpanel" aria-labelledby="market-tab-purchases" class="market-panel">
        <div class="ui-card market-table-card">
          <table v-if="models.length" class="ui-table">
            <thead><tr><th>Item</th><th>Type</th><th>Status</th></tr></thead>
            <tbody>
              <tr v-for="model in models" :key="model.name">
                <td data-label="Item"><strong>Local AI · {{ model.name }}</strong></td>
                <td data-label="Type">Local model</td>
                <td data-label="Status"><span class="ui-pill ok">✓ Active</span> Free, on this NAS</td>
              </tr>
            </tbody>
          </table>
          <p v-else class="ui-empty">{{ loading ? 'Checking…' : 'Nothing here yet.' }}</p>
        </div>
        <p class="ui-hint">Nothing has been bought, because nothing is on sale. Billing and invoices come with the plans.</p>
      </section>
    </div>
  </main>
</template>
