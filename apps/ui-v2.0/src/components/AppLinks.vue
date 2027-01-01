<script setup lang="ts">
import { t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { AlertTriangle, ExternalLink, Pencil, Trash2, X } from '@lucide/vue'
import AppLogo from '@/components/AppLogo.vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { linksService, type AppLink } from '@/services/links'

/*
 * Links to other web pages, below the apps (#225). The classic home screen
 * shows the same list.
 */

const props = withDefaults(defineProps<{ terms?: string[]; shown?: boolean }>(), { terms: () => [], shown: true })

const links = ref<AppLink[]>([])
const loadError = ref('')
const dialog = ref<HTMLElement | null>(null)
/** The link being changed or removed; null while a new one is added. */
const current = ref<AppLink | null>(null)
const mode = ref<'closed' | 'edit' | 'remove'>('closed')
const name = ref('')
const address = ref('')
const icon = ref('')
const error = ref('')
const working = ref(false)

const visibleLinks = computed(() => links.value.filter((link) => {
  const text = `${link.name} ${link.address}`.toLocaleLowerCase()
  return props.terms.every((term) => text.includes(term))
}))

function initials(link: AppLink): string {
  return link.name.split(/[\s-_]+/).filter(Boolean).slice(0, 2).map((part) => part[0]).join('').toUpperCase() || 'LI'
}

async function load(): Promise<void> {
  loadError.value = ''
  try {
    links.value = await linksService.list()
  } catch (reason) {
    loadError.value = reason instanceof Error ? reason.message : t('The links did not load.')
  }
}

function edit(link: AppLink | null): void {
  current.value = link
  name.value = link?.name ?? ''
  address.value = link?.address ?? 'https://'
  icon.value = link?.iconUrl ?? ''
  error.value = ''
  mode.value = 'edit'
}

function askRemove(link: AppLink): void {
  current.value = link
  error.value = ''
  mode.value = 'remove'
}

function close(): void {
  if (!working.value) mode.value = 'closed'
}

async function confirm(): Promise<void> {
  if (working.value) return
  working.value = true
  error.value = ''
  try {
    links.value = mode.value === 'remove' && current.value
      ? await linksService.remove(current.value.name)
      : await linksService.save({ name: name.value, address: address.value, icon: icon.value }, current.value?.name)
    loadError.value = ''
    mode.value = 'closed'
  } catch (reason) {
    error.value = reason instanceof Error ? reason.message : t('The link could not be saved.')
  } finally {
    working.value = false
  }
}

useModalFocus(computed(() => mode.value !== 'closed'), dialog, close, {
  canClose: () => !working.value,
  initialFocus: '[data-modal-initial-focus]',
})
onMounted(load)
defineExpose({ add: () => edit(null) })
</script>

<template>
  <section v-if="shown && (visibleLinks.length || loadError)" class="app-links" aria-labelledby="app-links-title">
    <h2 id="app-links-title">{{ t('Links') }}</h2>
    <p v-if="loadError" class="ui-banner warn" role="status">
      <AlertTriangle :size="15" aria-hidden="true" /> <span>{{ t('Your links did not load. {loadError}', { loadError }) }}</span>
      <button class="ui-button" type="button" @click="load">{{ t('Try again') }}</button>
    </p>
    <div class="app-cards">
      <article v-for="link in visibleLinks" :key="link.name" class="ui-card app-link-card" :aria-label="t('Link: {name}', { name: link.name })">
        <span class="app-card-icon"><AppLogo :src="link.iconUrl" :fallback="initials(link)" /></span>
        <div class="app-card-title">
          <h3 :title="link.name">{{ link.name }}</h3>
          <p :title="link.address">{{ link.url ? link.address : t('This address can’t be opened. Change it first.') }}</p>
        </div>
        <a v-if="link.url" class="ui-icon-button" :href="link.url" target="_blank" rel="noopener noreferrer" :aria-label="t('Open {name}', { name: link.name })" :title="t('Open {name}', { name: link.name })"><ExternalLink :size="15" aria-hidden="true" /></a>
        <button class="ui-icon-button" type="button" :aria-label="t('Change {name}', { name: link.name })" :title="t('Change {name}', { name: link.name })" @click="edit(link)"><Pencil :size="15" aria-hidden="true" /></button>
        <button class="ui-icon-button" type="button" :aria-label="t('Remove {name}', { name: link.name })" :title="t('Remove {name}', { name: link.name })" @click="askRemove(link)"><Trash2 :size="15" aria-hidden="true" /></button>
      </article>
    </div>
  </section>

  <div v-if="mode !== 'closed'" class="ui-dialog-backdrop" role="presentation" @click.self="close">
    <form ref="dialog" class="ui-dialog" role="dialog" aria-modal="true" aria-labelledby="app-link-dialog-title" novalidate @submit.prevent="confirm">
      <button class="ui-icon-button ui-dialog-close" type="button" :aria-label="t('Close')" :disabled="working" @click="close"><X :size="16" aria-hidden="true" /></button>
      <template v-if="mode === 'remove' && current">
        <h2 id="app-link-dialog-title">{{ t('Remove the link {name}?', { name: current.name }) }}</h2>
        <p>{{ t('Only the link goes away. The page it opens is not touched.') }}</p>
      </template>
      <template v-else>
        <h2 id="app-link-dialog-title">{{ current ? t('Change {name}', { name: current.name }) : t('Add a link') }}</h2>
        <label class="app-link-field"><span>{{ t('Address') }}</span><input v-model="address" type="url" inputmode="url" autocomplete="off" spellcheck="false" :placeholder="t('https://192.168.1.1')" data-modal-initial-focus></label>
        <label class="app-link-field"><span>{{ t('Name') }}</span><input v-model="name" type="text" autocomplete="off" maxlength="80"></label>
        <label class="app-link-field"><span>{{ t('Icon address (optional)') }}</span><input v-model="icon" type="url" inputmode="url" autocomplete="off" spellcheck="false" :placeholder="t('https://')"></label>
      </template>
      <p v-if="error" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> {{ error }}</p>
      <div class="ui-dialog-actions">
        <button class="ui-button" type="button" :disabled="working" :data-modal-initial-focus="mode === 'remove' ? '' : undefined" @click="close">{{ t('Cancel') }}</button>
        <button class="ui-button" :class="mode === 'remove' ? 'danger solid' : 'primary'" type="submit" :disabled="working">{{ working ? t('Working…') : mode === 'remove' ? t('Remove') : current ? t('Save') : t('Add') }}</button>
      </div>
    </form>
  </div>
</template>
