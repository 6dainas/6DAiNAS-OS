<script setup lang="ts">
import { dateLocale, t } from '@/i18n'
import { computed, inject, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle, Archive, ArrowDownToLine, ArrowLeft, ArrowRight, ArrowUp, ChevronDown, ClipboardPaste, Code2, Copy,
  File, FileAudio, FileImage, FileText, FileVideo, Folder, FolderPlus, HardDrive, Link2, Network, Pencil, Plus, RefreshCw,
  Scissors, Server, Share2, Trash2, Unlink, Upload, Users, X,
} from '@lucide/vue'
import type { Component } from 'vue'
import FileViewer from '@/components/FileViewer.vue'
import { routeLocationKey } from 'vue-router'
import NetworkShareDialog from '@/components/NetworkShareDialog.vue'
import RecycleBinDialog from '@/components/RecycleBinDialog.vue'
import { useFiles } from '@/composables/use-files'
import { useModalFocus } from '@/composables/use-modal-focus'
import { connectService } from '@/services/connect'
import { filesService } from '@/services/files'
import { isRemotePath } from '@/utils/remote-path'
import type { ConnectRemoteConnection } from '@/types/connect'
import type { FileClipboard, FileEntry, FileKind, ShareAccount } from '@/types/files'

/*
 * Files, UI 2.0 final design: it works like a desktop file manager.
 * A command bar (New, Cut, Copy, Paste, Rename, Download, Delete), an address
 * row, a folder list, the files as a list or tiles, and a details pane.
 * Rename happens in the row. Right-click opens the same commands, and the
 * usual keys work while the list has focus.
 *
 * Delete is permanent: only files deleted over the network, from a shared
 * folder, go to the recycle bin (RecycleBinDialog). One file needs one
 * confirmation; a folder or several items need the phrase typed.
 *
 * A file opens in the FileViewer, over the page.
 *
 * Upload has its own button, and files can be dropped on the list. Each file
 * is sent on its own, so one that already exists is skipped, not overwritten,
 * and the rest still go up.
 *
 * Share puts a folder on the network over SMB (Samba), as the classic
 * dashboard does, and shows the addresses and the share account to sign in
 * with. Stop sharing leaves the folder and its files in place.
 */

type SortMode = 'name-asc' | 'name-desc' | 'modified-desc' | 'size-desc'
type NewKind = 'folder' | 'txt' | 'md'

const DELETE_PHRASE = 'DELETE PERMANENTLY'
const NEW_NAMES: Record<NewKind, string> = { folder: t('New folder'), txt: 'New text file.txt', md: 'New file.md' }
const KIND_LABELS: Record<FileKind, string> = {
  folder: t('Folder'), image: t('Image'), video: t('Video'), audio: t('Audio'), document: t('Document'), archive: t('Archive'), code: t('Code'), file: t('File'),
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
const binOpen = ref(false)
const openFile = ref<FileEntry | null>(null)
const deletePhrase = ref('')
const uploadInput = ref<HTMLInputElement | null>(null)
const uploadProgress = ref<{ done: number; total: number; name: string } | null>(null)
const dropActive = ref(false)
const listRegion = ref<HTMLElement | null>(null)
const deleteDialog = ref<HTMLElement | null>(null)
// The share dialog: how to connect to a shared folder, or a check before sharing stops.
const shareDialog = ref<{ mode: 'connect' | 'stop'; entry: FileEntry } | null>(null)
const shareDialogOpen = computed(() => shareDialog.value !== null)
const shareDialogElement = ref<HTMLElement | null>(null)
const shareAccount = ref<ShareAccount | null>(null)
const shareAccountError = ref('')
const showPassword = ref(false)
const newPassword = ref('')
const changingPassword = ref(false)
const shareFailure = ref('')
const nasHost = typeof window === 'undefined' ? '' : (window.location.hostname.includes(':') ? `[${window.location.hostname}]` : window.location.hostname)
let committingRename = false
// Shared folders of other computers (#220). /mnt/<computer> lists its folders and cannot be changed itself.
const computers = ref<ConnectRemoteConnection[]>([])
const connectOpen = ref(false)
// Connect opens a computer here with ?path=. The router is optional, so the page also works on its own.
const route = inject(routeLocationKey, null)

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
  if (isRemotePath(currentPath.value)) {
    return parts.slice(1).map((name, index) => ({ name, path: `/${parts.slice(0, index + 2).join('/')}` }))
  }
  return parts.map((name, index) => ({ name: index === 0 ? t('Home') : name, path: `/${parts.slice(0, index + 1).join('/')}` }))
})
const currentFolderName = computed(() => breadcrumb.value[breadcrumb.value.length - 1]?.name || t('Home'))
const canGoBack = computed(() => historyIndex.value > 0)
const canGoForward = computed(() => historyIndex.value < history.value.length - 1)
const canGoUp = computed(() => breadcrumb.value.length > 1)
const atComputer = computed(() => isRemotePath(currentPath.value) && breadcrumb.value.length === 1)
const canOperate = computed(() => snapshot.value?.hardenedOperationsAvailable === true && !atComputer.value)
const directoryAvailable = computed(() => snapshot.value?.directoryAvailable !== false)
const hasSelection = computed(() => selectedEntries.value.length > 0)
const canDownload = computed(() => Boolean(singleSelection.value && !singleSelection.value.isDirectory))
// Share works on one folder at a time.
const shareTarget = computed(() => (singleSelection.value?.isDirectory && !isRemotePath(singleSelection.value.path) ? singleSelection.value : null))
const shareWindowsPath = computed(() => (shareDialog.value ? `\\\\${nasHost}\\${shareDialog.value.entry.name}` : ''))
const shareMacPath = computed(() => (shareDialog.value ? `smb://${nasHost}/${encodeURIComponent(shareDialog.value.entry.name)}` : ''))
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
  return new Intl.DateTimeFormat(dateLocale(), { dateStyle: 'medium', timeStyle: 'short' }).format(Date.parse(value))
}

function plural(count: number, word: 'item' | 'file' = 'item'): string {
  if (word === 'file') return count === 1 ? t('1 file') : t('{count} files', { count })
  return count === 1 ? t('1 item') : t('{count} items', { count })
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
  closeMenus()
  if (entry.isDirectory) void navigate(entry.path)
  else {
    selectOnly(entry)
    openFile.value = entry
  }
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
  }, t('The item could not be created.'))
  if (!created) return
  const entry = entries.value.find((item) => item.name === name)
  if (entry) {
    selectOnly(entry)
    startRename(entry)
  } else notice.value = { tone: 'ok', message: t('“{name}” created.', { name }) }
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
    renameError.value = t('“{name}” is already in this folder. Type another name.', { name })
    return
  }
  committingRename = true
  const parent = currentPath.value
  const renamed = await runOperation(async () => {
    await filesService.rename(entry, name)
    await refreshFiles(parent, true)
  }, t('The item could not be renamed.'))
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
  }, t('The items could not be pasted.'))
  if (!done) return
  notice.value = { tone: 'ok', message: held.type === 'move' ? t('{entries} moved to {folder}.', { entries: plural(held.entries.length), folder: currentFolderName.value }) : t('{entries} copied to {folder}.', { entries: plural(held.entries.length), folder: currentFolderName.value }) }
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
  }, t('The items could not be deleted.'))
  if (!done) return
  deleteOpen.value = false
  deletePhrase.value = ''
  if (clipboard.value) {
    const gone = new Set(doomed.map((entry) => entry.path))
    const left = clipboard.value.entries.filter((entry) => !gone.has(entry.path))
    clipboard.value = left.length ? { type: clipboard.value.type, entries: left } : null
  }
  clearSelection()
  notice.value = { tone: 'warn', message: t('{doomed} deleted for good.', { doomed: plural(doomed.length) }) }
}

function openUpload(): void {
  closeMenus()
  if (!canOperate.value || operating.value) return
  uploadInput.value?.click()
}

/**
 * Sends the files one by one into the open folder. A file whose name is
 * already there is skipped, never overwritten, and the rest still go up.
 */
async function uploadList(chosen: File[]): Promise<void> {
  if (!canOperate.value || operating.value || !chosen.length || !snapshot.value) return
  const parent = currentPath.value
  const folderName = currentFolderName.value
  const skipped: string[] = []
  operating.value = true
  failure.value = ''
  notice.value = null
  try {
    for (const [index, file] of chosen.entries()) {
      uploadProgress.value = { done: index, total: chosen.length, name: file.name }
      try {
        await filesService.upload(parent, file)
      } catch (reason) {
        skipped.push(`${file.name}: ${reason instanceof Error ? reason.message : t('the upload failed')}`)
      }
    }
    await refreshFiles(parent, true).catch(() => undefined)
  } finally {
    uploadProgress.value = null
    operating.value = false
  }
  const sent = chosen.length - skipped.length
  if (sent) notice.value = { tone: 'ok', message: t('{sent} uploaded to {folderName}. Nothing was overwritten.', { sent: plural(sent, 'file'), folderName }) }
  if (skipped.length) failure.value = `${t('{files} not uploaded.', { files: plural(skipped.length, 'file') })} ${skipped.join(' · ')}`
}

async function uploadFiles(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const chosen = [...(input.files ?? [])]
  input.value = ''
  await uploadList(chosen)
}

function hasDraggedFiles(event: DragEvent): boolean {
  return [...(event.dataTransfer?.types ?? [])].includes('Files')
}

function onDragOver(event: DragEvent): void {
  if (!hasDraggedFiles(event)) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = canOperate.value ? 'copy' : 'none'
  dropActive.value = canOperate.value && !operating.value
}

function onDragLeave(event: DragEvent): void {
  const next = event.relatedTarget as Node | null
  if (!next || !listRegion.value?.contains(next)) dropActive.value = false
}

async function onDrop(event: DragEvent): Promise<void> {
  if (!hasDraggedFiles(event)) return
  event.preventDefault()
  dropActive.value = false
  // Folders dropped from the computer come through as empty items; only files go up.
  const files = [...(event.dataTransfer?.items ?? [])]
    .filter((item) => item.kind === 'file' && (item.webkitGetAsEntry?.()?.isFile ?? true))
    .map((item) => item.getAsFile())
    .filter((file): file is File => Boolean(file))
  const dropped = files.length ? files : [...(event.dataTransfer?.files ?? [])]
  if (!dropped.length) {
    failure.value = t('Only files can be dropped here. To add a folder, make it with New, then drop its files into it.')
    return
  }
  await uploadList(dropped)
}

async function loadShareAccount(): Promise<void> {
  shareAccountError.value = ''
  try {
    shareAccount.value = await filesService.getShareAccount()
  } catch {
    shareAccount.value = null
    shareAccountError.value = t('The share account did not load. Close this and open it again in a moment.')
  }
}

function openShareConnect(entry: FileEntry): void {
  closeMenus()
  shareFailure.value = ''
  newPassword.value = ''
  showPassword.value = false
  shareDialog.value = { mode: 'connect', entry }
  void loadShareAccount()
}

async function shareSelected(entry: FileEntry | null = shareTarget.value): Promise<void> {
  closeMenus()
  if (!canOperate.value || !entry || !entry.isDirectory) return
  if (entry.shared) return openShareConnect(entry)
  const parent = currentPath.value
  const done = await runOperation(async () => {
    await filesService.shareFolder(entry)
    await refreshFiles(parent, true)
  }, t('The folder could not be shared.'))
  if (!done) return
  const shared = entries.value.find((item) => item.path === entry.path) || { ...entry, shared: true }
  selectOnly(shared)
  notice.value = { tone: 'ok', message: t('“{name}” is now shared on the network.', { name: entry.name }) }
  openShareConnect(shared)
}

function askStopSharing(entry: FileEntry | null = shareTarget.value): void {
  closeMenus()
  if (!canOperate.value || !entry?.shared) return
  shareFailure.value = ''
  shareDialog.value = { mode: 'stop', entry }
}

async function confirmStopSharing(): Promise<void> {
  const entry = shareDialog.value?.entry
  if (!entry || shareDialog.value?.mode !== 'stop') return
  const parent = currentPath.value
  const done = await runOperation(async () => {
    await filesService.stopSharing(entry)
    await refreshFiles(parent, true)
  }, t('Sharing could not be stopped.'))
  if (!done) {
    shareFailure.value = failure.value
    failure.value = ''
    return
  }
  shareDialog.value = null
  notice.value = { tone: 'ok', message: t('“{name}” is no longer shared. The folder and its files are still here.', { name: entry.name }) }
}

function closeShareDialog(): void {
  if (operating.value || changingPassword.value) return
  shareDialog.value = null
  newPassword.value = ''
  shareFailure.value = ''
}

async function changeSharePassword(random: boolean): Promise<void> {
  if (changingPassword.value) return
  changingPassword.value = true
  shareFailure.value = ''
  try {
    shareAccount.value = await filesService.setSharePassword(random ? '' : newPassword.value)
    newPassword.value = ''
    showPassword.value = true
    notice.value = { tone: 'ok', message: t('The share password was changed. Computers that saved the old one will ask again.') }
  } catch (reason) {
    shareFailure.value = reason instanceof Error ? reason.message : t('The password was not changed.')
  } finally {
    changingPassword.value = false
  }
}

async function copyText(value: string, label: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(value)
    notice.value = { tone: 'ok', message: t('{label} copied.', { label }) }
  } catch {
    shareFailure.value = t('This browser did not allow copying. Select the text and copy it yourself.')
  }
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
  }, t('The download failed.'))
}

async function copyPath(): Promise<void> {
  closeMenus()
  if (!singleSelection.value) return
  try {
    await navigator.clipboard.writeText(singleSelection.value.path)
    notice.value = { tone: 'ok', message: t('Path copied.') }
  } catch {
    failure.value = t('This browser did not allow copying to the clipboard.')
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
useModalFocus(shareDialogOpen, shareDialogElement, closeShareDialog, {
  canClose: () => !operating.value && !changingPassword.value,
  initialFocus: '[data-modal-initial-focus]',
})

/** The list is extra: Files works without it. */
async function loadComputers(): Promise<void> {
  try { computers.value = (await connectService.getRemoteConnections()).filter((item) => item.shares.length) } catch { computers.value = [] }
}

function onComputerConnected(connection: ConnectRemoteConnection): void {
  connectOpen.value = false
  void loadComputers()
  void navigate(`/mnt/${connection.host}`)
}

onMounted(() => {
  document.addEventListener('keydown', onDocumentKeydown)
  const wanted = route?.query.path
  void navigate(typeof wanted === 'string' && isRemotePath(wanted) ? wanted : '/DATA')
  void loadComputers()
})
onBeforeUnmount(() => document.removeEventListener('keydown', onDocumentKeydown))
</script>

<template>
  <main class="dashboard-page" @click="closeMenus">
    <div v-if="snapshot" class="fm">
      <!-- The design opens on the command bar; the heading stays for screen readers. -->
      <h1 class="sr-only">{{ t('Files · {currentFolderName}', { currentFolderName }) }}</h1>

      <p v-for="warning in snapshot.warnings" :key="warning" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ warning }}</p>
      <p v-if="!canOperate && !atComputer" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ t('This NAS does not offer the protected file API, so files can be browsed but not changed here.') }}</p>
      <p v-if="failure && !deleteOpen" class="ui-banner bad" role="alert">
        <AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span>
        <button class="ui-icon-button" type="button" :aria-label="t('Dismiss')" @click="failure = ''"><X :size="14" aria-hidden="true" /></button>
      </p>
      <p v-if="uploadProgress" class="ui-banner info fm-upload-progress" role="status">
        <Upload :size="15" aria-hidden="true" />
        <span>{{ t('Uploading {done} of {total}: {name}', { done: uploadProgress.done + 1, total: uploadProgress.total, name: uploadProgress.name }) }}</span>
        <progress :value="uploadProgress.done" :max="uploadProgress.total" :aria-label="t('Upload progress')" />
      </p>
      <p v-if="notice" class="ui-banner" :class="notice.tone" role="status">
        <span>{{ notice.message }}</span>
        <button class="ui-icon-button" type="button" :aria-label="t('Dismiss')" @click="notice = null"><X :size="14" aria-hidden="true" /></button>
      </p>

      <div class="ui-card fm-commands" role="toolbar" :aria-label="t('File commands')">
        <div class="ui-menu-anchor">
          <button class="ui-button primary" type="button" aria-haspopup="menu" :aria-expanded="newMenuOpen" :disabled="!canOperate || operating" @click.stop="newMenuOpen = !newMenuOpen; contextMenu = null">
            <Plus :size="15" aria-hidden="true" /> {{ t('New') }} <ChevronDown :size="14" aria-hidden="true" />
          </button>
          <div v-if="newMenuOpen" class="ui-menu" role="menu" :aria-label="t('New')">
            <button type="button" role="menuitem" @click="createNew('folder')"><FolderPlus :size="15" aria-hidden="true" /> {{ t('Folder') }}</button>
            <button type="button" role="menuitem" @click="createNew('txt')"><FileText :size="15" aria-hidden="true" /> {{ t('Text file') }} <span>{{ t('.txt') }}</span></button>
            <button type="button" role="menuitem" @click="createNew('md')"><FileText :size="15" aria-hidden="true" /> {{ t('Markdown file') }} <span>{{ t('.md') }}</span></button>
            <hr>
            <button type="button" role="menuitem" @click="openUpload"><Upload :size="15" aria-hidden="true" /> {{ t('Upload files') }}</button>
          </div>
        </div>
        <button class="ui-button" type="button" :title="t('Upload files from this computer into this folder')" :disabled="!canOperate || operating" @click="openUpload"><Upload :size="14" aria-hidden="true" /> {{ t('Upload') }}</button>
        <input ref="uploadInput" class="sr-only" type="file" multiple tabindex="-1" aria-hidden="true" @change="uploadFiles">
        <span class="fm-separator" aria-hidden="true" />
        <button class="ui-button" type="button" :title="t('Cut (Ctrl+X)')" :disabled="!canOperate || !hasSelection || operating" @click="setClipboard('move')"><Scissors :size="14" aria-hidden="true" /> {{ t('Cut') }}</button>
        <button class="ui-button" type="button" :title="t('Copy (Ctrl+C)')" :disabled="!canOperate || !hasSelection || operating" @click="setClipboard('copy')"><Copy :size="14" aria-hidden="true" /> {{ t('Copy') }}</button>
        <button class="ui-button" type="button" :title="t('Paste (Ctrl+V)')" :disabled="!canOperate || !clipboard || operating" @click="paste"><ClipboardPaste :size="14" aria-hidden="true" /> {{ t('Paste') }}</button>
        <span class="fm-separator" aria-hidden="true" />
        <button class="ui-button" type="button" :title="t('Rename (F2)')" :disabled="!canOperate || !singleSelection || operating" @click="startRename()"><Pencil :size="14" aria-hidden="true" /> {{ t('Rename') }}</button>
        <button class="ui-button" type="button" :title="t('Download the selected file')" :disabled="!canOperate || !canDownload || operating" @click="downloadSelected"><ArrowDownToLine :size="14" aria-hidden="true" /> {{ t('Download') }}</button>
        <button class="ui-button danger" type="button" :title="t('Delete (Del)')" :disabled="!canOperate || !hasSelection || operating" @click="openDelete"><Trash2 :size="14" aria-hidden="true" /> {{ t('Delete') }}</button>
        <span class="fm-separator" aria-hidden="true" />
        <button v-if="shareTarget?.shared" class="ui-button" type="button" :title="t('Stop sharing this folder on the network')" :disabled="!canOperate || operating" @click="askStopSharing()"><Unlink :size="14" aria-hidden="true" /> {{ t('Stop sharing') }}</button>
        <button v-else class="ui-button" type="button" :title="t('Select one folder to share it on the network (SMB)')" :disabled="!canOperate || !shareTarget || operating" @click="shareSelected()"><Share2 :size="14" aria-hidden="true" /> {{ t('Share') }}</button>
        <span class="fm-spacer" />
        <div class="ui-segment" role="group" :aria-label="t('View')">
          <button type="button" :aria-pressed="viewMode === 'list'" @click="viewMode = 'list'">{{ t('List') }}</button>
          <button type="button" :aria-pressed="viewMode === 'grid'" @click="viewMode = 'grid'">{{ t('Tiles') }}</button>
        </div>
        <button class="ui-button" type="button" :aria-pressed="detailsOpen" @click="detailsOpen = !detailsOpen">{{ detailsOpen ? t('Hide details') : t('Details') }}</button>
      </div>

      <div class="fm-address">
        <button class="ui-icon-button" type="button" :aria-label="t('Back')" :title="t('Back')" :disabled="!canGoBack" @click="goHistory(-1)"><ArrowLeft :size="16" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" :aria-label="t('Forward')" :title="t('Forward')" :disabled="!canGoForward" @click="goHistory(1)"><ArrowRight :size="16" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" :aria-label="t('Up one level')" :title="t('Up one level')" :disabled="!canGoUp" @click="goUp"><ArrowUp :size="16" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" :aria-label="t('Refresh')" :title="t('Refresh')" :disabled="refreshing || loading" @click="refreshFiles(currentPath, true)"><RefreshCw :size="16" :class="{ spinning: refreshing }" aria-hidden="true" /></button>
        <button class="ui-icon-button fm-bin-open" type="button" :aria-label="t('Recycle bin')" :title="t('Recycle bin')" aria-haspopup="dialog" @click="binOpen = true"><Trash2 :size="16" aria-hidden="true" /></button>
        <nav class="fm-crumbs" :aria-label="t('Folder path')">
          <template v-for="(crumb, index) in breadcrumb" :key="crumb.path">
            <span v-if="index" aria-hidden="true">›</span>
            <button type="button" :aria-current="index === breadcrumb.length - 1 ? 'location' : undefined" @click="navigate(crumb.path)">{{ crumb.name }}</button>
          </template>
        </nav>
        <label class="fm-sort">
          <span class="sr-only">{{ t('Sort') }}</span>
          <select v-model="sortMode">
            <option value="name-asc">{{ t('Name A–Z') }}</option>
            <option value="name-desc">{{ t('Name Z–A') }}</option>
            <option value="modified-desc">{{ t('Newest first') }}</option>
            <option value="size-desc">{{ t('Largest first') }}</option>
          </select>
        </label>
      </div>

      <div class="fm-body" :class="{ 'with-details': detailsOpen }">
        <nav class="ui-card fm-tree" :aria-label="t('Folders')">
          <h2>{{ t('This NAS') }}</h2>
          <button type="button" :class="{ active: currentPath === '/DATA' }" :aria-current="currentPath === '/DATA' ? 'location' : undefined" @click="navigate('/DATA')"><HardDrive :size="15" aria-hidden="true" /> {{ t('Home') }}</button>
          <button
            v-for="folder in snapshot.rootFolders"
            :key="folder.path"
            type="button"
            class="nested"
            :class="{ active: currentPath === folder.path || currentPath.startsWith(`${folder.path}/`) }"
            :aria-current="currentPath === folder.path ? 'location' : undefined"
            @click="navigate(folder.path)"
          ><Folder :size="15" aria-hidden="true" /> <span>{{ folder.name }}</span></button>

          <h2>{{ t('Locations') }}</h2>
          <a href="/ui-v2/#/storage"><Server :size="15" aria-hidden="true" /> <span>{{ t('Drives and pools') }}</span></a>
          <h2>{{ t('Other computers') }}</h2>
          <button
            v-for="computer in computers"
            :key="computer.id"
            type="button"
            :class="{ active: `${currentPath}/`.startsWith(`/mnt/${computer.host}/`) }"
            :aria-current="currentPath === `/mnt/${computer.host}` ? 'location' : undefined"
            @click="navigate(`/mnt/${computer.host}`)"
          ><Network :size="15" aria-hidden="true" /> <span>{{ computer.host }}</span></button>
          <button type="button" @click="connectOpen = true"><Plus :size="15" aria-hidden="true" /> <span>{{ t('Connect') }}</span></button>
          <h2>{{ t('Shared') }}</h2>
          <a href="/ui-v2/#/connect"><Network :size="15" aria-hidden="true" /> <span>{{ t('Network shares') }}</span></a>
          <!-- Shown as in the design, but not built yet: a row, not a button. -->
          <p class="fm-tree-planned"><Users :size="15" aria-hidden="true" /> <span>{{ t('Shared with me') }}</span> <small class="ui-pill muted">{{ t('Planned') }}</small></p>
          <h2>{{ t('Deleted') }}</h2>
          <button type="button" aria-haspopup="dialog" @click="binOpen = true"><Trash2 :size="15" aria-hidden="true" /> <span>{{ t('Recycle bin') }}</span></button>
        </nav>

        <section
          ref="listRegion"
          class="ui-card fm-list"
          :class="{ 'drop-active': dropActive }"
          :tabindex="visibleEntries.length ? -1 : 0"
          :aria-label="t('Files in this folder')"
          @keydown="onListKeydown"
          @contextmenu="openContextMenu($event, null)"
          @dragover="onDragOver"
          @dragleave="onDragLeave"
          @drop="onDrop"
        >
          <div v-if="dropActive" class="fm-drop-hint" aria-hidden="true"><Upload :size="22" /> {{ t('Drop files to upload them to {currentFolderName}', { currentFolderName }) }}</div>
          <div v-if="!directoryAvailable" class="ui-empty" role="status">
            <strong>{{ t('This folder did not load') }}</strong>
            <span>{{ t('Try Refresh. If it keeps failing, check that the drive is still mounted.') }}</span>
          </div>
          <div v-else-if="!visibleEntries.length" class="ui-empty">
            <strong>{{ combinedQuery ? t('Nothing here matches the search') : t('This folder is empty') }}</strong>
            <span>{{ combinedQuery ? t('Clear the search to see everything in this folder.') : atComputer ? t('No shared folder of this computer is connected.') : t('Use New to add a folder or a file, press Upload, or drop files here.') }}</span>
          </div>
          <table v-else-if="viewMode === 'list'" class="fm-table">
            <thead>
              <tr>
                <th class="fm-check"><input type="checkbox" :aria-label="t('Select all')" :checked="allVisibleSelected" @change="selectAll(($event.target as HTMLInputElement).checked)"></th>
                <th>{{ t('Name') }}</th><th>{{ t('Modified') }}</th><th>{{ t('Type') }}</th><th class="fm-number">{{ t('Size') }}</th><th>{{ t('Sharing') }}</th>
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
                <td class="fm-check"><input type="checkbox" :aria-label="t('Select {name}', { name: entry.name })" :checked="selectedPaths.has(entry.path)" @click.stop @change="toggleSelection(entry)"></td>
                <td>
                  <div class="fm-name">
                    <span class="fm-icon" :class="{ folder: entry.isDirectory }"><component :is="fileIcons[entry.kind]" :size="15" aria-hidden="true" /></span>
                    <span v-if="renamingPath === entry.path" class="fm-rename-box">
                      <input
                        v-model="renameValue"
                        class="fm-rename"
                        type="text"
                        :aria-label="t('New name')"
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
                <td><span v-if="entry.shared" class="ui-pill info"><Link2 :size="12" aria-hidden="true" /> {{ t('SMB share') }}</span><span v-else class="ui-pill muted">{{ isRemotePath(entry.path) ? t('Other computer') : t('Only this NAS') }}</span></td>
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
                <input v-model="renameValue" class="fm-rename" type="text" :aria-label="t('New name')" @click.stop @dblclick.stop @keydown.enter.prevent.stop="commitRename" @keydown.esc.prevent.stop="cancelRename(); focusList()" @keydown.stop @blur="commitRename">
                <small v-if="renameError" role="alert">{{ renameError }}</small>
              </span>
              <span v-else class="fm-name-text">{{ entry.name }}</span>
            </div>
          </div>
        </section>

        <aside v-if="detailsOpen" class="ui-card fm-details" :aria-label="t('Details')">
          <template v-if="focusedEntry">
            <div class="fm-details-head">
              <span class="fm-icon large" :class="{ folder: focusedEntry.isDirectory }"><component :is="fileIcons[focusedEntry.kind]" :size="22" aria-hidden="true" /></span>
              <strong>{{ focusedEntry.name }}</strong>
            </div>
            <dl>
              <div><dt>{{ t('Type') }}</dt><dd>{{ KIND_LABELS[focusedEntry.kind] }}</dd></div>
              <div v-if="!focusedEntry.isDirectory"><dt>{{ t('Size') }}</dt><dd>{{ formatBytes(focusedEntry.size) }}</dd></div>
              <div><dt>{{ t('Modified') }}</dt><dd>{{ formatDate(focusedEntry.modifiedAt) }}</dd></div>
              <div><dt>{{ t('Sharing') }}</dt><dd>{{ focusedEntry.shared ? t('Shared on the network over SMB') : t('Only on this NAS') }}</dd></div>
              <div><dt>{{ t('Path') }}</dt><dd class="fm-path">{{ focusedEntry.path }}</dd></div>
            </dl>
            <div class="fm-details-actions">
              <button class="ui-button primary" type="button" @click="openEntry(focusedEntry)">{{ t('Open') }}</button>
              <button v-if="!focusedEntry.isDirectory" class="ui-button" type="button" :disabled="!canOperate || !canDownload || operating" @click="downloadSelected">{{ t('Download') }}</button>
              <button class="ui-button" type="button" :disabled="!singleSelection" @click="copyPath">{{ t('Copy path') }}</button>
            </div>
            <div v-if="focusedEntry.isDirectory" class="fm-details-actions">
              <template v-if="focusedEntry.shared">
                <button class="ui-button" type="button" @click="openShareConnect(focusedEntry)"><Network :size="14" aria-hidden="true" /> {{ t('How to connect') }}</button>
                <button class="ui-button" type="button" :disabled="!canOperate || operating" @click="askStopSharing(focusedEntry)"><Unlink :size="14" aria-hidden="true" /> {{ t('Stop sharing') }}</button>
              </template>
              <button v-else class="ui-button" type="button" :disabled="!canOperate || operating" @click="shareSelected(focusedEntry)"><Share2 :size="14" aria-hidden="true" /> {{ t('Share on network') }}</button>
            </div>
          </template>
          <template v-else>
            <div class="fm-details-head"><span class="fm-icon large folder"><Folder :size="22" aria-hidden="true" /></span><strong>{{ currentFolderName }}</strong></div>
            <dl>
              <div><dt>{{ t('Contains') }}</dt><dd>{{ plural(entries.length) }}</dd></div>
              <div><dt>{{ t('Path') }}</dt><dd class="fm-path">{{ currentPath }}</dd></div>
              <div><dt>{{ t('Keys') }}</dt><dd>{{ t('Ctrl+X cut · Ctrl+C copy · Ctrl+V paste · F2 rename · Del delete · Enter open · Backspace up') }}</dd></div>
            </dl>
          </template>
        </aside>
      </div>

      <footer class="fm-status">
        <span>{{ plural(visibleEntries.length) }}<template v-if="hasSelection"> {{ t('· {count} selected', { count: selectedEntries.length }) }}<template v-if="selectedSize"> ({{ formatBytes(selectedSize) }})</template></template></span>
        <span v-if="clipboard" class="fm-clipboard">
          {{ plural(clipboard.entries.length) }} {{ clipboard.type === 'move' ? t('cut') : t('copied') }}
          <button class="ui-button primary" type="button" :disabled="!canOperate || operating" @click="paste">{{ t('Paste here') }}</button>
          <button class="ui-icon-button" type="button" :aria-label="t('Clear the clipboard')" @click="clipboard = null"><X :size="14" aria-hidden="true" /></button>
        </span>
        <span class="fm-spacer" />
        <span v-if="!hasSelection && !clipboard" class="fm-hint">{{ t('Double-click to open. Right-click for the menu.') }}</span>
        <span v-if="snapshot.storage" class="ui-pill muted">{{ t('{available} free of {total}', { available: formatBytes(snapshot.storage.available), total: formatBytes(snapshot.storage.total) }) }}</span>
      </footer>
    </div>
    <div v-else-if="error" class="ui-state" role="alert">
      <AlertTriangle :size="30" aria-hidden="true" />
      <h1>{{ t('Files did not load') }}</h1>
      <p>{{ error }}</p>
      <button class="ui-button primary" type="button" @click="refreshFiles('/DATA')">{{ t('Try again') }}</button>
    </div>
    <div v-else class="ui-state" role="status">{{ t('Loading files…') }}</div>

    <div v-if="contextMenu" class="ui-menu fm-context" role="menu" :aria-label="t('File commands')" :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }" @click.stop>
      <button v-if="singleSelection" type="button" role="menuitem" @click="openEntry(singleSelection)"><component :is="fileIcons[singleSelection.kind]" :size="15" aria-hidden="true" /> {{ t('Open') }} <span>{{ t('Enter') }}</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !hasSelection" @click="setClipboard('move')"><Scissors :size="15" aria-hidden="true" /> {{ t('Cut') }} <span>{{ t('Ctrl+X') }}</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !hasSelection" @click="setClipboard('copy')"><Copy :size="15" aria-hidden="true" /> {{ t('Copy') }} <span>{{ t('Ctrl+C') }}</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !clipboard" @click="paste"><ClipboardPaste :size="15" aria-hidden="true" /> {{ t('Paste') }} <span>{{ t('Ctrl+V') }}</span></button>
      <hr>
      <button type="button" role="menuitem" :disabled="!canOperate || !singleSelection" @click="startRename()"><Pencil :size="15" aria-hidden="true" /> {{ t('Rename') }} <span>F2</span></button>
      <button type="button" role="menuitem" :disabled="!canOperate || !canDownload" @click="downloadSelected"><ArrowDownToLine :size="15" aria-hidden="true" /> {{ t('Download') }}</button>
      <button type="button" role="menuitem" :disabled="!singleSelection" @click="copyPath"><Link2 :size="15" aria-hidden="true" /> {{ t('Copy path') }}</button>
      <template v-if="shareTarget">
        <hr>
        <template v-if="shareTarget.shared">
          <button type="button" role="menuitem" @click="openShareConnect(shareTarget)"><Network :size="15" aria-hidden="true" /> {{ t('How to connect') }}</button>
          <button type="button" role="menuitem" :disabled="!canOperate" @click="askStopSharing()"><Unlink :size="15" aria-hidden="true" /> {{ t('Stop sharing') }}</button>
        </template>
        <button v-else type="button" role="menuitem" :disabled="!canOperate" @click="shareSelected()"><Share2 :size="15" aria-hidden="true" /> {{ t('Share on network') }}</button>
      </template>
      <hr>
      <button type="button" role="menuitem" :disabled="!canOperate" @click="openUpload"><Upload :size="15" aria-hidden="true" /> {{ t('Upload files') }}</button>
      <button type="button" role="menuitem" :disabled="!canOperate" @click="createNew('folder')"><FolderPlus :size="15" aria-hidden="true" /> {{ t('New folder') }}</button>
      <button type="button" role="menuitem" class="danger" :disabled="!canOperate || !hasSelection" @click="openDelete"><Trash2 :size="15" aria-hidden="true" /> {{ t('Delete') }} <span>{{ t('Del') }}</span></button>
    </div>

    <div v-if="deleteOpen" class="ui-dialog-backdrop" role="presentation" @click.self="closeDelete">
      <section ref="deleteDialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="fm-delete-title">
        <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="operating" @click="closeDelete"><X :size="16" aria-hidden="true" /></button>
        <h2 id="fm-delete-title">{{ t('Delete {selectedEntries} for good?', { selectedEntries: singleSelection ? `“${singleSelection.name}”` : plural(selectedEntries.length) }) }}</h2>
        <p>{{ t('Files deleted here do not go to the recycle bin, so this cannot be undone.') }}{{ selectedEntries.some((entry) => entry.isDirectory) ? ` ${t('Everything inside the folder goes with it.')}` : '' }}</p>
        <ul v-if="!singleSelection" class="fm-delete-list"><li v-for="entry in selectedEntries.slice(0, 6)" :key="entry.path">{{ entry.name }}</li><li v-if="selectedEntries.length > 6">{{ t('and {selectedEntries} more', { selectedEntries: selectedEntries.length - 6 }) }}</li></ul>
        <label v-if="deleteNeedsPhrase" class="fm-delete-phrase">
          <span>{{ t('Type') }} <b>{{ DELETE_PHRASE }}</b> {{ t('to confirm') }}</span>
          <input v-model="deletePhrase" type="text" autocomplete="off" spellcheck="false" data-modal-initial-focus @keydown.enter.prevent="confirmDelete">
        </label>
        <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ failure }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="operating" :data-modal-initial-focus="deleteNeedsPhrase ? undefined : ''" @click="closeDelete">{{ t('Cancel') }}</button>
          <button class="ui-button danger solid" type="button" :disabled="!deleteAllowed || operating" @click="confirmDelete">{{ operating ? t('Deleting…') : t('Delete for good') }}</button>
        </div>
      </section>
    </div>

    <FileViewer :entry="openFile" :siblings="visibleEntries" @open="selectOnly($event); openFile = $event" @close="openFile = null" @saved="refreshFiles(currentPath, true)" />

    <RecycleBinDialog :open="binOpen" @close="binOpen = false" @changed="refreshFiles(currentPath, true)" />

    <div v-if="shareDialog" class="ui-dialog-backdrop" role="presentation" @click.self="closeShareDialog">
      <section ref="shareDialogElement" class="ui-dialog fm-share-dialog" role="dialog" aria-modal="true" aria-labelledby="fm-share-title">
        <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="operating || changingPassword" @click="closeShareDialog"><X :size="16" aria-hidden="true" /></button>
        <template v-if="shareDialog.mode === 'stop'">
          <h2 id="fm-share-title">{{ t('Stop sharing “{name}”?', { name: shareDialog.entry.name }) }}</h2>
          <p>{{ t('Computers on the network will no longer see this folder. The folder and its files stay on this NAS.') }}</p>
          <p v-if="shareFailure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ shareFailure }}</p>
          <div class="ui-dialog-actions">
            <button class="ui-button" type="button" :disabled="operating" data-modal-initial-focus @click="closeShareDialog">{{ t('Cancel') }}</button>
            <button class="ui-button danger solid" type="button" :disabled="operating" @click="confirmStopSharing">{{ operating ? t('Stopping…') : t('Stop sharing') }}</button>
          </div>
        </template>
        <template v-else>
          <h2 id="fm-share-title">{{ t('“{name}” is shared on the network', { name: shareDialog.entry.name }) }}</h2>
          <p>{{ t('Open one of these addresses on a computer on the same network.') }}</p>
          <dl class="fm-share-fields">
            <div>
              <dt>{{ t('Windows (File Explorer)') }}</dt>
              <dd><code>{{ shareWindowsPath }}</code><button class="ui-button" type="button" data-modal-initial-focus @click="copyText(shareWindowsPath, t('Windows address'))"><Copy :size="13" aria-hidden="true" /> {{ t('Copy') }}</button></dd>
            </div>
            <div>
              <dt>{{ t('Mac (Finder › Go › Connect to Server)') }}</dt>
              <dd><code>{{ shareMacPath }}</code><button class="ui-button" type="button" @click="copyText(shareMacPath, t('Mac address'))"><Copy :size="13" aria-hidden="true" /> {{ t('Copy') }}</button></dd>
            </div>
          </dl>
          <p>{{ t('When the computer asks, sign in with this account.') }}</p>
          <p v-if="shareAccountError" class="ui-banner warn" role="status"><AlertTriangle :size="15" aria-hidden="true" /> {{ shareAccountError }}</p>
          <p v-else-if="!shareAccount" class="ui-hint" role="status">{{ t('Loading the share account…') }}</p>
          <dl v-else class="fm-share-fields">
            <div>
              <dt>{{ t('Username') }}</dt>
              <dd><code>{{ shareAccount.username }}</code><button class="ui-button" type="button" @click="copyText(shareAccount.username, t('Username'))"><Copy :size="13" aria-hidden="true" /> {{ t('Copy') }}</button></dd>
            </div>
            <div>
              <dt>{{ t('Password') }}</dt>
              <dd>
                <code class="fm-share-password">{{ showPassword ? shareAccount.password : '••••••••••••' }}</code>
                <button class="ui-button" type="button" :aria-pressed="showPassword" @click="showPassword = !showPassword">{{ showPassword ? t('Hide') : t('Show') }}</button>
                <button class="ui-button" type="button" @click="copyText(shareAccount.password, t('Password'))"><Copy :size="13" aria-hidden="true" /> {{ t('Copy') }}</button>
              </dd>
            </div>
          </dl>
          <details v-if="shareAccount" class="fm-share-change">
            <summary>{{ t('Change the share password') }}</summary>
            <p class="ui-hint">{{ t('One account opens every shared folder. Changing it signs out computers that saved the old password.') }}</p>
            <label class="fm-delete-phrase">
              <span>{{ t('New password (8 to 64 characters)') }}</span>
              <input v-model="newPassword" type="password" autocomplete="new-password" spellcheck="false" @keydown.enter.prevent="newPassword && changeSharePassword(false)">
            </label>
            <div class="ui-dialog-actions">
              <button class="ui-button" type="button" :disabled="changingPassword" @click="changeSharePassword(true)">{{ t('Make a random one') }}</button>
              <button class="ui-button primary" type="button" :disabled="changingPassword || !newPassword" @click="changeSharePassword(false)">{{ changingPassword ? t('Saving…') : t('Save password') }}</button>
            </div>
          </details>
          <p v-if="shareFailure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ shareFailure }}</p>
          <p class="ui-hint">{{ t('Only computers that can reach this NAS on the network (port 445) can open the share.') }}</p>
          <div class="ui-dialog-actions">
            <button class="ui-button primary" type="button" :disabled="changingPassword" @click="closeShareDialog">{{ t('Done') }}</button>
          </div>
        </template>
      </section>
    </div>
    <NetworkShareDialog v-if="connectOpen" @close="connectOpen = false" @connected="onComputerConnected" />
  </main>
</template>
