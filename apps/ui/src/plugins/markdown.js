// Markdown to sanitised HTML for the app store description and app tips
// (MarkdownView.vue). It replaces @kangc/v-md-editor, whose prebuilt theme
// embedded markdown-it 12 (GHSA-r7fv-28h4-cvq7) and pulled in mermaid and
// @vuepress/*. The options match v-md-editor's GitHub theme: raw HTML allowed
// (then sanitised), line breaks kept, typographer on, no linkify, external
// links open in a new tab, fenced code highlighted with highlight.js.
import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/common'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import nginx from 'highlight.js/lib/languages/nginx'
import MarkdownIt from 'markdown-it'

// The common languages, and two that app descriptions are likely to use. All
// 190 would be 900 KB.
hljs.registerLanguage('dockerfile', dockerfile)
hljs.registerLanguage('nginx', nginx)

const md = new MarkdownIt({
	html: true,
	breaks: true,
	linkify: false,
	typographer: true,
	highlight(code, lang) {
		const language = lang && hljs.getLanguage(lang) ? lang : ''
		const body = language ? hljs.highlight(code, { language }).value : md.utils.escapeHtml(code)
		return `<pre class="hljs"><code>${body}</code></pre>`
	},
})

const defaultLinkOpen = md.renderer.rules.link_open
	|| ((tokens, idx, options, env, self) => self.renderToken(tokens, idx, options))

md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
	const token = tokens[idx]
	if (/^https?:/i.test(token.attrGet('href') || '')) {
		token.attrSet('target', '_blank')
		token.attrSet('rel', 'noopener noreferrer')
	}
	return defaultLinkOpen(tokens, idx, options, env, self)
}

// A separate DOMPurify instance, so settings here do not leak into the shared
// one used by v-dompurify-html and safe-messages.js.
const purify = typeof window !== 'undefined' ? DOMPurify(window) : DOMPurify

/**
 * Renders markdown to HTML that is safe to insert with innerHTML. Without a
 * DOM (DOMPurify unsupported) it fails closed and returns escaped text.
 * @param {string} source
 * @returns {string}
 */
export function renderMarkdown(source) {
	if (!source)
		return ''
	if (!purify.isSupported)
		return md.utils.escapeHtml(String(source))
	return purify.sanitize(md.render(String(source)), {
		ADD_ATTR: ['target'],
		FORBID_TAGS: ['style', 'form', 'input', 'button', 'textarea', 'select'],
	})
}
