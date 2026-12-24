import { useEffect } from "react"

const DIALOG_SELECTOR = '[role="dialog"],[role="alertdialog"]'

/**
 * The control to return to for the element focused when a dialog opened: a menu
 * item is gone once its menu has closed, so its opener is the menu's trigger
 * (the menu content is labelled by it).
 */
function openerOf(element: HTMLElement | null): HTMLElement | null {
  const triggerId = element?.closest('[role="menu"]')?.getAttribute("aria-labelledby")
  return (triggerId && document.getElementById(triggerId)) || element
}

/**
 * Hands focus back to the control that opened a dialog once the dialog closes
 * (WCAG 2.4.3, UIX-236).
 *
 * Radix returns focus to the dialog's own trigger element, so a dialog opened
 * from state (a toolbar button calling `setOpen(true)`, with no `DialogTrigger`)
 * has nothing to return to and focus falls to `<body>`. This remembers the last
 * element focused outside any dialog when one appears and refocuses it after the
 * last dialog is gone, only when focus was lost (a dialog that already returned
 * focus to its trigger is left alone). A dialog opened from a dropdown menu item
 * returns focus to the menu's trigger. Mount it once, in the app shell, so every
 * dialog gets it.
 */
export function useRestoreFocusAfterDialog(): void {
  useEffect(() => {
    let lastOutside: HTMLElement | null = null
    let opener: HTMLElement | null = null
    let dialogCount = 0
    let timer: ReturnType<typeof setTimeout> | undefined

    const onFocusIn = (event: FocusEvent) => {
      const target = event.target
      if (target instanceof HTMLElement && target !== document.body && !target.closest(DIALOG_SELECTOR)) {
        lastOutside = target
      }
    }

    const observer = new MutationObserver(() => {
      const count = document.querySelectorAll(DIALOG_SELECTOR).length
      if (count > 0 && dialogCount === 0) opener = openerOf(lastOutside)
      if (count === 0 && dialogCount > 0) {
        const target = opener
        opener = null
        // After Radix's own unmount focus handling has run.
        clearTimeout(timer)
        timer = setTimeout(() => {
          const active = document.activeElement
          if (target?.isConnected && (!active || active === document.body)) target.focus()
        }, 0)
      }
      dialogCount = count
    })

    document.addEventListener("focusin", onFocusIn)
    observer.observe(document.body, { childList: true, subtree: true })
    return () => {
      document.removeEventListener("focusin", onFocusIn)
      observer.disconnect()
      clearTimeout(timer)
    }
  }, [])
}
