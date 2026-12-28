import { describe, expect, it, vi } from "vitest"
import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter } from "react-router-dom"
import { QueryClientProvider } from "@tanstack/react-query"
import { FeatureSearch } from "./FeatureSearch"
import { createTestQueryClient, type TestSession } from "@/test/utils"

const navigateMock = vi.fn()
vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => {
  const actual = await importOriginal()
  return { ...actual, useNavigate: () => navigateMock }
})

function renderSearch(session: TestSession = {}) {
  render(
    <QueryClientProvider client={createTestQueryClient(session)}>
      <MemoryRouter initialEntries={["/dashboard"]}>
        <FeatureSearch />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe("FeatureSearch", () => {
  // UIX-215: a dimmed hint fell under 4.5:1, so it takes the box's own text colour, undimmed (UIX-329).
  it("draws the shortcut hint in the colour of the search text, as this keyboard writes it", () => {
    renderSearch()
    const hint = screen.getByText("Ctrl K")
    expect(hint.className).not.toMatch(/opacity/)
    expect(hint).toHaveClass("bg-transparent", "text-inherit")
  })

  it("shows a type-to-search hint when the palette is empty", async () => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    expect(await screen.findByText("Type to search features.")).toBeInTheDocument()
  })

  it("shows the best-matching result first when typing", async () => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    const input = await screen.findByPlaceholderText("Search features…")
    await user.type(input, "email")

    const items = screen.getAllByRole("option")
    expect(items[0]).toHaveTextContent("Email Configuration")
  })

  it("filters by keyword", async () => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    const input = await screen.findByPlaceholderText("Search features…")
    await user.type(input, "saml")
    expect(screen.getByText("Identity Providers")).toBeInTheDocument()
  })

  it("navigates on select", async () => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    const input = await screen.findByPlaceholderText("Search features…")
    await user.type(input, "mfa")
    await user.click(screen.getByText("MFA Configuration"))
    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith("/security/mfa/configure"))
  })

  it("shows an empty state when nothing matches", async () => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    const input = await screen.findByPlaceholderText("Search features…")
    await user.type(input, "zzzz")
    expect(await screen.findByText("No feature found.")).toBeInTheDocument()
  })

  // UIX-009: a regular tenant's console never offers the Tenants area.
  it("hides pages the caller cannot open", async () => {
    const user = userEvent.setup()
    renderSearch({ isRootTenant: false })
    await user.click(screen.getByLabelText("Search features"))
    await user.type(await screen.findByPlaceholderText("Search features…"), "tenant")
    expect(screen.queryByRole("option", { name: /^tenants$/i })).not.toBeInTheDocument()
  })

  it.each([
    ["password policy", "Password Policies"],
    ["templates sms", "SMS Templates"],
    ["audit", "Audit Log"],
    ["signing key", "Signing Keys"],
    ["block ip", "IP Restrictions"],
  ])("finds a page by whole words, in any order and number: %s", async (term, page) => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    await user.type(await screen.findByPlaceholderText("Search features…"), term)
    expect(screen.getAllByRole("option")[0]).toHaveTextContent(page)
  })

  it("treats spaces as nothing typed", async () => {
    const user = userEvent.setup()
    renderSearch()
    await user.click(screen.getByLabelText("Search features"))
    await user.type(await screen.findByPlaceholderText("Search features…"), "   ")
    expect(screen.getByText("Type to search features.")).toBeInTheDocument()
  })
})
