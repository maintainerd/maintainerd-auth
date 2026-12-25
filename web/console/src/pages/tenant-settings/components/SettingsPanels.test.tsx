import { beforeEach, describe, expect, it, vi } from "vitest"
import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { renderWithProviders } from "@/test/utils"

const mocks = vi.hoisted(() => ({
  useRateLimitConfig: vi.fn(),
  useUpdateRateLimitConfig: vi.fn(),
  useMaintenanceConfig: vi.fn(),
  useUpdateMaintenanceConfig: vi.fn(),
  useAuditConfig: vi.fn(),
  useUpdateAuditConfig: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn(),
}))

vi.mock("@/hooks/useRateLimitConfig", () => ({
  useRateLimitConfig: mocks.useRateLimitConfig,
  useUpdateRateLimitConfig: mocks.useUpdateRateLimitConfig,
}))
vi.mock("@/hooks/useMaintenanceConfig", () => ({
  useMaintenanceConfig: mocks.useMaintenanceConfig,
  useUpdateMaintenanceConfig: mocks.useUpdateMaintenanceConfig,
}))
vi.mock("@/hooks/useAuditConfig", () => ({
  useAuditConfig: mocks.useAuditConfig,
  useUpdateAuditConfig: mocks.useUpdateAuditConfig,
}))
vi.mock("@/hooks/useToast", () => ({
  useToast: () => ({ showSuccess: mocks.showSuccess, showError: mocks.showError }),
}))

import { AuditSettingsPanel, MaintenanceSettingsPanel, RateLimitSettingsPanel } from "./SettingsPanels"
import { toDatetimeLocalInput } from "@/lib/format"

// The exact key set ValidateRateLimitConfig accepts in
// internal/tenant/validation_setting.go — it 422s on the first key outside it.
const ACCEPTED_RATE_LIMIT_KEYS = [
  "enabled",
  "per_ip",
  "requests_per_window",
  "window_duration_seconds",
  "exempt_ips",
  "endpoint_overrides",
]

// The shape Go's time.RFC3339 accepts for scheduled_start / scheduled_end.
const RFC3339 = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/

function mutation() {
  const mutateAsync = vi.fn().mockResolvedValue(undefined)
  return { mutateAsync, isPending: false }
}

function loaded(data: unknown) {
  return { data, isLoading: false, isError: false }
}

const save = () => screen.getByRole("button", { name: /save changes/i })

beforeEach(() => {
  vi.clearAllMocks()
  mocks.useAuditConfig.mockReturnValue(loaded(undefined))
  mocks.useUpdateAuditConfig.mockReturnValue(mutation())
})

describe("RateLimitSettingsPanel", () => {
  const savedConfig = {
    enabled: true,
    requests_per_window: 250,
    window_duration_seconds: 30,
    per_ip: true,
    exempt_ips: [],
    endpoint_overrides: {},
  }

  it("submits only keys the API accepts, never per_api_key", async () => {
    const update = mutation()
    mocks.useRateLimitConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateRateLimitConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })

    renderWithProviders(<RateLimitSettingsPanel />)
    await user.click(save())

    await waitFor(() => expect(update.mutateAsync).toHaveBeenCalledTimes(1))
    const payload = update.mutateAsync.mock.calls[0][0]
    expect(payload).not.toHaveProperty("per_api_key")
    expect(Object.keys(payload).sort()).toEqual([
      "enabled",
      "per_ip",
      "requests_per_window",
      "window_duration_seconds",
    ])
    for (const key of Object.keys(payload)) {
      expect(ACCEPTED_RATE_LIMIT_KEYS).toContain(key)
    }
  })

  it("keeps the per-IP scope switch and drops the per-API-key one the backend never had", () => {
    mocks.useRateLimitConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateRateLimitConfig.mockReturnValue(mutation())

    renderWithProviders(<RateLimitSettingsPanel />)

    expect(screen.getByRole("switch", { name: "Per IP" })).toBeInTheDocument()
    expect(screen.queryByRole("switch", { name: "Per API Key" })).not.toBeInTheDocument()
  })

  it("carries edited threshold values through unchanged", async () => {
    const update = mutation()
    mocks.useRateLimitConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateRateLimitConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })

    renderWithProviders(<RateLimitSettingsPanel />)
    fireEvent.change(screen.getByLabelText("Requests per Window"), { target: { value: "500" } })
    await user.click(save())

    await waitFor(() => expect(update.mutateAsync).toHaveBeenCalledTimes(1))
    expect(update.mutateAsync.mock.calls[0][0]).toEqual({
      enabled: true,
      requests_per_window: 500,
      window_duration_seconds: 30,
      per_ip: true,
    })
  })
})

describe("MaintenanceSettingsPanel", () => {
  const savedConfig = {
    enabled: true,
    message: "Back shortly.",
    scheduled_start: "2026-08-05T14:30:00Z",
    scheduled_end: "2026-08-05T16:30:00Z",
  }

  it("hydrates the datetime-local inputs from the RFC3339 values the API returns", () => {
    mocks.useMaintenanceConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateMaintenanceConfig.mockReturnValue(mutation())

    renderWithProviders(<MaintenanceSettingsPanel />)

    expect(screen.getByLabelText("Scheduled Start")).toHaveValue(
      toDatetimeLocalInput(savedConfig.scheduled_start),
    )
    expect(screen.getByLabelText("Scheduled End")).toHaveValue(
      toDatetimeLocalInput(savedConfig.scheduled_end),
    )
  })

  it("submits RFC3339 timestamps, not the raw datetime-local values", async () => {
    const update = mutation()
    mocks.useMaintenanceConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateMaintenanceConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })

    renderWithProviders(<MaintenanceSettingsPanel />)
    await user.click(save())

    await waitFor(() => expect(update.mutateAsync).toHaveBeenCalledTimes(1))
    const payload = update.mutateAsync.mock.calls[0][0]
    expect(payload.scheduled_start).toMatch(RFC3339)
    expect(payload.scheduled_end).toMatch(RFC3339)
    // The load → display → save round trip must not move the scheduled window.
    expect(new Date(payload.scheduled_start).getTime()).toBe(
      new Date(savedConfig.scheduled_start).getTime(),
    )
    expect(new Date(payload.scheduled_end).getTime()).toBe(
      new Date(savedConfig.scheduled_end).getTime(),
    )
    expect(Object.keys(payload).sort()).toEqual([
      "enabled",
      "message",
      "scheduled_end",
      "scheduled_start",
    ])
  })

  // The regression that made every scheduled window 422: a value picked in the
  // control is "2026-09-01T08:15" — no seconds, no offset — and was submitted raw.
  it("converts a window picked in the datetime-local control into RFC3339", async () => {
    const update = mutation()
    mocks.useMaintenanceConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateMaintenanceConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })

    renderWithProviders(<MaintenanceSettingsPanel />)
    fireEvent.change(screen.getByLabelText("Scheduled Start"), { target: { value: "2026-09-01T08:15" } })
    fireEvent.change(screen.getByLabelText("Scheduled End"), { target: { value: "2026-09-01T10:15" } })
    await user.click(save())

    await waitFor(() => expect(update.mutateAsync).toHaveBeenCalledTimes(1))
    const payload = update.mutateAsync.mock.calls[0][0]
    expect(payload.scheduled_start).toMatch(RFC3339)
    expect(payload.scheduled_end).toMatch(RFC3339)
    // The picked wall clock is local time, so the instant is offset-dependent —
    // assert against the same local construction rather than a fixed UTC string.
    expect(new Date(payload.scheduled_start).getTime()).toBe(new Date(2026, 8, 1, 8, 15).getTime())
    expect(new Date(payload.scheduled_end).getTime()).toBe(new Date(2026, 8, 1, 10, 15).getTime())
  })

  it("sends null for a cleared schedule field, because the API rejects an empty string", async () => {
    const update = mutation()
    mocks.useMaintenanceConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateMaintenanceConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })

    renderWithProviders(<MaintenanceSettingsPanel />)
    fireEvent.change(screen.getByLabelText("Scheduled End"), { target: { value: "" } })
    fireEvent.change(screen.getByLabelText("Scheduled Start"), { target: { value: "" } })
    await user.click(save())

    await waitFor(() => expect(update.mutateAsync).toHaveBeenCalledTimes(1))
    const payload = update.mutateAsync.mock.calls[0][0]
    expect(payload.scheduled_start).toBeNull()
    expect(payload.scheduled_end).toBeNull()
  })

  it("blocks an inverted window on the field instead of letting the API reject it", async () => {
    const update = mutation()
    mocks.useMaintenanceConfig.mockReturnValue(loaded(savedConfig))
    mocks.useUpdateMaintenanceConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })

    renderWithProviders(<MaintenanceSettingsPanel />)
    fireEvent.change(screen.getByLabelText("Scheduled End"), { target: { value: "2026-08-05T09:00" } })
    await user.click(save())

    expect(
      await screen.findByText("Scheduled end must be after scheduled start"),
    ).toBeInTheDocument()
    expect(update.mutateAsync).not.toHaveBeenCalled()
  })
})

describe("loading state (UIX-111)", () => {
  it("shows the form skeleton and announces what is loading", () => {
    mocks.useRateLimitConfig.mockReturnValue({ data: undefined, isLoading: true, isError: false })
    mocks.useUpdateRateLimitConfig.mockReturnValue(mutation())
    renderWithProviders(<RateLimitSettingsPanel />)
    const status = screen.getByRole("status")
    expect(status).toHaveTextContent("Loading rate limit configuration…")
    expect(status.querySelector("[data-slot=form-skeleton]")).toBeTruthy()
  })

  it("does the same for maintenance", () => {
    mocks.useMaintenanceConfig.mockReturnValue({ data: undefined, isLoading: true, isError: false })
    mocks.useUpdateMaintenanceConfig.mockReturnValue(mutation())
    renderWithProviders(<MaintenanceSettingsPanel />)
    expect(screen.getByRole("status")).toHaveTextContent("Loading maintenance configuration…")
  })

  it("does the same for audit", () => {
    mocks.useAuditConfig.mockReturnValue({ data: undefined, isLoading: true, isError: false })
    renderWithProviders(<AuditSettingsPanel />)
    expect(screen.getByRole("status")).toHaveTextContent("Loading audit configuration…")
  })
})

// UIX-253, UIX-270: the form holds what was typed, and refuses on the field what
// the server refuses, without a request.
describe("number fields and the server's bounds", () => {
  const rateLimit = { enabled: true, requests_per_window: 250, window_duration_seconds: 30, per_ip: true }

  it("keeps an emptied field empty, so typing 5 gives 5 and an empty one shows required (UIX-270)", async () => {
    const update = mutation()
    mocks.useRateLimitConfig.mockReturnValue(loaded(rateLimit))
    mocks.useUpdateRateLimitConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<RateLimitSettingsPanel />)
    const field = screen.getByLabelText("Requests per Window")

    fireEvent.change(field, { target: { value: "" } })
    expect(field).toHaveValue(null)
    await user.click(save())
    expect(await screen.findByText("Enter a number")).toBeInTheDocument()
    expect(update.mutateAsync).not.toHaveBeenCalled()

    await user.type(field, "5")
    expect(field).toHaveValue(5)
  })

  it.each([
    ["Requests per Window", "100001", "Cannot exceed 100000"],
    ["Window Duration (seconds)", "3601", "Cannot exceed 3600"],
  ])("refuses %s %s on its field with no request (UIX-253)", async (label, value, message) => {
    const update = mutation()
    mocks.useRateLimitConfig.mockReturnValue(loaded(rateLimit))
    mocks.useUpdateRateLimitConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<RateLimitSettingsPanel />)

    fireEvent.change(screen.getByLabelText(label), { target: { value } })
    await user.click(save())

    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(update.mutateAsync).not.toHaveBeenCalled()
  })

  it("refuses retention above 3650 days and accepts 3650", async () => {
    const update = mutation()
    mocks.useAuditConfig.mockReturnValue(loaded({ enabled: true, retention_days: 90, pii_masking: false, log_level: "info" }))
    mocks.useUpdateAuditConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<AuditSettingsPanel />)
    const field = screen.getByLabelText("Retention (days)")

    fireEvent.change(field, { target: { value: "3651" } })
    await user.click(save())
    expect(await screen.findByText("Cannot exceed 3650")).toBeInTheDocument()
    expect(update.mutateAsync).not.toHaveBeenCalled()

    fireEvent.change(field, { target: { value: "3650" } })
    await user.click(save())
    await waitFor(() => expect(update.mutateAsync).toHaveBeenCalledTimes(1))
  })

  it("refuses a maintenance message of only spaces on the field (UIX-253)", async () => {
    const update = mutation()
    mocks.useMaintenanceConfig.mockReturnValue(loaded({ enabled: true, message: "Back shortly.", scheduled_start: null, scheduled_end: null }))
    mocks.useUpdateMaintenanceConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<MaintenanceSettingsPanel />)

    fireEvent.change(screen.getByLabelText("Maintenance Message"), { target: { value: "     " } })
    await user.click(save())

    expect(await screen.findByText("Message is required")).toBeInTheDocument()
    expect(update.mutateAsync).not.toHaveBeenCalled()
  })
})

// UIX-254: the panel tells the page about an unsaved edit and guards the reload.
describe("unsaved edits", () => {
  const rateLimit = { enabled: true, requests_per_window: 250, window_duration_seconds: 30, per_ip: true }

  it("reports a dirty panel, asks the browser before a reload, and is clean again after a save", async () => {
    const onDirtyChange = vi.fn()
    const update = mutation()
    mocks.useRateLimitConfig.mockReturnValue(loaded(rateLimit))
    mocks.useUpdateRateLimitConfig.mockReturnValue(update)
    const user = userEvent.setup({ pointerEventsCheck: 0 })
    renderWithProviders(<RateLimitSettingsPanel onDirtyChange={onDirtyChange} />)
    expect(onDirtyChange).toHaveBeenLastCalledWith(false)

    fireEvent.change(screen.getByLabelText("Requests per Window"), { target: { value: "500" } })
    await waitFor(() => expect(onDirtyChange).toHaveBeenLastCalledWith(true))
    const unload = new Event("beforeunload", { cancelable: true })
    window.dispatchEvent(unload)
    expect(unload.defaultPrevented).toBe(true)

    await user.click(save())
    await waitFor(() => expect(onDirtyChange).toHaveBeenLastCalledWith(false))
  })

  it("reports a clean panel when it goes away", async () => {
    const onDirtyChange = vi.fn()
    mocks.useRateLimitConfig.mockReturnValue(loaded(rateLimit))
    mocks.useUpdateRateLimitConfig.mockReturnValue(mutation())
    const { unmount } = renderWithProviders(<RateLimitSettingsPanel onDirtyChange={onDirtyChange} />)
    fireEvent.change(screen.getByLabelText("Requests per Window"), { target: { value: "500" } })
    await waitFor(() => expect(onDirtyChange).toHaveBeenLastCalledWith(true))
    unmount()
    expect(onDirtyChange).toHaveBeenLastCalledWith(false)
  })
})

// UIX-269: a role that may only read the settings is offered no Save.
describe("a read-only role", () => {
  it.each([
    ["rate limits", () => {
      mocks.useRateLimitConfig.mockReturnValue(loaded({ enabled: true, requests_per_window: 1, window_duration_seconds: 1, per_ip: true }))
      mocks.useUpdateRateLimitConfig.mockReturnValue(mutation())
      renderWithProviders(<RateLimitSettingsPanel />, { session: { permissions: ["tenant-setting:read"] } })
    }],
    ["audit", () => {
      mocks.useAuditConfig.mockReturnValue(loaded({ enabled: true, retention_days: 1, pii_masking: false, log_level: "info" }))
      renderWithProviders(<AuditSettingsPanel />, { session: { permissions: ["tenant-setting:read"] } })
    }],
    ["maintenance", () => {
      mocks.useMaintenanceConfig.mockReturnValue(loaded({ enabled: true, message: "x", scheduled_start: null, scheduled_end: null }))
      mocks.useUpdateMaintenanceConfig.mockReturnValue(mutation())
      renderWithProviders(<MaintenanceSettingsPanel />, { session: { permissions: ["tenant-setting:read"] } })
    }],
  ])("sees %s without Save Changes, and its fields are disabled", (_name, renderPanel) => {
    renderPanel()
    expect(screen.queryByRole("button", { name: /save changes/i })).not.toBeInTheDocument()
    expect(screen.getAllByRole("switch")[0]).toBeDisabled()
  })
})
