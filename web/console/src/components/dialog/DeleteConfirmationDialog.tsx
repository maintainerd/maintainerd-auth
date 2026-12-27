import { useState, useEffect } from "react"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Button,
  Input,
  Label,
} from "@maintainerd/maintainerd-ui"
import { TriangleAlert } from "lucide-react"
import { Trans, useTranslation } from "react-i18next"

interface DeleteConfirmationDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: () => void | Promise<void>
  title: string
  description: string
  /** Optional extra consequence shown as a destructive callout below the description. */
  confirmationText?: string
  /** The exact text the user must type to enable the destructive action. */
  itemName: string
  isDeleting?: boolean
  /** Label for the destructive button (default "Delete"). */
  confirmLabel?: string
}

export function DeleteConfirmationDialog({
  open,
  onOpenChange,
  onConfirm,
  title,
  description,
  confirmationText,
  itemName,
  isDeleting = false,
  confirmLabel,
}: DeleteConfirmationDialogProps) {
  const { t } = useTranslation()
  const [inputValue, setInputValue] = useState("")
  const isConfirmEnabled = inputValue.trim() === itemName.trim()

  // Reset input when dialog opens/closes
  useEffect(() => {
    if (!open) {
      setInputValue("")
    }
  }, [open])

  const handleConfirm = useSubmitOnce(async () => {
    if (isConfirmEnabled) {
      await onConfirm()
      onOpenChange(false)
    }
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[460px]">
        <DialogHeader>
          <div className="flex items-center gap-3">
            <div className="flex size-9 shrink-0 items-center justify-center rounded-full bg-destructive/10 text-destructive">
              <TriangleAlert className="size-5" />
            </div>
            <DialogTitle>{title}</DialogTitle>
          </div>
          <DialogDescription className="pt-1 text-left">{description}</DialogDescription>
        </DialogHeader>

        {confirmationText && (
          <div className="rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2.5 text-sm text-destructive">
            {confirmationText}
          </div>
        )}

        <form
          id="delete-confirmation-form"
          className="space-y-2"
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            // React passes the event on to a form the dialog was opened from.
            e.stopPropagation()
            void handleConfirm()
          }}
        >
          <Label htmlFor="confirmation-input" className="font-normal text-muted-foreground">
            <Trans
              i18nKey="components.deleteConfirmationDialog.typeToConfirm"
              values={{ itemName }}
              components={{ name: <span className="font-semibold text-foreground" /> }}
            />
          </Label>
          <Input
            id="confirmation-input"
            value={inputValue}
            onChange={(e) => setInputValue(e.target.value)}
            disabled={isDeleting}
            autoComplete="off"
            // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog opens to type the name; focus belongs in it
            autoFocus
          />
        </form>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={isDeleting}>
            {t("common.actions.cancel")}
          </Button>
          <Button
            type="submit"
            form="delete-confirmation-form"
            variant="destructive"
            disabled={!isConfirmEnabled}
            loading={isDeleting}
          >
            {confirmLabel ?? t("common.actions.delete")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
