import { Suspense, type CSSProperties } from "react"
import { Outlet, useLocation } from "react-router-dom"
import { useCanAccess } from "@/hooks/useAccess"
import { ForbiddenState } from "@/components/details/ForbiddenState"
import { AppSidebar } from "@/components/sidebar/AppSideBar"
import { AppTopNav } from "@/components/navigation/AppTopNav"
import { SidebarProvider, SidebarInset } from "@/components/ui/sidebar"
import { RouteProgress } from "@/components/ui/route-progress"
import { StepUpProvider } from "@/components/stepup/StepUpProvider"
import ErrorBoundary from "@/components/ErrorBoundary"
import { cn } from "@/lib/utils"

interface PrivateLayoutProps {
  fullWidth?: boolean
}

// Access gating (auth, registration completeness, tenant isolation) is handled
// centrally by AppBootstrap → RouteGuard; this layout only renders the chrome.
// It also mounts the step-up dialog, which only a signed-in admin can need.
//
// Chrome: the brand bar spans the full app, while the sidebar and content sit
// beneath it on the same calm canvas color as the login side-panel template.
export function PrivateLayout({ fullWidth = false }: PrivateLayoutProps) {
  const { pathname } = useLocation()
  const canAccess = useCanAccess()
  return (
    <StepUpProvider>
    <div className="min-h-svh bg-background">
      <SidebarProvider style={{ "--sidebar-width": "17rem" } as CSSProperties}>
        <AppTopNav />
        <AppSidebar variant="sidebar" />
        <SidebarInset className="min-w-0 bg-background pt-14">
          <main
            className={cn(
              "flex-1 px-4 py-6 sm:px-6 sm:py-8",
              !fullWidth && "w-full max-w-6xl mx-auto",
            )}
          >
            {/* A page that crashes, or whose chunk is gone after a deploy, keeps the shell (UIX-013). */}
            <ErrorBoundary variant="shell" resetKey={pathname}>
            {/* Route tier (UIX-208): a lazy page keeps the shell and shows a bar under the top panel. */}
            <Suspense fallback={<RouteProgress className="fixed inset-x-0 top-14 z-40" />}>
              {/* A page the caller may not open shows the forbidden state, inside the shell (UIX-009). */}
            {canAccess(pathname) ? <Outlet /> : <ForbiddenState />}
            </Suspense>
            </ErrorBoundary>
          </main>
        </SidebarInset>
      </SidebarProvider>
    </div>
    </StepUpProvider>
  )
}
