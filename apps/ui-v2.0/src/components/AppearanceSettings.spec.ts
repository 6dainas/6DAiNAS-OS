import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import AppearanceSettings from './AppearanceSettings.vue'
import { DEFAULT_APPEARANCE, initAppearance, useAppearance } from '@/composables/use-appearance'

const pressed = (wrapper: ReturnType<typeof mount>, text: string) => wrapper.findAll('button').find((button) => button.text().startsWith(text))!

describe('Settings > Appearance', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('style')
    initAppearance()
  })

  it('offers the dark themes and holds Daylight back', async () => {
    const panel = mount(AppearanceSettings)
    expect(pressed(panel, 'Silver Glass').attributes('aria-pressed')).toBe('true')
    expect(pressed(panel, 'Daylight').attributes('disabled')).toBeDefined()

    await pressed(panel, 'Arctic Glass').trigger('click')
    expect(useAppearance().appearance.theme).toBe('arctic')
    expect(document.documentElement.getAttribute('data-theme')).toBe('arctic')
    expect(pressed(panel, 'Arctic Glass').attributes('aria-pressed')).toBe('true')
  })

  it('changes the background', async () => {
    const panel = mount(AppearanceSettings)
    expect(pressed(panel, 'Plain black').attributes('aria-pressed')).toBe('true')
    await pressed(panel, 'Aurora').trigger('click')
    expect(document.documentElement.getAttribute('data-wallpaper')).toBe('aurora')
  })

  it('applies the sliders as they move', async () => {
    const panel = mount(AppearanceSettings)
    const [blur, , radius] = panel.findAll('input[type="range"]')
    await blur.setValue('6')
    await radius.setValue('20')
    expect(document.documentElement.style.getPropertyValue('--glass-blur')).toBe('6px')
    expect(document.documentElement.style.getPropertyValue('--radius-base')).toBe('20px')
    expect(panel.text()).toContain('6 px')
  })

  it('disables the glass sliders when glass is solid', async () => {
    const panel = mount(AppearanceSettings)
    await pressed(panel, 'Solid').trigger('click')
    const [blur, opacity, radius] = panel.findAll('input[type="range"]')
    expect(blur.attributes('disabled')).toBeDefined()
    expect(opacity.attributes('disabled')).toBeDefined()
    expect(radius.attributes('disabled')).toBeUndefined()
    expect(document.documentElement.getAttribute('data-glass')).toBe('solid')
  })

  it('sets the glow pattern and colour', async () => {
    const panel = mount(AppearanceSettings)
    await pressed(panel, 'Full rim').trigger('click')
    await panel.get('button[aria-label="Cyan"]').trigger('click')
    expect(document.documentElement.getAttribute('data-glow-pattern')).toBe('rim')
    expect(document.documentElement.style.getPropertyValue('--rim-2')).toBe('#6fe6fa')
  })

  it('resets everything and offers Undo', async () => {
    const panel = mount(AppearanceSettings)
    await pressed(panel, 'Violet Nebula').trigger('click')
    await pressed(panel, 'Icons only').trigger('click')
    await pressed(panel, 'Reset appearance').trigger('click')
    expect(useAppearance().appearance).toEqual(DEFAULT_APPEARANCE)

    await pressed(panel, 'Undo').trigger('click')
    expect(useAppearance().appearance).toMatchObject({ theme: 'violet', sidebar: 'icons' })
    expect(panel.findAll('button').some((button) => button.text() === 'Undo')).toBe(false)
  })
})
