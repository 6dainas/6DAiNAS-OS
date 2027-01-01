import MarkdownIt from 'markdown-it'
import { isolatedPage } from './isolated-page'

// HTML inside the Markdown is shown as text, not used.
const markdown = new MarkdownIt({ html: false, linkify: true })

const css = `
body { max-width: 780px; margin: 0 auto; padding: 24px; background: #fff; color: #1c2430; font: 16px/1.6 Inter, system-ui, sans-serif; overflow-wrap: anywhere; }
h1, h2, h3, h4 { line-height: 1.25; } a { color: #0b5cad; } img { max-width: 100%; }
pre, code { border-radius: 6px; background: #f1f4f8; font: 14px/1.5 ui-monospace, Consolas, monospace; } code { padding: 2px 5px; } pre { padding: 12px; overflow: auto; } pre code { padding: 0; }
blockquote { margin-left: 0; padding-left: 14px; border-left: 4px solid #cfd8e3; color: #4a5666; }
table { border-collapse: collapse; } th, td { padding: 6px 10px; border: 1px solid #cfd8e3; }`

export function markdownPage(source: string): string {
  return isolatedPage(markdown.render(source), css)
}
