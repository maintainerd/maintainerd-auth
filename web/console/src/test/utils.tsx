import type { ReactElement } from "react"
import { render } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { MemoryRouter, Routes, Route } from "react-router-dom"
import { Provider } from "react-redux"
import { configureStore } from "@reduxjs/toolkit"
import { authReducer } from "@/store/auth/reducers"
import { tenantReducer } from "@/store/tenant/reducers"
import { ACCESS_PERMISSIONS } from "@/lib/access"
import { http, HttpResponse } from "msw"
import { AppRoutes } from "@/App"
import { AppBootstrap } from "@/components/auth/AppBootstrap"
import type { AccountEntity } from "@/services/api/auth/types"
import type { TenantBootstrapTenant } from "@/services/api/tenants/types"
import { server } from "./msw"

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

interface RenderAppOptions {
  /** Initial URL. */
  route?: string
  /** The signed-in account, or null for a visitor with no session (401). */
  account?: Partial<AccountEntity> | null
  /** The tenant the host resolves to; `unavailable` makes it suspended. */
  tenant?: Partial<TenantBootstrapTenant> & { unavailable?: boolean }
  /** The account's permissions (defaults to every permission the console checks). */
  permissions?: readonly string[]
}

/**
 * Renders the real console: the boot gate (AppBootstrap → RouteGuard) and the
 * full route table over an empty store, with the boot requests answered by MSW
 * (`setupMswServer()` must run in the calling file). Add handlers for whatever
 * the page under test fetches with `server.use`.
 */
export function renderApp({
  route = "/",
  account = {},
  tenant = {},
  permissions = ACCESS_PERMISSIONS,
}: RenderAppOptions = {}) {
  const { unavailable, ...tenantFields } = tenant
  server.use(
    http.get("*/api/v1/tenant", () =>
      HttpResponse.json({
        success: true,
        data: {
          tenant: { tenant_id: "t-1", name: "system", display_name: "System", description: "", status: "active", is_system: true, ...tenantFields },
          surface: "console",
          identity_url: "https://identity.test",
          console_url: "https://console.test",
        },
      }),
    ),
    http.get("*/api/v1/account", () => {
      // What the backend's tenant-status middleware answers for a suspended tenant.
      if (unavailable) {
        return HttpResponse.json({ success: false, error: "This organization is not available.", code: "tenant_unavailable" }, { status: 403 })
      }
      if (account === null) return HttpResponse.json({ success: false, error: "No valid authentication found" }, { status: 401 })
      return HttpResponse.json({
        success: true,
        data: {
          user_id: "u-1",
          email: "ada@example.com",
          phone: "",
          email_verified: true,
          phone_verified: false,
          profiles: [{ profile_id: "p-1", first_name: "Ada", last_name: "Admin", display_name: "Ada Admin", default: true }],
          roles: ["super-admin"],
          tenant: { tenant_id: "t-1", name: "system", display_name: "System" },
          ...account,
          permissions: [...permissions],
        },
      })
    }),
  )
  const store = configureStore({ reducer: { auth: authReducer, tenant: tenantReducer } })
  return renderWithProviders(
    <AppBootstrap>
      <AppRoutes />
    </AppBootstrap>,
    { route, store: store as ReturnType<typeof createTestStore> },
  )
}
