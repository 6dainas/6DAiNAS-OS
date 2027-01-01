import { describe, expect, it } from 'vitest'
import { isolatedPage } from './isolated-page'
import { markdownPage } from './markdown'
import { lineEndingOf, viewerFor } from './open-file'

describe('viewerFor', () => {
  it('picks a viewer by the name, and opens web pages and scripts as text', () => {
    const wanted = {
      'a.PNG': 'image', 'a.svg': 'image', 'a.mp4': 'video', 'a.mp3': 'audio', 'a.pdf': 'pdf', 'a.docx': 'word', 'a.xlsx': 'sheet', 'a.pptx': 'slides',
      'a.md': 'markdown', 'a.txt': 'text', 'a.html': 'text', 'a.js': 'text', Dockerfile: 'text', 'a.doc': 'none', 'a.heic': 'none', unknown: 'none', 'a.constructor': 'none',
    }
    for (const [name, kind] of Object.entries(wanted)) expect([name, viewerFor(name)]).toEqual([name, kind])
  })
})

describe('lineEndingOf', () => {
  it('tells Windows, Unix and mixed files apart', () => {
    expect(['a', 'a\nb\n', 'a\r\nb\r\n', 'a\r\nb\n', 'a\rb', '\r\n\n'].map(lineEndingOf)).toEqual(['\n', '\n', '\r\n', 'mixed', 'mixed', 'mixed'])
  })
})

describe('isolatedPage', () => {
  it('keeps the content and drops everything that could act', () => {
    const html = isolatedPage(
      '<p onclick="x()">Text</p><script>x()</script><iframe srcdoc="x"></iframe><meta http-equiv="refresh" content="0;url=/"><svg><a xlink:href="javascript:x()">s</a></svg>'
      + '<a href=" java\tscript:x()">a</a><a href="/v1/sys">b</a><a href="https://example.com">c</a><style>p{color:red}</style>', 'b{}</style><script>y()</script>')
    expect(html).toContain("default-src 'none'")
    expect(html).toContain('<p>Text</p>')
    expect(html).toContain('p{color:red}')
    expect(html).toContain('<a href="https://example.com" target="_blank" rel="noopener noreferrer">c</a>')
    const page = new DOMParser().parseFromString(html, 'text/html')
    expect(page.querySelectorAll('iframe, [onclick], [srcdoc], meta[http-equiv=refresh]')).toHaveLength(0)
    expect(page.querySelectorAll('script')).toHaveLength(0)
    expect(page.body.innerHTML).not.toMatch(/script:|\/v1\/sys/)
  })

  it('shows HTML inside Markdown as text', () => {
    const page = new DOMParser().parseFromString(markdownPage('# Hi\n\n<img src=x onerror=x()>\n\n[bad](javascript:x())'), 'text/html')
    expect(page.querySelector('h1')?.textContent).toBe('Hi')
    expect(page.querySelectorAll('img, a')).toHaveLength(0)
    expect(page.body.textContent).toContain('<img src=x onerror=x()>')
  })
})
