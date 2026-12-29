import { useUserProfiles } from "@/hooks/useUsers"
import type { User } from "@/services/api/users/types"

/** What to call a user: the name in their default profile, else the account's own. */
export function useUserName(user: User, userId: string) {
  const { data } = useUserProfiles(userId, { page: 1, limit: 10 })
  const profile = data?.rows.find((row) => row.is_default) ?? data?.rows[0]
  const full = [profile?.first_name, profile?.last_name].filter(Boolean).join(" ") || user.fullname || user.username
  return { full, first: profile?.first_name || full.trim().split(/\s+/)[0] }
}
