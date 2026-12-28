import { afterEach, describe, expect, it, vi } from "vitest"
import { renderHook } from "@testing-library/react"
import { usePageFailure } from "./usePageFailure"

const chunk = new TypeError("Failed to fetch dynamically imported module: /assets/x.js")
const noop = () => {}
const online = (value: boolean) => vi.spyOn(navigator, "onLine", "get").mockReturnValue(value)

describe("usePageFailure (UIX-365)", () => {
  afterEach(() => vi.restoreAllMocks())

  it("tells a lost connection from a new version and from a crash", () => {
    online(true)
    expect(renderHook(() => usePageFailure(chunk, noop)).result.current).toBe("reload")
    expect(renderHook(() => usePageFailure({ name: "ChunkLoadError" }, noop)).result.current).toBe("reload")
    expect(renderHook(() => usePageFailure(new Error("boom"), noop)).result.current).toBe("error")
    expect(renderHook(() => usePageFailure(null, noop)).result.current).toBe("error")
  })

  it("opens the page by itself when the connection is back", () => {
    online(false)
    const reload = vi.fn()
    const { result, unmount } = renderHook(() => usePageFailure(chunk, reload))
    expect(result.current).toBe("offline")
    window.dispatchEvent(new Event("online"))
    expect(reload).toHaveBeenCalledTimes(1)
    unmount()
    window.dispatchEvent(new Event("online"))
    expect(reload).toHaveBeenCalledTimes(1)
  })
})
