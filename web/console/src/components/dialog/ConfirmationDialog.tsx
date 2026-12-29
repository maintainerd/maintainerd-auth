import {
  Dialog,
  DialogContent,
  DialogFooter,
  Button,
  Alert,
  AlertDescription,
  DialogHead,
} from "@maintainerd/maintainerd-ui"
import { AlertTriangle, Ban, CircleCheck, type LucideIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"

interface ConfirmationDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onConfirm: () => void | Promise<void>
  title: string
  description: string
  confirmText?: string
  cancelText?: string
  variant?: "default" | "destructive"
  /** What the pop-up is about. Without one: a stop sign for a destructive action, a tick for the rest. */
  icon?: LucideIcon
  /** Colour of the icon when it differs from the variant, such as amber for unsaved changes. */
  tone?: "default" | "danger" | "warning"
  isLoading?: boolean
  showWarning?: boolean
  warningMessage?: string
}

export function ConfirmationDialog({
  open,
  onOpenChange,
  onConfirm,
  title,
  description,
  confirmText,
  cancelText,
  variant = "default",
  icon,
  tone,
  isLoading = false,
  showWarning = false,
  warningMessage,
}: ConfirmationDialogProps) {
  const { t } = useTranslation()
  const destructive = variant === "destructive"
  const handleConfirm = useSubmitOnce(async () => {
    await onConfirm()
    onOpenChange(false)
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[500px]">
        <DialogHead
          icon={icon ?? (destructive ? Ban : CircleCheck)}
          tone={tone ?? (destructive ? "danger" : "default")}
          title={title}
          description={description}
        />

        {showWarning && warningMessage && (
          <Alert variant="destructive">
            <AlertTriangle className="h-4 w-4" />
            <AlertDescription>{warningMessage}</AlertDescription>
          </Alert>
        )}

        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={isLoading}
          >
            {cancelText ?? t("common.actions.cancel")}
          </Button>
          <Button
            variant={variant}
            onClick={handleConfirm}
            disabled={isLoading}
          >
            {isLoading ? t("components.confirmationDialog.processing") : (confirmText ?? t("components.confirmationDialog.confirm"))}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

