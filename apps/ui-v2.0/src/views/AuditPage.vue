<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { AlertTriangle, RefreshCw } from '@lucide/vue'
import { ApiError } from '@/services/http'
import { auditService, type AuditEntry, type AuditFilter } from '@/services/audit'
import { AUDIT_GROUPS, AUDIT_RESULTS, auditAction, auditTime, auditUser } from '@/utils/audit'

/*
 * The audit log: sign-ins and changes to the NAS, newest first. The NAS lets
 * only administrators read it, and nobody change it.
 */

const filter = reactive<AuditFilter>({ action: '', result: '' })
const entries = ref<AuditEntry[]>([])
const more = ref(false)
const retentionDays = ref(0)
const loaded = ref(false)
const loading = ref(false)
const error = ref('')
const forbidden = ref(false)
// Only the newest request may fill the list: a filter can change while one is under way.
let latest = 0

async function load(older = false): Promise<void> {
  const request = ++latest
  loading.value = true
  error.value = ''
  try {
    const page = await auditService.getPage({ ...filter }, older ? entries.value.at(-1)?.id : '')
    if (request !== latest) return
    entries.value = older ? [...entries.value, ...page.data] : page.data
    more.value = page.more
    retentionDays.value = page.retention_days
    loaded.value = true
  } catch (reason) {
    if (request !== latest) return
    forbidden.value = reason instanceof ApiError && reason.status === 403
    error.value = forbidden.value
      ? 'Only an administrator can read the audit log.'
      : reason instanceof Error ? reason.message : 'The audit log could not be loaded.'
  } finally {
    if (request === latest) loading.value = false
  }
}

watch(filter, () => load())
onMounted(() => load())
</script>

<template>
  <main class="dashboard-page">
    <div v-if="loaded" class="audit-v2">
      <header class="ui-title">
        <div>
          <h1>Audit log</h1>
          <p>Sign-ins and changes, newest first. Kept for {{ retentionDays }} days.</p>
        </div>
        <div class="ui-title-actions">
          <button class="ui-button" type="button" :disabled="loading" @click="load()"><RefreshCw :size="14" :class="{ spinning: loading }" aria-hidden="true" /> Refresh</button>
        </div>
      </header>

      <p v-if="error" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ error }}</p>

      <div class="log-toolbar">
        <label class="log-lines">
          Show
          <select v-model="filter.action">
            <option v-for="group in AUDIT_GROUPS" :key="group.id" :value="group.id">{{ group.name }}</option>
          </select>
        </label>
        <label class="log-lines">
          Result
          <select v-model="filter.result">
            <option value="">Any</option>
            <option v-for="(result, id) in AUDIT_RESULTS" :key="id" :value="id">{{ result.name }}</option>
          </select>
        </label>
      </div>

      <div v-if="entries.length" class="ui-card audit-card">
        <table class="ui-table audit-table">
          <caption class="sr-only">Audit log entries, newest first</caption>
          <thead>
            <tr><th scope="col">Time</th><th scope="col">User</th><th scope="col">Action</th><th scope="col">Target</th><th scope="col">Address</th><th scope="col">Result</th></tr>
          </thead>
          <tbody>
            <tr v-for="entry in entries" :key="entry.id">
              <td data-label="Time"><time :datetime="entry.time">{{ auditTime(entry) }}</time></td>
              <td data-label="User">{{ auditUser(entry) }}</td>
              <td data-label="Action">{{ auditAction(entry) }}</td>
              <td data-label="Target" class="audit-target">{{ entry.target || '–' }}</td>
              <td data-label="Address">{{ entry.address || '–' }}</td>
              <td data-label="Result"><span class="ui-pill" :class="AUDIT_RESULTS[entry.result]?.tone">{{ AUDIT_RESULTS[entry.result]?.name ?? entry.result }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else class="ui-card ui-empty">
        <strong>{{ filter.action || filter.result ? 'No entries match these filters' : 'Nothing recorded yet' }}</strong>
        <span>{{ filter.action || filter.result ? 'Choose other actions or another result.' : 'Sign-ins and changes show up here from now on.' }}</span>
      </div>
      <div v-if="more" class="audit-more">
        <button class="ui-button" type="button" :disabled="loading" @click="load(true)">{{ loading ? 'Loading…' : 'Show older entries' }}</button>
      </div>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ forbidden ? 'Administrators only' : 'The audit log did not load' }}</h1>
      <p>{{ error }}</p>
      <button v-if="!forbidden" class="ui-button primary" type="button" @click="load()">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading the audit log…</div>
  </main>
</template>
