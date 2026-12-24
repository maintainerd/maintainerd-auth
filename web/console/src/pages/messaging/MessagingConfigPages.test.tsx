/** UIX-286: the messaging configure forms count their invalid fields, cap text at the server's length and show a server 400 on its field. */
import { describe, it, expect, vi, beforeEach } from "vitest"
import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import EmailConfigPage from "./email/EmailConfigPage"
import SMSConfigPage from "./sms/SMSConfigPage"

const { emailData, smsData, emailUpdate, smsUpdate, parseErrorMock, showErrorMock } = vi.hoisted(() => ({
  emailData: { current: {} as Record<string, unknown> },
  smsData: { current: {} as Record<string, unknown> },
  emailUpdate: vi.fn(),
  smsUpdate: vi.fn(),
  parseErrorMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useNotifier", () => ({
  useEmailConfig: () => ({ data: emailData.current, isLoading: false, isError: false }),
  useUpdateEmailConfig: () => ({ mutateAsync: emailUpdate, isPending: false }),
  useSMSConfig: () => ({ data: smsData.current, isLoading: false, isError: false }),
  useUpdateSMSConfig: () => ({ mutateAsync: smsUpdate, isPending: false }),
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: vi.fn(), showError: showErrorMock, parseError: parseErrorMock }),
}))

const u = () => userEvent.setup({ pointerEventsCheck: 0 })
const LONG = "a".repeat(256)
const save = () => screen.getByRole("button", { name: "Save Changes" })

describe("EmailConfigPage", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    parseErrorMock.mockReturnValue({ message: "", fieldErrors: undefined, isValidationError: false })
    emailData.current = { provider: "smtp", host: "smtp.example.com", port: 587, encryption: "tls", username: "mailer", from_address: "noreply@example.com", from_name: "", reply_to: "", logo_url: "", test_mode: false }
  })

  it("refuses a 256-character host and user name on their fields and counts them", async () => {
    renderWithProviders(<EmailConfigPage />)
    const host = screen.getByLabelText("Host")
    await waitFor(() => expect(host).toHaveValue("smtp.example.com"))
    fireEvent.change(host, { target: { value: LONG } })
    fireEvent.change(screen.getByLabelText("Username"), { target: { value: LONG } })
    await u().click(save())
    expect(await screen.findByText("2 fields need attention")).toBeInTheDocument()
    expect(screen.getAllByText("Must not exceed 255 characters")).toHaveLength(2)
    expect(host).toHaveAttribute("aria-invalid", "true")
    expect(emailUpdate).not.toHaveBeenCalled()
  })

  it("counts an empty From Address", async () => {
    renderWithProviders(<EmailConfigPage />)
    const from = screen.getByLabelText(/From Address/)
    await waitFor(() => expect(from).toHaveValue("noreply@example.com"))
    await u().clear(from)
    await u().click(save())
    expect(await screen.findByText("1 field needs attention")).toBeInTheDocument()
  })

  it("puts a server 400 on the field it names", async () => {
    parseErrorMock.mockReturnValue({ message: "Host must not exceed 255 characters", fieldErrors: undefined, isValidationError: false })
    emailUpdate.mockRejectedValueOnce(new Error("bad"))
    renderWithProviders(<EmailConfigPage />)
    const host = screen.getByLabelText("Host")
    await waitFor(() => expect(host).toHaveValue("smtp.example.com"))
    await u().type(host, "x")
    await u().click(save())
    await waitFor(() => expect(host).toHaveAttribute("aria-invalid", "true"))
    expect(await screen.findByText("1 field needs attention")).toBeInTheDocument()
    expect(showErrorMock).toHaveBeenCalled()
  })

  it("puts structured server details on their fields", async () => {
    parseErrorMock.mockReturnValue({ message: "Validation failed", fieldErrors: { from_name: "From name must not exceed 255 characters" }, isValidationError: true })
    emailUpdate.mockRejectedValueOnce(new Error("bad"))
    renderWithProviders(<EmailConfigPage />)
    const host = screen.getByLabelText("Host")
    await waitFor(() => expect(host).toHaveValue("smtp.example.com"))
    await u().type(host, "x")
    await u().click(save())
    expect(await screen.findByText("From name must not exceed 255 characters")).toBeInTheDocument()
  })
})

describe("SMSConfigPage", () => {
  beforeEach(() => {
    vi.clearAllMocks()
    parseErrorMock.mockReturnValue({ message: "", fieldErrors: undefined, isValidationError: false })
    smsData.current = { provider: "twilio", account_sid: "AC123", from_number: "", sender_id: "", daily_send_limit: 1000, test_mode: false, allowed_providers: ["twilio", "sns", "vonage"] }
  })

  it("counts two invalid fields", async () => {
    renderWithProviders(<SMSConfigPage />)
    const limit = screen.getByLabelText(/Daily Send Limit/i)
    await waitFor(() => expect(limit).toHaveValue(1000))
    fireEvent.change(screen.getByLabelText(/Account SID/i), { target: { value: LONG } })
    fireEvent.change(limit, { target: { value: "-1" } })
    await u().click(save())
    expect(await screen.findByText("2 fields need attention")).toBeInTheDocument()
    expect(smsUpdate).not.toHaveBeenCalled()
  })

  it("puts a server 400 about the provider on the provider field", async () => {
    parseErrorMock.mockReturnValue({ message: "Provider must be one of: twilio, sns, vonage", fieldErrors: undefined, isValidationError: false })
    smsUpdate.mockRejectedValueOnce(new Error("bad"))
    renderWithProviders(<SMSConfigPage />)
    const limit = screen.getByLabelText(/Daily Send Limit/i)
    await waitFor(() => expect(limit).toHaveValue(1000))
    fireEvent.change(limit, { target: { value: "5" } })
    await u().click(save())
    expect(await screen.findByText("Provider must be one of: twilio, sns, vonage")).toBeInTheDocument()
    expect(await screen.findByText("1 field needs attention")).toBeInTheDocument()
  })
})
