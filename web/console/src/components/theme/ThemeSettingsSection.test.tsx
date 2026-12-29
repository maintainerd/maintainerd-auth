import { useState } from "react"
import { describe, expect, it } from "vitest"
import { fireEvent, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"

import { THEME_SECTIONS, type ThemeMode } from "@maintainerd/auth-platform/theme/settings"
import { themeValues, toSavedTheme } from "@maintainerd/auth-platform/theme/theme"
import { AppPreview } from "./AppPreview"
import { ThemeSettingsSection } from "./ThemeSettingsSection"

function Editor({ mode = "light" }: { mode?: ThemeMode }) {
  const [values, setValues] = useState(() => themeValues({ mode }))
  return (
    <>
      <ThemeSettingsSection section={THEME_SECTIONS[0]} values={values} mode={mode} onChange={setValues} open onOpenChange={() => {}} />
      <output data-testid="saved">{JSON.stringify(toSavedTheme(values, mode))}</output>
    </>
  )
}
const saved = () => JSON.parse(screen.getByTestId("saved").textContent)

describe("ThemeSettingsSection", () => {
  it("saves a changed colour, counts it and brings the default back", async () => {
    render(<Editor />)
    expect(screen.getByRole("button", { name: /Main colors.*Default/ })).toBeInTheDocument()
    const input = screen.getByRole("textbox", { name: "Colors: Main color" })
    await userEvent.clear(input)
    await userEvent.type(input, "#0f766e")
    await userEvent.tab()
    expect(saved()).toEqual({ mode: "light", colors: { primary: "#0f766e" } })
    expect(screen.getByText("1 changed")).toBeInTheDocument()
    await userEvent.click(screen.getByRole("button", { name: "Colors: Main color, Back to the default" }))
    expect(saved()).toEqual({ mode: "light" })
    expect(input).toHaveValue("#1e4bc8")
  })

  it("takes a colour from the picker", () => {
    render(<Editor />)
    fireEvent.change(screen.getByLabelText("Colors: Cards, Pick a color"), { target: { value: "#fafafa" } })
    expect(saved().colors).toEqual({ cardBackground: "#fafafa" })
  })

  it("says when something is not a colour", async () => {
    render(<Editor />)
    const input = screen.getByRole("textbox", { name: "Colors: Lines" })
    await userEvent.clear(input)
    await userEvent.type(input, "#12")
    expect(input).toHaveAttribute("aria-invalid", "true")
    expect(screen.getByRole("alert")).toHaveTextContent("Use a color such as")
  })
})

describe("AppPreview", () => {
  it("is a picture with the theme on it, whatever the page around it has", () => {
    const { container } = render(<AppPreview theme={{ mode: "dark", colors: { primary: "#ff8800" } }} label="Preview" />)
    expect(screen.getByRole("img", { name: "Preview" })).toBeInTheDocument()
    const scope = container.querySelector<HTMLElement>('[data-slot="theme-scope"]')!
    expect(scope).toHaveClass("dark")
    expect(scope).toHaveAttribute("inert")
    expect(scope.style.getPropertyValue("--primary")).toBe("#ff8800")
    expect(document.documentElement.style.getPropertyValue("--primary")).toBe("")
  })
})
