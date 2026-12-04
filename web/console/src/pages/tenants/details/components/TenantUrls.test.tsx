import { describe, it, expect } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import { TenantUrls } from "./TenantUrls"

describe("TenantUrls (UIX-099)", () => {
  it("shows the console and login URLs and opens the console in a new tab without an opener", () => {
    renderWithProviders(
      <TenantUrls consoleUrl="https://acme.console.example.com" identityUrl="https://acme.identity.example.com" />,
    )
    expect(screen.getByText("https://acme.console.example.com")).toBeInTheDocument()
    expect(screen.getByText("https://acme.identity.example.com")).toBeInTheDocument()
    const open = screen.getByRole("link", { name: /open console/i })
    expect(open).toHaveAttribute("href", "https://acme.console.example.com")
    expect(open).toHaveAttribute("target", "_blank")
    expect(open).toHaveAttribute("rel", "noopener noreferrer")
  })

  it("renders nothing without URLs", () => {
    const { container } = renderWithProviders(<TenantUrls />)
    expect(container).toBeEmptyDOMElement()
  })
})
