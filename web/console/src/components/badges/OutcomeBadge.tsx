import { StatusBadge } from "./StatusBadge"

/** How it went, or how serious it is, in the tones of the status pills. */
const TONE: Record<string, string> = {
  success: "active",
  failure: "blocked",
  partial: "pending",
  info: "inactive",
  warn: "pending",
  critical: "blocked",
}

/** The outcome, result or severity of a log entry: a pill with a dot, like every status (UIX-374). */
export function OutcomeBadge({ value }: { value: string }) {
  return <StatusBadge status={TONE[value.toLowerCase()] ?? "inactive"} label={value} className="capitalize" />
}
