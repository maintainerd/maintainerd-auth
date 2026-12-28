import { describe, it, expect, vi, afterEach } from "vitest"
import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { RecordUnavailable } from "./RecordUnavailable"

const show = (error?: unknown, onBack = vi.fn()) =>
  render(<RecordUnavailable error={error} notFoundTitle="API not found" notFoundDescription="It may have been removed." backLabel="Back to APIs" onBack={onBack} />)

describe("RecordUnavailable", () => {
  afterEach(() => vi.unstubAllGlobals())

  it.each([[undefined], [{ status: 404 }]])("says the record is gone only when the server said so (%o)", (error) => {
    show(error)
    expect(screen.getByRole("alert")).toHaveTextContent("API not found")
    expect(screen.queryByRole("button", { name: "Try again" })).not.toBeInTheDocument()
  })

  it.each([[{ status: 503 }], [{ status: 0 }], [{ status: 429 }], [new Error("boom")]])(
    "an outage is not reported as a missing record, and offers another try (%o)",
    async (error) => {
      const reload = vi.fn()
      vi.stubGlobal("location", { ...window.location, reload })
      show(error)
      expect(screen.getByRole("heading", { name: "Couldn't load this page" })).toBeInTheDocument()
      expect(screen.queryByText("API not found")).not.toBeInTheDocument()
      await userEvent.click(screen.getByRole("button", { name: "Try again" }))
      expect(reload).toHaveBeenCalledTimes(1)
    },
  )

  it("a refusal says the role does not allow it", async () => {
    const onBack = vi.fn()
    show({ status: 403 }, onBack)
    expect(screen.getByRole("heading", { name: "You don't have access" })).toBeInTheDocument()
    await userEvent.click(screen.getByRole("button", { name: "Back to APIs" }))
    expect(onBack).toHaveBeenCalledTimes(1)
  })
})
