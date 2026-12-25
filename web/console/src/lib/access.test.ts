import { describe, it, expect } from "vitest"
import { canAccess, hasAnyPermission } from "./access"

const root = (permissions: string[]) => ({ permissions, isRootTenant: true })
const regular = (permissions: string[]) => ({ permissions, isRootTenant: false })

describe("access table (UIX-009)", () => {
  it("any-of, exact names, like the backend's PermissionMiddleware", () => {
    expect(hasAnyPermission(["client:read"], ["client:read", "client:update"])).toBe(true)
    expect(hasAnyPermission(["client:*"], ["client:read"])).toBe(false)
    expect(hasAnyPermission([], ["client:read"])).toBe(false)
  })

  it("create, edit and read map to the resource's create, update and read", () => {
    expect(canAccess("/clients/create", root(["client:read"]))).toBe(false)
    expect(canAccess("/clients/create", root(["client:create"]))).toBe(true)
    expect(canAccess("/clients/c1/edit", root(["client:update"]))).toBe(true)
    expect(canAccess("/clients/c1", root(["client:read"]))).toBe(true)
    expect(canAccess("/clients", root([]))).toBe(false)
  })

  it("Tenants exists only in the root tenant's console", () => {
    expect(canAccess("/tenants", root(["tenant:read"]))).toBe(true)
    expect(canAccess("/tenants", regular(["tenant:read"]))).toBe(false)
    expect(canAccess("/tenants/t1", regular(["tenant:read"]))).toBe(false)
  })

  it("signing keys: root tenant and security:rotate-keys only (UIX-006)", () => {
    expect(canAccess("/security/keys", root(["security:rotate-keys"]))).toBe(true)
    expect(canAccess("/security/keys", root(["security-setting:read"]))).toBe(false)
    expect(canAccess("/security/keys", regular(["security:rotate-keys"]))).toBe(false)
  })

  it("security configure routes need :update, the tabs only :read (UIX-290)", () => {
    for (const tab of ["mfa", "password", "session", "token", "lockout", "registration", "threat"]) {
      expect(canAccess(`/security/${tab}/configure`, root(["security-setting:read"]))).toBe(false)
      expect(canAccess(`/security/${tab}/configure`, root(["security-setting:update"]))).toBe(true)
    }
    expect(canAccess("/security/mfa", root(["security-setting:read"]))).toBe(true)
    expect(canAccess("/security/ip-restrictions", root(["ip-restriction-rule:read"]))).toBe(true)
  })

  it("hubs open with any of their tabs' permissions", () => {
    expect(canAccess("/applications", root(["workload-identity-federation:read"]))).toBe(true)
    expect(canAccess("/applications", root(["user:read"]))).toBe(false)
  })

  it("Events & Webhooks opens with webhook or event-route read (D10)", () => {
    expect(canAccess("/events", regular(["webhook-endpoint:read"]))).toBe(true)
    expect(canAccess("/events", regular(["event-route:read"]))).toBe(true)
    expect(canAccess("/events", regular(["user:read"]))).toBe(false)
  })

  it("event-route pages follow the event-route permissions (D6)", () => {
    expect(canAccess("/event-routes/create", regular(["event-route:create"]))).toBe(true)
    expect(canAccess("/event-routes/create", regular(["event-route:read"]))).toBe(false)
    expect(canAccess("/event-routes/r1/edit", regular(["event-route:update"]))).toBe(true)
    expect(canAccess("/event-routes/r1/edit", regular(["webhook-endpoint:update"]))).toBe(false)
  })

  it("paths with no rule stay open", () => {
    expect(canAccess("/dashboard", regular([]))).toBe(true)
    expect(canAccess("/no-such-page", regular([]))).toBe(true)
  })
})
