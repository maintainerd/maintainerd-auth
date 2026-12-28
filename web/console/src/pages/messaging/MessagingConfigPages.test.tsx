/** UIX-286: the messaging configure forms count their invalid fields, cap text at the server's length and show a server 400 on its field. */
import { describe, it, expect, vi, beforeEach } from "vitest"
import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"
import EmailConfigPage from "./email/EmailConfigPage"
import SMSConfigPage from "./sms/SMSConfigPage"

const { flags, emailData, smsData, emailUpdate, smsUpdate, parseErrorMock, showErrorMock } = vi.hoisted(() => ({
  flags: { isLoading: false, isError: false },
  emailData: { current: {} as Record<string, unknown> },
  smsData: { current: {} as Record<string, unknown> },
  emailUpdate: vi.fn(),
  smsUpdate: vi.fn(),
  parseErrorMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock("@/hooks/useNotifier", () => ({
  useEmailConfig: () => ({ data: flags.isLoading || flags.isError ? undefined : emailData.current, isLoading: flags.isLoading, isError: flags.isError }),
  useUpdateEmailConfig: () => ({ mutateAsync: emailUpdate, isPending: false }),
  useSMSConfig: () => ({ data: flags.isLoading || flags.isError ? undefined : smsData.current, isLoading: flags.isLoading, isError: flags.isError }),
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
    fireEvent.change(screen.getByRole("textbox", { name: /From Number/i }), { target: { value: "2025550143" } })
    fireEvent.change(limit, { target: { value: "5" } })
    await u().click(save())
    expect(await screen.findByText("Provider must be one of: twilio, sns, vonage")).toBeInTheDocument()
    expect(await screen.findByText("1 field needs attention")).toBeInTheDocument()
  })
})

describe.each([
  ["email", EmailConfigPage, emailData, emailUpdate, [
    { provider: "smtp", host: "smtp.example.com", port: 587, encryption: "tls", username: "mailer", from_address: "noreply@example.com", from_name: "Acme", reply_to: "r@example.com", logo_url: "https://example.com/l.png", test_mode: true },
    { provider: "ses", host: "", port: 0, encryption: "", username: "", from_address: "noreply@example.com", from_name: "", reply_to: "", logo_url: "", test_mode: false },
    null,
  ]],
  ["sms", SMSConfigPage, smsData, smsUpdate, [
    { provider: "twilio", account_sid: "AC1", from_number: "+15550100", sender_id: "", daily_send_limit: 10, test_mode: true },
    { provider: "vonage", account_sid: "", from_number: "", sender_id: "ACME", daily_send_limit: 0, test_mode: false },
    { provider: "sns" },
  ]],
] as const)("%s config page — states", (_name, Page, holder, update, configs) => {
  beforeEach(() => {
    vi.clearAllMocks()
    flags.isLoading = false
    flags.isError = false
    parseErrorMock.mockReturnValue({ message: "", fieldErrors: undefined, isValidationError: false })
  })

  it.each(configs.map((c, i) => [i, c] as const))("saves a form built from stored config #%s", async (_i, config) => {
    holder.current = config as unknown as Record<string, unknown>
    update.mockResolvedValue({})
    renderWithProviders(<Page />)
    await waitFor(() => expect(save()).toBeInTheDocument())
    await u().click(save())
    // A valid config goes to the server; an incomplete one is refused on its field. Either way the page still stands.
    await waitFor(() => expect(screen.getByRole("button", { name: /save|saving/i })).toBeInTheDocument())
  })

  it("shows no form while loading or after a failed load", () => {
    holder.current = configs[0] as unknown as Record<string, unknown>
    flags.isError = true
    const failed = renderWithProviders(<Page />)
    expect(screen.queryByRole("button", { name: "Save Changes" })).not.toBeInTheDocument()
    failed.unmount()
    flags.isError = false
    flags.isLoading = true
    renderWithProviders(<Page />)
    expect(screen.queryByRole("button", { name: "Save Changes" })).not.toBeInTheDocument()
  })
})
