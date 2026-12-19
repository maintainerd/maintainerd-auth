import { useState, useEffect, useMemo } from "react"
import { useTranslation } from "react-i18next"
import { Search, Plus } from "lucide-react"
import {
  Button,
  Input,
  Label,
  Checkbox,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { useUsers } from "@/hooks/useUsers"
import { useAssignUserRoles } from "@/hooks/useUsers"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"

interface AssignUsersToRoleDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  roleId: string
  existingUserIds: string[]
}

export function AssignUsersToRoleDialog({
  open, onOpenChange, roleId, existingUserIds,
}: AssignUsersToRoleDialogProps) {
  const { t } = useTranslation()
  const [searchQuery, setSearchQuery] = useState("")
  const [selectedUserIds, setSelectedUserIds] = useState<string[]>([])

  const { showSuccess, showError } = useToast()
  const assignRolesMutation = useAssignUserRoles()

  // Fetch users not already assigned to this role
  const { data: usersData, isLoading } = useUsers(
    { page: 1, limit: 100, sort_by: "username", sort_order: "asc" },
  )

  useEffect(() => {
    if (!open) {
      setSelectedUserIds([])
      setSearchQuery("")
    }
  }, [open])

  const availableUsers = useMemo(() => {
    if (!usersData?.rows) return []
    return usersData.rows
      .filter((u) => !existingUserIds.includes(u.user_id))
      .filter((u) => {
        if (!searchQuery) return true
        const q = searchQuery.toLowerCase()
        return (
          u.username.toLowerCase().includes(q) ||
          u.email.toLowerCase().includes(q) ||
          (u.fullname || "").toLowerCase().includes(q)
        )
      })
  }, [usersData, existingUserIds, searchQuery])

  const handleToggle = (userId: string) => {
    setSelectedUserIds((prev) =>
      prev.includes(userId) ? prev.filter((id) => id !== userId) : [...prev, userId],
    )
  }

  const handleSelectAll = () => {
    const allIds = availableUsers.map((u) => u.user_id)
    setSelectedUserIds((prev) =>
      prev.length === allIds.length ? [] : allIds,
    )
  }

  // A second click while the request is in flight is ignored (UIX-226).
  const submit = useSubmitOnce(async () => {
    if (selectedUserIds.length === 0) {
      showError(t("roles.assignUsersDialog.selectRequired"))
      return
    }

    try {
      // Assign the role to each selected user
      await Promise.all(
        selectedUserIds.map((userId) =>
          assignRolesMutation.mutateAsync({ userId, data: { role_ids: [roleId] } }),
        ),
      )
      showSuccess(t("roles.assignUsersDialog.assigned", { count: selectedUserIds.length }))
      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  })

  // preventDefault stays outside the once-guard: a blocked second submit must not reload the page.
  const handleSubmit = (e?: React.FormEvent) => {
    e?.preventDefault()
    void submit()
  }

  const isLoadingMutation = assignRolesMutation.isPending

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("roles.assignUsersDialog.title")}</DialogTitle>
          <DialogDescription>
            {t("roles.assignUsersDialog.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          <div className="flex items-center justify-between">
            <Label>{t("roles.assignUsersDialog.selectUsers")}</Label>
            {availableUsers.length > 0 && (
              <Button type="button" variant="ghost" size="sm" onClick={handleSelectAll} className="h-7 text-xs">
                {selectedUserIds.length === availableUsers.length ? t("roles.assignUsersDialog.deselectAll") : t("roles.assignUsersDialog.selectAll")}
              </Button>
            )}
          </div>

          <div className="relative">
            <Search className="absolute left-2 top-2.5 size-4 text-muted-foreground" />
            <Input
              placeholder={t("roles.assignUsersDialog.searchPlaceholder")}
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="pl-8"
            />
          </div>

          <div className="border rounded-lg max-h-[300px] overflow-y-auto">
            {isLoading && (
              <ListSkeleton rows={3} label={t("roles.assignUsersDialog.loading")} className="p-3" />
            )}

            {!isLoading && availableUsers.length === 0 && (
              <div className="text-center py-8 text-muted-foreground text-sm">
                {searchQuery ? t("roles.assignUsersDialog.noMatches") : t("roles.assignUsersDialog.allAssigned")}
              </div>
            )}

            {!isLoading && availableUsers.map((user) => (
              <div
                key={user.user_id}
                className="flex items-start gap-3 p-3 hover:bg-accent/50 transition-colors"
              >
                <Checkbox
                  id={user.user_id}
                  checked={selectedUserIds.includes(user.user_id)}
                  onCheckedChange={() => handleToggle(user.user_id)}
                  disabled={isLoadingMutation}
                />
                <label htmlFor={user.user_id} className="flex-1 cursor-pointer min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-sm">{user.fullname || user.username}</span>
                    <span className="text-xs text-muted-foreground font-mono">@{user.username}</span>
                  </div>
                  <div className="text-xs text-muted-foreground mt-0.5">{user.email}</div>
                </label>
              </div>
            ))}
          </div>

          {selectedUserIds.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {t("roles.assignUsersDialog.selected", { count: selectedUserIds.length })}
            </p>
          )}
        </div>

        <DialogFooter>
          <form onSubmit={handleSubmit} className="contents">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isLoadingMutation}>
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={selectedUserIds.length === 0 || isLoadingMutation} className="gap-2">
              {isLoadingMutation ? t("common.actions.assigning") : <><Plus className="size-4" /> {t("roles.assignUsersDialog.assign")}</>}
            </Button>
          </form>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
