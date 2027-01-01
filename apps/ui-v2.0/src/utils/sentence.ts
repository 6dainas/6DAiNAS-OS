import { t } from '@/i18n'
/** The services send errors as "the drive is in use"; on screen they are a sentence. */
export function asSentence(reason: unknown): Error {
  const message = reason instanceof Error ? reason.message.trim() : ''
  if (!message) return new Error(t('The request failed.'))
  return new Error(message[0].toLocaleUpperCase() + message.slice(1) + (/[.!?]$/.test(message) ? '' : '.'))
}
