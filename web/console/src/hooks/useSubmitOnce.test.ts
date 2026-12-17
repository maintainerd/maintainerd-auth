import { describe, it, expect, vi } from "vitest"
import { act, renderHook } from "@testing-library/react"
import { useSubmitOnce } from "./useSubmitOnce"

describe("useSubmitOnce", () => {
  it("ignores a second call made before the first settles", async () => {
    let release!: () => void
    const action = vi.fn(() => new Promise<void>((resolve) => { release = resolve }))
    const { result } = renderHook(() => useSubmitOnce(action))

    let first!: Promise<void>
    await act(async () => {
      first = result.current()
      await result.current()
    })
    expect(action).toHaveBeenCalledTimes(1)

    await act(async () => {
      release()
      await first
    })
    await act(async () => {
      const again = result.current()
      release()
      await again
    })
    expect(action).toHaveBeenCalledTimes(2)
  })

  it("re-arms after the action rejects", async () => {
    const action = vi.fn().mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce(undefined)
    const { result } = renderHook(() => useSubmitOnce(action))
    await act(async () => { await expect(result.current()).rejects.toThrow("boom") })
    await act(async () => { await result.current() })
    expect(action).toHaveBeenCalledTimes(2)
  })
})
