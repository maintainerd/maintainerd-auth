/**
 * Keeps the first click on a submit button (UIX-338). A press moves the focus
 * out of the field, the field shows its error, the button moves down, and the
 * release lands beside it: the click never happens and nothing is saved. With
 * the focus left where it is, like with Enter, the submit checks every field.
 */
export function keepSubmitClicks(): void {
  document.addEventListener("mousedown", (event) => {
    const button = (event.target as Element | null)?.closest?.<HTMLButtonElement>('button[type="submit"]')
    const focused = document.activeElement
    if (button?.form && focused !== button && button.form.contains(focused)) event.preventDefault()
  })
}

/**
 * After a submit that was refused, puts the focus on the first field with an
 * error (UIX-348). Forms whose fields react-hook-form does not hold a reference
 * to left it on the last field typed in, often far below the first error.
 */
export function focusFirstError(): void {
  document.addEventListener("submit", (event) => {
    const form = event.target as HTMLFormElement
    window.setTimeout(() => {
      const invalid = form.querySelector<HTMLElement>('[aria-invalid="true"]')
      const field = invalid?.matches("input,textarea,button,select") ? invalid : invalid?.querySelector<HTMLElement>("input,textarea,button,select")
      if (field && field !== document.activeElement) field.focus()
    }, 100)
  })
}
