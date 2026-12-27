import type { TenantMember } from "@/services/api/tenants/members"

/** What to call a member: their name, or the username of somebody who has not given one. */
export const memberName = (member: TenantMember): string => member.user.fullname || member.user.username
