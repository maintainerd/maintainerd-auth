import type { ComponentProps } from "react"
import { DropdownMenuContent as BaseDropdownMenuContent } from "@maintainerd/maintainerd-ui"

const DIALOG_SELECTOR = '[role="dialog"],[role="alertdialog"]'

type CloseAutoFocusEvent = Parameters<NonNullable<ComponentProps<typeof BaseDropdownMenuContent>["onCloseAutoFocus"]>>[0]

/**
 * Whether the menu that is closing must leave focus where it is: the item ran
 * opened a dialog the menu does not live in, and that dialog already holds focus.
 *
 * Radix hands focus back to the menu's trigger once the menu's exit animation has
 * ended, which is after a dialog opened from one of its items has mounted and
 * focused its first field. The dialog's focus trap then pulls focus back to that
 * field with `select()`, so the next key typed replaces everything typed so far: a
 * type-to-confirm name loses its first characters (C-USR-47, C-EVT-42).
 */
function keepsFocusInDialog(event: CloseAutoFocusEvent): boolean {
  const dialog = document.activeElement?.closest(DIALOG_SELECTOR)
  if (!dialog) return false
  // A menu inside a dialog still returns focus to its trigger in that dialog.
  const content = event.currentTarget instanceof Element ? event.currentTarget : null
  const triggerId = content?.getAttribute("aria-labelledby")
  const trigger = triggerId ? document.getElementById(triggerId) : null
  return !(trigger && dialog.contains(trigger))
}

/**
 * The console's dropdown menu content: the library's, except that it never takes
 * focus back from a dialog one of its items opened. Once that dialog closes, focus
 * returns to the menu's trigger (useRestoreFocusAfterDialog, UIX-236).
 */
export function DropdownMenuContent({ onCloseAutoFocus, ...props }: ComponentProps<typeof BaseDropdownMenuContent>) {
  return (
    <BaseDropdownMenuContent
      {...props}
      onCloseAutoFocus={(event) => {
        onCloseAutoFocus?.(event)
        if (!event.defaultPrevented && keepsFocusInDialog(event)) event.preventDefault()
      }}
    />
  )
}
