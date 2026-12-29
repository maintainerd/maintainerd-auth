import { readdirSync, readFileSync } from "node:fs"
import { join, resolve } from "node:path"
import { afterEach, describe, expect, it } from "vitest"

import { THEME_SETTINGS } from "./settings"
import {
  applyTheme,
  changedSettings,
  mixColors,
  savedThemeFromMetadata,
  setThemeMode,
  setThemeValue,
  themeDefaults,
  themeMode,
  themeValues,
  themeVariables,
  toSavedTheme,
  withoutTheme,
} from "./theme"

const STYLES = join(resolve(process.cwd()), "..", "node_modules", "@maintainerd", "maintainerd-ui", "dist", "styles")
const read = (...path: string[]) => readFileSync(join(STYLES, ...path), "utf8").replace(/\/\*[\s\S]*?\*\//g, "")
const declared = (css: string) => Object.fromEntries([...css.matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]))

const brand = readdirSync(join(STYLES, "brand")).map((file) => read("brand", file)).join("\n")

/** The default the stylesheet paints for a --md-* name. */
function cssDefault(name: string): string | undefined {
  const start = brand.indexOf(`var(${name},`)
  if (start < 0) return undefined
  let depth = 0
  for (let i = start + 3; i < brand.length; i += 1) {
    if (brand[i] === "(") depth += 1
    if (brand[i] === ")") depth -= 1
    if (depth === 0) return brand.slice(start + name.length + 5, i).trim()
  }
  return undefined
}

function painted(value: string, palette: Record<string, string>): string {
  const reference = value.match(/^var\((--[a-z0-9-]+)(?:, (.+))?\)$/)
  if (reference) return painted(palette[reference[1]] ?? reference[2], palette)
  const sum = value.match(/^calc\((.+) \+ (\d+)px\)$/)
  if (sum) return `${Number.parseInt(painted(sum[1], palette), 10) + Number(sum[2])}px`
  const mix = value.match(/^color-mix\(in srgb, (\S+) (\d+)%, (\S+)\)$/)
  return mix ? mixColors(painted(mix[1], palette), painted(mix[3], palette), Number(mix[2]) / 100) : value.toLowerCase()
}

describe.each(["light", "dark"] as const)("the %s defaults are the ones of the stylesheet", (mode) => {
  const palette = {
    ...declared(read("tokens", "tailwind-theme.css")),
    ...declared(read("tokens", "palette.css")),
    ...(mode === "dark" ? declared(read("tokens", "palette-dark.css")) : {}),
  }
  const defaults = themeDefaults({}, mode)

  const cases = THEME_SETTINGS.filter(({ id }) => !id.endsWith(".size")).flatMap(({ id }) => {
    const path = id.split(".")
    const saved: Record<string, unknown> = {}
    path.slice(0, -1).reduce((at, key) => (at[key] = {}) as Record<string, unknown>, saved)[path[path.length - 1]] = "#010203"
    return Object.keys(themeVariables(saved)).flatMap((name) => {
      const value = palette[name] ?? cssDefault(name)
      return value === undefined || name.endsWith("primary-foreground") ? [] : [[id, name, value] as const]
    })
  })

  it("knows the stylesheet's name for nearly every setting", () => {
    expect(cases.length).toBeGreaterThan(220)
  })

  it.each(cases)("%s (%s)", (id, _name, value) => {
    expect(defaults[id].toLowerCase()).toBe(painted(value, palette))
  })
})

describe("a saved theme", () => {
  it("holds nothing but the mode while nothing was changed", () => {
    expect(toSavedTheme(themeValues({}), "light")).toEqual({ mode: "light" })
    expect(themeVariables({ mode: "light" })).toEqual({})
  })

  it("holds one value after one change, and the parts that follow move along", () => {
    const values = setThemeValue(themeValues({}), "light", "colors.primary", "#0f766e")
    expect(values["components.primaryButton.background"]).toBe("#0f766e")
    expect(values["components.primaryButton.hoverColor"]).toBe(mixColors("#0f766e", "#000000", 0.84))
    expect(toSavedTheme(values, "light")).toEqual({ mode: "light", colors: { primary: "#0f766e" } })
  })

  it("keeps a part that was changed itself", () => {
    let values = setThemeValue(themeValues({}), "light", "components.primaryButton.background", "#222222")
    values = setThemeValue(values, "light", "colors.primary", "#0f766e")
    expect(values["components.primaryButton.background"]).toBe("#222222")
    expect(values["components.switch.background"]).toBe("#0f766e")
  })

  it("goes back to the default with an empty value", () => {
    let values = setThemeValue(themeValues({}), "light", "colors.primary", "#0f766e")
    values = setThemeValue(values, "light", "colors.primary", "")
    expect(changedSettings(values, "light")).toEqual([])
    expect(values).toEqual(themeValues({}))
  })

  it("changes to dark and keeps what was changed", () => {
    const light = setThemeValue(themeValues({}), "light", "components.card.borderRadius", "20px")
    const dark = setThemeMode(light, "light", "dark")
    expect(dark["colors.cardBackground"]).toBe(themeValues({ mode: "dark" })["colors.cardBackground"])
    expect(toSavedTheme(dark, "dark")).toEqual({ mode: "dark", components: { card: { borderRadius: "20px" } } })
  })

  it("reads what it saved", () => {
    const saved = { mode: "dark" as const, colors: { primary: "#ff8800" }, components: { badges: { positive: { dotColor: "#00ff00" } } } }
    expect(toSavedTheme(themeValues(saved), "dark")).toEqual(saved)
  })

  it("is dark when it only says so with a dark page colour", () => {
    expect(themeMode({ colors: { appBackground: "#0b0b0b" } })).toBe("dark")
    expect(themeMode(null)).toBe("light")
  })
})

describe("themeVariables", () => {
  it("has a value for every setting, never the name of the setting it follows", () => {
    for (const mode of ["light", "dark"] as const) {
      const values = themeValues({ mode })
      expect(Object.values(values).filter((value) => value in values)).toEqual([])
    }
  })

  it("takes a blank value for no value", () => {
    expect(themeValues({ colors: { primary: "  " } })).toEqual(themeValues(null))
    expect(changedSettings({ ...themeValues(null), "colors.primary": " " }, "light")).not.toContain("colors.primary")
  })

  it("makes what follows from a short hex colour, and leaves one it cannot mix as it is", () => {
    const long = (values: Record<string, string>) => Object.values(values).map((value) => (value === "#f80" ? "#ff8800" : value))
    expect(long(themeValues({ colors: { primary: "#f80" } }))).toEqual(long(themeValues({ colors: { primary: "#ff8800" } })))
    const named = themeValues({ colors: { primary: "teal" } })
    expect(Object.values(named).filter((value) => value === "teal").length).toBeGreaterThan(1)
    expect(themeValues({ mode: "dark", colors: { primary: "teal" } })["colors.primary"]).toBe("teal")
  })

  it("picks a readable text for the main colour", () => {
    expect(themeVariables({ colors: { primary: "#ffee00" } })["--primary-foreground"]).toBe("#0f172a")
    expect(themeVariables({ colors: { primary: "#123456" } })["--primary-foreground"]).toBe("#ffffff")
  })

  it("sets a badge colour on every status of its tone, and a size as measures", () => {
    const variables = themeVariables({ components: { badges: { negative: { dotColor: "#ff0000" } }, switch: { size: "lg" } } })
    expect(variables["--md-status-blocked-dot"]).toBe("#ff0000")
    expect(variables["--md-status-revoked-dot"]).toBe("#ff0000")
    expect(variables["--md-switch-width"]).toBe("2.375rem")
  })

  it("sets the measures of a badge and of a button, and nothing for a size it does not know", () => {
    const variables = themeVariables({ components: { badges: { negative: { size: "lg" } }, primaryButton: { size: "sm" }, input: { size: "huge" } } })
    expect(variables["--md-status-blocked-padding-x"]).toBe("0.75rem")
    expect(variables["--md-status-blocked-dot-size"]).toBe("0.5rem")
    expect(Object.entries(variables).filter(([name]) => name.endsWith("-height")).map(([, value]) => value)).toEqual(["2.25rem"])
    expect(Object.keys(variables).some((name) => name.includes("input"))).toBe(false)
  })

  it("gives the edge of inputs and the colour of deleting to everything that shares them", () => {
    const variables = themeVariables({ components: { input: { borderColor: "#c0c8d4" }, destructiveButton: { background: "#b42318" }, card: { background: "12px" } } })
    expect(variables["--input"]).toBe("#c0c8d4")
    expect(variables["--destructive"]).toBe("#b42318")
    expect(Object.values(variables)).not.toContain("12px")
  })

  it("leaves out what could load a file or end the rule", () => {
    expect(themeVariables({ colors: { primary: "url(https://x.test/a)", border: "red; } body { display: none" }, font: { family: "x; y" } })).toEqual({})
  })
})

describe("applyTheme", () => {
  const root = document.documentElement
  afterEach(() => applyTheme(null))

  it("changes from one theme to the next and back to the library's own look", () => {
    applyTheme({ colors: { primary: "#0f766e" } })
    expect(root.style.getPropertyValue("--primary")).toBe("#0f766e")
    applyTheme({ mode: "dark", colors: { border: "#333333" } })
    expect(root.style.getPropertyValue("--primary")).toBe("")
    expect(root).toHaveClass("dark")
    applyTheme(null)
    expect(root.style.getPropertyValue("--border")).toBe("")
    expect(root).not.toHaveClass("dark")
  })
})

describe("savedThemeFromMetadata", () => {
  it("takes the look out of a theme's metadata, also from the first flat form", () => {
    const metadata = { layout: "centered", mode: "dark", colors: { border: "#222222" }, "color.primary": "#ff8800" }
    expect(savedThemeFromMetadata(metadata)).toEqual({ mode: "dark", colors: { primary: "#ff8800", border: "#222222" } })
    expect(savedThemeFromMetadata(JSON.stringify(metadata))).toEqual(savedThemeFromMetadata(metadata))
    for (const nothing of ["nonsense", "[1]", null, undefined]) expect(savedThemeFromMetadata(nothing)).toEqual({})
    expect(withoutTheme(metadata)).toEqual({ layout: "centered" })
  })
})
