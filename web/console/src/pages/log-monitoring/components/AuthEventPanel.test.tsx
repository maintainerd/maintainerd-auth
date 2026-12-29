import { describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import type { AuthEvent } from "@/services/api/auth-events/types"
import { AuthEventPanel } from "./AuthEventPanel"

const event = (own: Partial<AuthEvent> = {}): AuthEvent => ({
  auth_event_id: "e1", category: "AUTHN", event_type: "authn_login_fail", severity: "WARN", result: "failure",
  ip_address: "203.0.113.7", created_at: "2026-12-29T10:00:00Z", ...own,
})

describe("AuthEventPanel", () => {
  it("says in words what happened, to whom and why, and leads to the whole entry", async () => {
    const onClose = vi.fn()
    renderWithProviders(
      <AuthEventPanel
        event={event({
          error_reason: "wrong password",
          actor: { user_id: "u1", name: "Ana Cruz", login: "ana@example.com" },
          target: { user_id: "u2", name: "ben", login: "ben" },
          user_agent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36",
        })}
        onClose={onClose}
      />,
    )
    const panel = screen.getByRole("dialog", { name: "Sign-in failed" })
    for (const text of ["wrong password", "Ana Cruz (ana@example.com)", "ben", "203.0.113.7", "authn_login_fail"]) expect(panel).toHaveTextContent(text)
    expect(panel).toHaveTextContent(/Chrome/)
    expect(screen.getByRole("link", { name: "Open full entry" })).toHaveAttribute("href", "/logs/e1")
    await userEvent.setup({ pointerEventsCheck: 0 }).keyboard("{Escape}")
    expect(onClose).toHaveBeenCalled()
  })

  it("leaves out what the event does not have", () => {
    renderWithProviders(<AuthEventPanel event={event({ ip_address: "" })} onClose={vi.fn()} />)
    expect(screen.queryByText("Actor")).not.toBeInTheDocument()
    expect(screen.getByRole("dialog")).toHaveTextContent("—")
  })
})
