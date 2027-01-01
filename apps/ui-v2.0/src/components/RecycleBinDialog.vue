<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
import { computed, ref, toRef, watch } from 'vue'
import { AlertTriangle, RotateCcw, Trash2, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { recycleBinService, type RecycleBinResult, type RecycleBinSnapshot, type RecycledFile } from '@/services/recycle-bin'

/*
 * The recycle bin of the shared folders: files that computers on the network
 * deleted. They can be put back where they were, or deleted for good. Files
 * deleted on the Files page itself never come here.
 */

const DELETE_PHRASE = 'DELETE PERMANENTLY'
const KEEP_CHOICES = [7, 14, 30, 90, 365, 0]

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; changed: [] }>()

const snapshot = ref<RecycleBinSnapshot | null>(null)
const selected = ref(new Set<string>())
const query = ref('')
const busy = ref(false)
const failure = ref('')
const notice = ref('')
const confirming = ref<'selected' | 'all' | null>(null)
const phrase = ref('')
const dialog = ref<HTMLElement | null>(null)

const keyOf = (file: RecycledFile): string => `${file.folder}\n${file.path}`
const files = computed(() => snapshot.value?.files ?? [])
const visible = computed(() => {
  const wanted = query.value.trim().toLocaleLowerCase()
  return wanted ? files.value.filter((file) => file.original.toLocaleLowerCase().includes(wanted)) : files.value
})
// Only what can be seen is acted on.
const chosen = computed(() => visible.value.filter((file) => selected.value.has(keyOf(file))))
const allChosen = computed(() => visible.value.length > 0 && chosen.value.length === visible.value.length)
const keepChoices = computed(() => {
  const days = snapshot.value?.retentionDays ?? 30
  return KEEP_CHOICES.includes(days) ? KEEP_CHOICES : [days, ...KEEP_CHOICES]
})
const needsPhrase = computed(() => confirming.value === 'all' || chosen.value.length > 1)
const deleteAllowed = computed(() => !needsPhrase.value || phrase.value === DELETE_PHRASE)

const plural = (count: number): string => count === 1 ? t('1 file') : t('{count} files', { count })
const folderOf = (file: RecycledFile): string => file.original.slice(0, file.original.lastIndexOf('/')) || '/'

function formatBytes(bytes: number): string {
  if (bytes < 1) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  return `${(bytes / 1024 ** index).toFixed(index > 1 ? 1 : 0)} ${units[index]}`
}

function formatDate(value: string): string {
  const time = Date.parse(value)
  return Number.isFinite(time) ? new Intl.DateTimeFormat(dateLocale(), { dateStyle: 'medium', timeStyle: 'short' }).format(time) : '—'
}

function toggle(file: RecycledFile): void {
  const next = new Set(selected.value)
  if (!next.delete(keyOf(file))) next.add(keyOf(file))
  selected.value = next
}

function selectAll(checked: boolean): void {
  selected.value = new Set(checked ? visible.value.map(keyOf) : [])
}

async function load(): Promise<void> {
  snapshot.value = await recycleBinService.list()
  const present = new Set(files.value.map(keyOf))
  selected.value = new Set([...selected.value].filter((key) => present.has(key)))
}

/** Runs one action, then reloads the list whether it worked or not. */
async function run(work: () => Promise<void>, fallback: string): Promise<void> {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  notice.value = ''
  try {
    await work()
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : fallback
  }
  try {
    await load()
  } catch (reason) {
    failure.value ||= reason instanceof Error ? reason.message : t('The recycle bin did not load.')
  } finally {
    busy.value = false
  }
}

function report(results: RecycleBinResult[]): number {
  const failed = results.filter((result) => result.error)
  if (failed.length) failure.value = t('{failed} stayed in the bin. {error}', { failed: plural(failed.length), error: [...new Set(failed.map((result) => result.error))].join(' · ') })
  return results.length - failed.length
}

async function restore(): Promise<void> {
  const wanted = chosen.value
  if (!wanted.length) return
  await run(async () => {
    const results = await recycleBinService.restore(wanted)
    const done = report(results)
    if (!done) return
    const renamed = results.filter((result, index) => result.restored && result.restored !== wanted[index]?.original).length
    notice.value = t('{done} restored.', { done: plural(done) }) + (renamed ? ` ${t('{files} got a new name, because the old name was taken.', { files: plural(renamed) })}` : '')
    emit('changed')
  }, t('The files could not be restored.'))
}

function ask(what: 'selected' | 'all'): void {
  phrase.value = ''
  failure.value = ''
  notice.value = ''
  confirming.value = what
}

async function confirmDelete(): Promise<void> {
  if (!confirming.value || !deleteAllowed.value) return
  const wanted = confirming.value === 'all' ? null : chosen.value
  await run(async () => {
    if (wanted) {
      const done = report(await recycleBinService.deletePermanently(wanted))
      if (done) notice.value = t('{done} deleted for good.', { done: plural(done) })
    } else {
      await recycleBinService.empty()
      notice.value = t('The recycle bin was emptied.')
    }
  }, t('The files could not be deleted.'))
  confirming.value = null
}

async function changeRetention(event: Event): Promise<void> {
  const days = Number((event.target as HTMLSelectElement).value)
  await run(async () => {
    await recycleBinService.setRetention(days)
    notice.value = days ? t('Deleted files are now kept for {days} days. Older ones are removed within the hour.', { days }) : t('Deleted files are now kept until you empty the bin.')
  }, t('The setting was not saved.'))
}

function close(): void {
  if (busy.value) return
  if (confirming.value) confirming.value = null
  else emit('close')
}

watch(() => props.open, (open) => {
  if (!open) return
  snapshot.value = null
  selected.value = new Set()
  query.value = ''
  confirming.value = null
  void run(async () => undefined, '')
}, { immediate: true })

useModalFocus(toRef(props, 'open'), dialog, close, { canClose: () => !busy.value, initialFocus: '[data-modal-initial-focus]' })
</script>

<template>
  <div v-if="open" class="ui-dialog-backdrop" role="presentation" @click.self="close">
    <section ref="dialog" class="ui-dialog fm-bin" role="dialog" aria-modal="true" aria-labelledby="fm-bin-title" tabindex="-1">
      <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" data-modal-initial-focus @click="close"><X :size="16" aria-hidden="true" /></button>

      <template v-if="confirming">
        <h2 id="fm-bin-title">{{ confirming === 'all' ? t('Empty the recycle bin?') : t('Delete {chosen} for good?', { chosen: chosen.length === 1 ? `“${chosen[0].name}”` : plural(chosen.length) }) }}</h2>
        <p>{{ confirming === 'all' ? t('All files in the bin will be deleted ({files}).', { files: plural(snapshot?.total ?? 0) }) : t('The selection will be deleted from the bin.') }} {{ t('This cannot be undone.') }}</p>
        <label v-if="needsPhrase" class="fm-delete-phrase">
          <span>{{ t('Type') }} <b>{{ DELETE_PHRASE }}</b> {{ t('to confirm') }}</span>
          <input v-model="phrase" type="text" autocomplete="off" spellcheck="false" @keydown.enter.prevent="confirmDelete">
        </label>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="busy" @click="confirming = null">{{ t('Cancel') }}</button>
          <button class="ui-button danger solid" type="button" :disabled="busy || !deleteAllowed" @click="confirmDelete">{{ busy ? t('Deleting…') : t('Delete for good') }}</button>
        </div>
      </template>

      <template v-else>
        <h2 id="fm-bin-title">{{ t('Recycle bin') }}</h2>
        <p>{{ t('Files that computers on the network deleted from your shared folders. Files you delete on this page do not come here.') }}</p>
        <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span></p>
        <p v-if="notice" class="ui-banner ok" role="status">{{ notice }}</p>
        <template v-if="snapshot">
          <p v-if="!snapshot.available" class="ui-banner warn" role="status">
            <AlertTriangle :size="15" aria-hidden="true" />
            <span>{{ t('Files deleted over the network are not being kept, because a Samba part is missing on this NAS. Install the package') }} <code>samba-vfs-modules</code>{{ t(', then restart the NAS.') }}</span>
          </p>
          <p v-if="snapshot.incomplete" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('Some shared folders could not be read, so files may be missing from this list.') }}</span></p>
          <div class="fm-bin-bar">
            <input v-model="query" type="search" :aria-label="t('Search the recycle bin')" :placeholder="t('Search by name or folder')">
            <label>
              <span>{{ t('Keep for') }}</span>
              <select :value="snapshot.retentionDays" :disabled="busy" @change="changeRetention">
                <option v-for="days in keepChoices" :key="days" :value="days">{{ days ? t('{days} days', { days }) : t('Until emptied') }}</option>
              </select>
            </label>
          </div>
          <div v-if="!visible.length" class="ui-empty">
            <strong>{{ files.length ? t('Nothing here matches the search') : t('The recycle bin is empty') }}</strong>
          </div>
          <div v-else class="fm-bin-list">
            <table class="fm-table">
              <thead>
                <tr>
                  <th class="fm-check"><input type="checkbox" :aria-label="t('Select all')" :checked="allChosen" @change="selectAll(($event.target as HTMLInputElement).checked)"></th>
                  <th>{{ t('Name') }}</th><th>{{ t('Deleted') }}</th><th class="fm-number">{{ t('Size') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="file in visible" :key="keyOf(file)" :class="{ selected: selected.has(keyOf(file)) }" @click="toggle(file)">
                  <td class="fm-check"><input type="checkbox" :aria-label="t('Select {name}', { name: file.name })" :checked="selected.has(keyOf(file))" @click.stop @change="toggle(file)"></td>
                  <td><span class="fm-name-text">{{ file.name }}</span><small>{{ folderOf(file) }}</small></td>
                  <td>{{ formatDate(file.deletedAt) }}</td>
                  <td class="fm-number">{{ formatBytes(file.size) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="ui-hint">
            {{ t('{total} in the bin, using {totalSize}.', { total: plural(snapshot.total), totalSize: formatBytes(snapshot.totalSize) }) }}
            <template v-if="snapshot.total > files.length">{{ t('Showing the {count} deleted last.', { count: files.length }) }}</template>
            {{ t('A file that was changed or overwritten is not kept here, so this does not replace a backup.') }}
          </p>
        </template>
        <p v-else-if="busy" class="ui-hint" role="status">{{ t('Loading the recycle bin…') }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button danger" type="button" :disabled="busy || !snapshot?.total" @click="ask('all')">{{ t('Empty bin') }}</button>
          <span class="fm-spacer" />
          <button class="ui-button danger" type="button" :disabled="busy || !chosen.length" @click="ask('selected')"><Trash2 :size="14" aria-hidden="true" /> {{ t('Delete for good') }}</button>
          <button class="ui-button primary" type="button" :disabled="busy || !chosen.length" @click="restore"><RotateCcw :size="14" aria-hidden="true" /> {{ chosen.length ? t('Restore {files}', { files: plural(chosen.length) }) : t('Restore') }}</button>
        </div>
      </template>
    </section>
  </div>
</template>
