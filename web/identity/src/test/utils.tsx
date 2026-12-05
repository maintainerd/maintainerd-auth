import type { ReactElement } from "react"
import { render } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { MemoryRouter, Routes, Route } from "react-router-dom"
import { bootKeys } from "@/app/boot"
import type { AccountEntity } from "@/services/api/auth/types"
import type { TenantBootstrap } from "@/services/api/tenants/types"

export interface TestBoot {
  /** The signed-in account, or null for a settled no-session verdict. */
  account?: AccountEntity | null
  /** The host's domain bootstrap. */
  tenant?: TenantBootstrap
}

/**
 * A QueryClient with retries/logging disabled for deterministic tests. `boot`
 * seeds the boot queries (app/boot.ts) as a finished boot would leave them;
 * without it the session is still unknown, as on first load.
 */
export function createTestQueryClient(boot?: TestBoot) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  })
  if (boot) {
    // The boot results never go stale and are never collected, as in the app.
    for (const key of [bootKeys.tenant, bootKeys.session]) {
      queryClient.setQueryDefaults(key, { staleTime: Infinity, gcTime: Infinity })
    }
    if (boot.account !== undefined) queryClient.setQueryData(bootKeys.session, boot.account)
    if (boot.tenant) queryClient.setQueryData(bootKeys.tenant, boot.tenant)
  }
  return queryClient
}

interface RenderOptions {
  /** Initial URL — provides router params like tenantId / userPoolId. */
  route?: string
  /** Route pattern that `ui` is mounted under. */
  path?: string
  queryClient?: QueryClient
}

/**
 * Renders a component inside the providers it depends on:
 * QueryClientProvider + a MemoryRouter route (so useParams/useNavigate work).
 */
export function renderWithProviders(
  ui: ReactElement,
  { route = "/t1", path = "/:tenantId/*", queryClient = createTestQueryClient() }: RenderOptions = {},
) {
  return {
    queryClient,
    ...render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[route]}>
          <Routes>
            <Route path={path} element={ui} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    ),
  }
}
