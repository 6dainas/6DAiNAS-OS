/** How the Files page opens a file (#219). */
export type ViewerKind = 'image' | 'video' | 'audio' | 'pdf' | 'word' | 'sheet' | 'slides' | 'text' | 'markdown' | 'none'

const MB = 1_048_576

// Only formats that browsers can show. Others, such as HEIC or AVI, can be downloaded.
const byExtension: Record<string, ViewerKind> = {}
function register(kind: ViewerKind, extensions: string): void {
  for (const extension of extensions.split(' ')) byExtension[extension] = kind
}
register('image', 'png jpg jpeg jfif gif webp svg bmp avif ico')
register('video', 'mp4 m4v webm mov mkv ogv')
register('audio', 'mp3 flac wav m4a aac ogg oga opus')
register('pdf', 'pdf')
register('word', 'docx')
register('sheet', 'xlsx xlsm')
register('slides', 'pptx')
register('markdown', 'md markdown')
register('text', 'txt text log csv tsv json jsonl yaml yml toml ini conf cfg env properties xml html htm css scss less js mjs cjs ts tsx jsx vue '
  + 'go py rs java kt c h cpp hpp cs php rb lua pl r swift sh bash zsh fish ps1 bat cmd sql srt vtt sub nfo m3u m3u8 diff patch tex rst service')
const textNames = new Set(['dockerfile', 'makefile', 'readme', 'license', 'changelog'])

function extensionOf(name: string): string {
  const dot = name.lastIndexOf('.')
  return dot > 0 ? name.slice(dot + 1).toLowerCase() : ''
}

export function viewerFor(name: string): ViewerKind {
  const extension = extensionOf(name)
  if (!extension) return textNames.has(name.toLowerCase()) ? 'text' : 'none'
  return Object.hasOwn(byExtension, extension) ? byExtension[extension] : 'none'
}

/** PDF and Office files are read into the browser's memory, so very big ones are left to a real program. */
export const sizeLimits: Partial<Record<ViewerKind, number>> = { pdf: 200 * MB, word: 50 * MB, sheet: 50 * MB, slides: 100 * MB }

export type LineEnding = '\n' | '\r\n' | 'mixed'

/** A text box turns every line ending into \n. The file's own ending is put back when it is saved. */
export function lineEndingOf(text: string): LineEnding {
  if (!text.includes('\r')) return '\n'
  return /\r(?!\n)|(?<!\r)\n/.test(text) ? 'mixed' : '\r\n'
}
