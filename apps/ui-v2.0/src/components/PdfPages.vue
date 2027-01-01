<script setup lang="ts">
import { t } from '@/i18n'
import { nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { Minus, Plus } from '@lucide/vue'
import type { PDFDocumentLoadingTask, PDFDocumentProxy, RenderTask } from 'pdfjs-dist'

/*
 * Draws a PDF page by page, as pictures. Scripts, forms and links inside the
 * PDF are not used. Only the pages near the visible part are kept drawn, so a
 * long document doesn't fill the memory.
 */

const ZOOMS = [0.5, 0.75, 1, 1.25, 1.5, 2, 3]
const MAX_CANVAS = 16_000_000

const props = defineProps<{ data: ArrayBuffer }>()
const emit = defineEmits<{ ready: []; failed: [reason: string] }>()

const scroller = ref<HTMLElement | null>(null)
const pages = ref<Array<{ ratio: number; text: string }>>([])
const zoom = ref(1)
const pdf = shallowRef<PDFDocumentProxy | null>(null)
const drawing = new Map<number, RenderTask>()
const wanted = new Set<number>()
let loading: PDFDocumentLoadingTask | null = null
let observer: IntersectionObserver | null = null
let gone = false

const canvasOf = (number: number): HTMLCanvasElement | null | undefined => scroller.value?.querySelector<HTMLCanvasElement>(`[data-page="${number}"] canvas`)

async function draw(number: number): Promise<void> {
  const page = await pdf.value?.getPage(number)
  const canvas = canvasOf(number)
  if (!page || !canvas || gone || !wanted.has(number)) return
  const natural = page.getViewport({ scale: 1 })
  pages.value[number - 1].ratio = natural.width / natural.height
  await nextTick()
  let scale = (canvas.clientWidth / natural.width) * (window.devicePixelRatio || 1)
  scale = Math.min(scale, Math.sqrt(MAX_CANVAS / (natural.width * natural.height)))
  const viewport = page.getViewport({ scale })
  drawing.get(number)?.cancel()
  canvas.width = Math.floor(viewport.width)
  canvas.height = Math.floor(viewport.height)
  const task = page.render({ canvas, viewport })
  drawing.set(number, task)
  await task.promise
  if (pages.value[number - 1].text) return
  // The words of the page, for screen readers.
  const { items } = await page.getTextContent()
  pages.value[number - 1].text = items.map((item) => ('str' in item ? item.str + (item.hasEOL ? '\n' : '') : '')).join('')
}

function show(number: number): void {
  wanted.add(number)
  draw(number).catch((reason: unknown) => {
    // A drawing that was stopped because the page left the view is not an error.
    if (!gone && (reason as Error)?.name !== 'RenderingCancelledException') emit('failed', t('Page {number} could not be drawn.', { number }))
  })
}

function clear(number: number): void {
  wanted.delete(number)
  drawing.get(number)?.cancel()
  drawing.delete(number)
  const canvas = canvasOf(number)
  if (canvas) canvas.width = canvas.height = 0
}

async function changeZoom(step: number): Promise<void> {
  const next = ZOOMS[ZOOMS.indexOf(zoom.value) + step]
  if (!next) return
  zoom.value = next
  await nextTick()
  for (const number of wanted) show(number)
}

onMounted(async () => {
  try {
    const [{ getDocument, GlobalWorkerOptions }, worker] = await Promise.all([
      import('pdfjs-dist/legacy/build/pdf.mjs'), import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'),
    ])
    if (gone) return
    GlobalWorkerOptions.workerSrc = worker.default
    const assets = `${import.meta.env.BASE_URL}${import.meta.env.DEV ? 'node_modules/pdfjs-dist' : 'pdfjs'}/`
    loading = getDocument({
      data: new Uint8Array(props.data), enableXfa: false,
      cMapUrl: `${assets}cmaps/`, iccUrl: `${assets}iccs/`, standardFontDataUrl: `${assets}standard_fonts/`, wasmUrl: `${assets}wasm/`,
    })
    const document = await loading.promise
    const natural = (await document.getPage(1)).getViewport({ scale: 1 })
    if (gone) return
    pdf.value = document
    pages.value = Array.from({ length: document.numPages }, () => ({ ratio: natural.width / natural.height, text: '' }))
    emit('ready')
    await nextTick()
    observer = new IntersectionObserver((changes) => {
      for (const change of changes) {
        const number = Number((change.target as HTMLElement).dataset.page)
        if (change.isIntersecting) show(number)
        else clear(number)
      }
    }, { root: scroller.value, rootMargin: '100% 0px' })
    for (const page of scroller.value?.querySelectorAll('[data-page]') ?? []) observer.observe(page)
  } catch (reason) {
    if (gone) return
    emit('failed', (reason as Error)?.name === 'PasswordException' ? t('This PDF is protected with a password.') : t('This PDF is damaged or could not be read.'))
  }
})

onBeforeUnmount(() => {
  gone = true
  observer?.disconnect()
  for (const task of drawing.values()) task.cancel()
  void loading?.destroy()
})
</script>

<template>
  <div class="fv-pdf">
    <div v-if="pages.length" class="fv-pdf-bar">
      <span>{{ pages.length === 1 ? t('1 page') : t('{count} pages', { count: pages.length }) }}</span>
      <button class="ui-icon-button" type="button" :aria-label="t('Zoom out')" :disabled="zoom === ZOOMS[0]" @click="changeZoom(-1)"><Minus :size="15" aria-hidden="true" /></button>
      <span aria-live="polite">{{ Math.round(zoom * 100) }}%</span>
      <button class="ui-icon-button" type="button" :aria-label="t('Zoom in')" :disabled="zoom === ZOOMS[ZOOMS.length - 1]" @click="changeZoom(1)"><Plus :size="15" aria-hidden="true" /></button>
    </div>
    <div ref="scroller" class="fv-pdf-pages" tabindex="0" role="region" :aria-label="t('Pages')">
      <div v-for="(page, index) in pages" :key="index" class="fv-pdf-page" :data-page="index + 1" :style="{ width: `${zoom * 100}%`, maxWidth: `${zoom * 900}px`, aspectRatio: page.ratio }">
        <canvas role="img" :aria-label="t('Page {index}', { index: index + 1 })" />
        <p class="sr-only">{{ page.text }}</p>
      </div>
    </div>
  </div>
</template>
