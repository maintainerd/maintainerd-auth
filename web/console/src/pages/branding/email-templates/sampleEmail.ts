/** What the pieces of a template stand for while there is no real recipient. */
const SAMPLES: Record<string, string> = {
  OTP: "482 915",
  Code: "482 915",
  Name: "Ana Reyes",
  Minutes: "10",
}

/** A link in a preview goes nowhere. */
const LINK = /(URL|Url|Link)$/

/**
 * Fills a template with sample values, so it reads the way a person gets it.
 * It knows `{{.Name}}` and `{{if .Name}}…{{else}}…{{end}}`, which is what the
 * templates use; anything else stays visible, as the author wrote it.
 */
export function fillWithSamples(template: string, values: Record<string, string>): string {
  const sample = (name: string): string | undefined =>
    name in values ? values[name] : (SAMPLES[name] ?? (LINK.test(name) ? "#" : undefined))

  return template
    .replace(/{{\s*if\s+\.(\w+)\s*}}([\s\S]*?)(?:{{\s*else\s*}}([\s\S]*?))?{{\s*end\s*}}/g, (_, name: string, then: string, otherwise = "") =>
      sample(name) ? then : otherwise)
    .replace(/{{\s*\.(\w+)\s*}}/g, (whole, name: string) => sample(name) ?? whole)
}
