import { describe, it, expect, vi, beforeEach } from "vitest"
import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { useParams } from "react-router-dom"
import { renderWithProviders } from "@/test/utils"
import {
  authUiTemplatePresentationFromMetadata,
  authUiTemplatePresentationMetadata,
} from "@/lib/branding/authUiTemplates"
import { loginPageContentCollectionMetadata, loginPagePreviewsFromMetadata } from "@/lib/branding/loginPageContent"
import { DEFAULT_TOKENS, metadataFromTokens } from "../themeTokens"
import { BRANDING_THEMES_LIST_URL } from "../brandingNavigation"
import BrandingForm from "./BrandingForm"

const { useBrandingMock, createMutateAsync, updateMutateAsync, navigateMock, showErrorMock } = vi.hoisted(() => ({
  useBrandingMock: vi.fn(),
  createMutateAsync: vi.fn(),
  updateMutateAsync: vi.fn(),
  navigateMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual<typeof import("react-router-dom")>("react-router-dom")
  return {
    ...actual,
    useParams: vi.fn(() => ({})),
    useNavigate: () => navigateMock,
    useLocation: () => ({ state: null }),
  }
})

vi.mock("@/hooks/useBranding", () => ({
  useBranding: (...args: unknown[]) => useBrandingMock(...args),
  useCreateBranding: () => ({ mutateAsync: createMutateAsync, isPending: false }),
  useUpdateBranding: () => ({ mutateAsync: updateMutateAsync, isPending: false }),
}))

vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({
    showSuccess: vi.fn(),
    showError: showErrorMock,
    parseError: (error: unknown) => ({ message: error instanceof Error ? error.message : String(error) }),
  }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })

const savedBranding = {
  branding_id: "b1",
  name: "acme-light",
  layout: "centered",
  company_name: "Acme Inc.",
  logo_label: "Acme",
  logo_detail: "",
  show_logo_label: true,
  identity_logo_label: "Acme",
  identity_show_logo_label: true,
  logo_url: "https://acme.example.com/logo.svg",
  favicon_url: "",
  support_url: "",
  privacy_policy_url: "",
  terms_of_service_url: "",
  is_active: false,
  is_system: false,
  metadata: { auth_ui_template: "centered-card", colors: { primary: "#112233" } },
  created_at: "2024-01-01T00:00:00Z",
  updated_at: "2024-01-01T00:00:00Z",
}

describe("BrandingForm", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useParams).mockReturnValue({})
    useBrandingMock.mockReturnValue({ data: undefined, isLoading: false })
  })

  it("shows a link rule on its field and does not save", async () => {
    renderWithProviders(<BrandingForm />)
    await u().type(screen.getByLabelText(/^name/i), "acme-light")
    await u().type(screen.getByLabelText(/^favicon url/i), "ftp://acme.example.com/favicon.ico")
    await u().click(screen.getByRole("button", { name: "Create Template" }))

    expect(await screen.findByText("Favicon URL must start with http:// or https://")).toBeInTheDocument()
    expect(createMutateAsync).not.toHaveBeenCalled()
  })

  it("creates a theme with the default editor state", async () => {
    createMutateAsync.mockResolvedValueOnce({})
    renderWithProviders(<BrandingForm />)
    await u().type(screen.getByLabelText(/^name/i), "acme-light")
    await u().click(screen.getByRole("button", { name: "Create Template" }))

    // The whole body, so the create defaults stay exactly as they were.
    await waitFor(() =>
      expect(createMutateAsync).toHaveBeenCalledWith({
        name: "acme-light",
        layout: "centered",
        company_name: "",
        logo_label: "Maintainerd-Auth",
        logo_detail: "Identity and Access Management",
        show_logo_label: true,
        identity_logo_label: "Maintainerd",
        identity_show_logo_label: true,
        logo_url: "",
        favicon_url: "",
        support_url: "",
        privacy_policy_url: "",
        terms_of_service_url: "",
        metadata: loginPageContentCollectionMetadata(
          authUiTemplatePresentationMetadata(
            { ...metadataFromTokens(DEFAULT_TOKENS), auth_ui_template: "centered-card" },
            authUiTemplatePresentationFromMetadata(undefined),
          ),
          loginPagePreviewsFromMetadata(undefined),
        ),
        logo_data: undefined,
        logo_content_type: undefined,
      }),
    )
    expect(navigateMock).toHaveBeenCalledWith(BRANDING_THEMES_LIST_URL)
  })

  it("sends an uploaded logo instead of the logo URL", async () => {
    createMutateAsync.mockResolvedValueOnce({})
    renderWithProviders(<BrandingForm />)
    await u().type(screen.getByLabelText(/^name/i), "acme-light")
    await u().type(screen.getByLabelText(/^logo url/i), "https://acme.example.com/logo.svg")
    await u().click(screen.getByRole("button", { name: "Upload" }))
    const file = new File(["png"], "logo.png", { type: "image/png" })
    fireEvent.change(screen.getByLabelText(/^logo file/i), { target: { files: [file] } })
    expect(await screen.findByRole("img", { name: "Logo preview" })).toHaveAttribute("src", "data:image/png;base64,cG5n")

    await u().click(screen.getByRole("button", { name: "Create Template" }))
    await waitFor(() =>
      expect(createMutateAsync).toHaveBeenCalledWith(
        expect.objectContaining({ logo_url: "", logo_data: "cG5n", logo_content_type: "image/png" }),
      ),
    )
  })

  it("hydrates a saved theme and saves edited tokens and page copy", async () => {
    vi.mocked(useParams).mockReturnValue({ brandingId: "b1" })
    useBrandingMock.mockReturnValue({ data: savedBranding, isLoading: false })
    updateMutateAsync.mockResolvedValueOnce({})
    renderWithProviders(<BrandingForm />)
    expect(screen.getByLabelText(/^name/i)).toHaveValue("acme-light")

    await u().click(screen.getByRole("button", { name: /app foundation/i }))
    const primary = screen.getByRole("textbox", { name: "Primary value" })
    expect(primary).toHaveValue("#112233")
    await u().clear(primary)
    await u().type(primary, "#445566")

    await u().click(screen.getByRole("button", { name: /login template/i }))
    const title = screen.getByLabelText(/^page title/i)
    await u().clear(title)
    await u().type(title, "Welcome to Acme")

    await u().click(screen.getByRole("button", { name: "Update Template" }))
    await waitFor(() => expect(updateMutateAsync).toHaveBeenCalledTimes(1))
    const { brandingId, data } = updateMutateAsync.mock.calls[0][0]
    expect(brandingId).toBe("b1")
    expect(data).toMatchObject({
      name: "acme-light",
      logo_url: "https://acme.example.com/logo.svg",
      metadata: {
        colors: expect.objectContaining({ primary: "#445566" }),
        login_page_content: expect.objectContaining({
          login: expect.objectContaining({ title: { en: "Welcome to Acme" } }),
        }),
      },
    })
  })

  it("cancel with a pristine theme leaves without asking", async () => {
    vi.mocked(useParams).mockReturnValue({ brandingId: "b1" })
    useBrandingMock.mockReturnValue({ data: savedBranding, isLoading: false })
    renderWithProviders(<BrandingForm />)
    await u().click(screen.getByRole("button", { name: "Cancel" }))
    expect(navigateMock).toHaveBeenCalledWith(BRANDING_THEMES_LIST_URL)
  })

  it("cancel after editing a theme token prompts before discarding", async () => {
    vi.mocked(useParams).mockReturnValue({ brandingId: "b1" })
    useBrandingMock.mockReturnValue({ data: savedBranding, isLoading: false })
    renderWithProviders(<BrandingForm />)
    await u().click(screen.getByRole("button", { name: /app foundation/i }))
    await u().type(screen.getByRole("textbox", { name: "Primary value" }), "f")
    await u().click(screen.getByRole("button", { name: "Cancel" }))

    expect(await screen.findByText("Discard changes?")).toBeInTheDocument()
    expect(navigateMock).not.toHaveBeenCalled()
  })
})
