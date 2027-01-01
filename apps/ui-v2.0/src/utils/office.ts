/*
 * Reads Word, Excel and PowerPoint files (docx, xlsx, pptx) in the browser (#219).
 *
 * Word goes through docx-preview. Excel and PowerPoint get a plain view: the
 * values of each sheet, and the text, tables and pictures of each slide in
 * their places, without the theme's colours, charts or animations.
 */
import JSZip from 'jszip'
import { escapeHtml, isolatedPage } from './isolated-page'
import { t } from '@/i18n'

/** A small file can unpack to gigabytes. This is as much as a browser tab can take. */
const MAX_UNPACKED = 300 * 1_048_576
export const MAX_ROWS = 2_000
export const MAX_COLUMNS = 100
const MAX_SLIDES = 300

async function openZip(data: ArrayBuffer): Promise<JSZip> {
  let zip: JSZip
  try {
    zip = await JSZip.loadAsync(data)
  } catch {
    throw new Error(t('This file is damaged, or it is protected with a password.'))
  }
  let unpacked = 0
  zip.forEach((_, file) => {
    unpacked += (file as unknown as { _data?: { uncompressedSize?: number } })._data?.uncompressedSize ?? 0
  })
  if (unpacked > MAX_UNPACKED) throw new Error(t('This file is too large to open here.'))
  return zip
}

async function readXml(zip: JSZip, path: string): Promise<Document | null> {
  const text = await zip.file(path)?.async('string')
  if (text === undefined) return null
  const xml = new DOMParser().parseFromString(text, 'application/xml')
  if (xml.getElementsByTagName('parsererror').length) throw new Error(t('This file is damaged.'))
  return xml
}

const all = (node: Document | Element | null | undefined, name: string): Element[] => (node ? [...node.getElementsByTagNameNS('*', name)] : [])
const first = (node: Document | Element | null | undefined, name: string): Element | undefined => node?.getElementsByTagNameNS('*', name)[0]
const child = (node: Element | undefined, name: string): Element | undefined => (node ? [...node.children].find((item) => item.localName === name) : undefined)
const number = (node: Element | undefined, name: string, fallback = 0): number => {
  const value = Number(node?.getAttribute(name) ?? NaN)
  return Number.isFinite(value) ? value : fallback
}
/** An attribute of the relationships namespace, whatever its prefix is in this file. */
const relation = (node: Element | undefined, name: string): string =>
  [...(node?.attributes ?? [])].find((item) => item.localName === name && item.namespaceURI?.includes('relationships'))?.value ?? ''

interface Relation { type: string; path: string }

/** The parts that a part of the file points to, by id. */
async function relations(zip: JSZip, part: string): Promise<Map<string, Relation>> {
  const slash = part.lastIndexOf('/')
  const folder = part.slice(0, slash)
  const xml = await readXml(zip, `${folder}/_rels/${part.slice(slash + 1)}.rels`)
  return new Map(all(xml, 'Relationship').filter((item) => item.getAttribute('TargetMode') !== 'External').map((item) => {
    const target = item.getAttribute('Target') ?? ''
    const steps = target.startsWith('/') ? [] : folder.split('/')
    for (const step of target.split('/')) {
      if (step === '..') steps.pop()
      else if (step && step !== '.') steps.push(step)
    }
    return [item.getAttribute('Id') ?? '', { type: (item.getAttribute('Type') ?? '').split('/').pop() ?? '', path: steps.join('/') }]
  }))
}

// ── Word ─────────────────────────────────────────────────────────────────────

export async function wordPage(data: ArrayBuffer): Promise<string> {
  const zip = await openZip(data)
  if (!zip.file('word/document.xml')) throw new Error(t('This is not a Word file.'))
  const { parseAsync, renderDocument } = await import('docx-preview')
  // Pictures and fonts go inside the page, and web pages inside the document are left out.
  const options = { useBase64URL: true, renderAltChunks: false, experimental: false }
  const nodes = await renderDocument(await parseAsync(data, options), options)
  const html = nodes.map((node) => (node instanceof Element ? node.outerHTML : '')).join('')
  return isolatedPage(html, 'body { margin: 0; } .docx-wrapper { box-sizing: border-box; min-width: min-content; }')
}

// ── Excel ────────────────────────────────────────────────────────────────────

export interface Sheet { name: string; columns: string[]; rows: Array<{ number: number; cells: string[] }>; cut: boolean }

type NumberStyle = 'plain' | 'percent' | 'date' | 'time' | 'datetime'

function numberStyle(id: number, custom: Map<number, string>): NumberStyle {
  if (id === 9 || id === 10) return 'percent'
  if (id >= 14 && id <= 17) return 'date'
  if (id === 22) return 'datetime'
  if ((id >= 18 && id <= 21) || (id >= 45 && id <= 47)) return 'time'
  // Quoted text, colours and padding in a format say nothing about its kind.
  const format = (custom.get(id) ?? '').split(';')[0].replace(/"[^"]*"|\\.|_.|\*.|\[(?!h+\]|m+\]|s+\])[^\]]*\]/gi, '')
  if (/general/i.test(format)) return 'plain'
  const date = /[dy]/i.test(format) || (/m/i.test(format) && !/[hs]/i.test(format))
  const time = /[hs]/i.test(format)
  if (date && time) return 'datetime'
  if (date) return 'date'
  if (time) return 'time'
  return format.includes('%') ? 'percent' : 'plain'
}

function formatNumber(value: number, style: NumberStyle, from1904: boolean): string {
  // Hides the last digits of binary fractions, as Excel does: 0.1 + 0.2 is 0.3.
  const tidy = (number: number): string => String(Number(number.toPrecision(15)))
  if (style === 'percent') return `${tidy(value * 100)}%`
  if (style === 'plain') return tidy(value)
  if (style === 'time' && value >= 1) {
    const seconds = Math.round(value * 86_400)
    return [Math.floor(seconds / 3_600), Math.floor(seconds / 60) % 60, seconds % 60].map((part) => String(part).padStart(2, '0')).join(':')
  }
  // Excel counts 29 February 1900, a day that never was.
  const days = from1904 ? value + 1_462 : value < 60 ? value + 1 : value
  const date = new Date(Math.round((days - 25_569) * 86_400) * 1_000)
  if (!Number.isFinite(date.getTime())) return tidy(value)
  const [day, time] = date.toISOString().split(/[T.]/)
  return style === 'date' ? day : style === 'time' ? time : `${day} ${time}`
}

export function columnName(index: number): string {
  let name = ''
  for (let rest = index + 1; rest > 0; rest = Math.floor((rest - 1) / 26)) name = String.fromCharCode(65 + ((rest - 1) % 26)) + name
  return name
}

function columnIndex(reference: string): number {
  let index = 0
  for (const letter of reference.replace(/[^A-Z]/gi, '').toUpperCase()) index = index * 26 + letter.charCodeAt(0) - 64
  return index - 1
}

/** The text of a cell or shared string, without the reading aids (rPh) some languages add. */
const richText = (node: Element | undefined): string => all(node, 't').filter((item) => item.parentElement?.localName !== 'rPh').map((item) => item.textContent).join('')

export async function readWorkbook(data: ArrayBuffer): Promise<Sheet[]> {
  const zip = await openZip(data)
  const workbook = await readXml(zip, 'xl/workbook.xml')
  if (!workbook) throw new Error(t('This is not an Excel file.'))
  const parts = await relations(zip, 'xl/workbook.xml')
  const partOf = (type: string): string => [...parts.values()].find((item) => item.type === type)?.path ?? ''
  const strings = all(await readXml(zip, partOf('sharedStrings')), 'si').map(richText)
  const styles = await readXml(zip, partOf('styles'))
  const custom = new Map(all(first(styles, 'numFmts'), 'numFmt').map((item) => [number(item, 'numFmtId'), item.getAttribute('formatCode') ?? '']))
  const cellStyles = all(first(styles, 'cellXfs'), 'xf').map((item) => numberStyle(number(item, 'numFmtId'), custom))
  const from1904 = /^(1|true)$/.test(first(workbook, 'workbookPr')?.getAttribute('date1904') ?? '')

  const sheets: Sheet[] = []
  for (const entry of all(workbook, 'sheet')) {
    const part = parts.get(relation(entry, 'id'))
    if (part?.type !== 'worksheet' || (entry.getAttribute('state') ?? 'visible') !== 'visible') continue
    const rowNodes = all(first(await readXml(zip, part.path), 'sheetData'), 'row')
    let cut = rowNodes.length > MAX_ROWS
    let width = 0
    let previousRow = 0
    const rows = rowNodes.slice(0, MAX_ROWS).map((row) => {
      const cells: string[] = []
      let column = -1
      for (const cell of all(row, 'c')) {
        const reference = cell.getAttribute('r')
        column = reference ? columnIndex(reference) : column + 1
        if (column >= MAX_COLUMNS) { cut = true; break }
        const raw = first(cell, 'v')?.textContent ?? ''
        const type = cell.getAttribute('t') ?? 'n'
        let value = raw
        if (type === 's') value = strings[Number(raw)] ?? ''
        else if (type === 'inlineStr') value = richText(first(cell, 'is'))
        else if (type === 'b') value = raw === '1' ? 'TRUE' : 'FALSE'
        else if (type === 'n' && raw !== '') value = formatNumber(Number(raw), cellStyles[number(cell, 's')] ?? 'plain', from1904)
        if (value) cells[column] = value
      }
      width = Math.max(width, cells.length)
      previousRow = number(row, 'r', previousRow + 1)
      return { number: previousRow, cells }
    })
    sheets.push({
      name: entry.getAttribute('name') ?? '', cut, columns: Array.from({ length: width }, (_, index) => columnName(index)),
      rows: rows.map((row) => ({ number: row.number, cells: Array.from({ length: width }, (_, index) => row.cells[index] ?? '') })),
    })
  }
  if (!sheets.length) throw new Error(t('This file has no sheets to show.'))
  return sheets
}

// ── PowerPoint ───────────────────────────────────────────────────────────────

interface Box { x: number; y: number; width: number; height: number }

const pictureTypes: Record<string, string> = { png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', bmp: 'image/bmp', webp: 'image/webp', svg: 'image/svg+xml' }

function boxOf(transform: Element | undefined): Box | undefined {
  const offset = child(transform, 'off')
  const extent = child(transform, 'ext')
  return offset && extent ? { x: number(offset, 'x'), y: number(offset, 'y'), width: number(extent, 'cx'), height: number(extent, 'cy') } : undefined
}

const placeholderOf = (shape: Element): Element | undefined => first(child(shape, 'nvSpPr') ?? child(shape, 'nvPicPr'), 'ph')
const placeholderType = (placeholder: Element | undefined): string => (placeholder ? placeholder.getAttribute('type') ?? 'body' : '').replace('ctrTitle', 'title')

/** A shape without a place of its own takes it from the slide's layout, or else from the master. */
function inheritedBox(shape: Element, parents: Array<Document | null>): Box | undefined {
  const own = placeholderOf(shape)
  if (!own) return undefined
  for (const parent of parents) {
    const candidates = all(parent, 'sp').filter(placeholderOf)
    const index = own.getAttribute('idx')
    const match = candidates.find((item) => index !== null && placeholderOf(item)?.getAttribute('idx') === index)
      ?? candidates.find((item) => placeholderType(placeholderOf(item)) === placeholderType(own))
    const box = match && boxOf(child(child(match, 'spPr'), 'xfrm'))
    if (box) return box
  }
  return undefined
}

function paragraphs(body: Element | undefined, points: number, bullets: boolean, slidePoints: number): string {
  return [...(body?.children ?? [])].filter((item) => item.localName === 'p').map((paragraph) => {
    const settings = child(paragraph, 'pPr')
    const align = { ctr: 'center', r: 'right', just: 'justify' }[settings?.getAttribute('algn') ?? ''] ?? 'left'
    const level = number(settings, 'lvl')
    let text = ''
    let largest = 0
    for (const run of paragraph.children) {
      if (run.localName === 'br') text += '<br>'
      if (run.localName !== 'r' && run.localName !== 'fld') continue
      const style = child(run, 'rPr')
      const size = number(style, 'sz', points * 100) / 100
      largest = Math.max(largest, size)
      const css = `font-size:${((size / slidePoints) * 100).toFixed(3)}cqw;${style?.getAttribute('b') === '1' ? 'font-weight:700;' : ''}${style?.getAttribute('i') === '1' ? 'font-style:italic;' : ''}`
      text += `<span style="${css}">${escapeHtml(child(run, 't')?.textContent ?? '')}</span>`
    }
    const bullet = text && (bullets || child(settings, 'buChar') || child(settings, 'buAutoNum')) && !child(settings, 'buNone')
    const size = (((largest || points) / slidePoints) * 100).toFixed(3)
    return `<p style="text-align:${align};font-size:${size}cqw;margin-left:${level * 1.2 + (bullet ? 1 : 0)}em"${bullet ? ' class="bullet"' : ''}>${text || '&nbsp;'}</p>`
  }).join('')
}

export async function slidesPage(data: ArrayBuffer): Promise<string> {
  const zip = await openZip(data)
  const presentation = await readXml(zip, 'ppt/presentation.xml')
  if (!presentation) throw new Error(t('This is not a PowerPoint file.'))
  const parts = await relations(zip, 'ppt/presentation.xml')
  const size = first(presentation, 'sldSz')
  const slideWidth = number(size, 'cx', 12_192_000) || 12_192_000
  const slideHeight = number(size, 'cy', 6_858_000) || 6_858_000
  const slidePoints = slideWidth / 12_700
  const slideIds = all(presentation, 'sldId')

  async function slideHtml(path: string, label: string): Promise<string> {
    const slide = await readXml(zip, path)
    const links = await relations(zip, path)
    const layoutPath = [...links.values()].find((item) => item.type === 'slideLayout')?.path
    const layout = layoutPath ? await readXml(zip, layoutPath) : null
    const masterPath = layoutPath && [...(await relations(zip, layoutPath)).values()].find((item) => item.type === 'slideMaster')?.path
    const parents = [layout, masterPath ? await readXml(zip, masterPath) : null]

    async function shapes(tree: Element | undefined, place: (box: Box) => Box): Promise<string> {
      let html = ''
      for (const shape of tree?.children ?? []) {
        const kind = shape.localName
        if (!['sp', 'pic', 'grpSp', 'graphicFrame'].includes(kind)) continue
        const transform = kind === 'graphicFrame' ? child(shape, 'xfrm') : child(child(shape, kind === 'grpSp' ? 'grpSpPr' : 'spPr'), 'xfrm')
        const own = boxOf(transform)
        if (kind === 'grpSp') {
          const offset = child(transform, 'chOff')
          const extent = child(transform, 'chExt')
          const scaleX = own && number(extent, 'cx') ? own.width / number(extent, 'cx') : 1
          const scaleY = own && number(extent, 'cy') ? own.height / number(extent, 'cy') : 1
          html += await shapes(shape, (box) => place(own ? {
            x: own.x + (box.x - number(offset, 'x')) * scaleX, y: own.y + (box.y - number(offset, 'y')) * scaleY,
            width: box.width * scaleX, height: box.height * scaleY,
          } : box))
          continue
        }
        const box = own ? place(own) : inheritedBox(shape, parents) ?? { x: 0, y: 0, width: slideWidth, height: slideHeight }
        let content = ''
        if (kind === 'pic') {
          const file = links.get(relation(first(shape, 'blip'), 'embed'))?.path ?? ''
          const type = pictureTypes[file.split('.').pop()?.toLowerCase() ?? '']
          const picture = type ? await zip.file(file)?.async('base64') : undefined
          if (picture) content = `<img alt="${escapeHtml(first(shape, 'cNvPr')?.getAttribute('descr') ?? '')}" src="data:${type};base64,${picture}">`
        } else if (kind === 'graphicFrame') {
          const rows = all(first(shape, 'tbl'), 'tr').map((row) => `<tr>${all(row, 'tc').map((cell) => `<td>${paragraphs(child(cell, 'txBody'), 18, false, slidePoints)}</td>`).join('')}</tr>`)
          content = rows.length ? `<table>${rows.join('')}</table>` : '<p class="missing">A chart or drawing that is not shown here</p>'
        } else {
          const type = placeholderType(placeholderOf(shape))
          const points = type === 'title' ? 40 : type === 'body' || type === 'subTitle' ? 24 : ['dt', 'ftr', 'sldNum'].includes(type) ? 12 : 18
          const body = child(shape, 'txBody')
          if (all(body, 't').some((item) => item.textContent)) content = paragraphs(body, points, type === 'body', slidePoints)
        }
        if (!content) continue
        const percent = (value: number, total: number): string => `${((value / total) * 100).toFixed(3)}%`
        html += `<div class="shape" style="left:${percent(box.x, slideWidth)};top:${percent(box.y, slideHeight)};width:${percent(box.width, slideWidth)};height:${percent(box.height, slideHeight)}">${content}</div>`
      }
      return html
    }
    return `<section aria-label="${label}">${await shapes(first(slide, 'spTree'), (box) => box)}</section>`
  }

  const pages: string[] = []
  for (const [index, id] of slideIds.slice(0, MAX_SLIDES).entries()) {
    const path = parts.get(relation(id, 'id'))?.path
    if (path) pages.push(await slideHtml(path, t('Slide {index}', { index: index + 1 })))
  }
  if (!pages.length) throw new Error(t('This file has no slides to show.'))
  if (slideIds.length > MAX_SLIDES) pages.push(`<p class="missing">Only the first ${MAX_SLIDES} slides are shown.</p>`)
  return isolatedPage(pages.join(''), `
body { margin: 0; padding: 16px; background: #59616d; font-family: Inter, Calibri, system-ui, sans-serif; }
section { position: relative; container-type: inline-size; aspect-ratio: ${slideWidth} / ${slideHeight}; max-width: 1100px; margin: 0 auto 16px; overflow: hidden; background: #fff; color: #1c2430; }
.shape { position: absolute; } .shape p { margin: 0 0 0.25em; line-height: 1.15; overflow-wrap: anywhere; } .shape p.bullet::before { content: '•'; display: inline-block; width: 0.8em; margin-left: -0.8em; }
img { width: 100%; height: 100%; } table { width: 100%; border-collapse: collapse; } td { padding: 0.4cqw; border: 1px solid #b9c2cd; vertical-align: top; }
p.missing { color: #5b6675; font-size: max(12px, 1.5cqw); } body > p.missing { color: #fff; text-align: center; }`)
}
