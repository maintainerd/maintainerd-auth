import { describe, expect, it, vi } from "vitest"
import { act, renderHook } from "@testing-library/react"
import { MemoryRouter } from "react-router-dom"
import { useUnsavedChangesGuard } from "./useUnsavedChangesGuard"

function unload() {
  const event = new Event("beforeunload", { cancelable: true })
  window.dispatchEvent(event)
  return event
}

describe("useUnsavedChangesGuard (UIX-315)", () => {
  it("raises the browser prompt on unload only while the form is dirty", () => {
    const { rerender } = renderHook(({ dirty }) => useUnsavedChangesGuard(dirty), { initialProps: { dirty: false }, wrapper: MemoryRouter })
    expect(unload().defaultPrevented).toBe(false)
    rerender({ dirty: true })
    expect(unload().defaultPrevented).toBe(true)
    rerender({ dirty: false })
    expect(unload().defaultPrevented).toBe(false)
  })

  it("runs a guarded action at once when the form is clean", () => {
    const { result } = renderHook(() => useUnsavedChangesGuard(false), { wrapper: MemoryRouter })
    const action = vi.fn()
    act(() => result.current.guard(action))
    expect(action).toHaveBeenCalledTimes(1)
    expect(result.current.isPromptOpen).toBe(false)
  })

  it("holds a guarded action behind the prompt when dirty: stay drops it, leave runs it", () => {
    const { result } = renderHook(() => useUnsavedChangesGuard(true), { wrapper: MemoryRouter })
    const action = vi.fn()
    act(() => result.current.guard(action))
    expect(action).not.toHaveBeenCalled()
    expect(result.current.isPromptOpen).toBe(true)

    act(() => result.current.cancelLeave())
    expect(result.current.isPromptOpen).toBe(false)
    expect(action).not.toHaveBeenCalled()

    act(() => result.current.guard(action))
    act(() => result.current.confirmLeave())
    expect(action).toHaveBeenCalledTimes(1)
    expect(result.current.isPromptOpen).toBe(false)
  })
})
