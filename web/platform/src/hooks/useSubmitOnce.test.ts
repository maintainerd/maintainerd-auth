import { describe, it, expect, vi } from "vitest"
import { act, renderHook } from "@testing-library/react"
import { useMutateOnce, useSubmitOnce } from "./useSubmitOnce"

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

describe("useMutateOnce", () => {
  it("sends one request for two calls before the mutation resolves, and passes the variables", async () => {
    let release!: () => void
    const mutateAsync = vi.fn<(v: string) => Promise<void>>(() => new Promise<void>((resolve) => { release = resolve }))
    const { result } = renderHook(() => useMutateOnce(mutateAsync))

    let first!: Promise<void>
    await act(async () => {
      first = result.current("a")
      await result.current("b")
    })
    expect(mutateAsync).toHaveBeenCalledTimes(1)
    expect(mutateAsync).toHaveBeenCalledWith("a")
    await act(async () => { release(); await first })
  })

  it("swallows a failure the mutation already reported and allows a retry", async () => {
    const mutateAsync = vi.fn().mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce(undefined)
    const { result } = renderHook(() => useMutateOnce(mutateAsync))
    await act(async () => { await result.current(undefined) })
    await act(async () => { await result.current(undefined) })
    expect(mutateAsync).toHaveBeenCalledTimes(2)
  })
})
