import { reactive, readonly, ref } from 'vue'
import { t } from '@/i18n'

/**
 * Appearance settings for UI 2.0: theme, background, glass, edge glow, corners,
 * text size, motion and the sidebar mode. The settings are applied as data
 * attributes and custom properties on the root element, where tokens.css and
 * shell.css read them, and are kept in localStorage for this browser.
 */

export const THEMES = [
  { id: 'silver', name: t('Silver Glass'), note: t('Neutral frosted glass. The default.'), available: true },
  { id: 'arctic', name: t('Arctic Glass'), note: t('Slate with a cyan accent.'), available: true },
  { id: 'violet', name: t('Violet Nebula'), note: t('Deep indigo, violet accent.'), available: true },
  { id: 'emerald', name: t('Emerald Circuit'), note: t('Dark teal, green accent.'), available: true },
  // The pages still carry dark-only colours. Daylight opens once they are rebuilt.
  { id: 'day', name: t('Daylight'), note: t('Light frosted glass. Opens when the pages are rebuilt.'), available: false },
] as const

export const WALLPAPERS = [
  { id: 'black', name: t('Plain black'), kind: t('Default') },
  { id: 'gray', name: t('Plain gray'), kind: t('Plain') },
  { id: 'ribbons', name: t('Ribbons'), kind: t('Wallpaper') },
  { id: 'aurora', name: t('Aurora'), kind: t('Wallpaper') },
  { id: 'dunes', name: t('Dunes'), kind: t('Wallpaper') },
  { id: 'grid', name: t('Grid'), kind: t('Wallpaper') },
  { id: 'night', name: t('Night sky'), kind: t('Wallpaper') },
] as const

export const GLOW_PATTERNS = [
  { id: 'corners', name: t('Corners') },
  { id: 'rim', name: t('Full rim') },
  { id: 'top', name: t('Top light') },
  { id: 'pulse', name: t('Pulse') },
] as const

export const GLOW_COLORS = [
  { value: 'theme', name: t('Theme colour') },
  { value: '#ffffff', name: t('White') },
  { value: '#ff9ecb', name: t('Pink') },
  { value: '#6fe6fa', name: t('Cyan') },
  { value: '#b6a5ff', name: t('Violet') },
  { value: '#5ff0b5', name: t('Green') },
  { value: '#ffc56b', name: t('Amber') },
] as const

export type ThemeId = typeof THEMES[number]['id']
export type WallpaperId = typeof WALLPAPERS[number]['id']
export type GlowPattern = typeof GLOW_PATTERNS[number]['id']
export type GlassMode = 'full' | 'reduced' | 'solid' | 'custom'
export type TextSize = 's' | 'm' | 'l'
export type SidebarMode = 'expanded' | 'icons'

export interface Appearance {
  theme: ThemeId
  wallpaper: WallpaperId
  glass: GlassMode
  /** Backdrop blur in px, 0 to 40. */
  blur: number
  /** Glass fill opacity in percent, 2 to 90. null means the theme's own level. */
  opacity: number | null
  /** Base corner radius in px, 2 to 26. */
  radius: number
  glow: boolean
  /** Edge glow strength in percent, 0 to 100. */
  glowStrength: number
  glowPattern: GlowPattern
  /** 'theme' or a #rrggbb colour. */
  glowColor: string
  textSize: TextSize
  reducedMotion: boolean
  sidebar: SidebarMode
}

export const DEFAULT_APPEARANCE: Readonly<Appearance> = Object.freeze({
  theme: 'silver',
  wallpaper: 'black',
  glass: 'full',
  blur: 22,
  opacity: null,
  radius: 14,
  glow: true,
  glowStrength: 60,
  glowPattern: 'corners',
  glowColor: 'theme',
  textSize: 'm',
  reducedMotion: false,
  sidebar: 'expanded',
})

export const APPEARANCE_STORAGE_KEY = '6dainas.ui2.appearance'
const HEX_COLOR = /^#[0-9a-f]{6}$/i

function oneOf<T extends string>(value: unknown, allowed: readonly T[], fallback: T): T {
  return typeof value === 'string' && (allowed as readonly string[]).includes(value) ? value as T : fallback
}

function clamp(value: unknown, min: number, max: number, fallback: number): number {
  const number = typeof value === 'number' ? value : typeof value === 'string' && value.trim() !== '' ? Number(value) : Number.NaN
  return Number.isFinite(number) ? Math.min(max, Math.max(min, Math.round(number))) : fallback
}

/**
 * Returns a complete, valid Appearance from anything: a stored JSON value, a
 * partial update, or garbage. Values end up in style attributes, so nothing
 * that fails validation is passed through.
 */
export function sanitizeAppearance(value: unknown): Appearance {
  const input = (value && typeof value === 'object' ? value : {}) as Record<string, unknown>
  const base = DEFAULT_APPEARANCE
  const theme = oneOf(input.theme, THEMES.filter((item) => item.available).map((item) => item.id), base.theme)
  const glowColor = input.glowColor === 'theme' || (typeof input.glowColor === 'string' && HEX_COLOR.test(input.glowColor))
    ? (input.glowColor as string).toLowerCase()
    : base.glowColor
  return {
    theme,
    wallpaper: oneOf(input.wallpaper, WALLPAPERS.map((item) => item.id), base.wallpaper),
    glass: oneOf(input.glass, ['full', 'reduced', 'solid', 'custom'] as const, base.glass),
    blur: clamp(input.blur, 0, 40, base.blur),
    opacity: input.opacity === null || input.opacity === undefined ? null : clamp(input.opacity, 2, 90, 13),
    radius: clamp(input.radius, 2, 26, base.radius),
    glow: typeof input.glow === 'boolean' ? input.glow : base.glow,
    glowStrength: clamp(input.glowStrength, 0, 100, base.glowStrength),
    glowPattern: oneOf(input.glowPattern, GLOW_PATTERNS.map((item) => item.id), base.glowPattern),
    glowColor,
    textSize: oneOf(input.textSize, ['s', 'm', 'l'] as const, base.textSize),
    reducedMotion: typeof input.reducedMotion === 'boolean' ? input.reducedMotion : base.reducedMotion,
    sidebar: oneOf(input.sidebar, ['expanded', 'icons'] as const, base.sidebar),
  }
}

/** The glass opacity in effect, in percent: the chosen value or the level the mode implies. */
export function effectiveOpacity(appearance: Appearance): number {
  if (appearance.opacity !== null) return appearance.opacity
  return appearance.glass === 'reduced' ? 30 : 13
}

/** Data attributes for the root element. */
export function appearanceAttributes(appearance: Appearance): Record<string, string> {
  return {
    'data-theme': appearance.theme,
    'data-wallpaper': appearance.wallpaper,
    'data-glass': appearance.glass,
    'data-glow': appearance.glow ? 'on' : 'off',
    'data-glow-pattern': appearance.glowPattern,
    'data-text-size': appearance.textSize,
    'data-motion': appearance.reducedMotion ? 'reduced' : 'full',
  }
}

/** Custom properties for the root element. A null value removes the property. */
export function appearanceProperties(appearance: Appearance): Record<string, string | null> {
  const solid = appearance.glass === 'solid'
  const custom = appearance.glowColor !== 'theme'
  return {
    '--glass-blur': t('{blur}px', { blur: solid ? 0 : appearance.blur }),
    '--glass-alpha': solid ? null : String(effectiveOpacity(appearance) / 100),
    '--radius-base': t('{radius}px', { radius: appearance.radius }),
    '--glow-strength': String(appearance.glow ? appearance.glowStrength / 100 : 0),
    '--rim-2': custom ? appearance.glowColor : null,
    '--glow': custom ? `color-mix(in srgb, ${appearance.glowColor} 46%, transparent)` : null,
  }
}

export function applyAppearance(appearance: Appearance, root: HTMLElement | null = typeof document === 'undefined' ? null : document.documentElement): void {
  if (!root) return
  for (const [name, value] of Object.entries(appearanceAttributes(appearance))) root.setAttribute(name, value)
  for (const [name, value] of Object.entries(appearanceProperties(appearance))) {
    if (value === null) root.style.removeProperty(name)
    else root.style.setProperty(name, value)
  }
}

function readStored(): Appearance {
  try {
    const raw = typeof localStorage === 'undefined' ? null : localStorage.getItem(APPEARANCE_STORAGE_KEY)
    return sanitizeAppearance(raw ? JSON.parse(raw) : null)
  } catch {
    return sanitizeAppearance(null)
  }
}

function store(appearance: Appearance): void {
  try {
    localStorage.setItem(APPEARANCE_STORAGE_KEY, JSON.stringify(appearance))
  } catch {
    // Private mode or a full quota: the setting still applies for this visit.
  }
}

const state = reactive<Appearance>(sanitizeAppearance(null))
let beforeReset: Appearance | null = null
const canUndoReset = ref(false)
let started = false

function commit(next: Appearance): void {
  Object.assign(state, next)
  applyAppearance(state)
  store(state)
}

/** Reads the stored settings and applies them. Call once, before the app mounts. */
export function initAppearance(): void {
  started = true
  Object.assign(state, readStored())
  applyAppearance(state)
}

export function useAppearance() {
  if (!started) initAppearance()

  /** Applies a partial change. Presets and theme changes carry their side effects. */
  function update(patch: Partial<Appearance>): void {
    const next: Appearance = { ...state, ...patch }
    if (patch.glass === 'full') { next.blur = 22; next.opacity = null }
    else if (patch.glass === 'reduced') { next.blur = 8; next.opacity = null }
    // Moving a glass slider leaves the preset; keep what the preset showed for the other value.
    if ((patch.blur !== undefined || patch.opacity !== undefined) && patch.glass === undefined && state.glass !== 'solid') {
      if (patch.opacity === undefined && state.opacity === null) next.opacity = effectiveOpacity(state)
      next.glass = 'custom'
    }
    beforeReset = null
    canUndoReset.value = false
    commit(sanitizeAppearance(next))
  }

  function reset(): void {
    const previous = { ...state }
    commit(sanitizeAppearance(null))
    beforeReset = previous
    canUndoReset.value = true
  }

  function undoReset(): boolean {
    if (!beforeReset) return false
    const previous = beforeReset
    beforeReset = null
    canUndoReset.value = false
    commit(sanitizeAppearance(previous))
    return true
  }

  return { appearance: readonly(state), update, reset, undoReset, canUndoReset: readonly(canUndoReset) }
}
