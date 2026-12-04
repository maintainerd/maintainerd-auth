import { ExternalLink } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { CopyableCode } from "@/components/inputs"

interface TenantUrlsProps {
  consoleUrl?: string | null
  identityUrl?: string | null
}

/**
 * A tenant's console and login (hosted identity) URLs, with copy and "open in
 * a new tab". This is how root IT reaches another tenant: through its details,
 * not a console-wide switcher (UIX-099). Signing in there is a separate session
 * on that tenant's host, by design.
 */
export function TenantUrls({ consoleUrl, identityUrl }: TenantUrlsProps) {
  if (!consoleUrl && !identityUrl) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Access URLs</CardTitle>
        <CardDescription>Where this tenant's administrators and users sign in.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {consoleUrl && (
          <div className="space-y-1">
            <Label>Console URL</Label>
            <div className="flex items-center gap-2">
              <CopyableCode value={consoleUrl} label="Console URL" variant="block" className="flex-1" />
              <Button asChild variant="outline" size="sm">
                <a href={consoleUrl} target="_blank" rel="noopener noreferrer">
                  Open console
                  <ExternalLink className="ml-2 size-3.5" />
                </a>
              </Button>
            </div>
          </div>
        )}
        {identityUrl && (
          <div className="space-y-1">
            <Label>Login URL</Label>
            <CopyableCode value={identityUrl} label="Login URL" variant="block" />
          </div>
        )}
      </CardContent>
    </Card>
  )
}
