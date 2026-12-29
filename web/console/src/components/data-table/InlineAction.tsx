import { useState } from "react"
import { Button } from "@maintainerd/maintainerd-ui"
import { ConfirmationDialog } from "@/components/dialog"
import type { RowActionItem } from "./RowActions"

/**
 * One row action as a button of its own instead of an entry in the menu, with
 * the same confirmation (UIX-378). Nothing renders without an action: the
 * caller may not hold it.
 */
export function InlineAction({ item, label, variant = "link" }: {
  item?: RowActionItem
  /** A shorter text where the row already names what it is about. */
  label?: string
  variant?: "link" | "outline"
}) {
  const [open, setOpen] = useState(false)
  const [isRunning, setIsRunning] = useState(false)
  if (!item) return null

  const run = async () => {
    setIsRunning(true)
    try {
      await item.onSelect()
    } finally {
      setIsRunning(false)
      setOpen(false)
    }
  }

  return (
    <>
      <Button
        type="button"
        variant={variant}
        size="sm"
        className={variant === "link" ? "h-8 shrink-0 px-1" : "h-9 shrink-0"}
        aria-label={label ? item.label : undefined}
        onClick={() => (item.confirm ? setOpen(true) : void run())}
      >
        {label ?? item.label}
      </Button>
      {item.confirm && (
        <ConfirmationDialog
          open={open}
          onOpenChange={setOpen}
          onConfirm={run}
          title={item.confirm.title}
          description={item.confirm.description}
          confirmText={item.confirm.confirmText}
          icon={item.icon}
          variant={item.destructive ? "destructive" : "default"}
          isLoading={isRunning}
        />
      )}
    </>
  )
}
