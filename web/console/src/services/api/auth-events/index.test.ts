import { describe, it, expect, vi, beforeEach } from "vitest"

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }))

vi.mock("../client", () => ({ get: getMock }))

import { exportAuthEvents } from "./index"

describe("exportAuthEvents (UIX-279)", () => {
  beforeEach(() => vi.clearAllMocks())

  it("GETs the export endpoint through the API client as a blob, with the format", async () => {
    const blob = new Blob(["x"])
    getMock.mockResolvedValue(blob)
    await expect(exportAuthEvents("csv")).resolves.toBe(blob)
    expect(getMock).toHaveBeenCalledWith("/auth-events/export?format=csv", { responseType: "blob" })
  })

  it("sends the filters the endpoint accepts and drops empty values", async () => {
    getMock.mockResolvedValue(new Blob())
    await exportAuthEvents("json", { severity: "WARN", search: "10.0", result: "" })
    const url = getMock.mock.calls[0][0] as string
    const params = new URLSearchParams(url.split("?")[1])
    expect(Object.fromEntries(params)).toEqual({ format: "json", severity: "WARN", search: "10.0" })
  })
})
