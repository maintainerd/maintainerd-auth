/**
 * UIX-210 drift guard. Until the console consumes @maintainerd/maintainerd-ui from npm it
 * carries copies of the library's palette, brand CSS and primitives. This test
 * fails when a copy drifts from the library source.
 *
 * The library is found through MAINTAINERD_UI_DIR, or as a `maintainerd-ui`
 * sibling of any ancestor directory (the workspace layout). Where it is absent
 * (the auth repo's own CI, the Docker build) the suite is skipped.
 */
import { existsSync, readFileSync, readdirSync } from "node:fs"
import { dirname, join, resolve } from "node:path"
import { describe, expect, it } from "vitest"

function findLibrary(): string | undefined {
  const fromEnv = process.env.MAINTAINERD_UI_DIR
  if (fromEnv) return resolve(fromEnv)
  for (let dir = resolve(process.cwd()); dir !== dirname(dir); dir = dirname(dir)) {
    const candidate = join(dir, "maintainerd-ui")
    if (existsSync(join(candidate, "src", "styles", "tokens", "palette.css"))) return candidate
  }
  return undefined
}

const LIB = findLibrary()
const APP = resolve(process.cwd(), "src")

const read = (path: string) => readFileSync(path, "utf8")
// Import paths differ by design (`@/lib/utils` vs `../../lib/utils`).
const withoutImports = (src: string) =>
  src.replace(/^import\s[\s\S]*?(?:from\s+)?["'][^"']+["'];?\n/gm, "")
// Comments and blank lines are not part of the contract.
const cssRules = (css: string) =>
  css
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .split("\n")
    .filter((line) => line.trim() !== "" && !line.startsWith("@import"))
    .join("\n")

describe.skipIf(!LIB)("console copies match @maintainerd/maintainerd-ui", () => {
  const lib = (...p: string[]) => join(LIB!, "src", ...p)

  it("primitives in src/components/ui", () => {
    const files = readdirSync(join(APP, "components", "ui")).filter((f) => f.endsWith(".tsx"))
    for (const file of files) {
      expect(withoutImports(read(join(APP, "components", "ui", file))), file).toBe(
        withoutImports(read(lib("components", "ui", file))),
      )
    }
  })

  it("field scaffold", () => {
    expect(withoutImports(read(join(APP, "components", "form", "fieldControl.ts")))).toBe(
      withoutImports(read(lib("field", "field-control.ts"))),
    )
    expect(withoutImports(read(join(APP, "components", "form", "FieldShell.tsx")))).toBe(
      withoutImports(read(lib("field", "field-shell.tsx"))),
    )
  })

  it("palette, Tailwind bridge and base styles in index.css", () => {
    const parts = ["tokens/tailwind-theme.css", "tokens/palette.css", "tokens/palette-dark.css", "base/globals.css", "base/browser.css"]
    const expected = parts.map((p) => cssRules(read(lib("styles", p)))).join("\n")
    expect(cssRules(read(join(APP, "index.css")))).toBe(expected)
  })

  it("brand layer in styles/console-theme.css", () => {
    const order = [...read(lib("styles", "brand", "index.css")).matchAll(/@import\s+"\.\/([^"]+)"/g)].map((m) => m[1])
    const expected = order.map((f) => cssRules(read(lib("styles", "brand", f)))).join("\n")
    expect(cssRules(read(join(APP, "styles", "console-theme.css")))).toBe(expected)
  })

  it("contrast helper", () => {
    expect(read(join(APP, "lib", "contrast.ts"))).toBe(read(lib("lib", "contrast.ts")))
  })

  it("toaster configuration", () => {
    expect(read(join(APP, "lib", "toaster.ts"))).toBe(read(lib("lib", "toaster.ts")))
  })

  it("toast styles", () => {
    expect(read(join(APP, "styles", "toast.css"))).toBe(read(lib("styles", "toast.css")))
  })
})
