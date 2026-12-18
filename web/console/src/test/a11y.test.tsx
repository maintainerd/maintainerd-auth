/**
 * UIX-017 accessibility gate: the dashboard, a list, a detail page, a form and
 * the step-up dialog render with no serious or critical axe violations. Runs
 * in CI (`npm run test:a11y`) as well as in the full suite. Colour contrast is
 * covered by the design-system contrast tests (jsdom cannot compute it).
 */
import type { ReactElement } from "react"
import { describe, expect, it, vi } from "vitest"
import { render, screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { seriousA11yViolations } from "@maintainerd/auth-platform/test/axe"
import DashboardPage from "@/pages/dashboard/DashboardPage"
import { RoleListing } from "@/pages/roles/components/RoleListing"
import TenantDetailsPage from "@/pages/tenants/details/TenantDetailsPage"
import RoleAddOrUpdateForm from "@/pages/roles/form/RoleAddOrUpdateForm"
import { FormPhoneFieldWithCountry } from "@/components/inputs/FormPhoneFieldWithCountry"
import { UserRoles } from "@/pages/users/details/components/UserRoles"
import { StepUpDialog } from "@/components/stepup/StepUpDialog"

const { role, tenant, mutation, count } = vi.hoisted(() => {
  const role = {
    role_id: "r1", name: "admin", description: "Administrator role", is_default: false, is_system: false,
    status: "active", created_at: "2024-01-01T00:00:00Z", updated_at: "2024-01-01T00:00:00Z",
  }
  const tenant = {
    tenant_id: "t-1", name: "acme-corp", display_name: "Acme Corporation", description: "The Acme tenant",
    status: "active", is_system: false, created_at: "2025-01-01T00:00:00Z", updated_at: "2025-01-01T00:00:00Z",
    console_url: "https://acme-corp.console.test", identity_url: "https://acme-corp.identity.test",
  }
  const mutation = () => ({ mutateAsync: vi.fn(), isPending: false })
  const count = { total: 3, active: 2, inactive: 1 }
  return { role, tenant, mutation, count }
})

vi.mock("@/hooks/useDashboard", () => ({
  useDashboardSummary: () => ({
    data: {
      users: { total: 5, active: 4, inactive: 0, suspended: 0, pending: 1 },
      services: count, clients: count, identity_providers: count, roles: count,
      recent_logins_24h: 7, failed_logins_24h: 1,
    },
    isLoading: false,
    isError: false,
  }),
}))
vi.mock("@/hooks/useUsers", () => ({
  useRecentActivity: () => ({ data: { rows: [] }, isLoading: false, isError: false }),
  useUserRoles: () => ({
    data: { rows: [{ ...role, description: "Role held by the user" }], total: 1, page: 1, limit: 10, total_pages: 1 },
    isLoading: false,
    isError: false,
  }),
  useRemoveUserRole: mutation,
}))
vi.mock("@/hooks/useRoles", () => ({
  useRoles: () => ({ data: { rows: [role], total: 1 }, isLoading: false, error: null }),
  useRole: () => ({ data: undefined, isLoading: false }),
  useCreateRole: mutation,
  useUpdateRole: mutation,
  useDeleteRole: mutation,
  useUpdateRoleStatus: mutation,
}))
vi.mock("@/hooks/useTenants", () => ({
  useTenantById: () => ({ data: tenant, isLoading: false, isError: false, error: null }),
  useDeleteTenant: mutation,
  useUpdateTenantStatus: mutation,
}))
vi.mock("@/pages/users/details/components/AssignUserRolesDialog", () => ({ AssignUserRolesDialog: () => null }))
vi.mock("@/hooks/useSetup", () => ({ useControlledMode: () => false }))
// The members tab is the settings page's member list, gated on its own.
vi.mock("@/pages/tenants/details/members/MembersSettings", () => ({
  MembersSettings: () => <p>Members</p>,
}))
vi.mock("@/services/api/mfa", () => ({
  fetchMFAStatus: vi.fn().mockResolvedValue({ enabled: true, methods: ["totp"] }),
  issueStepUpChallenge: vi.fn().mockResolvedValue({ challenge_token: "c", allowed_methods: ["totp", "backup_code"] }),
  beginWebAuthnAuthentication: vi.fn(),
  sendStepUpSMS: vi.fn(),
  sendStepUpEmailOtp: vi.fn(),
  verifyStepUp: vi.fn(),
}))

const screens: [name: string, ui: ReactElement, route: string, path: string, ready: string][] = [
  ["dashboard", <DashboardPage />, "/", "/*", "heading"],
  ["role list", <RoleListing />, "/roles", "/roles", "table"],
  ["tenant detail", <TenantDetailsPage />, "/tenants/t-1", "/tenants/:id", "tablist"],
  ["role form", <RoleAddOrUpdateForm />, "/roles/create", "/roles/create", "textbox"],
  ["phone field", <FormPhoneFieldWithCountry label="Phone" />, "/users/create", "/users/create", "combobox"],
  ["user roles tab", <UserRoles userId="u1" />, "/users/u1", "/users/:id", "link"],
  ["step-up dialog", <StepUpDialog open onOpenChange={() => {}} onVerified={() => {}} />, "/", "/*", "radiogroup"],
]

describe("accessibility gate (axe)", () => {
  it.each(screens)("%s has no serious or critical violations", async (_name, ui, route, path, ready) => {
    renderWithProviders(ui, { route, path })
    // Wait for the real content, not a loading state.
    expect((await screen.findAllByRole(ready)).length).toBeGreaterThan(0)
    // The body, not the container: dialogs render in a portal.
    expect(await seriousA11yViolations(document.body)).toEqual([])
  })

  // The gate must be able to fail: an unnamed button and an unlabeled input.
  it("reports a real violation", async () => {
    const { container } = render(<form><input type="text" /><button type="submit"><svg /></button></form>)
    expect((await seriousA11yViolations(container)).length).toBeGreaterThan(0)
  })
})
