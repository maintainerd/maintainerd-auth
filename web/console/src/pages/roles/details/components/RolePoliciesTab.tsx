import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { FileText, Plus } from "lucide-react"
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ListSkeleton,
} from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { ConfirmationDialog } from "@/components/dialog"
import { EmptyState, ListingItemCard } from "@/components/details"
import { FormSelectField } from "@/components/form"
import { useAttachRolePolicy, useDetachRolePolicy, useRolePolicies } from "@/hooks/useRolePolicies"
import { usePolicies } from "@/hooks/usePolicies"
import { useCan } from "@/hooks/useAccess"
import { useSubmitOnce } from "@/hooks/useSubmitOnce"
import { useToast } from "@/hooks/useToast"
import type { Policy } from "@/services/api/policies/types"

/**
 * The policies attached to a role (IAM-008, UIX-007): every active user holding
 * the role is a principal of them. System roles are read-only on the backend.
 */
export function RolePoliciesTab({ roleId, isSystem }: { roleId: string; isSystem: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError } = useToast()
  const { data: policies, isLoading, isError } = useRolePolicies(roleId)
  const attach = useAttachRolePolicy()
  const detach = useDetachRolePolicy()
  const canAttach = useCan("role:permission:create") && !isSystem
  const canDetach = useCan("role:permission:delete") && !isSystem
  const [attachOpen, setAttachOpen] = useState(false)
  const [chosen, setChosen] = useState("")
  const [detaching, setDetaching] = useState<Policy | null>(null)
  const { data: allPolicies } = usePolicies({ limit: 100, sort_by: "name", sort_order: "asc" }, { enabled: attachOpen })

  const attached = new Set((policies ?? []).map((p) => p.policy_id))
  const options = (allPolicies?.rows ?? [])
    .filter((p) => !attached.has(p.policy_id))
    .map((p) => ({ value: p.policy_id, label: p.name }))

  // A second click while the request is in flight is ignored (UIX-226).
  const doAttach = useSubmitOnce(async () => {
    try {
      await attach.mutateAsync({ roleId, policyId: chosen })
      showSuccess(t("roles.policiesTab.attached"))
      setAttachOpen(false)
      setChosen("")
    } catch (error) {
      // Containment refusals (IAM-002) carry the backend's own message.
      showError(error)
    }
  })

  const doDetach = async () => {
    if (!detaching) return
    try {
      await detach.mutateAsync({ roleId, policyId: detaching.policy_id })
      showSuccess(t("roles.policiesTab.detached"))
      setDetaching(null)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title={t("roles.policiesTab.title")}
        description={t("roles.policiesTab.description")}
        icon={FileText}
      >
        <div className="space-y-4">
          {isSystem ? (
            <p className="text-sm text-muted-foreground">{t("roles.policiesTab.systemNote")}</p>
          ) : (
            canAttach && (
              <div className="flex justify-end">
                <Button size="sm" className="gap-2" onClick={() => setAttachOpen(true)}>
                  <Plus className="size-4" />
                  {t("roles.policiesTab.attach")}
                </Button>
              </div>
            )
          )}
          {isLoading && <ListSkeleton label={t("components.loadingScreen.loading")} />}
          {isError && <EmptyState icon={FileText} title={t("roles.policiesTab.loadFailedTitle")} description={t("roles.policiesTab.loadFailedDescription")} />}
          {policies?.length === 0 && <EmptyState icon={FileText} title={t("roles.policiesTab.emptyTitle")} description={t("roles.policiesTab.emptyDescription")} />}
          <div className="space-y-2">
            {policies?.map((policy) => (
              <ListingItemCard
                key={policy.policy_id}
                icon={FileText}
                action={
                  canDetach && (
                    <Button variant="outline" size="sm" onClick={() => setDetaching(policy)}>
                      {t("roles.policiesTab.detach")}
                    </Button>
                  )
                }
              >
                <button
                  type="button"
                  className="min-w-0 space-y-1 text-left"
                  onClick={() => navigate(`/policies/${policy.policy_id}`, { state: { from: `/roles/${roleId}?tab=policies`, backLabel: t("roles.details.backToRoleDetails") } })}
                >
                  <p className="text-sm font-medium">{policy.name}</p>
                  {policy.description && <p className="text-sm text-muted-foreground">{policy.description}</p>}
                </button>
              </ListingItemCard>
            ))}
          </div>
        </div>
      </InformationCard>

      <Dialog open={attachOpen} onOpenChange={setAttachOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("roles.policiesTab.attachDialogTitle")}</DialogTitle>
            <DialogDescription>{t("roles.policiesTab.attachDialogDescription")}</DialogDescription>
          </DialogHeader>
          <FormSelectField id="attach-policy" label={t("roles.policiesTab.policyLabel")} options={options} value={chosen} onValueChange={setChosen} placeholder={t("roles.policiesTab.policyPlaceholder")} required />
          <DialogFooter>
            <Button variant="outline" onClick={() => setAttachOpen(false)} disabled={attach.isPending}>{t("common.actions.cancel")}</Button>
            <Button onClick={doAttach} disabled={!chosen || attach.isPending}>{t("roles.policiesTab.attachConfirm")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmationDialog
        open={!!detaching}
        onOpenChange={(open) => { if (!open) setDetaching(null) }}
        title={t("roles.policiesTab.detachDialogTitle")}
        description={t("roles.policiesTab.detachDialogDescription", { name: detaching?.name ?? "" })}
        confirmText={t("roles.policiesTab.detach")}
        variant="destructive"
        isLoading={detach.isPending}
        onConfirm={doDetach}
      />
    </>
  )
}
