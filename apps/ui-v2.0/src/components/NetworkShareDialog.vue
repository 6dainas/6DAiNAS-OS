<script setup lang="ts">
import { t } from '@/i18n'
import { ref } from 'vue'
import { AlertTriangle, X } from '@lucide/vue'
import { useModalFocus } from '@/composables/use-modal-focus'
import { connectService } from '@/services/connect'
import type { ConnectRemoteConnection } from '@/types/connect'

/*
 * Connects this NAS to the shared folders (SMB) of another computer. Every
 * folder the account can open is mounted and shows up in Files.
 */

const emit = defineEmits<{ close: []; connected: [connection: ConnectRemoteConnection] }>()
const element = ref<HTMLElement | null>(null)
const host = ref('')
const username = ref('')
const password = ref('')
const port = ref(445)
const working = ref(false)
const failure = ref('')

function close(): void {
  if (!working.value) emit('close')
}

async function connect(): Promise<void> {
  if (working.value) return
  working.value = true
  failure.value = ''
  try {
    const connection = await connectService.addRemoteConnection({ host: host.value, username: username.value, password: password.value, port: port.value || undefined })
    emit('connected', connection)
  } catch (reason) {
    failure.value = reason instanceof Error ? reason.message : t('The connection failed.')
  } finally {
    working.value = false
  }
}

useModalFocus(ref(true), element, close, { canClose: () => !working.value, initialFocus: '[data-modal-initial-focus]' })
</script>

<template>
  <div class="ui-dialog-backdrop" role="presentation" @click.self="close">
    <section ref="element" class="ui-dialog network-share-dialog" role="dialog" aria-modal="true" aria-labelledby="network-share-title" aria-describedby="network-share-description">
      <button class="ui-icon-button ui-dialog-close" type="button" :disabled="working" :aria-label="t('Close')" @click="close"><X :size="16" aria-hidden="true" /></button>
      <h2 id="network-share-title">{{ t('Connect to another computer') }}</h2>
      <p id="network-share-description">{{ t('Opens the shared folders (SMB) of a computer or NAS on your network in Files. The password is kept on this NAS, so it can connect again after a restart.') }}</p>
      <form @submit.prevent="connect">
        <label class="storage-field"><span>{{ t('Name or address') }}</span><input v-model="host" type="text" required autocomplete="off" autocapitalize="none" spellcheck="false" placeholder="192.168.1.20" :disabled="working" data-modal-initial-focus></label>
        <label class="storage-field"><span>{{ t('User name on that computer') }}</span><input v-model="username" type="text" required autocomplete="off" autocapitalize="none" spellcheck="false" :disabled="working"></label>
        <label class="storage-field"><span>{{ t('Password') }}</span><input v-model="password" type="password" autocomplete="new-password" :disabled="working"></label>
        <label class="storage-field"><span>{{ t('Port') }}</span><input v-model.number="port" type="number" min="1" max="65535" :disabled="working"></label>
        <p v-if="failure" class="ui-banner bad" role="alert"><AlertTriangle :size="15" aria-hidden="true" /> <span>{{ failure }}</span></p>
        <p v-if="working" role="status">{{ t('Connecting. This can take a minute.') }}</p>
        <div class="ui-dialog-actions">
          <button class="ui-button" type="button" :disabled="working" @click="close">{{ t('Cancel') }}</button>
          <button class="ui-button primary" type="submit" :disabled="working || !host.trim() || !username.trim()">{{ working ? t('Connecting…') : t('Connect') }}</button>
        </div>
      </form>
    </section>
  </div>
</template>
