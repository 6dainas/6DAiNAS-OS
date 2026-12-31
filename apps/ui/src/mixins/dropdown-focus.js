/**
 * Keyboard focus for a b-dropdown whose menu is appended to <body> or holds
 * plain items: opening moves focus into the menu and closing moves it back
 * to the control that opened it. Buefy does neither.
 *
 * @param {object} dropdown the b-dropdown component
 * @param {boolean} open its new state, from @active-change
 */
export function moveDropdownFocus(dropdown, open) {
  const menu = dropdown.$refs.dropdownMenu
  const trigger = dropdown.$refs.trigger
  if (open) {
    // After Buefy has shown and placed the menu.
    requestAnimationFrame(() => {
      menu.querySelector('button:not([disabled]), a[href], a[tabindex="0"], input, select')?.focus({ preventScroll: true })
    })
  }
  else if (menu.contains(document.activeElement)) {
    trigger.querySelector('button, [tabindex="0"]')?.focus({ preventScroll: true })
  }
}
