import { describe, it, expect } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { ClientInformation } from "./ClientInformation"
import type { ClientResponse } from "@/services/api/clients/types"

function makeClient(overrides: Partial<ClientResponse> = {}): ClientResponse {
  return {
    client_id: "c1", name: "console", display_name: "Console",
    client_type: "traditional", status: "active", is_default: false, is_system: false,
    allow_registration: true,
    allow_magic_link: false, created_at: "", updated_at: "", ...overrides,
  }
}

describe("ClientInformation", () => {
  // UIX-021: a self-registered client shows its RFC 7591/7592 registration.
  it("shows the registration metadata card only for a self-registered client", () => {
    const { unmount } = renderWithProviders(<ClientInformation client={makeClient()} />)
    expect(screen.queryByText("Registration metadata")).not.toBeInTheDocument()
    unmount()

    renderWithProviders(
      <ClientInformation client={makeClient({ registered_via: "dcr", identifier: "dyn-123", created_at: "2026-11-01T10:00:00Z" })} />,
    )
    expect(screen.getByText("Registration metadata")).toBeInTheDocument()
    expect(screen.getByText("Dynamic client registration")).toBeInTheDocument()
    expect(screen.getByText(/\/oauth\/register\/dyn-123$/)).toBeInTheDocument()
  })

  // UIX-109: the logo and legal links a self-registered app gave (RFC 7591 §2).
  it("shows the registered logo and links, https only, opened safely", () => {
    renderWithProviders(
      <ClientInformation
        client={makeClient({
          registered_via: "dcr", identifier: "dyn-123", display_name: "Shop",
          logo_uri: "https://shop.example/logo.png",
          policy_uri: "https://shop.example/privacy",
          tos_uri: "javascript:alert(1)",
        })}
      />,
    )
    expect(screen.getByRole("img", { name: "Shop logo" })).toHaveAttribute("src", "https://shop.example/logo.png")
    const policy = screen.getByRole("link", { name: "https://shop.example/privacy" })
    expect(policy).toHaveAttribute("rel", "noopener noreferrer")
    expect(screen.getByText("Privacy policy")).toBeInTheDocument()
    expect(screen.queryByText("Terms of service")).not.toBeInTheDocument()
  })

  it("shows inherit labels when overrides are unset", () => {
    renderWithProviders(<ClientInformation client={makeClient()} />)
    expect(screen.getByText("Security & Sessions")).toBeInTheDocument()
    expect(screen.getAllByText("Inherits tenant default").length).toBe(4)
  })

  it("formats PKCE, ACR, and session timeouts when set", () => {
    renderWithProviders(
      <ClientInformation
        client={makeClient({
          require_pkce: true,
          required_acr: "2",
          session_idle_timeout: 1800,
          session_absolute_timeout: 86400,
        })}
      />,
    )
    expect(screen.getByText("Required")).toBeInTheDocument()
    expect(screen.getByText("Step-up — MFA (ACR 2)")).toBeInTheDocument()
    expect(screen.getByText("30 minutes (1800 seconds)")).toBeInTheDocument()
    expect(screen.getByText("1 day (86400 seconds)")).toBeInTheDocument()
  })

  it("formats disabled PKCE, hour-based timeouts, and raw seconds", () => {
    renderWithProviders(
      <ClientInformation
        client={makeClient({
          require_pkce: false,
          session_idle_timeout: 3600,
          session_absolute_timeout: 90,
        })}
      />,
    )
    expect(screen.getByText("Disabled")).toBeInTheDocument()
    expect(screen.getByText("1 hour (3600 seconds)")).toBeInTheDocument()
    expect(screen.getByText("90 seconds")).toBeInTheDocument()
  })
})
