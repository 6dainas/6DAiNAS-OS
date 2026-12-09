<script setup lang="ts">
import { computed } from 'vue'
import { Palette, RotateCcw } from '@lucide/vue'
import {
  DEFAULT_APPEARANCE, GLOW_COLORS, GLOW_PATTERNS, THEMES, WALLPAPERS,
  effectiveOpacity, useAppearance,
  type GlassMode, type TextSize,
} from '@/composables/use-appearance'

/*
 * Settings > Appearance. Every control applies at once and is saved in this
 * browser. Reset appearance goes back to the defaults and can be undone.
 */

const { appearance, update, reset, undoReset, canUndoReset } = useAppearance()

const solid = computed(() => appearance.glass === 'solid')
const customGlow = computed(() => appearance.glowColor !== 'theme' && !GLOW_COLORS.some((color) => color.value === appearance.glowColor))
const glassModes: Array<{ id: GlassMode, name: string }> = [
  { id: 'full', name: 'Full' },
  { id: 'reduced', name: 'Reduced' },
  { id: 'solid', name: 'Solid' },
]
const textSizes: Array<{ id: TextSize, name: string }> = [
  { id: 's', name: 'Small' },
  { id: 'm', name: 'Default' },
  { id: 'l', name: 'Large' },
]

function numberFrom(event: Event): number {
  return Number((event.target as HTMLInputElement).value)
}
</script>

<template>
  <article class="dashboard-card settings-card appearance-card" aria-labelledby="appearance-title">
    <div class="settings-card-heading">
      <span class="settings-card-icon"><Palette :size="20" aria-hidden="true" /></span>
      <div><h2 id="appearance-title">Appearance</h2><p>Theme, background, glass and glow. Saved in this browser.</p></div>
    </div>

    <fieldset class="appearance-group">
      <legend>Theme</legend>
      <div class="appearance-options">
        <button
          v-for="theme in THEMES"
          :key="theme.id"
          type="button"
          class="appearance-option"
          :aria-pressed="appearance.theme === theme.id"
          :disabled="!theme.available"
          @click="update({ theme: theme.id, opacity: null })"
        >
          <span class="appearance-preview" :data-theme="theme.id" aria-hidden="true"><i /><u /><b /></span>
          <strong>{{ theme.name }}</strong>
          <small>{{ theme.note }}</small>
        </button>
      </div>
    </fieldset>

    <fieldset class="appearance-group">
      <legend>Background</legend>
      <div class="appearance-options wallpapers">
        <button
          v-for="wallpaper in WALLPAPERS"
          :key="wallpaper.id"
          type="button"
          class="appearance-option"
          :aria-pressed="appearance.wallpaper === wallpaper.id"
          @click="update({ wallpaper: wallpaper.id })"
        >
          <span class="appearance-preview" :data-wallpaper="wallpaper.id" aria-hidden="true" />
          <strong>{{ wallpaper.name }}</strong>
          <small>{{ wallpaper.kind }}</small>
        </button>
      </div>
      <p class="appearance-hint">Plain backgrounds are the easiest to read. Wallpapers take their colours from the theme.</p>
    </fieldset>

    <div class="appearance-columns">
      <fieldset class="appearance-group">
        <legend>Glass</legend>
        <div class="appearance-segment" role="group" aria-label="Glass preset">
          <button v-for="mode in glassModes" :key="mode.id" type="button" :aria-pressed="appearance.glass === mode.id" @click="update({ glass: mode.id })">{{ mode.name }}</button>
        </div>
        <label class="appearance-range">
          <span>Glass blur</span><output>{{ solid ? 0 : appearance.blur }} px</output>
          <input type="range" min="0" max="40" step="1" :value="solid ? 0 : appearance.blur" :disabled="solid" @input="update({ blur: numberFrom($event) })">
        </label>
        <label class="appearance-range">
          <span>Glass opacity</span><output>{{ effectiveOpacity(appearance) }}%</output>
          <input type="range" min="2" max="90" step="1" :value="effectiveOpacity(appearance)" :disabled="solid" @input="update({ opacity: numberFrom($event) })">
        </label>
        <label class="appearance-range">
          <span>Corner radius</span><output>{{ appearance.radius }} px</output>
          <input type="range" min="2" max="26" step="1" :value="appearance.radius" @input="update({ radius: numberFrom($event) })">
        </label>
        <p class="appearance-hint">Solid turns transparency off. It is the easiest to read and the lightest to draw.</p>
      </fieldset>

      <fieldset class="appearance-group">
        <legend>Edge glow</legend>
        <div class="appearance-segment" role="group" aria-label="Edge glow">
          <button type="button" :aria-pressed="appearance.glow" @click="update({ glow: true })">On</button>
          <button type="button" :aria-pressed="!appearance.glow" @click="update({ glow: false })">Off</button>
        </div>
        <label class="appearance-range">
          <span>Glow strength</span><output>{{ appearance.glowStrength }}%</output>
          <input type="range" min="0" max="100" step="1" :value="appearance.glowStrength" :disabled="!appearance.glow" @input="update({ glowStrength: numberFrom($event) })">
        </label>
        <div class="appearance-group">
          <h3>Pattern</h3>
          <div class="appearance-segment" role="group" aria-label="Glow pattern">
            <button v-for="pattern in GLOW_PATTERNS" :key="pattern.id" type="button" :aria-pressed="appearance.glowPattern === pattern.id" @click="update({ glowPattern: pattern.id })">{{ pattern.name }}</button>
          </div>
        </div>
        <div class="appearance-group">
          <h3>Colour</h3>
          <div class="appearance-swatches">
            <button
              v-for="color in GLOW_COLORS"
              :key="color.value"
              type="button"
              class="appearance-swatch"
              :style="color.value === 'theme' ? undefined : { background: color.value }"
              :aria-label="color.name"
              :title="color.name"
              :aria-pressed="appearance.glowColor === color.value"
              @click="update({ glowColor: color.value })"
            >{{ color.value === 'theme' ? 'Auto' : '' }}</button>
            <label class="appearance-swatch custom" :class="{ selected: customGlow }" title="Pick any colour">
              <input type="color" aria-label="Pick any glow colour" :value="customGlow ? appearance.glowColor : '#ff9ecb'" @change="update({ glowColor: ($event.target as HTMLInputElement).value })">
            </label>
          </div>
        </div>
      </fieldset>
    </div>

    <div class="appearance-columns">
      <fieldset class="appearance-group">
        <legend>Sidebar</legend>
        <div class="appearance-segment" role="group" aria-label="Sidebar">
          <button type="button" :aria-pressed="appearance.sidebar === 'expanded'" @click="update({ sidebar: 'expanded' })">Expanded</button>
          <button type="button" :aria-pressed="appearance.sidebar === 'icons'" @click="update({ sidebar: 'icons' })">Icons only</button>
        </div>
      </fieldset>
      <fieldset class="appearance-group">
        <legend>Text size</legend>
        <div class="appearance-segment" role="group" aria-label="Text size">
          <button v-for="size in textSizes" :key="size.id" type="button" :aria-pressed="appearance.textSize === size.id" @click="update({ textSize: size.id })">{{ size.name }}</button>
        </div>
      </fieldset>
      <fieldset class="appearance-group">
        <legend>Motion</legend>
        <div class="appearance-segment" role="group" aria-label="Motion">
          <button type="button" :aria-pressed="!appearance.reducedMotion" @click="update({ reducedMotion: false })">On</button>
          <button type="button" :aria-pressed="appearance.reducedMotion" @click="update({ reducedMotion: true })">Reduced</button>
        </div>
      </fieldset>
    </div>

    <div class="appearance-footer">
      <button type="button" class="appearance-button" @click="reset"><RotateCcw :size="15" aria-hidden="true" /> Reset appearance</button>
      <button v-if="canUndoReset" type="button" class="appearance-button" @click="undoReset">Undo</button>
      <p class="appearance-hint" role="status">{{ canUndoReset ? `Back to the defaults: ${THEMES.find((theme) => theme.id === DEFAULT_APPEARANCE.theme)?.name}, plain black.` : 'Changes apply at once.' }}</p>
    </div>
  </article>
</template>
