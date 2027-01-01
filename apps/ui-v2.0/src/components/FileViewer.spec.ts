import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import FileViewer from './FileViewer.vue'
import { ApiError } from '@/services/http'
import type { FileEntry } from '@/types/files'

const service = vi.hoisted(() => ({ readText: vi.fn(), saveText: vi.fn(), readBytes: vi.fn(), download: vi.fn() }))
vi.mock('@/services/files', () => ({ filesService: service, mediaUrl: (entry: FileEntry) => `/v3/file?path=${entry.path}` }))

const file = (name: string, size = 10): FileEntry => ({ name, path: `/DATA/${name}`, isDirectory: false, size, modifiedAt: '', kind: 'file', shared: false })
const button = (wrapper: VueWrapper, text: string) => wrapper.findAll('button').find((item) => item.text() === text)!

async function open(name: string, siblings: FileEntry[] = [], size = 10) {
  const wrapper = mount(FileViewer, { props: { entry: file(name, size), siblings }, attachTo: document.body })
  await flushPromises()
  return wrapper
}

describe('FileViewer', () => {
  beforeEach(() => {
    Object.values(service).forEach((mock) => mock.mockReset())
    service.readText.mockResolvedValue({ content: 'one\r\ntwo\r\n', version: 'v1' })
    service.saveText.mockResolvedValue('v2')
  })

  it('saves an edit with the line endings the file had, then from the new version', async () => {
    const wrapper = await open('notes.txt')
    expect(button(wrapper, 'Save').attributes('disabled')).toBeDefined()
    await wrapper.get('textarea').setValue('one\nthree\n')
    await wrapper.get('textarea').trigger('keydown', { key: 's', ctrlKey: true })
    await flushPromises()
    expect(service.saveText).toHaveBeenLastCalledWith(expect.objectContaining({ path: '/DATA/notes.txt' }), 'one\r\nthree\r\n', 'v1')
    expect(wrapper.text()).toContain('Saved.')
    await wrapper.get('textarea').setValue('four')
    await button(wrapper, 'Save').trigger('click')
    await flushPromises()
    expect(service.saveText).toHaveBeenLastCalledWith(expect.anything(), 'four', 'v2')
    wrapper.unmount()
  })

  it('asks before unsaved changes are lost', async () => {
    const wrapper = await open('notes.txt')
    await wrapper.get('textarea').setValue('changed')
    await wrapper.get('[aria-label="Close"]').trigger('click')
    expect(wrapper.emitted('close')).toBeUndefined()
    await button(wrapper, 'Keep editing').trigger('click')
    expect(wrapper.get('textarea').element.value).toBe('changed')
    await wrapper.get('[aria-label="Close"]').trigger('click')
    await button(wrapper, 'Discard').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(service.saveText).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('keeps the text when the file changed elsewhere, and replaces it only when told to', async () => {
    const wrapper = await open('notes.txt')
    service.saveText.mockRejectedValueOnce(new ApiError('changed', 409))
    await wrapper.get('textarea').setValue('mine')
    await button(wrapper, 'Save').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('changed somewhere else')
    expect(wrapper.get('textarea').element.value).toBe('mine')
    service.readText.mockResolvedValueOnce({ content: 'theirs', version: 'v9' })
    await button(wrapper, 'Replace it with mine').trigger('click')
    await flushPromises()
    expect(service.saveText).toHaveBeenLastCalledWith(expect.anything(), 'mine', 'v9')
    wrapper.unmount()
  })

  it('only reads a file with mixed line endings', async () => {
    service.readText.mockResolvedValue({ content: 'a\r\nb\n', version: 'v1' })
    const wrapper = await open('notes.txt')
    expect(wrapper.get('textarea').attributes('readonly')).toBeDefined()
    wrapper.unmount()
  })

  it('opens a web page as text and an SVG as a picture, never as a page', async () => {
    service.readText.mockResolvedValue({ content: '<script>x()</script>', version: 'v1' })
    const html = await open('page.html')
    expect(html.get('textarea').element.value).toBe('<script>x()</script>')
    html.unmount()
    const svg = await open('logo.svg', [file('logo.svg'), file('notes.txt'), file('photo.jpg')])
    expect(svg.get('img').attributes('src')).toBe('/v3/file?path=/DATA/logo.svg')
    expect(svg.find('iframe, object, embed').exists()).toBe(false)
    await svg.get('[aria-label="Next picture"]').trigger('click')
    expect(svg.emitted('open')?.[0]).toEqual([expect.objectContaining({ name: 'photo.jpg' })])
    svg.unmount()
  })

  it('previews Markdown in a sandbox without scripts or the NAS as its origin', async () => {
    service.readText.mockResolvedValue({ content: '# Title', version: 'v1' })
    const wrapper = await open('notes.md')
    await button(wrapper, 'Preview').trigger('click')
    await vi.waitFor(() => expect(wrapper.find('iframe').exists()).toBe(true))
    const sandbox = wrapper.get('iframe').attributes('sandbox')
    expect(sandbox).toBeTruthy()
    expect(sandbox).not.toMatch(/allow-scripts|allow-same-origin/)
    expect(wrapper.get('iframe').attributes('srcdoc')).toContain('<h1>Title</h1>')
    wrapper.unmount()
  })

  it('offers a download for other types and for files that are too large', async () => {
    const other = await open('photo.heic')
    expect(other.text()).toContain('can’t be shown')
    service.readText.mockRejectedValue(new ApiError('this file is not plain text', 415))
    await button(other, 'Open as text').trigger('click')
    await flushPromises()
    expect(other.text()).toContain('not plain text')
    other.unmount()
    const big = await open('scan.pdf', [], 900 * 1_048_576)
    expect(big.text()).toContain('too large')
    expect(service.readBytes).not.toHaveBeenCalled()
    big.unmount()
  })
})
