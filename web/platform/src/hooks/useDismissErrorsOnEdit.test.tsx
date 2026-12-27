import { fireEvent, render, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"
import { useDismissErrorsOnEdit, type Toaster } from "./useDismissErrorsOnEdit"

function setup() {
  let emit: Parameters<Toaster["onChange"]>[0] = () => {}
  const stop = vi.fn()
  const toaster = {
    onChange: vi.fn((listener: typeof emit) => { emit = listener; return stop }),
    dismiss: vi.fn(),
  }
  function Page() {
    useDismissErrorsOnEdit(toaster)
    return <><form><input aria-label="email" /></form><input aria-label="search" /></>
  }
  const view = render(<Page />)
  const type = (field: string) => fireEvent.input(screen.getByLabelText(field), { target: { value: `${Math.random()}` } })
  return { ...view, toaster, stop, type, emit: (item: Parameters<typeof emit>[0]) => emit(item) }
}

describe("useDismissErrorsOnEdit (UIX-331)", () => {
  it("closes an error once when a form is edited", () => {
    const { toaster, emit, type } = setup()
    emit({ id: "refused", type: "error", status: "added" })
    type("email")
    type("email")
    expect(toaster.dismiss.mock.calls).toEqual([["refused"]])
  })

  it("leaves other messages, closed errors and edits outside a form alone", () => {
    const { toaster, emit, type } = setup()
    emit({ id: "saved", type: "success", status: "added" })
    emit({ id: "gone", type: "error", status: "added" })
    emit({ id: "gone", type: "error", status: "removed" })
    type("email")
    emit({ id: "refused", type: "error", status: "added" })
    type("search")
    expect(toaster.dismiss).not.toHaveBeenCalled()
  })

  it("stops listening when unmounted", () => {
    const { unmount, stop, toaster, emit } = setup()
    emit({ id: "refused", type: "error", status: "added" })
    unmount()
    fireEvent.input(document.body)
    expect(stop).toHaveBeenCalledOnce()
    expect(toaster.dismiss).not.toHaveBeenCalled()
  })
})
