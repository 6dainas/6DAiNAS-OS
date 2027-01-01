/*
 * Shows the content of a file as a page that can do nothing (#219).
 *
 * The result goes into the srcdoc of an iframe whose sandbox allows neither
 * scripts nor the NAS's own origin, so nothing in a file can read the session.
 * The policy below also stops it from loading anything, and cleaning the
 * content first means that no single one of these has to be perfect.
 */

/** The sandbox of every iframe that shows an isolated page. Links may open a new tab, and nothing else. */
export const ISOLATED_SANDBOX = 'allow-popups allow-popups-to-escape-sandbox'

const POLICY = "default-src 'none'; img-src data:; font-src data:; style-src 'unsafe-inline'"
const FORBIDDEN = 'script, iframe, frame, object, embed, link, meta, base, form, template, noscript, portal'

export function isolatedPage(body: string, css = ''): string {
  // A document made by DOMParser runs no scripts and loads nothing.
  const page = new DOMParser().parseFromString(body, 'text/html')
  for (const element of page.querySelectorAll(FORBIDDEN)) element.remove()
  for (const element of page.querySelectorAll('*')) {
    for (const { name, value } of [...element.attributes]) {
      if (/^on/i.test(name) || name === 'srcdoc' || name === 'action' || name === 'formaction') element.removeAttribute(name)
      else if (/(^|:)href$/i.test(name) && !/^(https?:|mailto:)/i.test(value.trim())) element.removeAttribute(name)
    }
    if (element.hasAttribute('href')) {
      element.setAttribute('target', '_blank')
      element.setAttribute('rel', 'noopener noreferrer')
    }
  }
  const styles = [...page.querySelectorAll('style')].map((style) => {
    style.remove()
    return style.textContent ?? ''
  })
  const style = [css, ...styles].join('\n').replace(/<\/style/gi, '')
  return `<!doctype html><html><head><meta http-equiv="Content-Security-Policy" content="${POLICY}"><meta charset="utf-8">`
    + `<meta name="viewport" content="width=device-width"><style>${style}</style></head><body>${page.body.innerHTML}</body></html>`
}

export function escapeHtml(text: string): string {
  return text.replace(/[&<>"']/g, (character) => `&#${character.charCodeAt(0)};`)
}
