import { Badge } from "@/components/ui/badge"

/** Marks a client that registered itself through RFC 7591 dynamic registration (UIX-021). */
export function DcrBadge({ registeredVia }: { registeredVia?: string }) {
  if (registeredVia !== "dcr") return null
  return (
    <Badge variant="outline" className="text-xs" title="Registered itself through dynamic client registration (RFC 7591)">
      Self-registered
    </Badge>
  )
}
