import { useEffect } from "react"

type ToastId = string | number

/** The parts of react-toastify's `toast` this uses; the package does not depend on it. */
export interface Toaster {
  onChange: (listener: (item: { id: ToastId; type?: string; status: string }) => void) => () => void
  dismiss: (id: ToastId) => void
}

/**
 * Closes the error messages on screen as soon as the person edits a form
 * (UIX-331). A message sits where a form's submit button can be and stays while
 * the pointer rests on it, so a corrected form could not be sent. Its text is
 * about the values just replaced, and field errors stay on their fields. Mount
 * it once, next to the toast container.
 */
export function useDismissErrorsOnEdit(toaster: Toaster): void {
  useEffect(() => {
    const errors = new Set<ToastId>()
    const stopListening = toaster.onChange(({ id, type, status }) => {
      if (status === "removed") errors.delete(id)
      else if (type === "error") errors.add(id)
    })
    const onInput = (event: Event) => {
      if (errors.size === 0 || !(event.target instanceof Element) || !event.target.closest("form")) return
      errors.forEach((id) => toaster.dismiss(id))
      errors.clear()
    }
    document.addEventListener("input", onInput)
    return () => {
      stopListening()
      document.removeEventListener("input", onInput)
    }
  }, [toaster])
}
