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

/** What a person does first when they start to correct a form themselves. */
const CORRECTING = ["input", "keydown", "mousedown"] as const

/** How many frames a refused submit gets to show its errors, about 200 ms. */
const ERROR_FRAMES = 12

/**
 * After a submit that was refused, puts the focus on the first field with an
 * error (UIX-348). Forms whose fields react-hook-form does not hold a reference
 * to left it on the last field typed in, often far below the first error.
 *
 * It moves the focus as soon as an error shows, and not at all once the person
 * has gone on: moved later, the next letters would land in another field.
 */
export function focusFirstError(): void {
  document.addEventListener("submit", (event) => {
    const form = event.target as HTMLFormElement
    let frame = 0
    let request = 0
    const stop = () => {
      window.cancelAnimationFrame(request)
      CORRECTING.forEach((type) => document.removeEventListener(type, stop, true))
    }
    const look = () => {
      const invalid = form.querySelector<HTMLElement>('[aria-invalid="true"]')
      const field = invalid?.matches("input,textarea,button,select") ? invalid : invalid?.querySelector<HTMLElement>("input,textarea,button,select")
      frame += 1
      if (!field && frame < ERROR_FRAMES) {
        request = window.requestAnimationFrame(look)
        return
      }
      stop()
      if (field && field !== document.activeElement) field.focus()
    }
    CORRECTING.forEach((type) => document.addEventListener(type, stop, true))
    request = window.requestAnimationFrame(look)
  })
}
