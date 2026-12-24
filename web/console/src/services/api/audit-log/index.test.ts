import { describe, it, expect, vi, beforeEach } from "vitest"

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }))

vi.mock("../client", () => ({ get: getMock }))

import { fetchAuditLogResourceTypes } from "./index"

describe("fetchAuditLogResourceTypes (UIX-274)", () => {
  beforeEach(() => vi.clearAllMocks())

  it("reads the resource types the server holds", async () => {
    getMock.mockResolvedValue({ success: true, data: ["profile", "route"] })
    await expect(fetchAuditLogResourceTypes()).resolves.toEqual(["profile", "route"])
    expect(getMock).toHaveBeenCalledWith("/management-audit-log/resource-types")
  })
})
