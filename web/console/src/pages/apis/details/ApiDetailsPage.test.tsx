import { describe, it, expect, vi, beforeEach } from "vitest"
import { screen } from "@testing-library/react"
import { renderWithProviders } from "@/test/utils"
import ApiDetailsPage from "./ApiDetailsPage"
import type { Api } from "@/services/api/api/types"

const { useApiMock, navigateMock } = vi.hoisted(() => ({
  useApiMock: vi.fn(),
  navigateMock: vi.fn(),
}))

vi.mock("react-router-dom", async (importOriginal: () => Promise<typeof import("react-router-dom")>) => {
  const actual = await importOriginal()
  return {
    ...actual,
    useParams: () => ({ apiId: "a1" }),
    useNavigate: () => navigateMock,
  }
})

vi.mock("@/hooks/useApis", () => ({
  useApi: (...args: unknown[]) => useApiMock(...args),
}))

vi.mock("./components", () => ({
  ApiHeader: ({ api }: { api: Api }) => <div data-testid="api-header">{api.display_name}</div>,
  ApiIdentity: () => <div data-testid="api-identity" />,
  ApiPermissionsTab: () => <div data-testid="permissions-tab" />,
}))

function makeApi(overrides: Partial<Api> = {}): Api {
  return {
    api_id: "a1", name: "billing-api", display_name: "Billing API",
    description: "Invoices", identifier: "https://api.example.com/billing",
    service: {
      service_id: "s1", name: "billing-service", display_name: "Billing Service",
      description: "", version: "1.0.0", status: "active", is_system: false,
      api_count: 0, policy_count: 0, created_at: "", updated_at: "",
    },
    status: "active", is_system: false, created_at: "", updated_at: "", ...overrides,
  }
}

describe("ApiDetailsPage", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    useApiMock.mockReturnValue({ data: undefined, isLoading: false })
  })

  it("renders the loading state", () => {
    useApiMock.mockReturnValue({ data: undefined, isLoading: true })
    const { container } = renderWithProviders(<ApiDetailsPage />)
    expect(container.querySelector(".animate-pulse")).toBeTruthy()
  })

  it("renders the not-found state", () => {
    useApiMock.mockReturnValue({ data: undefined, isLoading: false, isError: true })
    renderWithProviders(<ApiDetailsPage />)
    expect(screen.getByText("API not found")).toBeInTheDocument()
  })

  it("renders the API header with display name", () => {
    useApiMock.mockReturnValue({ data: makeApi(), isLoading: false })
    renderWithProviders(<ApiDetailsPage />)
    expect(screen.getByTestId("api-header")).toHaveTextContent("Billing API")
  })

  it("shows its address and its permissions on one page", () => {
    useApiMock.mockReturnValue({ data: makeApi(), isLoading: false })
    renderWithProviders(<ApiDetailsPage />)
    expect(screen.getByTestId("api-identity")).toBeInTheDocument()
    expect(screen.getByTestId("permissions-tab")).toBeInTheDocument()
    expect(screen.queryByRole("tab")).not.toBeInTheDocument()
  })
})
