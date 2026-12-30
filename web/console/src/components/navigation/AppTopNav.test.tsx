import { expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import { SidebarProvider } from "@maintainerd/maintainerd-ui"
import { renderWithProviders } from "@/test/utils"
import { AppTopNav } from "./AppTopNav"

vi.mock("@/hooks/useAuth", () => ({ useAuth: () => ({ profile: { display_name: "Alex Rivera" } }) }))
vi.mock("@/hooks/useSignOut", () => ({ useSignOut: () => ({ signOut: vi.fn() }) }))
vi.mock("@/components/navigation/CreateMenu", () => ({ CreateMenu: () => null }))
vi.mock("@/hooks/useTenant", () => ({
  useTenant: () => ({ currentTenant: { branding: { company_name: "Harbor Books", logo_detail: "Staff only" } }, identityUrl: "https://identity.example" }),
}))

it("shows the name of the company with its second line, and who is signed in", () => {
  renderWithProviders(<SidebarProvider><AppTopNav /></SidebarProvider>)
  expect(screen.getByText("Harbor Books")).toBeInTheDocument()
  expect(screen.getByText("Staff only")).toBeInTheDocument()
  expect(screen.getByText("Alex Rivera")).toBeInTheDocument()
})
