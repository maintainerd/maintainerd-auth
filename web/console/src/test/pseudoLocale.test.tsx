/**
 * Pseudo-locale smoke test of the shell (UIX-018): with every catalog message
 * accented, any plain ASCII letter left on screen is copy that bypassed t().
 */
import type { ReactNode } from "react"
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest"
import { screen } from "@testing-library/react"
import { Route, Routes } from "react-router-dom"
import i18n from "@/i18n"
import { renderWithProviders } from "@/test/utils"
import { switchToPseudoLocale, untranslatedText } from "@maintainerd/auth-platform/test/pseudo"
import { en } from "@/i18n/locales/en"
import { PrivateLayout } from "@/components/layout/PrivateLayout"
import AppLoadingScreen from "@/components/layout/AppLoadingScreen"
import { RouteErrorBoundary } from "@/components/ErrorBoundary"
import NotFoundPage from "@/pages/not-found/NotFoundPage"
import NoAccessPage from "@/pages/no-access/NoAccessPage"
import ServiceUnavailablePage from "@/pages/service-unavailable/ServiceUnavailablePage"
import TenantUnavailablePage from "@/pages/tenant-unavailable/TenantUnavailablePage"

vi.mock("@/components/navigation/FeatureSearch", () => ({ FeatureSearch: () => null }))

// The test tenant's name ("System") is data, not copy.
const tenantName = /\bSystem\b/

function Crash(): never {
  throw new Error("boom")
}

function inShell(page: ReactNode) {
  return (
    <Routes>
      <Route element={<PrivateLayout />}>
        <Route path="*" element={page} />
      </Route>
    </Routes>
  )
}

const untranslated = () => untranslatedText().filter((text) => !tenantName.test(text))

describe("console shell in a pseudo-locale", () => {
  beforeAll(() => switchToPseudoLocale(en))
  afterAll(() => i18n.changeLanguage("en-US"))

  it.each([
    ["sidebar, top bar and 404 inside the shell", () => inShell(<NotFoundPage />)],
    ["no access", () => <NoAccessPage />],
    ["service unavailable", () => <ServiceUnavailablePage />],
    ["tenant unavailable", () => <TenantUnavailablePage code="maintenance_mode" />],
  ])("%s has no untranslated text", (_name, ui) => {
    vi.spyOn(console, "error").mockImplementation(() => {})
    renderWithProviders(ui(), { route: "/dashboard" })
    expect(untranslated()).toEqual([])
  })

  it("the error page has no untranslated text", () => {
    vi.spyOn(console, "error").mockImplementation(() => {})
    renderWithProviders(<Crash />, { route: "/dashboard", errorElement: <RouteErrorBoundary /> })
    expect(untranslated()).toEqual([])
  })

  it("the loading splash has no untranslated text", async () => {
    renderWithProviders(<AppLoadingScreen />)
    await screen.findByRole("status")
    await new Promise((resolve) => setTimeout(resolve, 200))
    expect(untranslated()).toEqual([])
  })
})
