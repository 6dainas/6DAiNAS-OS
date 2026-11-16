import { nextTick, onBeforeUnmount, watch, type Ref } from 'vue'

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

interface ModalFocusOptions {
  canClose?: () => boolean
  initialFocus?: string
}

function focusElement(element: HTMLElement | null): void {
  if (!element) return
  element.focus({ preventScroll: true })
}

function focusableElements(container: HTMLElement): HTMLElement[] {
  return [...container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)]
    .filter((element) => element.getClientRects().length > 0 || import.meta.env.MODE === 'test')
}

/**
 * Gives route dialogs a complete keyboard lifecycle without coupling their state
 * to shared shell components: focus enters the dialog, Tab stays inside it,
 * Escape requests a safe close, and focus returns to the opening control.
 */
export function useModalFocus(
  open: Readonly<Ref<boolean>>,
  container: Ref<HTMLElement | null>,
  close: () => void,
  options: ModalFocusOptions = {},
): void {
  let returnFocus: HTMLElement | null = null
  let listening = false

  const stopListening = () => {
    if (!listening) return
    document.removeEventListener('keydown', onKeydown, true)
    listening = false
  }

  const onKeydown = (event: KeyboardEvent) => {
    const modal = container.value
    if (!modal || !open.value) return

    if (event.key === 'Escape') {
      if (options.canClose?.() === false) return
      event.preventDefault()
      event.stopPropagation()
      close()
      return
    }

    if (event.key !== 'Tab') return
    const focusable = focusableElements(modal)
    if (!focusable.length) {
      event.preventDefault()
      focusElement(modal)
      return
    }

    const first = focusable[0]
    const last = focusable[focusable.length - 1]
    const active = document.activeElement
    if (!modal.contains(active)) {
      event.preventDefault()
      focusElement(event.shiftKey ? last : first)
    } else if (event.shiftKey && active === first) {
      event.preventDefault()
      focusElement(last)
    } else if (!event.shiftKey && active === last) {
      event.preventDefault()
      focusElement(first)
    }
  }

  watch(open, async (isOpen) => {
    if (isOpen) {
      returnFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
      await nextTick()
      const modal = container.value
      if (!modal || !open.value) return
      const initial = options.initialFocus
        ? modal.querySelector<HTMLElement>(options.initialFocus)
        : null
      focusElement(initial || focusableElements(modal)[0] || modal)
      if (!listening) {
        document.addEventListener('keydown', onKeydown, true)
        listening = true
      }
      return
    }

    stopListening()
    const target = returnFocus
    returnFocus = null
    await nextTick()
    if (target?.isConnected) focusElement(target)
  }, { flush: 'post' })

  onBeforeUnmount(stopListening)
}
