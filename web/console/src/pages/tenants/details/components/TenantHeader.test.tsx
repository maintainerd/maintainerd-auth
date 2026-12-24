import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import { renderWithProviders } from "@/test/utils"
import { TenantHeader } from "./TenantHeader"
import type { TenantEntity } from "@/services/api/tenants/types"

const { updateStatusMutateAsync, showSuccessMock } = vi.hoisted(() => ({
  updateStatusMutateAsync: vi.fn(),
  showSuccessMock: vi.fn(),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: showSuccessMock, showError: vi.fn() }),
}))

vi.mock("@/hooks/useTenants", () => ({
  useUpdateTenantStatus: () => ({ mutateAsync: updateStatusMutateAsync, isPending: false }),
  useDeleteTenant: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))

const controlledMode = vi.hoisted(() => ({ value: false }))
vi.mock("@/hooks/useSetup", () => ({
  useControlledMode: () => controlledMode.value,
}))

const tenant: TenantEntity = {
  tenant_id: "t-1",
  name: "acme-corp",
  display_name: "Acme Corporation",
  description: "The Acme tenant",
  status: "active",
  is_system: false,
  created_at: "2025-01-01T00:00:00.000Z",
  updated_at: "2025-01-01T00:00:00.000Z",
}

beforeEach(() => {
  controlledMode.value = false
})

describe("TenantHeader", () => {
  it("offers the status and delete menu on a standalone instance", () => {
    renderWithProviders(<TenantHeader tenant={tenant} tenantId="t-1" />)
    expect(screen.getByRole("button", { name: "Open actions" })).toBeInTheDocument()
  })

  it("hides the status and delete menu on a controlled instance (TEN-017)", () => {
    controlledMode.value = true
    renderWithProviders(<TenantHeader tenant={tenant} tenantId="t-1" />)
    expect(screen.queryByRole("button", { name: "Open actions" })).not.toBeInTheDocument()
    // Display name and description stay editable.
    expect(screen.getByRole("button", { name: /Edit/ })).toBeInTheDocument()
  })

  it("confirms a status change and toasts the localized status", async () => {
    updateStatusMutateAsync.mockResolvedValueOnce(undefined)
    const u = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<TenantHeader tenant={tenant} tenantId="t-1" />)
    await u.click(screen.getByRole("button", { name: "Open actions" }))
    await u.click(await screen.findByRole("menuitem", { name: /Suspend/ }))
    await u.click(await screen.findByRole("button", { name: /Suspend/ }))
    await waitFor(() => expect(showSuccessMock).toHaveBeenCalledWith("Tenant status updated to Suspended"))
  })

  // UIX-269: a role that holds only tenant:read is offered no write.
  it("offers a tenant:read role neither Edit nor the menu", () => {
    renderWithProviders(<TenantHeader tenant={tenant} tenantId="t-1" />, { session: { permissions: ["tenant:read"] } })
    expect(screen.queryByRole("button", { name: /Edit/ })).not.toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Open actions" })).not.toBeInTheDocument()
  })

  it("offers tenant:update Edit and the status actions without Delete", async () => {
    const u = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<TenantHeader tenant={tenant} tenantId="t-1" />, { session: { permissions: ["tenant:update"] } })
    expect(screen.getByRole("button", { name: /Edit/ })).toBeInTheDocument()
    await u.click(screen.getByRole("button", { name: "Open actions" }))
    expect(await screen.findByRole("menuitem", { name: /Suspend/ })).toBeInTheDocument()
    expect(screen.queryByRole("menuitem", { name: /Delete/ })).not.toBeInTheDocument()
  })

  it("offers tenant:delete the menu with Delete alone", async () => {
    const u = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<TenantHeader tenant={tenant} tenantId="t-1" />, { session: { permissions: ["tenant:delete"] } })
    expect(screen.queryByRole("button", { name: /Edit/ })).not.toBeInTheDocument()
    await u.click(screen.getByRole("button", { name: "Open actions" }))
    expect(await screen.findByRole("menuitem", { name: /Delete/ })).toBeInTheDocument()
    expect(screen.queryByRole("menuitem", { name: /Suspend/ })).not.toBeInTheDocument()
  })
})
