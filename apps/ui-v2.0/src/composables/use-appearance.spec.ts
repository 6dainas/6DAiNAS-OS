import { beforeEach, describe, expect, it } from 'vitest'
import {
  APPEARANCE_STORAGE_KEY, DEFAULT_APPEARANCE,
  appearanceAttributes, appearanceProperties, applyAppearance, effectiveOpacity, initAppearance, sanitizeAppearance, useAppearance,
} from './use-appearance'

describe('appearance settings', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('style')
    initAppearance()
  })

  it('starts on Silver Glass with a plain black background', () => {
    expect(sanitizeAppearance(null)).toEqual(DEFAULT_APPEARANCE)
    expect(DEFAULT_APPEARANCE.theme).toBe('silver')
    expect(DEFAULT_APPEARANCE.wallpaper).toBe('black')
  })

  it('rejects stored values that are not valid settings', () => {
    const cleaned = sanitizeAppearance({
      theme: 'day', // not offered until the pages are rebuilt
      wallpaper: 'url(javascript:alert(1))',
      glass: 'liquid',
      blur: 9000,
      opacity: -4,
      radius: 'big',
      glow: 'yes',
      glowStrength: 250,
      glowPattern: 'spiral',
      glowColor: 'red; background: url(x)',
      textSize: 'xl',
      reducedMotion: 1,
      sidebar: 'hidden',
    })
    expect(cleaned).toEqual({ ...DEFAULT_APPEARANCE, blur: 40, opacity: 2, glowStrength: 100 })
  })

  it('keeps a valid custom glow colour and lower-cases it', () => {
    expect(sanitizeAppearance({ glowColor: '#6FE6FA' }).glowColor).toBe('#6fe6fa')
    expect(sanitizeAppearance({ glowColor: '#12345' }).glowColor).toBe('theme')
  })

  it('applies the settings to the root element', () => {
    const root = document.createElement('div')
    applyAppearance(sanitizeAppearance({ theme: 'arctic', wallpaper: 'aurora', blur: 4, radius: 22, glowPattern: 'rim', glowColor: '#6fe6fa' }), root)
    expect(root.getAttribute('data-theme')).toBe('arctic')
    expect(root.getAttribute('data-wallpaper')).toBe('aurora')
    expect(root.getAttribute('data-glow-pattern')).toBe('rim')
    expect(root.style.getPropertyValue('--glass-blur')).toBe('4px')
    expect(root.style.getPropertyValue('--radius-base')).toBe('22px')
    expect(root.style.getPropertyValue('--rim-2')).toBe('#6fe6fa')

    applyAppearance(sanitizeAppearance({ glowColor: 'theme' }), root)
    expect(root.style.getPropertyValue('--rim-2')).toBe('')
  })

  it('turns blur and glow off through the tokens', () => {
    const solid = sanitizeAppearance({ glass: 'solid', blur: 30, glow: false })
    expect(appearanceProperties(solid)['--glass-blur']).toBe('0px')
    expect(appearanceProperties(solid)['--glass-alpha']).toBeNull()
    expect(appearanceProperties(solid)['--glow-strength']).toBe('0')
    expect(appearanceAttributes(solid)['data-glow']).toBe('off')
  })

  it('saves changes and reads them back', () => {
    const { update } = useAppearance()
    update({ theme: 'violet', wallpaper: 'grid' })
    expect(JSON.parse(localStorage.getItem(APPEARANCE_STORAGE_KEY) ?? '{}')).toMatchObject({ theme: 'violet', wallpaper: 'grid' })
    expect(document.documentElement.getAttribute('data-theme')).toBe('violet')

    initAppearance()
    expect(useAppearance().appearance.wallpaper).toBe('grid')
  })

  it('survives unreadable stored settings', () => {
    localStorage.setItem(APPEARANCE_STORAGE_KEY, '{not json')
    initAppearance()
    expect(useAppearance().appearance).toEqual(DEFAULT_APPEARANCE)
  })

  it('moves to a custom glass when a slider is used, keeping the other value', () => {
    const { appearance, update } = useAppearance()
    update({ glass: 'reduced' })
    expect(appearance.blur).toBe(8)
    expect(effectiveOpacity(appearance)).toBe(30)

    update({ blur: 12 })
    expect(appearance.glass).toBe('custom')
    expect(appearance.blur).toBe(12)
    expect(appearance.opacity).toBe(30)

    update({ glass: 'full' })
    expect(appearance.blur).toBe(22)
    expect(appearance.opacity).toBeNull()
  })

  it('resets to the defaults and can undo it once', () => {
    const { appearance, update, reset, undoReset, canUndoReset } = useAppearance()
    update({ theme: 'emerald', radius: 20, sidebar: 'icons' })
    reset()
    expect(appearance).toEqual(DEFAULT_APPEARANCE)
    expect(canUndoReset.value).toBe(true)

    expect(undoReset()).toBe(true)
    expect(appearance).toMatchObject({ theme: 'emerald', radius: 20, sidebar: 'icons' })
    expect(canUndoReset.value).toBe(false)
    expect(undoReset()).toBe(false)
  })
})
