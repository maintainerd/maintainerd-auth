/**
 * UIX-210 drift guard. Until identity consumes @maintainerd/maintainerd-ui from npm it
 * carries copies of the library's palette and primitives (its brand layer is
 * still a fork under data-identity-theme). This test fails when a copy drifts.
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

/** The `--name: value` declarations of the first block opened by `header`. */
function declarations(css: string, header: string): Record<string, string> {
  const start = css.indexOf(`${header} {`)
  if (start < 0) return {}
  const body = css.slice(start, css.indexOf("\n}", start)).replace(/\/\*[\s\S]*?\*\//g, "")
  return Object.fromEntries([...body.matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]))
}

describe.skipIf(!LIB)("identity copies match @maintainerd/maintainerd-ui", () => {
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

  it("palette and Tailwind bridge in index.css", () => {
    const app = read(join(APP, "index.css"))
    expect(declarations(app, ":root")).toEqual(declarations(read(lib("styles", "tokens", "palette.css")), ":root"))
    expect(declarations(app, ".dark")).toEqual(declarations(read(lib("styles", "tokens", "palette-dark.css")), ".dark"))
    expect(declarations(app, "@theme inline")).toEqual(
      declarations(read(lib("styles", "tokens", "tailwind-theme.css")), "@theme inline"),
    )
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
