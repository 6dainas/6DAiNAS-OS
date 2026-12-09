<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle, Archive, ArrowDownToLine, ArrowLeft, ArrowRight, ArrowUp, ChevronDown, ClipboardPaste, Code2, Copy,
  File, FileAudio, FileImage, FileText, FileVideo, Folder, FolderPlus, HardDrive, Link2, Network, Pencil, Plus, RefreshCw,
  Scissors, Server, Trash2, Upload, Users, X,
} from '@lucide/vue'
import type { Component } from 'vue'
import { useFiles } from '@/composables/use-files'
import { useModalFocus } from '@/composables/use-modal-focus'
import { filesService } from '@/services/files'
import type { FileClipboard, FileEntry, FileKind } from '@/types/files'

/*
 * Files, UI 2.0 final design: it works like a desktop file manager.
 * A command bar (New, Cut, Copy, Paste, Rename, Download, Delete), an address
 * row, a folder list, the files as a list or tiles, and a details pane.
 * Rename happens in the row. Right-click opens the same commands, and the
 * usual keys work while the list has focus.
 *
 * Delete is permanent: the server has no recycle bin yet. One file needs one
 * confirmation; a folder or several items need the phrase typed.
 */

type SortMode = 'name-asc' | 'name-desc' | 'modified-desc' | 'size-desc'
type NewKind = 'folder' | 'txt' | 'md'

const DELETE_PHRASE = 'DELETE PERMANENTLY'
const NEW_NAMES: Record<NewKind, string> = { folder: 'New folder', txt: 'New text file.txt', md: 'New file.md' }
const KIND_LABELS: Record<FileKind, string> = {
  folder: 'Folder', image: 'Image', video: 'Video', audio: 'Audio', document: 'Document', archive: 'Archive', code: 'Code', file: 'File',
}
const fileIcons: Record<FileKind, Component> = {
  folder: Folder, image: FileImage, video: FileVideo, audio: FileAudio, document: FileText, archive: Archive, code: Code2, file: File,
}

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshFiles } = useFiles()

const selectedPaths = ref(new Set<string>())
const focusedPath = ref<string | null>(null)
const anchorPath = ref<string | null>(null)
const viewMode = ref<'list' | 'grid'>('list')
const detailsOpen = ref(true)
const sortMode = ref<SortMode>('name-asc')
const history = ref<string[]>(['/DATA'])
const historyIndex = ref(0)
const clipboard = ref<FileClipboard | null>(null)
const operating = ref(false)
const failure = ref('')
const notice = ref<{ tone: 'ok' | 'warn'; message: string } | null>(null)
const newMenuOpen = ref(false)
const contextMenu = ref<{ x: number; y: number } | null>(null)
const renamingPath = ref<string | null>(null)
const renameValue = ref('')
const renameError = ref('')
const deleteOpen = ref(false)
const deletePhrase = ref('')
const uploadInput = ref<HTMLInputElement | null>(null)
const listRegion = ref<HTMLElement | null>(null)
const deleteDialog = ref<HTMLElement | null>(null)
let committingRename = false

const currentPath = computed(() => snapshot.value?.currentPath || '/DATA')
const entries = computed(() => snapshot.value?.entries ?? [])
const selectedEntries = computed(() => entries.value.filter((entry) => selectedPaths.value.has(entry.path)))
const singleSelection = computed(() => (selectedEntries.value.length === 1 ? selectedEntries.value[0] : null))
const focusedEntry = computed(() => entries.value.find((entry) => entry.path === focusedPath.value) || selectedEntries.value[0] || null)
// The search field in the header filters this folder.
const combinedQuery = computed(() => props.searchQuery.trim().toLocaleLowerCase())
const visibleEntries = computed(() => entries.value
  .filter((entry) => !combinedQuery.value || `${entry.name} ${entry.kind} ${entry.shared ? 'shared smb' : ''}`.toLocaleLowerCase().includes(combinedQuery.value))
  .sort((left, right) => {
    if (left.isDirectory !== right.isDirectory) return Number(right.isDirectory) - Number(left.isDirectory)
    if (sortMode.value === 'name-desc') return right.name.localeCompare(left.name)
    if (sortMode.value === 'modified-desc') return Date.parse(right.modifiedAt) - Date.parse(left.modifiedAt)
    if (sortMode.value === 'size-desc') return right.size - left.size || left.name.localeCompare(right.name)
    return left.name.localeCompare(right.name)
  }))
const breadcrumb = computed(() => {
  const parts = currentPath.value.split('/').filter(Boolean)
  return parts.map((name, index) => ({ name: index === 0 ? 'Home' : name, path: `/${parts.slice(0, index + 1).join('/')}` }))
})
const currentFolderName = computed(() => breadcrumb.value[breadcrumb.value.length - 1]?.name || 'Home')
const canGoBack = computed(() => historyIndex.value > 0)
const canGoForward = computed(() => historyIndex.value < history.value.length - 1)
const canGoUp = computed(() => currentPath.value !== '/DATA')
const canOperate = computed(() => snapshot.value?.hardenedOperationsAvailable === true)
const directoryAvailable = computed(() => snapshot.value?.directoryAvailable !== false)
const hasSelection = computed(() => selectedEntries.value.length > 0)
const canDownload = computed(() => Boolean(singleSelection.value && !singleSelection.value.isDirectory))
const cutPaths = computed(() => new Set(clipboard.value?.type === 'move' ? clipboard.value.entries.map((entry) => entry.path) : []))
const selectedSize = computed(() => selectedEntries.value.reduce((total, entry) => total + (entry.isDirectory ? 0 : entry.size), 0))
const allVisibleSelected = computed(() => visibleEntries.value.length > 0 && visibleEntries.value.every((entry) => selectedPaths.value.has(entry.path)))
// A folder or several items cannot be brought back, so they need the phrase typed.
const deleteNeedsPhrase = computed(() => selectedEntries.value.length > 1 || selectedEntries.value.some((entry) => entry.isDirectory))
const deleteAllowed = computed(() => !deleteNeedsPhrase.value || deletePhrase.value === DELETE_PHRASE)

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 1) return bytes === 0 ? '0 B' : '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  return `${(bytes / 1024 ** index).toFixed(index > 1 ? 1 : 0)} ${units[index]}`
}

function formatDate(value: string): string {
  if (!value || !Number.isFinite(Date.parse(value))) return '—'
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(Date.parse(value))
}

function plural(count: number, word = 'item'): string {
  return `${count} ${word}${count === 1 ? '' : 's'}`
}

function closeMenus(): void {
  newMenuOpen.value = false
  contextMenu.value = null
}

function clearSelection(): void {
  selectedPaths.value = new Set()
  focusedPath.value = null
  anchorPath.value = null
}

function selectOnly(entry: FileEntry): void {
  selectedPaths.value = new Set([entry.path])
  focusedPath.value = entry.path
  anchorPath.value = entry.path
}

function toggleSelection(entry: FileEntry): void {
  const next = new Set(selectedPaths.value)
  if (next.has(entry.path)) next.delete(entry.path)
  else next.add(entry.path)
  selectedPaths.value = next
  focusedPath.value = entry.path
  anchorPath.value = entry.path
}

function selectRange(entry: FileEntry): void {
  const list = visibleEntries.value
  const from = list.findIndex((item) => item.path === anchorPath.value)
  const to = list.findIndex((item) => item.path === entry.path)
  if (from < 0 || to < 0) return selectOnly(entry)
  selectedPaths.value = new Set(list.slice(Math.min(from, to), Math.max(from, to) + 1).map((item) => item.path))
  focusedPath.value = entry.path
}

function selectAll(checked: boolean): void {
  selectedPaths.value = checked ? new Set(visibleEntries.value.map((entry) => entry.path)) : new Set()
}

function onEntryClick(event: MouseEvent, entry: FileEntry): void {
  if (renamingPath.value) return
  if (event.ctrlKey || event.metaKey) toggleSelection(entry)
  else if (event.shiftKey) selectRange(entry)
  else selectOnly(entry)
}

async function navigate(path: string, record = true): Promise<void> {
  closeMenus()
  cancelRename()
  clearSelection()
  if (record && path !== history.value[historyIndex.value]) {
    history.value = [...history.value.slice(0, historyIndex.value + 1), path]
    historyIndex.value = history.value.length - 1
  }
  await refreshFiles(path)
}

function goHistory(delta: number): void {
  const next = historyIndex.value + delta
  if (next < 0 || next >= history.value.length) return
  historyIndex.value = next
  void navigate(history.value[next], false)
}

function goUp(): void {
  if (!canGoUp.value) return
  void navigate(currentPath.value.slice(0, currentPath.value.lastIndexOf('/')) || '/DATA')
}

function openEntry(entry: FileEntry): void {
  if (renamingPath.value) return
  if (entry.isDirectory) void navigate(entry.path)
  else selectOnly(entry)
}

/** "New folder", then "New folder (2)": a name nothing in this folder has yet. */
function freeName(wanted: string): string {
  const taken = new Set(entries.value.map((entry) => entry.name.toLocaleLowerCase()))
  if (!taken.has(wanted.toLocaleLowerCase())) return wanted
  const dot = wanted.lastIndexOf('.')
  const base = dot > 0 ? wanted.slice(0, dot) : wanted
  const extension = dot > 0 ? wanted.slice(dot) : ''
  let index = 2
  while (taken.has(`${base} (${index})${extension}`.toLocaleLowerCase())) index += 1
  return `${base} (${index})${extension}`
}

async function runOperation(work: () => Promise<void>, fallback: string): Promise<boolean> {
  operating.value = true
  failure.value = ''
  try {
    await work()
    return true
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : fallback
    return false
  } finally {
    operating.value = false
  }
}

/** Creates the item under a free name, then lets you type the real one, as a desktop does. */
async function createNew(kind: NewKind): Promise<void> {
  closeMenus()
  if (!canOperate.value || !snapshot.value) return
  const parent = currentPath.value
  const name = freeName(NEW_NAMES[kind])
  const created = await runOperation(async () => {
    if (kind === 'folder') await filesService.createFolder(parent, name)
    else await filesService.createFile(parent, name)
    await refreshFiles(parent, true)
  }, 'The item could not be created.')
  if (!created) return
  const entry = entries.value.find((item) => item.name === name)
  if (entry) {
    selectOnly(entry)
    startRename(entry)
  } else notice.value = { tone: 'ok', message: `“${name}” created.` }
}

function startRename(entry: FileEntry | null = singleSelection.value): void {
  closeMenus()
  if (!canOperate.value || !entry) return
  renamingPath.value = entry.path
  renameValue.value = entry.name
  renameError.value = ''
  void nextTick(() => {
    const input = listRegion.value?.querySelector<HTMLInputElement>('input.fm-rename')
    if (!input) return
    input.focus()
    const dot = entry.name.lastIndexOf('.')
    input.setSelectionRange(0, entry.isDirectory || dot <= 0 ? entry.name.length : dot)
  })
}

function cancelRename(): void {
  renamingPath.value = null
  renameValue.value = ''
  renameError.value = ''
}

async function commitRename(): Promise<void> {
  const entry = entries.value.find((item) => item.path === renamingPath.value)
  if (!entry || committingRename) return
  const name = renameValue.value.trim()
  if (!name || name === entry.name) return cancelRename()
  if (entries.value.some((item) => item.path !== entry.path && item.name.toLocaleLowerCase() === name.toLocaleLowerCase())) {
    renameError.value = `“${name}” is already in this folder. Type another name.`
    return
  }
  committingRename = true
  const parent = currentPath.value
  const renamed = await runOperation(async () => {
    await filesService.rename(entry, name)
    await refreshFiles(parent, true)
  }, 'The item could not be renamed.')
  committingRename = false
  if (!renamed) {
    renameError.value = failure.value
    failure.value = ''
    return
  }
  cancelRename()
  const next = entries.value.find((item) => item.name === name)
  if (next) selectOnly(next)
  focusList()
}

function setClipboard(type: 'copy' | 'move'): void {
  closeMenus()
  if (!canOperate.value || !hasSelection.value) return
  clipboard.value = { type, entries: [...selectedEntries.value] }
  notice.value = null
}

async function paste(): Promise<void> {
  closeMenus()
  const held = clipboard.value
  if (!canOperate.value || !held || !snapshot.value) return
  const destination = currentPath.value
  const done = await runOperation(async () => {
    await filesService.operate(held.type, held.entries, destination)
    await refreshFiles(destination, true)
  }, 'The items could not be pasted.')
  if (!done) return
  notice.value = { tone: 'ok', message: `${plural(held.entries.length)} ${held.type === 'move' ? 'moved' : 'copied'} to ${currentFolderName.value}.` }
  if (held.type === 'move') clipboard.value = null
  clearSelection()
}

function openDelete(): void {
  closeMenus()
  if (!canOperate.value || !hasSelection.value) return
  deletePhrase.value = ''
  failure.value = ''
  deleteOpen.value = true
}

function closeDelete(): void {
  if (operating.value) return
  deleteOpen.value = false
  deletePhrase.value = ''
}

async function confirmDelete(): Promise<void> {
  if (!deleteAllowed.value || !snapshot.value) return
  const doomed = [...selectedEntries.value]
  const parent = currentPath.value
  const done = await runOperation(async () => {
    await filesService.deletePermanently(doomed)
    await refreshFiles(parent, true)
  }, 'The items could not be deleted.')
  if (!done) return
  deleteOpen.value = false
  deletePhrase.value = ''
  if (clipboard.value) {
    const gone = new Set(doomed.map((entry) => entry.path))
    const left = clipboard.value.entries.filter((entry) => !gone.has(entry.path))
    clipboard.value = left.length ? { type: clipboard.value.type, entries: left } : null
  }
  clearSelection()
  notice.value = { tone: 'warn', message: `${plural(doomed.length)} deleted for good.` }
}

async function uploadFiles(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const chosen = [...(input.files ?? [])]
  if (!canOperate.value || !chosen.length || !snapshot.value) return
  const parent = currentPath.value
  const done = await runOperation(async () => {
    for (const file of chosen) await filesService.upload(parent, file)
    await refreshFiles(parent, true)
  }, 'The upload failed.')
  input.value = ''
  if (done) notice.value = { tone: 'ok', message: `${plural(chosen.length, 'file')} uploaded. Nothing was overwritten.` }
}

async function downloadSelected(): Promise<void> {
  closeMenus()
  if (!canOperate.value || !canDownload.value) return
  await runOperation(async () => {
    const result = await filesService.download(selectedEntries.value)
    const url = URL.createObjectURL(result.blob)
    const link = document.createElement('a')
    link.href = url
    link.download = result.filename
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1_000)
  }, 'The download failed.')
}

async function copyPath(): Promise<void> {
  closeMenus()
  if (!singleSelection.value) return
  try {
    await navigator.clipboard.writeText(singleSelection.value.path)
    notice.value = { tone: 'ok', message: 'Path copied.' }
  } catch {
    failure.value = 'This browser did not allow copying to the clipboard.'
  }
}

function openContextMenu(event: MouseEvent, entry: FileEntry | null): void {
  if (renamingPath.value) return
  event.preventDefault()
  newMenuOpen.value = false
  if (entry && !selectedPaths.value.has(entry.path)) selectOnly(entry)
  else if (!entry) clearSelection()
  contextMenu.value = {
    x: Math.max(8, Math.min(event.clientX, window.innerWidth - 220)),
    y: Math.max(8, Math.min(event.clientY, window.innerHeight - 320)),
  }
}

function focusList(): void {
  void nextTick(() => {
    const target = listRegion.value?.querySelector<HTMLElement>('[data-entry][tabindex="0"]') || listRegion.value
    target?.focus({ preventScroll: true })
  })
}

function moveFocus(delta: number): void {
  const list = visibleEntries.value
  if (!list.length) return
  const index = list.findIndex((entry) => entry.path === focusedPath.value)
  const next = list[Math.max(0, Math.min(list.length - 1, index < 0 ? 0 : index + delta))]
  selectOnly(next)
  focusList()
}

function onListKeydown(event: KeyboardEvent): void {
  const target = event.target as HTMLElement
  if (target.matches('input, select, textarea')) return
  const command = event.ctrlKey || event.metaKey
  const key = event.key.toLowerCase()
  const run = (action: () => void): void => { event.preventDefault(); action() }
  if (command && key === 'a') run(() => selectAll(true))
  else if (command && key === 'x') run(() => setClipboard('move'))
  else if (command && key === 'c') run(() => setClipboard('copy'))
  else if (command && key === 'v') run(() => void paste())
  else if (event.key === 'F2') run(() => startRename())
  else if (event.key === 'Delete') run(openDelete)
  else if (event.key === 'Enter' && focusedEntry.value) run(() => openEntry(focusedEntry.value as FileEntry))
  else if (event.key === 'Backspace') run(goUp)
  else if (event.key === 'ArrowDown') run(() => moveFocus(1))
  else if (event.key === 'ArrowUp') run(() => moveFocus(-1))
  else if (event.key === 'Escape') run(() => { if (contextMenu.value || newMenuOpen.value) closeMenus(); else clearSelection() })
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && (contextMenu.value || newMenuOpen.value)) closeMenus()
}

watch(entries, () => {
  const valid = new Set(entries.value.map((entry) => entry.path))
  selectedPaths.value = new Set([...selectedPaths.value].filter((path) => valid.has(path)))
  if (focusedPath.value && !valid.has(focusedPath.value)) focusedPath.value = null
  if (renamingPath.value && !valid.has(renamingPath.value)) cancelRename()
})

useModalFocus(deleteOpen, deleteDialog, closeDelete, {
  canClose: () => !operating.value,
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(() => {
  document.addEventListener('keydown', onDocumentKeydown)
  void refreshFiles('/DATA')
})
onBeforeUnmount(() => document.removeEventListener('keydown', onDocumentKeydown))
</script>

<template>
  <main class="dashboard-page" @click="closeMenus">
    <div v-if="snapshot" class="fm">
      <!-- The design opens on the command bar; the heading stays for screen readers. -->
      <h1 class="sr-only">Files · {{ currentFolderName }}</h1>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>
      <p v-if="!canOperate" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> This NAS does not offer the protected file API, so files can be browsed but not changed here.</p>
      <p v-if="failure && !deleteOpen" class="ui-banner bad" role="alert">
        <AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span>
        <button class="ui-icon-button" type="button" aria-label="Dismiss" @click="failure = ''"><X :size="14" aria-hidden="true" /></button>
      </p>
      <p v-if="notice" class="ui-banner" :class="notice.tone" role="status">
        <span>{{ notice.message }}</span>
        <button class="ui-icon-button" type="button" aria-label="Dismiss" @click="notice = null"><X :size="14" aria-hidden="true" /></button>
      </p>

      <div class="ui-card fm-commands" role="toolbar" aria-label="File commands">
        <div class="ui-menu-anchor">
          <button class="ui-button primary" type="button" aria-haspopup="menu" :aria-expanded="newMenuOpen" :disabled="!canOperate || operating" @click.stop="newMenuOpen = !newMenuOpen; contextMenu = null">
            <Plus :size="15" aria-hidden="true" /> New <ChevronDown :size="14" aria-hidden="true" />
          </button>
          <div v-if="newMenuOpen" class="ui-menu" role="menu" aria-label="New">
            <button type="button" role="menuitem" @click="createNew('folder')"><FolderPlus :size="15" aria-hidden="true" /> Folder</button>
            <button type="button" role="menuitem" @click="createNew('txt')"><FileText :size="15" aria-hidden="true" /> Text file <span>.txt</span></button>
            <button type="button" role="menuitem" @click="createNew('md')"><FileText :size="15" aria-hidden="true" /> Markdown file <span>.md</span></button>
            <hr>
            <button type="button" role="menuitem" @click="closeMenus(); uploadInput?.click()"><Upload :size="15" aria-hidden="true" /> Upload files</button>
          </div>
        </div>
        <input ref="uploadInput" class="sr-only" type="file" multiple tabindex="-1" aria-hidden="true" @change="uploadFiles">
        <span class="fm-separator" aria-hidden="true" />
        <button class="ui-button" type="button" title="Cut (Ctrl+X)" :disabled="!canOperate || !hasSelection || operating" @click="setClipboard('move')"><Scissors :size="14" aria-hidden="true" /> Cut</button>
        <button class="ui-button" type="button" title="Copy (Ctrl+C)" :disabled="!canOperate || !hasSelection || operating" @click="setClipboard('copy')"><Copy :size="14" aria-hidden="true" /> Copy</button>
        <button class="ui-button" type="button" title="Paste (Ctrl+V)" :disabled="!canOperate || !clipboard || operating" @click="paste"><ClipboardPaste :size="14" aria-hidden="true" /> Paste</button>
        <span class="fm-separator" aria-hidden="true" />
        <button class="ui-button" type="button" title="Rename (F2)" :disabled="!canOperate || !singleSelection || operating" @click="startRename()"><Pencil :size="14" aria-hidden="true" /> Rename</button>
        <button class="ui-button" type="button" title="Download the selected file" :disabled="!canOperate || !canDownload || operating" @click="downloadSelected"><ArrowDownToLine :size="14" aria-hidden="true" /> Download</button>
        <button class="ui-button danger" type="button" title="Delete (Del)" :disabled="!canOperate || !hasSelection || operating" @click="openDelete"><Trash2 :size="14" aria-hidden="true" /> Delete</button>
        <span class="fm-spacer" />
        <div class="ui-segment" role="group" aria-label="View">
          <button type="button" :aria-pressed="viewMode === 'list'" @click="viewMode = 'list'">List</button>
          <button type="button" :aria-pressed="viewMode === 'grid'" @click="viewMode = 'grid'">Tiles</button>
        </div>
        <button class="ui-button" type="button" :aria-pressed="detailsOpen" @click="detailsOpen = !detailsOpen">{{ detailsOpen ? 'Hide details' : 'Details' }}</button>
      </div>

      <div class="fm-address">
        <button class="ui-icon-button" type="button" aria-label="Back" title="Back" :disabled="!canGoBack" @click="goHistory(-1)"><ArrowLeft :size="16" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" aria-label="Forward" title="Forward" :disabled="!canGoForward" @click="goHistory(1)"><ArrowRight :size="16" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" aria-label="Up one level" title="Up one level" :disabled="!canGoUp" @click="goUp"><ArrowUp :size="16" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" aria-label="Refresh" title="Refresh" :disabled="refreshing || loading" @click="refreshFiles(currentPath, true)"><RefreshCw :size="16" :class="{ spinning: refreshing }" aria-hidden="true" /></button>
        <nav class="fm-crumbs" aria-label="Folder path">
          <template v-for="(crumb, index) in breadcrumb" :key="crumb.path">
            <span v-if="index" aria-hidden="true">›</span>
            <button type="button" :aria-current="index === breadcrumb.length - 1 ? 'location' : undefined" @click="navigate(crumb.path)">{{ crumb.name }}</button>
          </template>
        </nav>
        <label class="fm-sort">
          <span class="sr-only">Sort</span>
          <select v-model="sortMode">
            <option value="name-asc">Name A–Z</option>
            <option value="name-desc">Name Z–A</option>
            <option value="modified-desc">Newest first</option>
            <option value="size-desc">Largest first</option>
          </select>
        </label>
      </div>

      <div class="fm-body" :class="{ 'with-details': detailsOpen }">
        <nav class="ui-card fm-tree" aria-label="Folders">
          <h2>This NAS</h2>
          <button type="button" :class="{ active: currentPath === '/DATA' }" :aria-current="currentPath === '/DATA' ? 'location' : undefined" @click="navigate('/DATA')"><HardDrive :size="15" aria-hidden="true" /> Home</button>
          <button
            v-for="folder in snapshot.rootFolders"
            :key="folder.path"
            type="button"
            class="nested"
            :class="{ active: currentPath === folder.path || currentPath.startsWith(`${folder.path}/`) }"
            :aria-current="currentPath === folder.path ? 'location' : undefined"
            @click="navigate(folder.path)"
          ><Folder :size="15" aria-hidden="true" /> <span>{{ folder.name }}</span></button>

          <h2>Locations</h2>
          <a href="/ui-v2/#/storage"><Server :size="15" aria-hidden="true" /> <span>Drives and pools</span></a>
          <h2>Shared</h2>
          <a href="/ui-v2/#/connect"><Network :size="15" aria-hidden="true" /> <span>Network shares</span></a>
          <!-- Shown as in the design, but not built yet: a row, not a button. -->
          <p class="fm-tree-planned"><Users :size="15" aria-hidden="true" /> <span>Shared with me</span> <small class="ui-pill muted">Planned</small></p>
          <h2>Deleted</h2>
          <p class="fm-tree-planned" title="Delete is permanent until the recycle bin is built"><Trash2 :size="15" aria-hidden="true" /> <span>Recycle bin</span> <small class="ui-pill muted">Planned</small></p>
        </nav>

        <section
          ref="listRegion"
          class="ui-card fm-list"
          :tabindex="visibleEntries.length ? -1 : 0"
          aria-label="Files in this folder"
          @keydown="onListKeydown"
          @contextmenu="openContextMenu($event, null)"
        >
          <div v-if="!directoryAvailable" class="ui-empty" role="status">
            <strong>This folder did not load</strong>
            <span>Try Refresh. If it keeps failing, check that the drive is still mounted.</span>
          </div>
          <div v-else-if="!visibleEntries.length" class="ui-empty">
            <strong>{{ combinedQuery ? 'Nothing here matches the search' : 'This folder is empty' }}</strong>
            <span>{{ combinedQuery ? 'Clear the search to see everything in this folder.' : 'Use New to add a folder or a file, or upload files.' }}</span>
          </div>
          <table v-else-if="viewMode === 'list'" class="fm-table">
            <thead>
              <tr>
                <th class="fm-check"><input type="checkbox" aria-label="Select all" :checked="allVisibleSelected" @change="selectAll(($event.target as HTMLInputElement).checked)"></th>
                <th>Name</th><th>Modified</th><th>Type</th><th class="fm-number">Size</th><th>Sharing</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="(entry, index) in visibleEntries"
                :key="entry.path"
                data-entry
                :class="{ selected: selectedPaths.has(entry.path), focused: focusedPath === entry.path, cut: cutPaths.has(entry.path) }"
                :tabindex="focusedPath === entry.path || (!focusedPath && index === 0) ? 0 : -1"
                :aria-selected="selectedPaths.has(entry.path)"
                @click="onEntryClick($event, entry)"
                @dblclick="openEntry(entry)"
                @contextmenu.stop="openContextMenu($event, entry)"
              >
                <td class="fm-check"><input type="checkbox" :aria-label="`Select ${entry.name}`" :checked="selectedPaths.has(entry.path)" @click.stop @change="toggleSelection(entry)"></td>
                <td>
                  <div class="fm-name">
                    <span class="fm-icon" :class="{ folder: entry.isDirectory }"><component :is="fileIcons[entry.kind]" :size="15" aria-hidden="true" /></span>
                    <span v-if="renamingPath === entry.path" class="fm-rename-box">
                      <input
                        v-model="renameValue"
                        class="fm-rename"
                        type="text"
                        aria-label="New name"
                        :aria-invalid="Boolean(renameError)"
                        @click.stop
                        @dblclick.stop
                        @keydown.enter.prevent.stop="commitRename"
                        @keydown.esc.prevent.stop="cancelRename(); focusList()"
                        @keydown.stop
                        @blur="commitRename"
                      >
                      <small v-if="renameError" role="alert">{{ renameError }}</small>
                    </span>
                    <span v-else class="fm-name-text">{{ entry.name }}</span>
                  </div>
                </td>
                <td>{{ formatDate(entry.modifiedAt) }}</td>
                <td>{{ KIND_LABELS[entry.kind] }}</td>
                <td class="fm-number">{{ entry.isDirectory ? '—' : formatBytes(entry.size) }}</td>
                <td><span v-if="entry.shared" class="ui-pill info"><Link2 :size="12" aria-hidden="true" /> SMB share</span><span v-else class="ui-pill muted">Only this NAS</span></td>
              </tr>
            </tbody>
          </table>
          <div v-else class="fm-tiles">
            <div
              v-for="(entry, index) in visibleEntries"
              :key="entry.path"
              data-entry
              class="fm-tile"
              :class="{ selected: selectedPaths.has(entry.path), focused: focusedPath === entry.path, cut: cutPaths.has(entry.path) }"
              :tabindex="focusedPath === entry.path || (!focusedPath && index === 0) ? 0 : -1"
              role="option"
              :aria-selected="selectedPaths.has(entry.path)"
              :title="entry.name"
              @click="onEntryClick($event, entry)"
              @dblclick="openEntry(entry)"
              @contextmenu.stop="openContextMenu($event, entry)"
            >
              <span class="fm-icon large" :class="{ folder: entry.isDirectory }"><component :is="fileIcons[entry.kind]" :size="22" aria-hidden="true" /></span>
              <span v-if="renamingPath === entry.path" class="fm-rename-box">
                <input v-model="renameValue" class="fm-rename" type="text" aria-label="New name" @click.stop @dblclick.stop @keydown.enter.prevent.stop="commitRename" @keydown.esc.prevent.stop="cancelRename(); focusList()" @keydown.stop @blur="commitRename">
                <small v-if="renameError" role="alert">{{ renameError }}</small>
              </span>
              <span v-else class="fm-name-text">{{ entry.name }}</span>
            </div>
          </div>
        </section>

        <aside v-if="detailsOpen" class="ui-card fm-details" aria-label="Details">
          <template v-if="focusedEntry">
            <div class="fm-details-head">
              <span class="fm-icon large" :class="{ folder: focusedEntry.isDirectory }"><component :is="fileIcons[focusedEntry.kind]" :size="22" aria-hidden="true" /></span>
              <strong>{{ focusedEntry.name }}</strong>
            </div>
            <dl>
              <div><dt>Type</dt><dd>{{ KIND_LABELS[focusedEntry.kind] }}</dd></div>
              <div v-if="!focusedEntry.isDirectory"><dt>Size</dt><dd>{{ formatBytes(focusedEntry.size) }}</dd></div>
              <div><dt>Modified</dt><dd>{{ formatDate(focusedEntry.modifiedAt) }}</dd></div>
              <div><dt>Sharing</dt><dd>{{ focusedEntry.shared ? 'Shared on the network over SMB' : 'Only on this NAS' }}</dd></div>
              <div><dt>Path</dt><dd class="fm-path">{{ focusedEntry.path }}</dd></div>
            </dl>
            <div class="fm-details-actions">
              <button v-if="focusedEntry.isDirectory" class="ui-button primary" type="button" @click="openEntry(focusedEntry)">Open</button>
              <button v-else class="ui-button primary" type="button" :disabled="!canOperate || !canDownload || operating" @click="downloadSelected">Download</button>
              <button class="ui-button" type="button" :disabled="!singleSelection" @click="copyPath">Copy path</button>
            </div>
          </template>
          <template v-else>
            <div class="fm-details-head"><span class="fm-icon large folder"><Folder :size="22" aria-hidden="true" /></span><strong>{{ currentFolderName }}</strong></div>
            <dl>
              <div><dt>Contains</dt><dd>{{ plural(entries.length) }}</dd></div>
              <div><dt>Path</dt><dd class="fm-path">{{ currentPath }}</dd></div>
              <div><dt>Keys</dt><dd>Ctrl+X cut · Ctrl+C copy · Ctrl+V paste · F2 rename · Del delete · Enter open · Backspace up</dd></div>
            </dl>
          </template>
        </aside>
      </div>

      <footer class="fm-status">
        <span>{{ plural(visibleEntries.length) }}<template v-if="hasSelection"> · {{ selectedEntries.length }} selected<template v-if="selectedSize"> ({{ formatBytes(selectedSize) }})</template></template></span>
        <span v-if="clipboard" class="fm-clipboard">
          {{ plural(clipboard.entries.length) }} {{ clipboard.type === 'move' ? 'cut' : 'copied' }}
          <button class="ui-button primary" type="button" :disabled="!canOperate || operating" @click="paste">Paste here</button>
          <button class="ui-icon-button" type="button" aria-label="Clear the clipboard" @click="clipboard = null"><X :size="14" aria-hidden="true" /></button>
        </span>
        <span class="fm-spacer" />
        <span v-if="!hasSelection && !clipboard" class="fm-hint">Double-click a folder to open it. Right-click for the menu.</span>
        <span v-if="snapshot.storage" class="ui-pill muted">{{ formatBytes(snapshot.storage.available) }} free of {{ formatBytes(snapshot.storage.total) }}</span>
      </footer>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>Files did not load</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshFiles('/DATA')">Try again</button>
    </div>
    <div v-else class="ui-state" role="status">Loading files…</div>

    <div v-if="contextMenu" class="ui-menu fm-context" role="menu" aria-label="File commands" :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }" @click.stop>
      <button v-if="singleSelection?.isDirectory" type="button" role="menuitem" @click="openEntry(singleSelection)"><Folder :size="15" aria-hidden="true" /> Open <span>Enter</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !hasSelection" @click="setClipboard('move')"><Scissors :size="15" aria-hidden="true" /> Cut <span>Ctrl+X</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !hasSelection" @click="setClipboard('copy')"><Copy :size="15" aria-hidden="true" /> Copy <span>Ctrl+C</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !clipboard" @click="paste"><ClipboardPaste :size="15" aria-hidden="true" /> Paste <span>Ctrl+V</span></button>
      <hr>
      <button type="button" role="menuitem" :disabled="!canOperate || !singleSelection" @click="startRename()"><Pencil :size="15" aria-hidden="true" /> Rename <span>F2</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !canDownload" @click="downloadSelected"><ArrowDownToLine :size="15" aria-hidden="true" /> Download</button>
      <button type="button" role="menuitem" :disabled="!singleSelection" @click="copyPath"><Link2 :size="15" aria-hidden="true" /> Copy path</button>
      <hr>
      <button type="button" role="menuitem" :disabled="!canOperate" @click="createNew('folder')"><FolderPlus :size="15" aria-hidden="true" /> New folder</button>
      <button type="button" role="menuitem" class="danger" :disabled="!canOperate || !hasSelection" @click="openDelete"><Trash2 :size="15" aria-hidden="true" /> Delete <span>Del</span></button>
    </div>

    <div v-if="deleteOpen" class="ui-dialog-backdrop" role="presentation" @click.self="closeDelete">
      <section ref="deleteDialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="fm-delete-title">
        <button class="ui-icon-button ui-dialog-close" type="button" aria-label="Close" :disabled="operating" @click="closeDelete"><X :size="16" aria-hidden="true" /></button>
        <h2 id="fm-delete-title">Delete {{ singleSelection ? `“${singleSelection.name}”` : plural(selectedEntries.length) }} for good?</h2>
        <p>There is no recycle bin yet, so this cannot be undone.{{ selectedEntries.some((entry) => entry.isDirectory) ? ' Everything inside the folder goes with it.' : '' }}</p>
        <ul v-if="!singleSelection" class="fm-delete-list"><li v-for="entry in selectedEntries.slice(0, 6)" :key="entry.path">{{ entry.name }}</li><li v-if="selectedEntries.length > 6">and {{ selectedEntries.length - 6 }} more</li></ul>
        <label v-if="deleteNeedsPhrase" class="fm-delete-phrase">
          <span>Type <b>{{ DELETE_PHRASE }}</b> to confirm</span>
          <input v-model="deletePhrase" type="text" autocomplete="off" spellcheck="false" data-modal-initial-focus @keydown.enter.prevent="confirmDelete">
        </label>
        <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ failure }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="operating" :data-modal-initial-focus="deleteNeedsPhrase ? undefined : ''" @click="closeDelete">Cancel</button>
          <button class="ui-button danger solid" type="button" :disabled="!deleteAllowed || operating" @click="confirmDelete">{{ operating ? 'Deleting…' : 'Delete for good' }}</button>
        </div>
      </section>
    </div>
  </main>
</template>
