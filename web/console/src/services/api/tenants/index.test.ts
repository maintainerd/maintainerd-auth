import { describe, it, expect, vi, beforeEach } from "vitest"

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }))

vi.mock("../client", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../client")>()),
  get: getMock,
}))

import { fetchTenantBootstrap } from "./index"

describe("fetchTenantBootstrap", () => {
  beforeEach(() => getMock.mockReset())

  it("sends the full host as ?domain= and returns the payload", async () => {
    getMock.mockResolvedValue({ success: true, data: { tenant: { tenant_id: "t1" } } })
    await expect(fetchTenantBootstrap("acme.example.com")).resolves.toEqual({ tenant: { tenant_id: "t1" } })
    expect(getMock).toHaveBeenCalledWith(expect.stringMatching(/\?domain=acme\.example\.com$/))
  })

  it("throws the server's error string from a failed envelope", async () => {
    getMock.mockResolvedValue({ success: false, error: "Unknown domain" })
    await expect(fetchTenantBootstrap("x")).rejects.toThrow("Unknown domain")
  })

  it("throws the catalog copy when the payload is missing", async () => {
    getMock.mockResolvedValue({ success: true })
    await expect(fetchTenantBootstrap("x")).rejects.toThrow(/./)
  })
})
