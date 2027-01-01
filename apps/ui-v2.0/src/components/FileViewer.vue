<script setup lang="ts">
import { t } from '@/i18n'
import { computed, defineAsyncComponent, inject, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { routerKey } from 'vue-router'
import { AlertTriangle, ArrowDownToLine, ChevronLeft, ChevronRight, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { filesService, mediaUrl } from '@/services/files'
import { ApiError } from '@/services/http'
import type { FileEntry } from '@/types/files'
import { ISOLATED_SANDBOX } from '@/utils/isolated-page'
import { lineEndingOf, sizeLimits, viewerFor, type LineEnding, type ViewerKind } from '@/utils/open-file'
import type { Sheet } from '@/utils/office'

/*
 * Opens one file over the Files page: pictures, video, sound, PDF and Office
 * files to look at, text and Markdown to edit.
 *
 * What is in a file is never trusted. Pictures go in an <img>, where an SVG
 * can't run scripts. HTML and other code opens as text. Word, PowerPoint and
 * Markdown become a page in a sandboxed iframe (utils/isolated-page.ts), and
 * Excel values and text are set as plain text.
 */

const PdfPages = defineAsyncComponent(() => import('@/components/PdfPages.vue'))

const props = defineProps<{ entry: FileEntry | null; siblings: FileEntry[] }>()
const emit = defineEmits<{ open: [entry: FileEntry]; close: []; saved: [] }>()

const open = computed(() => props.entry !== null)
const dialog = ref<HTMLElement | null>(null)
const kind = ref<ViewerKind>('none')
const loading = ref(false)
const problem = ref('')
const failure = ref('')
const downloading = ref(false)

const source = ref('')
const pdf = shallowRef<ArrayBuffer | null>(null)
const page = ref('')
const sheets = shallowRef<Sheet[]>([])
const sheetIndex = ref(0)

const text = ref('')
const savedText = ref('')
const version = ref('')
const lineEnding = ref<LineEnding>('\n')
const preview = ref(false)
const saving = ref(false)
const conflict = ref(false)
const confirming = ref(false)
const savedNotice = ref(false)
// Set when the unsaved changes stopped a page change, so Discard can finish it.
let afterDiscard: (() => void) | null = null
let request = 0

const isText = computed(() => (kind.value === 'text' || kind.value === 'markdown') && !problem.value && !loading.value)
const dirty = computed(() => open.value && isText.value && text.value !== savedText.value)
const sheet = computed(() => sheets.value[sheetIndex.value])
const pictures = computed(() => (kind.value === 'image' ? props.siblings.filter((item) => !item.isDirectory && viewerFor(item.name) === 'image') : []))
const pictureIndex = computed(() => pictures.value.findIndex((item) => item.path === props.entry?.path))

async function load(entry: FileEntry, as: ViewerKind = viewerFor(entry.name)): Promise<void> {
  const current = ++request
  kind.value = as
  problem.value = ''
  failure.value = ''
  source.value = ''
  pdf.value = null
  page.value = ''
  sheets.value = []
  sheetIndex.value = 0
  text.value = savedText.value = version.value = ''
  preview.value = false
  conflict.value = confirming.value = savedNotice.value = false
  afterDiscard = null
  loading.value = false
  if (as === 'none') {
    problem.value = t('This type of file can’t be shown in the browser.')
    return
  }
  if (as === 'image' || as === 'video' || as === 'audio') {
    source.value = mediaUrl(entry)
    return
  }
  if (entry.size > (sizeLimits[as] ?? Infinity)) {
    problem.value = t('This file is too large to open in the browser.')
    return
  }
  loading.value = true
  try {
    if (as === 'text' || as === 'markdown') {
      const file = await filesService.readText(entry)
      if (current !== request) return
      lineEnding.value = lineEndingOf(file.content)
      text.value = savedText.value = file.content.replace(/\r\n?/g, '\n')
      version.value = file.version
    } else {
      const data = await filesService.readBytes(entry)
      if (current !== request) return
      if (as === 'pdf') {
        pdf.value = data
        return // PdfPages says when the first page is there.
      }
      const office = await import('@/utils/office')
      if (as === 'sheet') {
        const read = await office.readWorkbook(data)
        if (current === request) sheets.value = read
      } else {
        const made = as === 'word' ? await office.wordPage(data) : await office.slidesPage(data)
        if (current === request) page.value = made
      }
    }
  } catch (reason) {
    if (current === request) problem.value = reason instanceof Error ? reason.message : t('The file did not open.')
  }
  if (current === request) loading.value = false
}

async function save(overwrite = false): Promise<boolean> {
  const entry = props.entry
  if (!entry || saving.value || lineEnding.value === 'mixed' || !isText.value) return false
  saving.value = true
  failure.value = ''
  savedNotice.value = false
  const current = request
  const sent = text.value
  try {
    if (overwrite) version.value = (await filesService.readText(entry)).version
    const next = await filesService.saveText(entry, lineEnding.value === '\r\n' ? sent.replace(/\n/g, '\r\n') : sent, version.value)
    emit('saved')
    if (current !== request) return false
    version.value = next
    savedText.value = sent
    conflict.value = false
    savedNotice.value = true
    return true
  } catch (reason) {
    if (current !== request) return false
    if (reason instanceof ApiError && reason.status === 409) conflict.value = true
    else failure.value = t('Not saved. {message}', { message: reason instanceof Error ? reason.message : t('Try again.') })
    confirming.value = false
    return false
  } finally {
    saving.value = false
  }
}

async function togglePreview(): Promise<void> {
  if (!preview.value) page.value = (await import('@/utils/markdown')).markdownPage(text.value)
  preview.value = !preview.value
}

function close(): void {
  if (saving.value) return
  if (dirty.value) confirming.value = !confirming.value
  else emit('close')
}

function discard(): void {
  const next = afterDiscard
  savedText.value = text.value
  emit('close')
  next?.()
}

async function saveAndClose(): Promise<void> {
  const next = afterDiscard
  // Something typed while the save ran keeps the file open.
  if (await save() && !dirty.value) {
    emit('close')
    next?.()
  } else confirming.value = false
}

async function download(): Promise<void> {
  if (!props.entry || downloading.value) return
  downloading.value = true
  failure.value = ''
  try {
    const { blob, filename } = await filesService.download([props.entry])
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1_000)
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : t('The download failed.')
  } finally {
    downloading.value = false
  }
}

function step(delta: number): void {
  const next = pictures.value[pictureIndex.value + delta]
  if (next) emit('open', next)
}

function onKeydown(event: KeyboardEvent): void {
  // The list behind the dialog has its own keys for these.
  event.stopPropagation()
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    if (dirty.value) void save()
  } else if (kind.value === 'image' && event.key === 'ArrowLeft') step(-1)
  else if (kind.value === 'image' && event.key === 'ArrowRight') step(1)
}

function beforeUnload(event: BeforeUnloadEvent): void {
  if (dirty.value) event.preventDefault()
}

const router = inject(routerKey, null)
const removeGuard = router?.beforeEach((to) => {
  if (!dirty.value) return true
  confirming.value = true
  afterDiscard = () => void router.push(to.fullPath)
  return false
})

watch(() => props.entry, (entry, previous) => {
  if (!entry) request += 1
  else if (entry.path !== previous?.path) void load(entry)
}, { immediate: true })

watch(text, () => { if (dirty.value) savedNotice.value = false })

useModalFocus(open, dialog, close, { canClose: () => !saving.value, initialFocus: '[data-modal-initial-focus]' })

onMounted(() => window.addEventListener('beforeunload', beforeUnload))
onBeforeUnmount(() => {
  request += 1
  window.removeEventListener('beforeunload', beforeUnload)
  removeGuard?.()
})
</script>

<template>
  <div v-if="entry" class="ui-dialog-backdrop" role="presentation" @click.self="close" @click.stop @keydown="onKeydown">
    <section ref="dialog" class="ui-dialog fv" role="dialog" aria-modal="true" aria-labelledby="fv-title" tabindex="-1">
      <header class="fv-head">
        <h2 id="fv-title">{{ entry.name }}<span v-if="dirty" class="ui-pill warn">{{ t('Not saved') }}</span></h2>
        <div v-if="kind === 'markdown' && isText" class="ui-segment" role="group" :aria-label="t('View')">
          <button type="button" :aria-pressed="!preview" @click="preview && togglePreview()">{{ t('Edit') }}</button>
          <button type="button" :aria-pressed="preview" @click="preview || togglePreview()">{{ t('Preview') }}</button>
        </div>
        <button v-if="isText" class="ui-button primary" type="button" :title="t('Save (Ctrl+S)')" :disabled="!dirty || saving || lineEnding === 'mixed'" @click="save()">{{ saving ? t('Saving…') : t('Save') }}</button>
        <button class="ui-button" type="button" :disabled="downloading" @click="download"><ArrowDownToLine :size="14" aria-hidden="true" /> {{ downloading ? t('Downloading…') : t('Download') }}</button>
        <button class="ui-icon-button" type="button" :aria-label="t('Close')" data-modal-initial-focus :disabled="saving" @click="close"><X :size="16" aria-hidden="true" /></button>
      </header>

      <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span></p>
      <p v-if="savedNotice && !dirty" class="ui-banner ok" role="status">{{ t('Saved.') }}</p>
      <div v-if="conflict" class="ui-banner warn fv-ask" role="alert">
        <AlertTriangle :size="15" aria-hidden="true" />
        <span>{{ t('This file was changed somewhere else after you opened it, so your text was not saved.') }}</span>
        <button class="ui-button" type="button" :disabled="saving" @click="load(entry, kind)">{{ t('Open the other version') }}</button>
        <button class="ui-button danger" type="button" :disabled="saving" @click="save(true)">{{ t('Replace it with mine') }}</button>
      </div>
      <div v-if="confirming" class="ui-banner warn fv-ask" role="alert">
        <AlertTriangle :size="15" aria-hidden="true" />
        <span>{{ t('Your changes are not saved.') }}</span>
        <button class="ui-button" type="button" @click="confirming = false; afterDiscard = null">{{ t('Keep editing') }}</button>
        <button class="ui-button danger" type="button" @click="discard">{{ t('Discard') }}</button>
        <button class="ui-button primary" type="button" :disabled="saving" @click="saveAndClose">{{ t('Save and close') }}</button>
      </div>

      <div class="fv-body">
        <div v-if="problem" class="ui-empty" role="alert">
          <strong>{{ problem }}</strong>
          <span>{{ t('You can download it and open it on your computer.') }}</span>
          <button v-if="kind === 'none'" class="ui-button" type="button" @click="load(entry, 'text')">{{ t('Open as text') }}</button>
        </div>
        <template v-else>
          <p v-if="loading" class="fv-loading" role="status">{{ t('Opening…') }}</p>

          <template v-if="kind === 'image'">
            <img class="fv-image" :src="source" :alt="entry.name" @error="problem = t('This picture could not be shown.')">
            <button v-if="pictureIndex > 0" class="ui-icon-button fv-previous" type="button" :aria-label="t('Previous picture')" @click="step(-1)"><ChevronLeft :size="20" aria-hidden="true" /></button>
            <button v-if="pictureIndex < pictures.length - 1" class="ui-icon-button fv-next" type="button" :aria-label="t('Next picture')" @click="step(1)"><ChevronRight :size="20" aria-hidden="true" /></button>
          </template>
          <video v-else-if="kind === 'video'" :key="source" class="fv-video" :src="source" controls playsinline preload="metadata" @error="problem = t('This browser can’t play this video.')" />
          <audio v-else-if="kind === 'audio'" :key="source" class="fv-audio" :src="source" controls preload="metadata" @error="problem = t('This browser can’t play this file.')" />
          <PdfPages v-else-if="pdf" :key="entry.path" :data="pdf" @ready="loading = false" @failed="problem = $event; loading = false" />

          <template v-else-if="sheet">
            <div class="fv-sheet" tabindex="0" role="region" :aria-label="sheet.name">
              <table v-if="sheet.rows.length">
                <thead><tr><th /><th v-for="column in sheet.columns" :key="column" scope="col">{{ column }}</th></tr></thead>
                <tbody>
                  <tr v-for="row in sheet.rows" :key="row.number"><th scope="row">{{ row.number }}</th><td v-for="(cell, index) in row.cells" :key="index">{{ cell }}</td></tr>
                </tbody>
              </table>
              <p v-else class="fv-loading">{{ t('This sheet is empty.') }}</p>
            </div>
            <div class="fv-tabs">
              <button v-for="(item, index) in sheets" :key="index" class="ui-button" type="button" :aria-pressed="index === sheetIndex" @click="sheetIndex = index">{{ item.name }}</button>
              <span class="ui-hint">{{ sheet.cut ? `${t('Only the first 2,000 rows and 100 columns are shown.')} ` : '' }}{{ t('Values only, without colours and charts.') }}</span>
            </div>
          </template>

          <template v-else-if="isText && !preview">
            <p v-if="lineEnding === 'mixed'" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('This file mixes two kinds of line endings. Saving it here would change lines you didn’t edit, so it can only be read.') }}</span></p>
            <textarea v-model="text" class="fv-text" :aria-label="t('Text of {name}', { name: entry.name })" :readonly="lineEnding === 'mixed' || saving" spellcheck="false" autocapitalize="off" autocomplete="off" />
          </template>

          <!-- No scripts and no access to this page: see utils/isolated-page.ts. -->
          <iframe v-else-if="page" class="fv-page" :sandbox="ISOLATED_SANDBOX" :srcdoc="page" referrerpolicy="no-referrer" tabindex="0" :title="entry.name" />
          <p v-if="kind === 'slides' && page" class="ui-hint">{{ t('A simple view: text, tables and pictures, without the design, charts and animations.') }}</p>
        </template>
      </div>
    </section>
  </div>
</template>
