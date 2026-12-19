import { describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { UriListField } from "./UriListField"

const props = { label: "Redirect URIs", description: "d", placeholder: "https://", addLabel: "Add URI", onAdd: vi.fn(), onChange: vi.fn() }

describe("UriListField", () => {
  it("offers no remove button for a single entry", () => {
    renderWithProviders(<UriListField {...props} items={[{ uri: "https://a.example" }]} onRemove={vi.fn()} />)
    expect(screen.queryByRole("button", { name: /remove/i })).not.toBeInTheDocument()
  })

  it("names each remove button after its row (UIX-229)", async () => {
    const onRemove = vi.fn()
    renderWithProviders(
      <UriListField {...props} items={[{ uri: "https://a.example" }, { uri: "https://b.example" }]} onRemove={onRemove} />,
    )
    expect(screen.getByRole("button", { name: "Remove Redirect URIs 1" })).toBeInTheDocument()
    await userEvent.setup().click(screen.getByRole("button", { name: "Remove Redirect URIs 2" }))
    expect(onRemove).toHaveBeenCalledWith(1)
  })
})
