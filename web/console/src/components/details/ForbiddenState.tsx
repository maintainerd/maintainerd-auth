import { ShieldAlert } from "lucide-react"
import { useNavigate } from "react-router-dom"
import { Button } from "@/components/ui/button"
import { StatusMessage } from "@/components/feedback/StatusMessage"

/**
 * In-shell state for a page the caller's permissions do not allow (UIX-009).
 * The backend refuses the requests anyway; this says so before the page loads.
 */
export function ForbiddenState() {
  const navigate = useNavigate()
  return (
    <StatusMessage
      alert
      variant="shell"
      icon={ShieldAlert}
      tone="warning"
      title="You don't have access"
      description="Your role does not allow this page. Ask an administrator if you need it."
    >
      <Button variant="outline" onClick={() => navigate("/dashboard")}>
        Back to dashboard
      </Button>
    </StatusMessage>
  )
}
