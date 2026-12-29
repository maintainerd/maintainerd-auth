import { TriangleAlert } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Button,
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHead,
} from "@maintainerd/maintainerd-ui"

/** The "Discard changes?" confirmation of useUnsavedChangesGuard (UIX-315). */
export function UnsavedChangesDialog({
  open,
  onStay,
  onLeave,
}: {
  open: boolean
  onStay: () => void
  onLeave: () => void
}) {
  const { t } = useTranslation()
  return (
    <Dialog open={open} onOpenChange={(next) => { if (!next) onStay() }}>
      <DialogContent className="sm:max-w-md">
        <DialogHead
          icon={TriangleAlert} tone="warning"
          title={t("common.unsavedChanges.title")}
          description={t("common.unsavedChanges.description")}
        />
        <DialogFooter>
          <Button variant="ghost" onClick={onStay}>{t("common.unsavedChanges.stay")}</Button>
          <Button variant="destructive" onClick={onLeave}>{t("common.unsavedChanges.leave")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
