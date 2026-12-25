import { describe, it, expect, vi, beforeEach } from "vitest"

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }))

vi.mock("../client", async (importOriginal) => ({
  ...(await importOriginal<typeof import("../client")>()),
  get: getMock,
}))

import { fetchMembershipCandidates } from "./index"

describe("fetchMembershipCandidates (UIX-266)", () => {
  beforeEach(() => getMock.mockReset())

  it("puts search, page and limit in the query string, not in the request config", async () => {
    getMock.mockResolvedValue({ success: true, data: { rows: [], total: 0, page: 1, limit: 100, total_pages: 0 } })

    await fetchMembershipCandidates({ search: "ada lovelace", page: 2, limit: 100 })

    expect(getMock).toHaveBeenCalledTimes(1)
    expect(getMock).toHaveBeenCalledWith("/users/membership-candidates?search=ada+lovelace&page=2&limit=100")
  })

  it("sends no query string when there is nothing to send", async () => {
    getMock.mockResolvedValue({ success: true, data: { rows: [], total: 0, page: 1, limit: 20, total_pages: 0 } })

    await fetchMembershipCandidates({ search: undefined })

    expect(getMock).toHaveBeenCalledWith("/users/membership-candidates")
  })
})
