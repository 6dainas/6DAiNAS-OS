import type { Terminal } from '@xterm/xterm'
import type { FitAddon } from '@xterm/addon-fit'

export interface XtermModules {
  Terminal: typeof Terminal
  FitAddon: typeof FitAddon
}

/**
 * xterm.js is only needed once an SSH session starts, so it is split out of the System page chunk
 * and fetched on the first Connect.
 */
export async function loadXterm(): Promise<XtermModules> {
  const [xterm, fit] = await Promise.all([
    import('@xterm/xterm'),
    import('@xterm/addon-fit'),
    import('@xterm/xterm/css/xterm.css'),
  ])
  return { Terminal: xterm.Terminal, FitAddon: fit.FitAddon }
}
