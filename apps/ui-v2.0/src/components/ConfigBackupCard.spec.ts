import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ConfigBackupCard from './ConfigBackupCard.vue'
import { apiRequest, ApiError } from '@/services/http'
import { MAX_UPLOAD_BYTES } from '@/services/config-backup'
import { reloadPage } from '@/services/system-settings'
import { downloadBlob } from '@/utils/download'

vi.mock('@/services/http', async (importOriginal) => ({ ...await importOriginal<typeof import('@/services/http')>(), apiRequest: vi.fn() }))
vi.mock('@/services/system-settings', () => ({ reloadPage: vi.fn() }))
vi.mock('@/utils/download', () => ({ downloadBlob: vi.fn() }))

const none = { result: '', started_at: 0, finished_at: 0, last_success: 0, message: '' }
const good = { ...none, result: 'ok', finished_at: 1_786_572_252, last_success: 1_786_572_252 }
function answer(overrides: Record<string, unknown> = {}) {
  return { success: 200, data: {
    settings: { enabled: true, keep: 7, destination: '' },
    disks: [{ path: '/mnt/data', available: 5 * 1024 ** 3 }],
    backups: [{ id: 'system/a.tar.gz', name: 'a.tar.gz', created_at: 1_786_572_252, size: 2048, uploaded: false, on_disk: false }],
    running: '',
    last_backup: good,
    last_restore: none,
    ...overrides,
  } }
}

describe('ConfigBackupCard', () => {
  let current: unknown
  let wrapper: VueWrapper
  const calls = () => vi.mocked(apiRequest).mock.calls.filter(([, options]) => options?.method).map(([path, options]) => `${options?.method} ${path} ${typeof options?.body === 'string' ? options.body : ''}`.trim())

  beforeEach(() => {
    vi.useFakeTimers()
    current = answer()
    vi.mocked(apiRequest).mockReset().mockImplementation(async (path) => {
      if (path !== '/v1/backup') return undefined
      if (current instanceof Error) throw current
      return current
    })
    vi.mocked(reloadPage).mockReset()
    vi.mocked(downloadBlob).mockReset()
  })
  afterEach(() => {
    wrapper.unmount()
    vi.useRealTimers()
  })

  async function open(): Promise<void> {
    wrapper = mount(ConfigBackupCard, { attachTo: document.body })
    await flushPromises()
  }

  it('shows the schedule and the backups, and saves a change', async () => {
    await open()
    expect(wrapper.text()).toContain('✓ Backed up')
    expect(wrapper.text()).toContain('2 KB · system disk')
    expect(wrapper.text()).toContain('If the system disk fails')
    expect(wrapper.findAll('#backup-destination option').map((option) => option.text())).toEqual(['System disk', '/mnt/data (5.0 GB free)'])

    await wrapper.get('#backup-destination').setValue('/mnt/data')
    await flushPromises()
    await wrapper.get('[role="switch"]').trigger('click')
    await flushPromises()
    expect(calls()).toEqual([
      'PUT /v1/backup/settings {"enabled":true,"keep":7,"destination":"/mnt/data"}',
      'PUT /v1/backup/settings {"enabled":false,"keep":7,"destination":""}',
    ])
  })

  it('keeps a disk that is not connected in the list and says why the backup failed', async () => {
    current = answer({
      settings: { enabled: true, keep: 5, destination: '/mnt/gone' },
      last_backup: { ...good, result: 'failed', message: 'The backup disk at /mnt/gone is not connected' },
    })
    await open()
    expect(wrapper.text()).toContain('! Last backup failed')
    expect(wrapper.text()).toContain('The backup disk at /mnt/gone is not connected')
    expect(wrapper.text()).toContain('The last good backup is from')
    expect((wrapper.get('#backup-destination').element as HTMLSelectElement).value).toBe('/mnt/gone')
    expect((wrapper.get('#backup-keep').element as HTMLSelectElement).value).toBe('5')
  })

  it('backs up now and follows it to the end', async () => {
    await open()
    current = answer({ running: 'backup' })
    await wrapper.get('[data-action="backup-now"]').trigger('click')
    await flushPromises()
    expect(calls()).toEqual(['POST /v1/backup'])
    expect(wrapper.get('[data-action="backup-now"]').attributes('disabled')).toBeDefined()
    current = answer()
    await vi.advanceTimersByTimeAsync(2_000)
    expect(wrapper.text()).toContain('Backup finished.')
    const reads = vi.mocked(apiRequest).mock.calls.length
    await vi.advanceTimersByTimeAsync(10_000)
    expect(vi.mocked(apiRequest).mock.calls.length).toBe(reads)
  })

  it('restores after a confirmation, waits for the services and reloads', async () => {
    await open()
    await wrapper.findAll('.settings-backups button')[1].trigger('click')
    expect(calls()).toEqual([])
    expect(document.querySelector('[role="dialog"]')?.textContent).toContain('everyone has to sign in again')
    current = answer({ running: 'restore' })
    document.querySelector<HTMLButtonElement>('[data-action="confirm-restore"]')!.click()
    await flushPromises()
    expect(calls()).toEqual(['POST /v1/backup/restore {"id":"system/a.tar.gz"}'])
    current = new TypeError('Failed to fetch')
    await vi.advanceTimersByTimeAsync(4_000)
    expect(wrapper.text()).toContain('Restoring.')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(reloadPage).not.toHaveBeenCalled()
    current = answer({ last_restore: good })
    await vi.advanceTimersByTimeAsync(2_000)
    expect(reloadPage).toHaveBeenCalledOnce()
  })

  it('stops waiting when the restore signed this browser out or failed', async () => {
    current = answer({ running: 'restore' })
    await open()
    current = new ApiError('Unauthorized', 401)
    await vi.advanceTimersByTimeAsync(2_000)
    const reads = vi.mocked(apiRequest).mock.calls.length
    await vi.advanceTimersByTimeAsync(10_000)
    expect(vi.mocked(apiRequest).mock.calls.length).toBe(reads)
    wrapper.unmount()

    current = answer({ last_restore: { ...good, result: 'failed', message: 'The file is not a 6DAiNAS-OS backup' } })
    await open()
    expect(wrapper.text()).toContain('The file is not a 6DAiNAS-OS backup')
    expect(reloadPage).not.toHaveBeenCalled()
  })

  it('downloads and uploads, and refuses a file the NAS would not take', async () => {
    await open()
    await wrapper.findAll('.settings-backups button')[0].trigger('click')
    await flushPromises()
    expect(vi.mocked(apiRequest).mock.calls.at(-1)?.[0]).toBe('/v1/backup/archive?id=system%2Fa.tar.gz')
    expect(vi.mocked(downloadBlob).mock.calls[0][0]).toBe('a.tar.gz')

    const input = wrapper.get('input[type="file"]')
    const choose = async (size: number) => {
      const file = new File(['x'], 'b.tar.gz')
      Object.defineProperty(file, 'size', { value: size })
      Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
      await input.trigger('change')
      await flushPromises()
    }
    await choose(MAX_UPLOAD_BYTES + 1)
    expect(wrapper.get('[role="alert"]').text()).toContain('too large')
    expect(calls()).toEqual([])
    await choose(10)
    expect(calls()).toEqual(['POST /v1/backup/upload'])
    expect(wrapper.text()).toContain('File uploaded.')
  })

  it('reports an answer it does not understand', async () => {
    current = { success: 200, data: { settings: {} } }
    await open()
    expect(wrapper.get('[role="alert"]').text()).toBe('The NAS returned unexpected backup settings.')
  })
})
