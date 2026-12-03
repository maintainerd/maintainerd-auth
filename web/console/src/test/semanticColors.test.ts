/**
 * UIX-202 guard: pages and components use the semantic colour tokens
 * (success, warning, destructive, info, and the --md-* chrome), never raw
 * Tailwind hues, which fail AA and ignore the theme and dark mode.
 */
import { readFileSync, readdirSync } from "node:fs"
import { join, resolve } from "node:path"
import { expect, it } from "vitest"

const RAW_HUE =
  /\b(?:bg|text|border|ring|from|to|fill|stroke|divide|outline|decoration|placeholder)-(?:red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|slate|gray|zinc|neutral|stone)-\d/

it("no raw Tailwind hue classes outside components/ui", () => {
  const src = resolve(process.cwd(), "src")
  const offenders = readdirSync(src, { recursive: true, encoding: "utf8" })
    .filter((path) => /^(pages|components)\//.test(path) && !path.startsWith("components/ui/"))
    .filter((path) => /\.tsx?$/.test(path) && !/\.test\.tsx?$/.test(path))
    .flatMap((path) =>
      readFileSync(join(src, path), "utf8")
        .split("\n")
        .map((line, i) => (RAW_HUE.test(line) ? `${path}:${i + 1}` : ""))
        .filter(Boolean),
    )
  expect(offenders).toEqual([])
})
