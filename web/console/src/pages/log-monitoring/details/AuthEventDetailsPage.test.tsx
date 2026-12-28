import { describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import AuthEventDetailsPage from "./AuthEventDetailsPage"
import { authEventColumns } from "../components/AuthEventColumns"
import type { AuthEvent } from "@/services/api/auth-events/types"

const maya = { user_id: "u1", name: "Maya Cruz", login: "maya@example.com" }
const noah = { user_id: "u2", name: "Noah Lee", login: "noah@example.com" }
const event: AuthEvent = {
  auth_event_id: "e1", actor: maya, target: noah, ip_address: "10.0.0.1", category: "USER", event_type: "user_updated",
  severity: "INFO", result: "failure", created_at: "2026-12-28T00:00:00Z",
}
vi.mock("@/hooks/useAuthEvents", () => ({ useAuthEvent: () => ({ data: event, isLoading: false, isError: false, error: null }) }))

function userCell(row: AuthEvent) {
  const column = authEventColumns.find((c) => c.id === "actor")
  const cell = column?.cell as unknown as (ctx: { row: { original: AuthEvent } }) => React.ReactElement
  return cell({ row: { original: row } })
}

describe("sign-in log", () => {
  it("says who did it and to whom, with links, and how it ended", () => {
    renderWithProviders(<AuthEventDetailsPage />)
    expect(screen.getByRole("link", { name: "Maya Cruz" })).toHaveAttribute("href", expect.stringContaining("/users/u1"))
    expect(screen.getByRole("link", { name: "Noah Lee" })).toBeInTheDocument()
    expect(screen.getAllByText("failure").length).toBeGreaterThan(0)
    expect(screen.queryByText("Inactive")).not.toBeInTheDocument()
  })

  it("names the user in the list", () => {
    const { rerender } = renderWithProviders(userCell(event))
    expect(screen.getByText("on Noah Lee")).toBeInTheDocument()
    rerender(userCell({ ...event, target: maya }))
    expect(screen.getByText("maya@example.com")).toBeInTheDocument()
    rerender(userCell({ ...event, actor: undefined, target: undefined }))
    expect(screen.queryByText("Maya Cruz")).not.toBeInTheDocument()
  })
})
