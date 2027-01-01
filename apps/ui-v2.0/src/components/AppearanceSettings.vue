<script setup lang="ts">
import { t } from '@/i18n'
import { computed } from 'vue'
import { RotateCcw } from '@lucide/vue'
import {
  DEFAULT_APPEARANCE, GLOW_COLORS, GLOW_PATTERNS, THEMES, WALLPAPERS,
  effectiveOpacity, useAppearance,
  type GlassMode, type TextSize,
} from '@/composables/use-appearance'

/*
 * Settings > Appearance, laid out as in the final design: Theme, Background,
 * Glass beside Edge glow, then Sidebar, Text size and Motion. Every control
 * applies at once and is saved in this browser. Reset appearance goes back
 * to the defaults and can be undone.
 */

const { appearance, update, reset, undoReset, canUndoReset } = useAppearance()

const solid = computed(() => appearance.glass === 'solid')
const customGlow = computed(() => appearance.glowColor !== 'theme' && !GLOW_COLORS.some((color) => color.value === appearance.glowColor))
const glassModes: Array<{ id: GlassMode, name: string }> = [
  { id: 'full', name: t('Full') },
  { id: 'reduced', name: t('Reduced') },
  { id: 'solid', name: t('Solid') },
]
const textSizes: Array<{ id: TextSize, name: string }> = [
  { id: 's', name: t('Small') },
  { id: 'm', name: t('Default') },
  { id: 'l', name: t('Large') },
]

function numberFrom(event: Event): number {
  return Number((event.target as HTMLInputElement).value)
}
</script>

<template>
  <div class="appearance-card">
    <section class="ui-card" aria-labelledby="appearance-theme-title">
      <div class="ui-card-head"><h2 id="appearance-theme-title">{{ t('Theme') }}</h2><span class="ui-card-note">{{ t('saved in this browser') }}</span></div>
      <div class="appearance-options" role="group" aria-labelledby="appearance-theme-title">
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
          <span v-if="appearance.theme === theme.id" class="ui-pill ok">{{ t('✓ In use') }}</span>
        </button>
      </div>
    </section>

    <section class="ui-card" aria-labelledby="appearance-background-title">
      <div class="ui-card-head"><h2 id="appearance-background-title">{{ t('Background') }}</h2><span class="ui-card-note">{{ t('2 plain · {count} wallpapers', { count: WALLPAPERS.length - 2 }) }}</span></div>
      <div class="appearance-options wallpapers" role="group" aria-labelledby="appearance-background-title">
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
      <p class="ui-hint">{{ t('Plain backgrounds are the easiest to read. Wallpapers take their colours from the theme.') }}</p>
    </section>

    <div class="settings-grid two">
      <section class="ui-card appearance-group" aria-labelledby="appearance-glass-title">
        <div class="ui-card-head"><h2 id="appearance-glass-title">{{ t('Glass') }}</h2><span class="ui-card-note">{{ t('blur · opacity · corners') }}</span></div>
        <div class="appearance-segment" role="group" :aria-label="t('Glass preset')">
          <button v-for="mode in glassModes" :key="mode.id" type="button" :aria-pressed="appearance.glass === mode.id" @click="update({ glass: mode.id })">{{ mode.name }}</button>
        </div>
        <label class="appearance-range">
          <span>{{ t('Glass blur') }}</span><output>{{ t('{blur} px', { blur: solid ? 0 : appearance.blur }) }}</output>
          <input type="range" min="0" max="40" step="1" :value="solid ? 0 : appearance.blur" :disabled="solid" @input="update({ blur: numberFrom($event) })">
        </label>
        <label class="appearance-range">
          <span>{{ t('Glass opacity') }}</span><output>{{ effectiveOpacity(appearance) }}%</output>
          <input type="range" min="2" max="90" step="1" :value="effectiveOpacity(appearance)" :disabled="solid" @input="update({ opacity: numberFrom($event) })">
        </label>
        <label class="appearance-range">
          <span>{{ t('Corner radius') }}</span><output>{{ t('{radius} px', { radius: appearance.radius }) }}</output>
          <input type="range" min="2" max="26" step="1" :value="appearance.radius" @input="update({ radius: numberFrom($event) })">
        </label>
        <p class="ui-hint">{{ t('Solid turns transparency off. It is the easiest to read and the lightest to draw.') }}</p>
      </section>

      <section class="ui-card appearance-group" aria-labelledby="appearance-glow-title">
        <div class="ui-card-head"><h2 id="appearance-glow-title">{{ t('Edge glow') }}</h2><span class="ui-card-note">{{ t('strength · pattern · colour') }}</span></div>
        <div class="appearance-segment" role="group" :aria-label="t('Edge glow')">
          <button type="button" :aria-pressed="appearance.glow" @click="update({ glow: true })">{{ t('On') }}</button>
          <button type="button" :aria-pressed="!appearance.glow" @click="update({ glow: false })">{{ t('Off') }}</button>
        </div>
        <label class="appearance-range">
          <span>{{ t('Glow strength') }}</span><output>{{ appearance.glowStrength }}%</output>
          <input type="range" min="0" max="100" step="1" :value="appearance.glowStrength" :disabled="!appearance.glow" @input="update({ glowStrength: numberFrom($event) })">
        </label>
        <div class="appearance-group">
          <h3>{{ t('Pattern') }}</h3>
          <div class="appearance-segment" role="group" :aria-label="t('Glow pattern')">
            <button v-for="pattern in GLOW_PATTERNS" :key="pattern.id" type="button" :aria-pressed="appearance.glowPattern === pattern.id" @click="update({ glowPattern: pattern.id })">{{ pattern.name }}</button>
          </div>
        </div>
        <div class="appearance-group">
          <h3>{{ t('Colour') }}</h3>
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
            >{{ color.value === 'theme' ? t('Auto') : '' }}</button>
            <label class="appearance-swatch custom" :class="{ selected: customGlow }" :title="t('Pick any colour')">
              <input type="color" :aria-label="t('Pick any glow colour')" :value="customGlow ? appearance.glowColor : '#ff9ecb'" @change="update({ glowColor: ($event.target as HTMLInputElement).value })">
            </label>
          </div>
        </div>
      </section>
    </div>

    <div class="settings-grid three">
      <section class="ui-card" aria-labelledby="appearance-sidebar-title">
        <div class="ui-card-head"><h2 id="appearance-sidebar-title">{{ t('Sidebar') }}</h2></div>
        <div class="appearance-segment" role="group" :aria-label="t('Sidebar')">
          <button type="button" :aria-pressed="appearance.sidebar === 'expanded'" @click="update({ sidebar: 'expanded' })">{{ t('Expanded') }}</button>
          <button type="button" :aria-pressed="appearance.sidebar === 'icons'" @click="update({ sidebar: 'icons' })">{{ t('Icons only') }}</button>
        </div>
        <p class="ui-hint">{{ t('Tablets start with icons only. Phones use the tab bar.') }}</p>
      </section>
      <section class="ui-card" aria-labelledby="appearance-text-title">
        <div class="ui-card-head"><h2 id="appearance-text-title">{{ t('Text size') }}</h2></div>
        <div class="appearance-segment" role="group" :aria-label="t('Text size')">
          <button v-for="size in textSizes" :key="size.id" type="button" :aria-pressed="appearance.textSize === size.id" @click="update({ textSize: size.id })">{{ size.name }}</button>
        </div>
        <p class="ui-hint">{{ t('Scales the page content, not the sidebar.') }}</p>
      </section>
      <section class="ui-card" aria-labelledby="appearance-motion-title">
        <div class="ui-card-head"><h2 id="appearance-motion-title">{{ t('Motion') }}</h2></div>
        <div class="appearance-segment" role="group" :aria-label="t('Motion')">
          <button type="button" :aria-pressed="!appearance.reducedMotion" @click="update({ reducedMotion: false })">{{ t('On') }}</button>
          <button type="button" :aria-pressed="appearance.reducedMotion" @click="update({ reducedMotion: true })">{{ t('Reduced') }}</button>
        </div>
        <p class="ui-hint">{{ t('Reduced stops the glow pulse and the other animations.') }}</p>
      </section>
    </div>

    <div class="appearance-footer">
      <button type="button" class="ui-button" @click="reset"><RotateCcw :size="15" aria-hidden="true" /> {{ t('Reset appearance') }}</button>
      <button v-if="canUndoReset" type="button" class="ui-button" @click="undoReset">{{ t('Undo') }}</button>
      <p class="appearance-hint" role="status">{{ canUndoReset ? t('Back to the defaults: {name}, plain black.', { name: THEMES.find((theme) => theme.id === DEFAULT_APPEARANCE.theme)?.name }) : t('Changes apply at once and are saved in this browser.') }}</p>
    </div>
  </div>
</template>
