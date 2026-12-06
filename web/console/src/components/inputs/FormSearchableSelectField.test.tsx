import { describe, it, expect, vi } from "vitest"
import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import { FormSearchableSelectField } from "./FormSearchableSelectField"

const OPTIONS = [
  { value: "a", label: "Alpha", description: "first" },
  { value: "b", label: "Beta", keywords: "second" },
]

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

describe("FormSearchableSelectField", () => {
  it("filters client-side by label, keywords and description, and commits a choice", async () => {
    const onValueChange = vi.fn()
    renderWithProviders(<FormSearchableSelectField label="Thing" options={OPTIONS} onValueChange={onValueChange} />)
    const user = u()
    await user.click(screen.getByRole("combobox"))
    await user.type(screen.getByPlaceholderText("Search…"), "second")
    expect(screen.queryByText("Alpha")).not.toBeInTheDocument()
    await user.click(screen.getByText("Beta"))
    expect(onValueChange).toHaveBeenCalledWith("b")
    expect(screen.getByRole("combobox")).toHaveTextContent("Beta")
  })

  it("shows the empty text when nothing matches", async () => {
    renderWithProviders(<FormSearchableSelectField label="Thing" options={[]} emptyText="Nothing here" />)
    await u().click(screen.getByRole("combobox"))
    expect(await screen.findByText("Nothing here")).toBeInTheDocument()
    expect(screen.queryByRole("status")).not.toBeInTheDocument()
  })

  it("announces the wait with the list skeleton while the first page loads (UIX-111)", async () => {
    renderWithProviders(
      <FormSearchableSelectField label="Thing" options={[]} loading loadingText="Loading things…" emptyText="Nothing here" />,
    )
    await u().click(screen.getByRole("combobox"))
    const status = await screen.findByRole("status")
    expect(status).toHaveTextContent("Loading things…")
    expect(status.querySelector("[data-slot=list-skeleton]")).toBeTruthy()
    expect(screen.queryByText("Nothing here")).not.toBeInTheDocument()
  })

  it("falls back to the generic loading label", async () => {
    renderWithProviders(<FormSearchableSelectField label="Thing" options={[]} loading />)
    await u().click(screen.getByRole("combobox"))
    expect(await screen.findByRole("status")).toHaveTextContent("Loading…")
  })

  it("keeps loaded options visible while a search refetches", async () => {
    renderWithProviders(<FormSearchableSelectField label="Thing" options={OPTIONS} loading />)
    await u().click(screen.getByRole("combobox"))
    expect(await screen.findByText("Alpha")).toBeInTheDocument()
    expect(screen.queryByRole("status")).not.toBeInTheDocument()
  })

  it("links the error to the trigger", () => {
    renderWithProviders(<FormSearchableSelectField id="thing" label="Thing" error="Pick one" />)
    expect(screen.getByRole("combobox")).toHaveAttribute("aria-describedby", "thing-error")
    expect(screen.getByRole("combobox")).toHaveAttribute("aria-invalid", "true")
  })
})
