import { describe, expect, it } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { ProfileActions } from "./ProfileActions"
import type { UserProfile } from "@/services/api/users/types"

const profile = { profile_id: "p1", is_default: false } as UserProfile
const noop = () => {}
const show = (permissions: string[]) =>
  renderWithProviders(<ProfileActions profile={profile} onEdit={noop} onDelete={noop} onSetAsDefault={noop} />, { session: { permissions } })

describe("actions on a user's tabs follow the role", () => {
  it("offers no profile menu to a role that only reads", () => {
    show(["user:read"])
    expect(screen.queryByRole("button")).not.toBeInTheDocument()
  })
  it("offers it to one that may change users", () => {
    show(["user:read", "user:update"])
    expect(screen.getByRole("button", { name: "Open menu" })).toBeInTheDocument()
  })
})
