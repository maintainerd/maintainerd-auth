import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { WorkloadIdentityHeader } from "./WorkloadIdentityHeader"
import { WorkloadIdentityTrust } from "./WorkloadIdentityTrust"
import type { WorkloadIdentityFederation } from "@/services/api/workload-identity/types"

vi.mock("@/hooks/useWorkloadIdentity", () => ({
  useUpdateWorkloadIdentity: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useDeleteWorkloadIdentity: () => ({ mutateAsync: vi.fn(), isPending: false }),
}))
vi.mock("@/hooks/useClients", () => ({ useClient: (id: string) => ({ data: id === "c1" ? { client_id: "c1", name: "nightly", display_name: "Nightly job" } : undefined }) }))
vi.mock("@/hooks/useToast", () => ({ useToast: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))

const federation = {
  workload_identity_federation_id: "fed-1", name: "gh", description: "", issuer_url: "https://token.example.com",
  subject_claim: "sub", is_active: true, created_at: "2026-01-01T00:00:00Z",
} as WorkloadIdentityFederation

describe("WorkloadIdentityHeader", () => {
  it("links to the client its tokens act as", () => {
    renderWithProviders(<WorkloadIdentityTrust federation={{ ...federation, client_id: "c1" }} />)
    expect(screen.getByRole("link", { name: "Nightly job" })).toHaveAttribute("href", expect.stringContaining("/clients/c1"))
  })

  it("shows Edit with :update", () => {
    renderWithProviders(<WorkloadIdentityHeader federation={federation} federationId="fed-1" />)
    expect(screen.getByRole("button", { name: /edit/i })).toBeInTheDocument()
  })

  it("shows no Edit button to a read-only admin (UIX-281)", () => {
    renderWithProviders(<WorkloadIdentityHeader federation={federation} federationId="fed-1" />, {
      session: { permissions: ["workload-identity-federation:read"] },
    })
    expect(screen.queryByRole("button", { name: /edit/i })).not.toBeInTheDocument()
  })

  it("shows no menu at all to a read-only admin, as View Details points at this page (UIX-281)", () => {
    renderWithProviders(<WorkloadIdentityHeader federation={federation} federationId="fed-1" />, {
      session: { permissions: ["workload-identity-federation:read"] },
    })
    expect(screen.queryByRole("button", { name: /open menu/i })).not.toBeInTheDocument()
  })
})
