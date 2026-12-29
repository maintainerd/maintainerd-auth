import { beforeEach, describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import type { User } from "@/services/api/users/types"
import { UserCard } from "./UserCard"

const mocks = vi.hoisted(() => ({ branding: undefined as unknown }))

vi.mock("@/hooks/useTenant", () => ({ useTenant: () => ({ currentTenant: { tenant_id: "t1", branding: mocks.branding } }) }))
vi.mock("@/hooks/useUsers", () => ({
  useUserRoles: () => ({ data: { rows: [{ role_id: "r1", name: "editor" }], total: 2 } }),
  useUserProfiles: () => ({ data: undefined }),
}))

function makeUser(overrides: Partial<User> = {}): User {
  return {
    user_id: "u1",
    username: "jdoe",
    fullname: "John Doe",
    email: "jdoe@example.com",
    phone: "12345",
    is_email_verified: true,
    is_phone_verified: false,
    is_profile_completed: true,
    is_account_completed: false,
    status: "active",
    metadata: {},
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-02-01T00:00:00Z",
    ...overrides,
  }
}

describe("UserCard", () => {
  beforeEach(() => {
    mocks.branding = undefined
  })
  const setup = (overrides: Partial<User> = {}) => renderWithProviders(<UserCard user={makeUser(overrides)} userId="u1" />)

  it("renders verified email, phone, completion marks, and tenant when present", () => {
    setup({
      is_email_verified: true,
      phone: "12345",
      is_phone_verified: true,
      tenant: {
        tenant_id: "t1",
        name: "acme",
        display_name: "Acme Inc",
        description: "",
        status: "active",
        is_public: true,
        is_system: false,
        metadata: null,
        created_at: "2024-01-01T00:00:00Z",
        updated_at: "2024-01-01T00:00:00Z",
      },
    })
    expect(screen.getByText("jdoe@example.com")).toBeInTheDocument()
    expect(screen.getByText("12345")).toBeInTheDocument()
    expect(screen.getByText("Acme Inc")).toBeInTheDocument()
    expect(screen.getByText("acme")).toBeInTheDocument()
    // Two "Verified" marks (email + phone) since both are verified.
    expect(screen.getAllByText("Verified").length).toBe(2)
  })

  it("renders unverified marks, no-phone placeholder, and no tenant block", () => {
    setup({ is_email_verified: false, phone: "", tenant: undefined })
    expect(screen.getAllByText("Not verified").length).toBeGreaterThan(0)
    // Phone falls back to the em-dash placeholder.
    expect(screen.getAllByText("—").length).toBeGreaterThan(0)
    expect(screen.queryByText("Acme")).not.toBeInTheDocument()
  })

  it("uses initials from the fullname", () => {
    setup({ fullname: "John Doe" })
    expect(screen.getByText("JD")).toBeInTheDocument()
  })

  it("uses initials from the username when fullname is empty", () => {
    setup({ fullname: "", username: "zoe" })
    expect(screen.getByText("ZO")).toBeInTheDocument()
    // Title also falls back to the username.
    expect(screen.getByRole("heading", { name: "zoe" })).toBeInTheDocument()
  })

  it("has the picture of the organization, or no picture of ours beside its own logo (UIX-386)", () => {
    mocks.branding = { logo_url: "/public/branding/images/l1", metadata: { user_card_image_url: "/public/branding/images/p1" } }
    const { container, unmount } = setup()
    expect(container.querySelector('img[src$="/public/branding/images/p1"]')).toBeInTheDocument()
    unmount()

    mocks.branding = { logo_url: "/public/branding/images/l1", metadata: null }
    expect(setup().container.querySelector("section > div svg[viewBox='0 0 24 24'] path[fill='#1E40AF']")).toBeNull()
  })
})
