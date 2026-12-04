import { ShieldAlert } from "lucide-react"
import { useNavigate } from "react-router-dom"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"

/**
 * In-shell state for a page the caller's permissions do not allow (UIX-009).
 * The backend refuses the requests anyway; this says so before the page loads.
 */
export function ForbiddenState() {
  const navigate = useNavigate()
  return (
    <Card role="alert">
      <CardContent className="flex flex-col items-center justify-center gap-4 py-12 text-center">
        <div className="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
          <ShieldAlert className="size-6" />
        </div>
        <div className="space-y-1">
          <h2 className="text-lg font-semibold">You don't have access</h2>
          <p className="text-sm text-muted-foreground">
            Your role does not allow this page. Ask an administrator if you need it.
          </p>
        </div>
        <Button variant="outline" onClick={() => navigate("/dashboard")}>
          Back to dashboard
        </Button>
      </CardContent>
    </Card>
  )
}
