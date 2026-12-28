import { matchPath } from "react-router-dom"

/**
 * One table decides what the console offers the caller (UIX-009). It mirrors
 * the backend's route permissions so the UI hides what the server would refuse;
 * the backend still enforces every request.
 *
 * `any` follows the backend's PermissionMiddleware: the caller needs at least
 * one of the listed permissions (exact names, no wildcards). `rootOnly` areas
 * exist only in the root tenant's console (MTN-004, UIX-099).
 */
export interface AccessRule {
  any?: readonly string[]
  rootOnly?: boolean
}

export interface AccessContext {
  permissions: readonly string[]
  isRootTenant: boolean
}

type Rule = [pattern: string, rule: AccessRule]

// create → :create, edit → :update, everything else under the base → :read.
function crud(base: string, resource: string, extra: AccessRule = {}): Rule[] {
  return [
    [`${base}/create`, { ...extra, any: [`${resource}:create`] }],
    [`${base}/:id/edit`, { ...extra, any: [`${resource}:update`] }],
    [`${base}/*`, { ...extra, any: [`${resource}:read`] }],
  ]
}

/** Delete and erasure have no route of their own (DELETE /users/{id}, erasure request). */
export const USER_DELETE: readonly string[] = ["user:delete"]
/** Clearing a user's second factors has its own permission. */
export const USER_MFA_RESET = "user:mfa:reset"

/**
 * Write actions on a role or client that have no route of their own (menus, header
 * buttons and tab buttons check them with useCan, UIX-233). Tests grant them to a full admin.
 */
const ROLE_CLIENT_ACTIONS: readonly string[] = [
  "role:update",
  "role:delete",
  "role:permission:create",
  "role:permission:delete",
  "client:update",
  "client:delete",
  "client:secret:rotate",
  "client:api:create",
  "client:api:delete",
  "client:api:permission:create",
  "client:api:permission:delete",
  "client:role:create",
  "client:role:delete",
  "client:identity_provider:create",
  "client:identity_provider:update",
  "client:identity_provider:delete",
]

/**
 * Service, API, policy and permission writes with no route of their own (menus, header
 * and tab buttons check them with useCan, UIX-321).
 */
const RESOURCE_ACTIONS: readonly string[] = [
  "service:delete",
  "service:policy:assign",
  "service:policy:remove",
  "api:delete",
  "policy:delete",
  "permission:create",
  "permission:update",
  "permission:delete",
]

/**
 * Delete and activate actions with no route of their own (menus check them with
 * useCan, UIX-281, UIX-290, UIX-298).
 */
const DELETE_ACTIONS: readonly string[] = [
  "workload-identity-federation:delete",
  "webhook-endpoint:delete",
  "idp:delete",
  "registration-flow:delete",
  "branding:activate",
  "branding:delete",
]

// First match wins, so specific patterns come before their base.
const RULES: Rule[] = [
  ...crud("/tenants", "tenant", { rootOnly: true }),
  ["/user-management", { any: ["user:read", "role:read", "user:invite"] }],
  ...crud("/users", "user"),
  ...crud("/roles", "role"),
  ["/invites/*", { any: ["user:invite"] }],
  ["/authentication", { any: ["idp:read", "registration-flow:read"] }],
  ...crud("/providers/identity", "idp"),
  ...crud("/registration-flows", "registration-flow"),
  ["/applications", { any: ["client:read", "workload-identity-federation:read"] }],
  ...crud("/clients", "client"),
  ...crud("/workload-identity", "workload-identity-federation"),
  ["/apis-resources", { any: ["service:read", "api:read", "policy:read"] }],
  ...crud("/services", "service"),
  ...crud("/apis", "api"),
  ...crud("/policies", "policy"),
  ["/permissions", { any: ["permission:read"] }],
  ...crud("/webhooks", "webhook-endpoint"),
  // Event routes have their own permissions (D10); event types are readable with either.
  ...crud("/event-routes", "event-route"),
  ["/events", { any: ["webhook-endpoint:read", "event-route:read"] }],
  ["/security/keys", { any: ["security:rotate-keys"], rootOnly: true }],
  // The settings forms need :update; the read-only tabs need only :read (UIX-290).
  ["/security/:tab/configure", { any: ["security-setting:update"] }],
  ["/security/*", { any: ["security-setting:read", "ip-restriction-rule:read"] }],
  ...crud("/branding/templates", "branding"),
  ...crud("/branding/email-templates", "email-template"),
  ...crud("/branding/sms-templates", "sms-template"),
  ["/branding", { any: ["branding:read", "email-template:read", "sms-template:read"] }],
  ["/messaging/email/configure", { any: ["email-config:update"] }],
  ["/messaging/sms/configure", { any: ["sms-config:update"] }],
  ["/messaging", { any: ["email-config:read", "sms-config:read"] }],
  ["/monitoring", { any: ["auth_event:read", "audit:read"] }],
  ["/logs/*", { any: ["auth_event:read"] }],
  ["/audit-log/*", { any: ["audit:read"] }],
  ["/settings", { any: ["tenant-setting:read", "tenant:read"] }],
]

/** Tenant and tenant-setting writes with no route of their own (menus and Save buttons check them with useCan, UIX-269). */
const TENANT_ACTIONS: readonly string[] = ["tenant:update", "tenant:delete", "tenant-setting:update"]

/** Every permission the table checks (tests grant these to a full admin). */
export const ACCESS_PERMISSIONS: readonly string[] = [
  ...new Set([...RULES.flatMap(([, rule]) => rule.any ?? []), ...USER_DELETE, USER_MFA_RESET, ...ROLE_CLIENT_ACTIONS, ...RESOURCE_ACTIONS, ...DELETE_ACTIONS, ...TENANT_ACTIONS]),
]

export function accessRuleFor(pathname: string): AccessRule | undefined {
  return RULES.find(([pattern]) => matchPath({ path: pattern, end: true }, pathname))?.[1]
}

/** Whether the caller holds at least one of `required` (backend any-of). */
export function hasAnyPermission(permissions: readonly string[], required: readonly string[]): boolean {
  return required.some((p) => permissions.includes(p))
}

/** Whether the caller may open `pathname`. Paths with no rule are open. */
export function canAccess(pathname: string, ctx: AccessContext): boolean {
  const rule = accessRuleFor(pathname)
  if (!rule) return true
  if (rule.rootOnly && !ctx.isRootTenant) return false
  return !rule.any || hasAnyPermission(ctx.permissions, rule.any)
}
