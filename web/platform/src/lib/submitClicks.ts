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
