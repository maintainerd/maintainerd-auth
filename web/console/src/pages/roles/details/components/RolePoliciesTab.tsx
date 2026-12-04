import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { FileText, Plus } from "lucide-react"
import { Button } from "@/components/ui/button"
import { InformationCard } from "@/components/card"
import { ConfirmationDialog } from "@/components/dialog"
import { EmptyState, ListSkeleton, ListingItemCard } from "@/components/details"
import { FormSelectField } from "@/components/form"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { useAttachRolePolicy, useDetachRolePolicy, useRolePolicies } from "@/hooks/useRolePolicies"
import { usePolicies } from "@/hooks/usePolicies"
import { useCan } from "@/hooks/useAccess"
import { useToast } from "@/hooks/useToast"
import type { Policy } from "@/services/api/policies/types"

/**
 * The policies attached to a role (IAM-008, UIX-007): every active user holding
 * the role is a principal of them. System roles are read-only on the backend.
 */
export function RolePoliciesTab({ roleId, isSystem }: { roleId: string; isSystem: boolean }) {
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

  const doAttach = async () => {
    try {
      await attach.mutateAsync({ roleId, policyId: chosen })
      showSuccess("Policy attached")
      setAttachOpen(false)
      setChosen("")
    } catch (error) {
      // Containment refusals (IAM-002) carry the backend's own message.
      showError(error)
    }
  }

  const doDetach = async () => {
    if (!detaching) return
    try {
      await detach.mutateAsync({ roleId, policyId: detaching.policy_id })
      showSuccess("Policy detached")
      setDetaching(null)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <InformationCard
        title="Policies"
        description="Every active user holding this role is a principal of these policies."
        icon={FileText}
      >
        <div className="space-y-4">
          {isSystem ? (
            <p className="text-sm text-muted-foreground">System roles are managed by the platform; their policies cannot be changed.</p>
          ) : (
            canAttach && (
              <div className="flex justify-end">
                <Button size="sm" className="gap-2" onClick={() => setAttachOpen(true)}>
                  <Plus className="size-4" />
                  Attach policy
                </Button>
              </div>
            )
          )}
          {isLoading && <ListSkeleton />}
          {isError && <EmptyState icon={FileText} title="Couldn't load the policies" description="Try again in a moment." />}
          {policies?.length === 0 && <EmptyState icon={FileText} title="No policies" description="No policy is attached to this role." />}
          <div className="space-y-2">
            {policies?.map((policy) => (
              <ListingItemCard
                key={policy.policy_id}
                icon={FileText}
                action={
                  canDetach && (
                    <Button variant="outline" size="sm" onClick={() => setDetaching(policy)}>
                      Detach
                    </Button>
                  )
                }
              >
                <button
                  type="button"
                  className="min-w-0 space-y-1 text-left"
                  onClick={() => navigate(`/policies/${policy.policy_id}`, { state: { from: `/roles/${roleId}?tab=policies`, backLabel: "Back to Role Details" } })}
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
            <DialogTitle>Attach a policy</DialogTitle>
            <DialogDescription>Its statements then apply to every active user holding this role.</DialogDescription>
          </DialogHeader>
          <FormSelectField id="attach-policy" label="Policy" options={options} value={chosen} onValueChange={setChosen} placeholder="Select a policy" required />
          <DialogFooter>
            <Button variant="outline" onClick={() => setAttachOpen(false)} disabled={attach.isPending}>Cancel</Button>
            <Button onClick={doAttach} disabled={!chosen || attach.isPending}>Attach</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmationDialog
        open={!!detaching}
        onOpenChange={(open) => { if (!open) setDetaching(null) }}
        title="Detach policy"
        description={`Users holding this role stop being principals of "${detaching?.name ?? ""}".`}
        confirmText="Detach"
        variant="destructive"
        isLoading={detach.isPending}
        onConfirm={doDetach}
      />
    </>
  )
}
