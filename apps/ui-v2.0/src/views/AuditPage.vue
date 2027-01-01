<script setup lang="ts">
import { t } from '@/i18n'
import { onMounted, reactive, ref, watch } from 'vue'
import AdminPage from '@/components/AdminPage.vue'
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
    error.value = reason instanceof ApiError && reason.status === 403
      ? t('Only an administrator can read the audit log.')
      : reason instanceof Error ? reason.message : t('The audit log could not be loaded.')
  } finally {
    if (request === latest) loading.value = false
  }
}

watch(filter, () => load())
onMounted(() => load())
</script>

<template>
  <AdminPage
    :title="t('Audit log')"
    :about="t('Sign-ins and changes, newest first. Kept for {retentionDays} days.', { retentionDays })"
    path="/admin/audit"
    :loaded="loaded"
    :loading="loading"
    :error="error"
    @refresh="load()"
  >
    <div class="log-toolbar">
      <label class="log-lines">
        {{ t('Show') }}
        <select v-model="filter.action">
          <option v-for="group in AUDIT_GROUPS" :key="group.id" :value="group.id">{{ group.name }}</option>
        </select>
      </label>
      <label class="log-lines">
        {{ t('Result') }}
        <select v-model="filter.result">
          <option value="">{{ t('Any') }}</option>
          <option v-for="(result, id) in AUDIT_RESULTS" :key="id" :value="id">{{ result.name }}</option>
        </select>
      </label>
    </div>

    <div v-if="entries.length" class="ui-card audit-card">
      <table class="ui-table audit-table">
        <caption class="sr-only">{{ t('Audit log entries, newest first') }}</caption>
        <thead>
          <tr><th scope="col">{{ t('Time') }}</th><th scope="col">{{ t('User') }}</th><th scope="col">{{ t('Action') }}</th><th scope="col">{{ t('Target') }}</th><th scope="col">{{ t('Address') }}</th><th scope="col">{{ t('Result') }}</th></tr>
        </thead>
        <tbody>
          <tr v-for="entry in entries" :key="entry.id">
            <td :data-label="t('Time')"><time :datetime="entry.time">{{ auditTime(entry) }}</time></td>
            <td :data-label="t('User')">{{ auditUser(entry) }}</td>
            <td :data-label="t('Action')">{{ auditAction(entry) }}</td>
            <td :data-label="t('Target')" class="audit-target">{{ entry.target || '–' }}</td>
            <td :data-label="t('Address')">{{ entry.address || '–' }}</td>
            <td :data-label="t('Result')"><span class="ui-pill" :class="AUDIT_RESULTS[entry.result]?.tone">{{ AUDIT_RESULTS[entry.result]?.name ?? entry.result }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="ui-card ui-empty">
      <strong>{{ filter.action || filter.result ? t('No entries match these filters') : t('Nothing recorded yet') }}</strong>
      <span>{{ filter.action || filter.result ? t('Choose other actions or another result.') : t('Sign-ins and changes show up here from now on.') }}</span>
    </div>
    <div v-if="more" class="audit-more">
      <button class="ui-button" type="button" :disabled="loading" @click="load(true)">{{ loading ? t('Loading…') : t('Show older entries') }}</button>
    </div>
  </AdminPage>
</template>
