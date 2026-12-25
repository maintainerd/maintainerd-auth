import { useState, useCallback, useMemo } from "react"
import { useTranslation } from "react-i18next"
import { useCan } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { IpRuleDialog } from "./IpRuleDialog"
import { ipRestrictionColumns } from "./IpRestrictionColumns"
import {
  useIpRestrictionRules,
  useCreateIpRestrictionRule,
  useUpdateIpRestrictionRule,
} from "@/hooks/useIpRestrictionRules"
import { useToast } from "@/hooks/useToast"
import type { IpRestrictionRule } from "@/services/api/ip-restriction-rules/types"

// Backend field name; the camelCase API key is not in the sort allow-list.
const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["ip_address", "description"]

export function IpRestrictionListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const { t } = useTranslation()
  const { showSuccess, showError } = useToast()
  const filterGroups: readonly FilterGroup[] = useMemo(
    () => [
      { key: "type", label: t("security.ipRestrictions.list.filters.type"), options: ["allow", "deny"] },
      { key: "status", label: t("security.ipRestrictions.list.filters.status"), options: ["active", "inactive"] },
    ],
    [t],
  )
  const canCreate = useCan("ip-restriction-rule:create")
  const createMutation = useCreateIpRestrictionRule()
  const updateMutation = useUpdateIpRestrictionRule()

  const [dialogOpen, setDialogOpen] = useState(false)
  const [selectedRule, setSelectedRule] = useState<IpRestrictionRule | undefined>()

  const handleEdit = useCallback((rule: IpRestrictionRule) => {
    setSelectedRule(rule)
    setDialogOpen(true)
  }, [])

  const handleCreate = useCallback(() => {
    setSelectedRule(undefined)
    setDialogOpen(true)
  }, [])

  const handleDialogClose = useCallback(() => {
    setDialogOpen(false)
    setSelectedRule(undefined)
  }, [])

  const columns = useMemo(
    () => ipRestrictionColumns(handleEdit),
    [handleEdit],
  )

  const handleSubmit = async (formData: {
    description: string
    type: "allow" | "deny"
    ipAddress: string
    status: "active" | "inactive"
  }) => {
    const payload = {
      description: formData.description,
      type: formData.type,
      ip_address: formData.ipAddress,
      status: formData.status,
    }

    try {
      if (selectedRule) {
        await updateMutation.mutateAsync({
          id: selectedRule.ipRestrictionRuleId,
          data: payload,
        })
        showSuccess(t("security.ipRestrictions.list.toast.updated"))
      } else {
        await createMutation.mutateAsync(payload)
        showSuccess(t("security.ipRestrictions.list.toast.created"))
      }
      handleDialogClose()
    } catch (error) {
      showError(error)
    }
  }

  return (
    <>
      <ResourceListing
        tableInCard={tableInCard}
        columns={columns}
        defaultSort={DEFAULT_SORT}
        searchFields={SEARCH_FIELDS}
        searchPlaceholder={t("security.ipRestrictions.list.searchPlaceholder")}
        useData={useIpRestrictionRules}
        filterGroups={filterGroups}
        onCreate={canCreate ? handleCreate : undefined}
        createLabel={t("security.ipRestrictions.list.createLabel")}
        emptyTitle={t("security.ipRestrictions.list.emptyTitle")}
        emptyDescription={t("security.ipRestrictions.list.emptyDescription")}
      />
      <IpRuleDialog
        open={dialogOpen}
        onOpenChange={handleDialogClose}
        onSubmit={handleSubmit}
        rule={selectedRule}
        isLoading={createMutation.isPending || updateMutation.isPending}
      />
    </>
  )
}
