import type { ChangeEvent } from "react"

/**
 * What a number box holds as a form value: the typed number, or `undefined`
 * when it is empty or not a number (UIX-294). Never a stand-in such as 0 or 1,
 * so the schema's "required" rule can refuse a cleared field instead of the
 * form saving a value nobody typed.
 */
export function parseNumberInput(raw: string): number | undefined {
  if (raw.trim() === "") return undefined
  const n = Number(raw)
  return Number.isNaN(n) ? undefined : n
}

/** The text a number box shows for a form value (empty when there is none). */
export function numberInputText(value: number | null | undefined): string {
  return value == null || Number.isNaN(value) ? "" : String(value)
}

/**
 * `value` / `onChange` props for a controlled `type="number"` field that keeps
 * what was typed: `<FormInputField type="number" {...numberFieldProps(v, set)} />`.
 */
export function numberFieldProps(
  value: number | null | undefined,
  onValueChange: (value: number | undefined) => void,
) {
  return {
    value: numberInputText(value),
    onChange: (e: ChangeEvent<HTMLInputElement>) => onValueChange(parseNumberInput(e.target.value)),
  }
}
