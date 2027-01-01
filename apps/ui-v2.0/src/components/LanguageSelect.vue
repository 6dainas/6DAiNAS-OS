<script setup lang="ts">
import { ref } from 'vue'
import { currentLanguage, LANGUAGES, t, type Language } from '@/i18n'
import { saveLanguage } from '@/services/language'
import { reloadPage } from '@/services/system-settings'

const selected = ref<Language>(currentLanguage())
const saving = ref(false)
const failure = ref('')

async function choose(): Promise<void> {
  saving.value = true
  failure.value = ''
  try {
    await saveLanguage(selected.value)
    reloadPage()
  } catch (reason) {
    selected.value = currentLanguage()
    failure.value = reason instanceof Error ? reason.message : t('The language was not saved.')
    saving.value = false
  }
}
</script>

<template>
  <div>
    <dl class="ui-kv">
      <div>
        <dt><label for="settings-language">{{ t('Language') }}</label></dt>
        <dd>
          <select id="settings-language" v-model="selected" class="settings-select" :disabled="saving" @change="choose">
            <option v-for="(name, code) in LANGUAGES" :key="code" :value="code" :lang="code.split('_')[0]">{{ name }}</option>
          </select>
        </dd>
      </div>
    </dl>
    <p class="ui-hint">{{ t('The page loads again in the new language. Text that is not translated yet stays in English.') }}</p>
    <p v-if="failure" class="ui-banner bad" role="alert">{{ failure }}</p>
  </div>
</template>
