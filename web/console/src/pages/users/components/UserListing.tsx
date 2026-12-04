import { useNavigate } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import type { SortingState } from "@tanstack/react-table"
import { ResourceListing, type FilterGroup } from "@/components/data-table"
import { userColumns } from "./UserColumns"
import { useUsersList } from "@/hooks/useUsers"

const DEFAULT_SORT: SortingState = [{ id: "created_at", desc: false }]
const SEARCH_FIELDS = ["search"]
const FILTER_GROUPS: readonly FilterGroup[] = [
  { key: "status", label: "Status", options: ["active", "inactive", "pending", "suspended"] },
  // A deleted account still holds data until erased, so it can be found here
  // and erasure requested from its row (UIX-021).
  { key: "show", label: "Show", options: ["deleted"] },
]

export function UserListing({ tableInCard }: { tableInCard?: boolean } = {}) {
  const navigate = useNavigate()
  const canAccess = useCanAccess()

  return (
    <ResourceListing
      tableInCard={tableInCard}
      columns={userColumns}
      defaultSort={DEFAULT_SORT}
      searchFields={SEARCH_FIELDS}
      searchPlaceholder="Search users by name, username, email, or phone…"
      useData={useUsersList}
      filterGroups={FILTER_GROUPS}
      // A deleted user has no details page; its row offers erasure only.
      onRowClick={(user) => { if (!user.deleted_at) navigate(`/users/${user.user_id}`) }}
      onCreate={canAccess("/users/create") ? () => navigate(`/users/create`) : undefined}
      createLabel="New User"
      emptyTitle="No users yet"
      emptyDescription="Add your first user to start managing accounts, authentication, and security settings."
    />
  )
}
