<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle,
  Archive,
  ArrowDownToLine,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  CheckCircle2,
  Clipboard,
  CloudOff,
  Code2,
  Copy,
  File,
  FileAudio,
  FileImage,
  FileText,
  FileVideo,
  Files,
  Folder,
  FolderOpen,
  FolderPlus,
  Grid2X2,
  HardDrive,
  History,
  Link2Off,
  List,
  LoaderCircle,
  MoreHorizontal,
  Pencil,
  RefreshCw,
  Scissors,
  Search,
  ShieldCheck,
  Trash2,
  Upload,
  WalletCards,
  X,
} from '@lucide/vue'
import type { Component } from 'vue'
import { useFiles } from '@/composables/use-files'
import { useModalFocus } from '@/composables/use-modal-focus'
import { filesService } from '@/services/files'
import type { FileClipboard, FileEntry, FileKind } from '@/types/files'

type SortMode = 'name-asc' | 'name-desc' | 'modified-desc' | 'size-desc'
type DialogMode = 'folder' | 'rename' | 'delete' | null

const props = withDefaults(defineProps<{ searchQuery?: string }>(), { searchQuery: '' })
const { snapshot, loading, refreshing, error, refreshFiles } = useFiles()
const selectedPaths = ref(new Set<string>())
const focusedPath = ref<string | null>(null)
const viewMode = ref<'list' | 'grid'>('list')
const sortMode = ref<SortMode>('name-asc')
const localQuery = ref('')
const history = ref<string[]>(['/DATA'])
const historyIndex = ref(0)
const clipboard = ref<FileClipboard | null>(null)
const dialogMode = ref<DialogMode>(null)
const dialogValue = ref('')
const dialogError = ref('')
const operating = ref(false)
const uploadInput = ref<HTMLInputElement | null>(null)
const filesDialog = ref<HTMLElement | null>(null)
const notice = ref<{ tone: 'success' | 'warning'; message: string } | null>(null)

const entries = computed(() => snapshot.value?.entries ?? [])
const selectedEntries = computed(() => entries.value.filter((entry) => selectedPaths.value.has(entry.path)))
const focusedEntry = computed(() => entries.value.find((entry) => entry.path === focusedPath.value)
  || selectedEntries.value[0] || null)
const combinedQuery = computed(() => `${props.searchQuery} ${localQuery.value}`.trim().toLocaleLowerCase())
const visibleEntries = computed(() => entries.value.filter((entry) => !combinedQuery.value
  || `${entry.name} ${entry.kind} ${entry.shared ? 'shared smb' : ''}`.toLocaleLowerCase().includes(combinedQuery.value))
  .sort((left, right) => {
    if (left.isDirectory !== right.isDirectory) return Number(right.isDirectory) - Number(left.isDirectory)
    if (sortMode.value === 'name-desc') return right.name.localeCompare(left.name)
    if (sortMode.value === 'modified-desc') return Date.parse(right.modifiedAt) - Date.parse(left.modifiedAt)
    if (sortMode.value === 'size-desc') return right.size - left.size || left.name.localeCompare(right.name)
    return left.name.localeCompare(right.name)
  }))
const breadcrumb = computed(() => {
  const parts = (snapshot.value?.currentPath || '/DATA').split('/').filter(Boolean)
  return parts.map((name, index) => ({ name: index === 0 ? 'Root' : name, path: `/${parts.slice(0, index + 1).join('/')}` }))
})
const canGoBack = computed(() => historyIndex.value > 0)
const canGoForward = computed(() => historyIndex.value < history.value.length - 1)
const currentFolderName = computed(() => snapshot.value?.currentPath.split('/').pop() || 'DATA')
const sharedCount = computed(() => entries.value.filter((entry) => entry.shared).length)
const canOperate = computed(() => snapshot.value?.hardenedOperationsAvailable === true)
const directoryAvailable = computed(() => snapshot.value?.directoryAvailable !== false)

const fileIcons: Record<FileKind, Component> = {
  folder: Folder, image: FileImage, video: FileVideo, audio: FileAudio,
  document: FileText, archive: Archive, code: Code2, file: File,
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 1) return bytes === 0 ? '0 B' : '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const index = Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024)))
  return `${(bytes / 1024 ** index).toFixed(index > 1 ? 1 : 0)} ${units[index]}`
}

function formatDate(value: string): string {
  if (!value || !Number.isFinite(Date.parse(value))) return 'Not reported'
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(Date.parse(value))
}

function clearSelection(): void {
  selectedPaths.value = new Set()
  focusedPath.value = null
}

async function navigate(path: string, record = true): Promise<void> {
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
  const current = snapshot.value?.currentPath || '/DATA'
  if (current === '/DATA') return
  void navigate(current.slice(0, current.lastIndexOf('/')) || '/DATA')
}

function toggleSelection(entry: FileEntry): void {
  const next = new Set(selectedPaths.value)
  if (next.has(entry.path)) next.delete(entry.path)
  else next.add(entry.path)
  selectedPaths.value = next
  focusedPath.value = entry.path
}

function focusEntry(entry: FileEntry): void {
  focusedPath.value = entry.path
  selectedPaths.value = new Set([entry.path])
}

function openEntry(entry: FileEntry): void {
  if (entry.isDirectory) void navigate(entry.path)
  else focusEntry(entry)
}

function selectAll(checked: boolean): void {
  selectedPaths.value = checked ? new Set(visibleEntries.value.map((entry) => entry.path)) : new Set()
}

function setClipboard(type: 'copy' | 'move'): void {
  if (!canOperate.value || !selectedEntries.value.length) return
  clipboard.value = { type, entries: [...selectedEntries.value] }
  notice.value = { tone: 'success', message: `${selectedEntries.value.length} item${selectedEntries.value.length === 1 ? '' : 's'} ready to ${type === 'copy' ? 'copy' : 'move'}. Navigate to a destination and choose Paste.` }
}

async function paste(): Promise<void> {
  if (!canOperate.value || !clipboard.value || !snapshot.value) return
  operating.value = true
  dialogError.value = ''
  try {
    await filesService.operate(clipboard.value.type, clipboard.value.entries, snapshot.value.currentPath)
    const moved = clipboard.value.type === 'move'
    notice.value = { tone: 'success', message: `${clipboard.value.entries.length} item${clipboard.value.entries.length === 1 ? '' : 's'} ${moved ? 'moved' : 'copied'} successfully.` }
    if (moved) clipboard.value = null
    await refreshFiles(snapshot.value.currentPath, true)
    clearSelection()
  } catch (reason) { dialogError.value = reason instanceof Error ? reason.message : 'Paste operation failed.' }
  finally { operating.value = false }
}

function openDialog(mode: Exclude<DialogMode, null>): void {
  if (!canOperate.value) return
  dialogMode.value = mode
  dialogError.value = ''
  dialogValue.value = mode === 'rename' ? selectedEntries.value[0]?.name || '' : ''
}

function closeDialog(): void {
  if (operating.value) return
  dialogMode.value = null
  dialogValue.value = ''
  dialogError.value = ''
}

async function submitDialog(): Promise<void> {
  if (!snapshot.value || !dialogMode.value) return
  operating.value = true
  dialogError.value = ''
  try {
    if (dialogMode.value === 'folder') {
      await filesService.createFolder(snapshot.value.currentPath, dialogValue.value)
      notice.value = { tone: 'success', message: `Folder “${dialogValue.value.trim()}” created.` }
    } else if (dialogMode.value === 'rename' && selectedEntries.value.length === 1) {
      await filesService.rename(selectedEntries.value[0], dialogValue.value)
      notice.value = { tone: 'success', message: 'Item renamed successfully.' }
    } else if (dialogMode.value === 'delete' && dialogValue.value === 'DELETE PERMANENTLY') {
      await filesService.deletePermanently(selectedEntries.value)
      notice.value = { tone: 'warning', message: `${selectedEntries.value.length} item${selectedEntries.value.length === 1 ? '' : 's'} permanently deleted. This operation cannot be undone.` }
    } else {
      throw new Error('Enter the exact confirmation phrase.')
    }
    dialogMode.value = null
    dialogValue.value = ''
    dialogError.value = ''
    clearSelection()
    await refreshFiles(snapshot.value.currentPath, true)
  } catch (reason) { dialogError.value = reason instanceof Error ? reason.message : 'The file operation failed.' }
  finally { operating.value = false }
}

async function uploadFiles(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const selected = [...(input.files ?? [])]
  if (!canOperate.value || !selected.length || !snapshot.value) return
  operating.value = true
  dialogError.value = ''
  try {
    for (const file of selected) await filesService.upload(snapshot.value.currentPath, file)
    notice.value = { tone: 'success', message: `${selected.length} file${selected.length === 1 ? '' : 's'} uploaded without overwriting existing data.` }
    await refreshFiles(snapshot.value.currentPath, true)
  } catch (reason) { dialogError.value = reason instanceof Error ? reason.message : 'Upload failed.' }
  finally { operating.value = false; input.value = '' }
}

async function downloadSelected(): Promise<void> {
  if (!canOperate.value || selectedEntries.value.length !== 1 || selectedEntries.value[0].isDirectory) return
  operating.value = true
  dialogError.value = ''
  try {
    const result = await filesService.download(selectedEntries.value)
    const url = URL.createObjectURL(result.blob)
    const link = document.createElement('a')
    link.href = url
    link.download = result.filename
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(url), 1_000)
  } catch (reason) { dialogError.value = reason instanceof Error ? reason.message : 'Download failed.' }
  finally { operating.value = false }
}

async function copyPath(): Promise<void> {
  if (selectedEntries.value.length !== 1) return
  try {
    await navigator.clipboard.writeText(selectedEntries.value[0].path)
    notice.value = { tone: 'success', message: 'Virtual File Manager path copied.' }
  } catch { dialogError.value = 'Clipboard access is unavailable in this browser context.' }
}

watch(entries, () => {
  const valid = new Set(entries.value.map((entry) => entry.path))
  selectedPaths.value = new Set([...selectedPaths.value].filter((path) => valid.has(path)))
  if (focusedPath.value && !valid.has(focusedPath.value)) focusedPath.value = null
})

useModalFocus(computed(() => Boolean(dialogMode.value)), filesDialog, closeDialog, {
  canClose: () => !operating.value,
  initialFocus: '[data-modal-initial-focus]',
})

onMounted(() => void refreshFiles('/DATA'))
</script>

<template>
  <main class="dashboard-page files-page">
    <div v-if="snapshot" class="files-content">
      <header class="files-heading"><div><span class="files-heading-icon"><FolderOpen :size="24" /></span><section><p>SECURE LOCAL WORKSPACE</p><h1>File Manager</h1><small>Browse and organize files inside the hardened /DATA boundary.</small></section></div><section><button type="button" disabled><History :size="14" /> Activity</button><a href="/ui-v2/#/settings"><MoreHorizontal :size="14" /> Settings</a></section></header>
      <div class="files-boundary" :class="{ compatibility: !canOperate }"><ShieldCheck v-if="canOperate" :size="15" /><AlertTriangle v-else :size="15" /><span>{{ canOperate ? 'Every operation is confined to /DATA. Hidden paths, traversal, symlinks and implicit overwrite are rejected by the server. Deletion is permanent because no trash or snapshot API exists.' : 'Core upgrade required. Files and operations stay unavailable because the legacy directory API cannot enforce the hardened symlink boundary.' }}</span></div>
      <div v-if="snapshot.warnings.length" class="apps-notice warning"><AlertTriangle :size="15" /> {{ snapshot.warnings.join(' ') }}</div>
      <div v-if="notice" class="apps-notice" :class="notice.tone"><CheckCircle2 v-if="notice.tone === 'success'" :size="15" /><AlertTriangle v-else :size="15" />{{ notice.message }}<button type="button" aria-label="Dismiss message" @click="notice = null"><X :size="13" /></button></div>
      <div v-if="dialogError && !dialogMode" class="apps-notice error"><AlertTriangle :size="15" />{{ dialogError }}<button type="button" aria-label="Dismiss error" @click="dialogError = ''"><X :size="13" /></button></div>

      <section class="files-summary-grid">
        <article class="dashboard-card" :class="{ unavailable: !directoryAvailable }"><span class="tone-blue"><Files :size="20" /></span><div><small>Current Items</small><strong>{{ directoryAvailable ? entries.length : '—' }}</strong><p>{{ directoryAvailable ? 'Live directory entries' : 'Directory unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !directoryAvailable }"><span class="tone-cyan"><Folder :size="20" /></span><div><small>Folders</small><strong>{{ directoryAvailable ? entries.filter((entry) => entry.isDirectory).length : '—' }}</strong><p>{{ directoryAvailable ? 'At this directory level' : 'Directory unavailable' }}</p></div></article>
        <article class="dashboard-card" :class="{ unavailable: !directoryAvailable }"><span class="tone-violet"><Link2Off :size="20" /></span><div><small>SMB Shared</small><strong>{{ directoryAvailable ? sharedCount : '—' }}</strong><p>{{ directoryAvailable ? 'Configuration observations' : 'Share state unavailable' }}</p></div></article>
        <article class="dashboard-card"><span class="tone-amber"><HardDrive :size="20" /></span><div><small>Storage Used</small><strong>{{ snapshot.storage ? `${snapshot.storage.percent.toFixed(0)}%` : 'Unknown' }}</strong><p>{{ snapshot.storage ? `${formatBytes(snapshot.storage.used)} / ${formatBytes(snapshot.storage.total)}` : 'Capacity unavailable' }}</p></div></article>
        <article class="dashboard-card"><span class="tone-green"><WalletCards :size="20" /></span><div><small>Storage Free</small><strong>{{ snapshot.storage ? formatBytes(snapshot.storage.available) : 'Unknown' }}</strong><p>Available in the main pool</p></div></article>
      </section>

      <section class="dashboard-card files-toolbar" aria-label="File operations">
        <button type="button" :disabled="!canOperate" @click="openDialog('folder')"><FolderPlus :size="14" /> New Folder</button>
        <button type="button" :disabled="!canOperate || operating" @click="uploadInput?.click()"><Upload :size="14" /> Upload</button><input ref="uploadInput" class="visually-hidden" type="file" multiple @change="uploadFiles">
        <i />
        <button type="button" :disabled="!canOperate || !selectedEntries.length" @click="setClipboard('move')"><Scissors :size="14" /> Cut</button>
        <button type="button" :disabled="!canOperate || !selectedEntries.length" @click="setClipboard('copy')"><Copy :size="14" /> Copy</button>
        <button type="button" :disabled="!canOperate || !clipboard || operating" @click="paste"><Clipboard :size="14" /> Paste</button>
        <button type="button" :disabled="!canOperate || selectedEntries.length !== 1 || selectedEntries[0]?.shared" @click="openDialog('rename')"><Pencil :size="14" /> Rename</button>
        <button type="button" :disabled="!canOperate || selectedEntries.length !== 1 || selectedEntries[0]?.isDirectory || operating" @click="downloadSelected"><ArrowDownToLine :size="14" /> Download</button>
        <button type="button" :disabled="selectedEntries.length !== 1" @click="copyPath"><Copy :size="14" /> Copy Path</button>
        <button type="button" disabled title="Secure share-link API is unavailable"><Link2Off :size="14" /> Share</button>
        <button class="danger" type="button" :disabled="!canOperate || !selectedEntries.length || selectedEntries.some((entry) => entry.shared)" @click="openDialog('delete')"><Trash2 :size="14" /> Delete</button>
      </section>

      <section class="dashboard-card files-pathbar">
        <div class="files-navigation-buttons"><button type="button" :disabled="!canGoBack" aria-label="Back" @click="goHistory(-1)"><ArrowLeft :size="14" /></button><button type="button" :disabled="!canGoForward" aria-label="Forward" @click="goHistory(1)"><ArrowRight :size="14" /></button><button type="button" :disabled="snapshot.currentPath === '/DATA'" aria-label="Parent folder" @click="goUp"><ArrowUp :size="14" /></button></div>
        <nav aria-label="Current directory"><button v-for="crumb in breadcrumb" :key="crumb.path" type="button" @click="navigate(crumb.path)">{{ crumb.name }}</button></nav>
        <div class="files-directory-search"><Search :size="13" /><input v-model="localQuery" type="search" :placeholder="`Search in ${currentFolderName}...`"></div>
        <select v-model="sortMode" aria-label="Sort files"><option value="name-asc">Name A–Z</option><option value="name-desc">Name Z–A</option><option value="modified-desc">Newest</option><option value="size-desc">Largest</option></select>
        <div class="files-view-toggle"><button type="button" :class="{ active: viewMode === 'grid' }" aria-label="Grid view" @click="viewMode = 'grid'"><Grid2X2 :size="14" /></button><button type="button" :class="{ active: viewMode === 'list' }" aria-label="List view" @click="viewMode = 'list'"><List :size="14" /></button></div>
        <button class="files-refresh" type="button" :disabled="refreshing" aria-label="Refresh directory" @click="refreshFiles(snapshot.currentPath, true)"><RefreshCw :size="14" :class="{ spinning: refreshing }" /></button>
      </section>

      <section class="files-browser-grid">
        <aside class="dashboard-card files-sidebar"><div><strong><Folder :size="13" /> Local Files</strong><span>/DATA</span></div><button type="button" :class="{ active: snapshot.currentPath === '/DATA' }" @click="navigate('/DATA')"><HardDrive :size="14" /> Root</button><button v-for="folder in snapshot.rootFolders" :key="folder.path" type="button" :class="{ active: snapshot.currentPath === folder.path }" @click="navigate(folder.path)"><Folder :size="14" />{{ folder.name }}</button><section><p>EXTERNAL LOCATIONS</p><button type="button" disabled><CloudOff :size="14" /> Cloud providers</button><button type="button" disabled><Link2Off :size="14" /> Network shares</button></section></aside>

        <article class="dashboard-card files-list-panel">
          <div v-if="viewMode === 'list'" class="files-table-scroll"><table><thead><tr><th><input type="checkbox" :checked="visibleEntries.length > 0 && visibleEntries.every((entry) => selectedPaths.has(entry.path))" aria-label="Select all visible files" @change="selectAll(($event.target as HTMLInputElement).checked)"></th><th>Name</th><th>Type</th><th>Size</th><th>Modified</th><th>Share</th></tr></thead><tbody><tr v-for="entry in visibleEntries" :key="entry.path" :class="{ selected: selectedPaths.has(entry.path), focused: focusedPath === entry.path }" :aria-selected="selectedPaths.has(entry.path)" @click="focusEntry(entry)" @focusin="focusedPath = entry.path" @dblclick="openEntry(entry)"><td @click.stop><input type="checkbox" :checked="selectedPaths.has(entry.path)" :aria-label="`Select ${entry.name}`" @change="toggleSelection(entry)"></td><td><span :class="`kind-${entry.kind}`"><component :is="fileIcons[entry.kind]" :size="17" /></span><button type="button" @click.stop="openEntry(entry)">{{ entry.name }}</button></td><td>{{ entry.isDirectory ? 'Folder' : entry.kind }}</td><td>{{ entry.isDirectory ? '—' : formatBytes(entry.size) }}</td><td>{{ formatDate(entry.modifiedAt) }}</td><td><span v-if="entry.shared" class="file-shared">SMB</span><span v-else>—</span></td></tr></tbody></table></div>
          <div v-else class="files-card-grid"><button v-for="entry in visibleEntries" :key="entry.path" type="button" :class="['dashboard-card', `kind-${entry.kind}`, { selected: selectedPaths.has(entry.path), focused: focusedPath === entry.path }]" :aria-pressed="selectedPaths.has(entry.path)" @focus="focusedPath = entry.path" @click="toggleSelection(entry)" @dblclick="openEntry(entry)"><component :is="fileIcons[entry.kind]" :size="30" /><strong>{{ entry.name }}</strong><span>{{ entry.isDirectory ? 'Folder' : formatBytes(entry.size) }}</span><em v-if="entry.shared">SMB shared</em></button></div>
          <div v-if="!visibleEntries.length" class="files-empty" :class="{ unavailable: !directoryAvailable }"><AlertTriangle v-if="!directoryAvailable" :size="29" /><FolderOpen v-else :size="29" /><strong>{{ !directoryAvailable ? 'Directory data unavailable' : entries.length ? 'No matching items' : 'This folder is empty' }}</strong><span>{{ !directoryAvailable ? 'Retry before treating this directory as empty.' : entries.length ? 'Clear the directory or header search to see files.' : 'Create a folder or upload files to begin.' }}</span></div>
          <footer><span>{{ selectedEntries.length }} selected</span><span>{{ visibleEntries.length }} of {{ entries.length }} items</span></footer>
        </article>

        <aside class="dashboard-card files-details-panel"><template v-if="focusedEntry"><header><span :class="`kind-${focusedEntry.kind}`"><component :is="fileIcons[focusedEntry.kind]" :size="31" /></span><div><h2>{{ focusedEntry.name }}</h2><small>{{ focusedEntry.isDirectory ? 'Folder' : focusedEntry.kind }}</small></div></header><dl><div><dt>Virtual path</dt><dd>{{ focusedEntry.path }}</dd></div><div><dt>Size</dt><dd>{{ focusedEntry.isDirectory ? 'Calculated on demand unavailable' : formatBytes(focusedEntry.size) }}</dd></div><div><dt>Modified</dt><dd>{{ formatDate(focusedEntry.modifiedAt) }}</dd></div><div><dt>SMB share</dt><dd>{{ focusedEntry.shared ? `Configured${focusedEntry.shareId ? ` · #${focusedEntry.shareId}` : ''}` : 'Not configured' }}</dd></div></dl><button v-if="focusedEntry.isDirectory" type="button" @click="openEntry(focusedEntry)"><FolderOpen :size="14" /> Open Folder</button><button v-else type="button" :disabled="!canOperate" @click="downloadSelected"><ArrowDownToLine :size="14" /> {{ canOperate ? 'Download File' : 'Upgrade Core to Download' }}</button><button type="button" disabled><Link2Off :size="14" /> Secure Link Unavailable</button></template><div v-else class="files-detail-empty"><File :size="27" /><strong>Select an item</strong><span>Details and supported actions will appear here.</span></div></aside>
      </section>

      <section class="files-capability-grid"><article class="dashboard-card"><CloudOff :size="17" /><div><strong>Cloud Locations</strong><span>Discovery is disabled because the legacy cloud endpoint can hang indefinitely.</span></div><em>GATED</em></article><article class="dashboard-card"><History :size="17" /><div><strong>Version History & Trash</strong><span>No snapshot, revision or recoverable-trash contract exists.</span></div><em>GATED</em></article><article class="dashboard-card"><Link2Off :size="17" /><div><strong>Secure Share Links</strong><span>SMB configuration is not an expiring, scoped sharing link.</span></div><em>GATED</em></article><article class="dashboard-card"><RefreshCw :size="17" /><div><strong>Cross-device Sync</strong><span>File peers do not expose sync jobs, offline files or conflict state.</span></div><em>GATED</em></article></section>
    </div>
    <div v-else-if="error" class="dashboard-state dashboard-error" role="alert"><AlertTriangle :size="30" /><h1>File Manager unavailable</h1><p>{{ error }}</p><button class="secondary-button" type="button" @click="refreshFiles('/DATA')">Try again</button></div>
    <div v-else class="dashboard-loading" role="status"><LoaderCircle :size="18" class="spinning" /> Loading protected local files…</div>

    <div v-if="dialogMode" class="app-modal-backdrop" role="presentation" @click.self="closeDialog"><section ref="filesDialog" class="app-modal files-dialog" role="dialog" aria-modal="true" :aria-label="dialogMode === 'folder' ? 'Create folder' : dialogMode === 'rename' ? 'Rename item' : 'Permanently delete items'" tabindex="-1"><button class="app-modal-close" type="button" aria-label="Close dialog" :disabled="operating" @click="closeDialog"><X :size="17" /></button><header><FolderPlus v-if="dialogMode === 'folder'" :size="22" /><Pencil v-else-if="dialogMode === 'rename'" :size="22" /><Trash2 v-else :size="22" /><div><p>{{ dialogMode === 'delete' ? 'DESTRUCTIVE ACTION' : 'LOCAL FILE OPERATION' }}</p><h2>{{ dialogMode === 'folder' ? 'Create New Folder' : dialogMode === 'rename' ? 'Rename Item' : 'Delete Permanently' }}</h2></div></header><p v-if="dialogMode === 'delete'">This immediately removes {{ selectedEntries.length }} selected item{{ selectedEntries.length === 1 ? '' : 's' }}. There is no trash, snapshot or undo API. Type <strong>DELETE PERMANENTLY</strong> to continue.</p><p v-else>{{ dialogMode === 'folder' ? `Create inside ${snapshot?.currentPath}.` : `Rename ${selectedEntries[0]?.name}.` }}</p><label><span>{{ dialogMode === 'delete' ? 'Confirmation phrase' : dialogMode === 'folder' ? 'Folder name' : 'New name' }}</span><input v-model="dialogValue" data-modal-initial-focus type="text" maxlength="255" autocomplete="off" @keyup.enter="submitDialog"></label><div v-if="dialogError" class="apps-notice error"><AlertTriangle :size="14" />{{ dialogError }}</div><footer><button type="button" :disabled="operating" @click="closeDialog">Cancel</button><button type="button" :class="{ danger: dialogMode === 'delete' }" :disabled="operating || !dialogValue || (dialogMode === 'delete' && dialogValue !== 'DELETE PERMANENTLY')" @click="submitDialog"><LoaderCircle v-if="operating" :size="14" class="spinning" />{{ operating ? 'Working…' : dialogMode === 'delete' ? 'Delete Permanently' : 'Save' }}</button></footer></section></div>
  </main>
</template>
