import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiRequestMock = vi.hoisted(() => vi.fn())

vi.mock('./http', () => ({
  apiUrl: (path: string) => path,
  apiRequest: apiRequestMock,
  ApiError: class ApiError extends Error {
    constructor(message: string, public status: number, public payload?: unknown) { super(message) }
  },
}))

import { LiveFilesService, assertDataPath, joinDataPath, mediaUrl, uploadTimeoutMs, validEntryName } from './files'

describe('LiveFilesService', () => {
  beforeEach(() => {
    apiRequestMock.mockReset()
    apiRequestMock.mockImplementation((path: string) => {
      if (path === '/v1/file-manager?path=%2FDATA') return Promise.resolve({ success: 200, data: { content: [
        { name: 'Documents', path: '/DATA/Documents', is_dir: true, size: 4096, modified: '2026-08-12T10:00:00Z', shared: false },
        { name: '.temp', path: '/DATA/.temp', is_dir: true, size: 4096, modified: '2026-08-12T10:00:00Z' },
        { name: 'escape', path: '/etc/passwd', is_dir: false, size: 100, modified: '2026-08-12T10:00:00Z' },
        { name: 'photo.jpg', path: '/DATA/photo.jpg', is_dir: false, size: 2048, modified: '2026-08-12T10:00:00Z', shared: true, share_id: 4 },
      ] } })
      if (path === '/v1/storage?system=show') return Promise.resolve({ data: [{ children: [{ size: '1000', used: '750', avail: '250' }] }] })
      return Promise.resolve({ success: 200, message: 'ok', data: {} })
    })
  })

  it('normalizes only visible entries inside the virtual /DATA boundary', async () => {
    const snapshot = await new LiveFilesService().getSnapshot('/DATA')

    expect(snapshot.entries).toEqual([
      expect.objectContaining({ name: 'Documents', kind: 'folder', isDirectory: true }),
      expect.objectContaining({ name: 'photo.jpg', kind: 'image', shared: true, shareId: 4 }),
    ])
    expect(snapshot.storage).toEqual({ used: 750, total: 1000, available: 250, percent: 75 })
    expect(snapshot.hardenedOperationsAvailable).toBe(true)
    expect(snapshot.directoryAvailable).toBe(true)
    expect(JSON.stringify(snapshot)).not.toContain('/etc/passwd')
    expect(JSON.stringify(snapshot)).not.toContain('.temp')
  })

  it('does not expose legacy directory data when the hardened core route is absent', async () => {
    const { ApiError } = await import('./http')
    apiRequestMock.mockImplementation((path: string) => {
      if (path.startsWith('/v1/file-manager?')) return Promise.reject(new ApiError('Not found', 404))
      return Promise.resolve({ data: [] })
    })

    const snapshot = await new LiveFilesService().getSnapshot('/DATA')

    expect(snapshot.hardenedOperationsAvailable).toBe(false)
    expect(snapshot.directoryAvailable).toBe(false)
    expect(snapshot.entries).toEqual([])
    expect(snapshot.warnings.join(' ')).toContain('Files remain hidden')
    expect(apiRequestMock.mock.calls.map(([path]) => path).some((path) => String(path).startsWith('/v1/folder?'))).toBe(false)
  })

  it('preserves an explicit unavailable snapshot when directory telemetry fails', async () => {
    const { ApiError } = await import('./http')
    apiRequestMock.mockImplementation((path: string) => path.startsWith('/v1/file-manager?')
      ? Promise.reject(new ApiError('Core unavailable', 503))
      : Promise.reject(new ApiError('Storage unavailable', 503)))

    const snapshot = await new LiveFilesService().getSnapshot('/DATA')

    expect(snapshot.directoryAvailable).toBe(false)
    expect(snapshot.entries).toEqual([])
    expect(snapshot.storage).toBeUndefined()
    expect(snapshot.warnings.join(' ')).toContain('No empty-folder claim')
  })

  it('rejects traversal, hidden names, separators and paths outside /DATA', () => {
    for (const path of ['/etc', '/DATA/../etc', '/DATA/.temp']) expect(() => assertDataPath(path)).toThrow()
    for (const name of ['', '.hidden', '../escape', 'nested/name', 'bad\\name']) expect(() => validEntryName(name)).toThrow()
    expect(joinDataPath('/DATA/Documents', 'Report.pdf')).toBe('/DATA/Documents/Report.pdf')
  })

  it('uses the hardened non-overwriting endpoints and explicit deletion phrase', async () => {
    const service = new LiveFilesService()
    const entry = { name: 'Report.pdf', path: '/DATA/Report.pdf', isDirectory: false, size: 10, modifiedAt: '', kind: 'document' as const, shared: false }

    await service.createFolder('/DATA', 'Projects')
    await service.rename(entry, 'Annual.pdf')
    await service.operate('copy', [entry], '/DATA/Documents')
    await service.deletePermanently([entry])

    expect(apiRequestMock).toHaveBeenCalledWith('/v1/file-manager/folder', expect.objectContaining({ body: JSON.stringify({ parent: '/DATA', name: 'Projects' }) }))
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/file-manager/name', expect.objectContaining({ body: JSON.stringify({ path: '/DATA/Report.pdf', name: 'Annual.pdf' }) }))
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/file-manager/operate', expect.objectContaining({ body: JSON.stringify({ type: 'copy', paths: ['/DATA/Report.pdf'], destination: '/DATA/Documents' }) }))
    expect(apiRequestMock).toHaveBeenCalledWith('/v1/file-manager/permanent-delete', expect.objectContaining({ body: JSON.stringify({ paths: ['/DATA/Report.pdf'], confirmation: 'DELETE PERMANENTLY' }) }))
  })

  it('uploads multipart without manually setting Content-Type and downloads through an authenticated blob request', async () => {
    const service = new LiveFilesService()
    const file = new File(['hello'], 'hello.txt', { type: 'text/plain' })
    apiRequestMock.mockResolvedValueOnce({ success: 200, data: {} })
    await service.upload('/DATA', file)

    const uploadOptions = apiRequestMock.mock.calls[0][1]
    expect(apiRequestMock.mock.calls[0][0]).toBe('/v1/file-manager/upload')
    expect(uploadOptions.body).toBeInstanceOf(FormData)
    expect(uploadOptions.headers).toBeUndefined()

    apiRequestMock.mockResolvedValueOnce(new Blob(['hello']))
    await service.download([{ name: 'hello.txt', path: '/DATA/hello.txt', isDirectory: false, size: 5, modifiedAt: '', kind: 'document', shared: false }])
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/file-manager/download?path=%2FDATA%2Fhello.txt', expect.objectContaining({ responseType: 'blob' }))
  })

  it('reads and saves text with its version, and only builds media addresses inside /DATA', async () => {
    const service = new LiveFilesService()
    const entry = { name: 'a b.txt', path: '/DATA/a b.txt', isDirectory: false, size: 5, modifiedAt: '', kind: 'document' as const, shared: false }
    apiRequestMock.mockResolvedValueOnce({ success: 200, data: { content: 'hi', version: 'v1' } })
    expect(await service.readText(entry)).toEqual({ content: 'hi', version: 'v1' })
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/file-manager/content?path=%2FDATA%2Fa%20b.txt')
    apiRequestMock.mockResolvedValueOnce({ success: 200, data: { version: 'v2' } })
    expect(await service.saveText(entry, 'new', 'v1')).toBe('v2')
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/file-manager/content', expect.objectContaining({
      method: 'PUT', body: JSON.stringify({ path: '/DATA/a b.txt', content: 'new', version: 'v1' }),
    }))
    expect(mediaUrl(entry)).toBe('/v3/file?path=%2FDATA%2Fa%20b.txt')
    expect(() => mediaUrl({ ...entry, path: '/etc/passwd' })).toThrow()
  })

  it('creates an empty file through the non-overwriting upload', async () => {
    apiRequestMock.mockResolvedValue({ success: 200 })
    const service = new LiveFilesService()
    await service.createFile('/DATA/Documents', 'New text file.txt')

    const [path, options] = apiRequestMock.mock.calls[0]
    expect(path).toBe('/v1/file-manager/upload')
    const form = options.body as FormData
    const file = form.get('file') as File
    expect(form.get('parent')).toBe('/DATA/Documents')
    expect(file.name).toBe('New text file.txt')
    expect(file.size).toBe(0)

    await expect(service.createFile('/DATA', '.hidden')).rejects.toThrow('Use a visible name')
    await expect(service.createFile('/etc', 'a.txt')).rejects.toThrow('restricted to /DATA')
  })

  it('gives big uploads more time than small ones', async () => {
    expect(uploadTimeoutMs(0)).toBe(120_000)
    expect(uploadTimeoutMs(500 * 1_048_576)).toBe(620_000)
    apiRequestMock.mockResolvedValue({ success: 200 })
    await new LiveFilesService().upload('/DATA', new File(['x'], 'a.txt'))
    expect(apiRequestMock.mock.calls[0][1].timeoutMs).toBe(121_000)
  })

  it('shares a folder privately through the classic SMB API and stops sharing by id', async () => {
    apiRequestMock.mockResolvedValue({ success: 200, data: {} })
    const service = new LiveFilesService()
    const folder = { name: 'Documents', path: '/DATA/Documents', isDirectory: true, size: 0, modifiedAt: '', kind: 'folder' as const, shared: false }
    await service.shareFolder(folder)
    const [path, options] = apiRequestMock.mock.calls[0]
    expect(path).toBe('/v1/samba/shares')
    expect(options.method).toBe('POST')
    expect(JSON.parse(options.body as string)).toEqual([{ path: '/DATA/Documents', anonymous: false }])

    await service.stopSharing({ ...folder, shared: true, shareId: 7 })
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/samba/shares/7', { method: 'DELETE' })

    await expect(service.shareFolder({ ...folder, isDirectory: false, kind: 'file' })).rejects.toThrow('Only folders')
    await expect(service.shareFolder({ ...folder, path: '/etc' })).rejects.toThrow()
    await expect(service.stopSharing(folder)).rejects.toThrow('is not shared')
  })

  it('turns the core API share errors into plain messages', async () => {
    const { ApiError } = await import('./http')
    const folder = { name: 'Documents', path: '/DATA/Documents', isDirectory: true, size: 0, modifiedAt: '', kind: 'folder' as const, shared: false }
    apiRequestMock.mockRejectedValueOnce(new ApiError('Share name already exists', 400))
    await expect(new LiveFilesService().shareFolder(folder)).rejects.toThrow('Another shared folder is already called “Documents”')
    apiRequestMock.mockResolvedValueOnce({ success: 60004, message: 'Directory does not exist' })
    await expect(new LiveFilesService().shareFolder(folder)).rejects.toThrow('no longer on this NAS')
  })

  it('reads and changes the share account', async () => {
    apiRequestMock.mockResolvedValueOnce({ success: 200, data: { username: '6dainas-share', password: 'abc12345' } })
    const service = new LiveFilesService()
    await expect(service.getShareAccount()).resolves.toEqual({ username: '6dainas-share', password: 'abc12345' })
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/samba/credentials')

    apiRequestMock.mockResolvedValueOnce({ success: 200, data: { username: '6dainas-share', password: 'random-one-1' } })
    await expect(service.setSharePassword('')).resolves.toEqual({ username: '6dainas-share', password: 'random-one-1' })
    expect(apiRequestMock).toHaveBeenLastCalledWith('/v1/samba/credentials', { method: 'PUT', body: JSON.stringify({ password: '' }) })

    await expect(service.setSharePassword('short')).rejects.toThrow('8 to 64 characters')
    apiRequestMock.mockResolvedValueOnce({ success: 200, data: {} })
    await expect(service.getShareAccount()).rejects.toThrow('not reported')
  })
})
