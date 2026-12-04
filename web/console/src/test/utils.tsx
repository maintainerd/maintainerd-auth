import type { ReactElement } from "react"
import { render } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { MemoryRouter, Routes, Route } from "react-router-dom"
import { Provider } from "react-redux"
import { configureStore } from "@reduxjs/toolkit"
import { authReducer } from "@/store/auth/reducers"
import { tenantReducer } from "@/store/tenant/reducers"
import { ACCESS_PERMISSIONS } from "@/lib/access"

/**
 * A Redux store for tests. By default the caller is a full admin on the root
 * tenant, so pages render every action; pass `permissions` / `isRootTenant` to
 * test the gating (UIX-009).
 */
export function createTestStore({
  permissions = ACCESS_PERMISSIONS,
  isRootTenant = true,
  userId,
}: { permissions?: readonly string[]; isRootTenant?: boolean; userId?: string } = {}) {
  const store = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } })
  const state = store.getState()
  return configureStore({
    reducer: { auth: authReducer, tenant: tenantReducer },
    preloadedState: {
      auth: {
        ...state.auth,
        permissions: [...permissions],
        account: userId ? ({ ...state.auth.account, user_id: userId } as typeof state.auth.account) : state.auth.account,
      },
      tenant: {
        ...state.tenant,
        currentTenant: {
          tenant_id: "t-test",
          name: isRootTenant ? "system" : "acme",
          display_name: isRootTenant ? "System" : "Acme",
          description: "",
          status: "active" as const,
          is_system: isRootTenant,
          created_at: "",
          updated_at: "",
        },
      },
    },
  })
}

/** A QueryClient with retries/logging disabled for deterministic tests. */
export function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  })
}

interface RenderOptions {
  /** Initial URL — provides router params like tenantId / userPoolId. */
  route?: string
  /** Route pattern that `ui` is mounted under. */
  path?: string
  queryClient?: QueryClient
  store?: ReturnType<typeof createTestStore>
}

/**
 * Renders a component inside the providers it depends on:
 * QueryClientProvider + a MemoryRouter route (so useParams/useNavigate work).
 */
export function renderWithProviders(
  ui: ReactElement,
  { route = "/", path = "/*", queryClient = createTestQueryClient(), store = createTestStore() }: RenderOptions = {},
) {
  return {
    queryClient,
    ...render(
      <Provider store={store}>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[route]}>
          <Routes>
            <Route path={path} element={ui} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
      </Provider>,
    ),
  }
}
