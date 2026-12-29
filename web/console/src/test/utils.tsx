import type { ReactElement } from "react"
import { render } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { createMemoryRouter, RouterProvider } from "react-router-dom"
import { ACCESS_PERMISSIONS } from "@/lib/access"
import { http, HttpResponse } from "msw"
import { routes } from "@/app/routes"
import { bootKeys, type TenantBoot } from "@/app/boot"
import type { AccountEntity } from "@/services/api/auth/types"
import type { TenantBootstrapTenant } from "@/services/api/tenants/types"
import { server } from "./msw"

export interface TestSession {
  /** The caller's permissions (defaults to every permission the console checks). */
  permissions?: readonly string[]
  /** Whether the host is the root tenant's console. */
  isRootTenant?: boolean
  userId?: string
}

/**
 * Seeds the boot queries (app/boot.ts) as a finished boot would leave them. By
 * default the caller is a full admin on the root tenant, so pages render every
 * action; pass `permissions` / `isRootTenant` to test the gating (UIX-009).
 */
function seedBoot(queryClient: QueryClient, { permissions = ACCESS_PERMISSIONS, isRootTenant = true, userId = "u-test" }: TestSession) {
  // The boot results never go stale and are never collected, as in the app.
  for (const key of [bootKeys.tenant, bootKeys.session]) {
    queryClient.setQueryDefaults(key, { staleTime: Infinity, gcTime: Infinity })
  }
  const tenant: TenantBoot = {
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
    surface: null,
    identityUrl: null,
    issuer: null,
    consoleUrl: null,
    consoleClient: null,
    error: null,
    setupRoute: null,
    unavailableCode: null,
    unknownHost: false,
  }
  queryClient.setQueryData(bootKeys.tenant, tenant)
  queryClient.setQueryData(bootKeys.session, { user_id: userId, permissions: [...permissions] } as AccountEntity)
}

/**
 * A QueryClient with retries/logging disabled for deterministic tests, holding
 * a booted session (see TestSession). Pass `null` for a client with no boot
 * results, as on first load.
 */
export function createTestQueryClient(session: TestSession | null = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false },
    },
  })
  if (session) seedBoot(queryClient, session)
  return queryClient
}

interface RenderOptions {
  /** Initial URL — provides router params like tenantId / userPoolId. */
  route?: string
  /** Route pattern that `ui` is mounted under. */
  path?: string
  queryClient?: QueryClient
  /** The booted session, when no `queryClient` is given. */
  session?: TestSession
  /** The route's error element, for tests of the error boundaries. */
  errorElement?: ReactElement
}

/**
 * Renders a component inside the providers it depends on:
 * QueryClientProvider + a memory data router with one route (so useParams,
 * useNavigate and the data-router hooks work).
 */
export function renderWithProviders(
  ui: ReactElement,
  { route = "/", path = "/*", session = {}, queryClient = createTestQueryClient(session), errorElement }: RenderOptions = {},
) {
  const router = createMemoryRouter([{ path, element: ui, errorElement }], { initialEntries: [route] })
  return {
    queryClient,
    router,
    ...render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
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
 * Renders the real console: the route table (app/routes.tsx) with its boot
 * gate (AppBootstrap → RouteGuard) over an empty query cache, with the boot requests answered by MSW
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
  const queryClient = createTestQueryClient(null)
  const router = createMemoryRouter(routes, { initialEntries: [route] })
  return {
    queryClient,
    router,
    ...render(
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>,
    ),
  }
}
