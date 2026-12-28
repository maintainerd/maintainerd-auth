import { Suspense, type CSSProperties } from "react"
import { Outlet, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import { useFreshRights } from "@/hooks/useFreshRights"
import { useRestoreFocusAfterDialog } from "@/hooks/useRestoreFocusAfterDialog"
import { ForbiddenState } from "@/components/details/ForbiddenState"
import { AppSidebar } from "@/components/sidebar/AppSideBar"
import { AppTopNav } from "@/components/navigation/AppTopNav"
import { SidebarProvider, cn, RouteProgress } from "@maintainerd/maintainerd-ui"
import { CONTENT_ID, SkipLink } from "@maintainerd/auth-platform/components/SkipLink"
import { StepUpProvider } from "@/components/stepup/StepUpProvider"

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
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const canAccess = useCanAccess()
  // A dialog opened from state returns focus to its opener when it closes (UIX-236).
  useRestoreFocusAfterDialog()
  useFreshRights()
  return (
    <StepUpProvider>
    <div className="min-h-svh bg-background">
      {/* On a tablet the menu starts closed: beside it a list has no room (UIX-345). */}
      <SidebarProvider defaultOpen={window.innerWidth >= 1024} style={{ "--sidebar-width": "17rem" } as CSSProperties}>
        <SkipLink>{t("common.a11y.skipToContent")}</SkipLink>
        <AppTopNav />
        <AppSidebar variant="sidebar" />
        {/* Not the package's SidebarInset: that is a <main> around ours (UIX-341). */}
        <div data-slot="sidebar-inset" className="relative flex w-full min-w-0 flex-1 flex-col bg-background pt-14">
          <main
            id={CONTENT_ID}
            tabIndex={-1}
            className={cn(
              "flex-1 px-4 py-6 sm:px-6 sm:py-8",
              !fullWidth && "w-full max-w-6xl mx-auto",
            )}
          >
            {/* A page that crashes, or whose chunk is gone after a deploy, keeps the shell:
                the shell's error element renders in this outlet (UIX-011, UIX-013). */}
            {/* Route tier (UIX-208): a lazy page keeps the shell and shows a bar under the top panel. */}
            <Suspense fallback={<RouteProgress label={t("common.status.loadingPage")} className="fixed inset-x-0 top-14 z-40" />}>
              {/* A page the caller may not open shows the forbidden state, inside the shell (UIX-009). */}
            {canAccess(pathname) ? <Outlet /> : <ForbiddenState />}
            </Suspense>
          </main>
        </div>
      </SidebarProvider>
    </div>
    </StepUpProvider>
  )
}
