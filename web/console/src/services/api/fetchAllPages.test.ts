import { describe, expect, it, vi } from "vitest"
import { fetchAllPages } from "./fetchAllPages"

const pages = (total: number) => vi.fn((page: number) => Promise.resolve({ rows: [`row ${page}`], total_pages: total }))

describe("fetchAllPages", () => {
  it("joins the rows of every page, in order", async () => {
    await expect(fetchAllPages(pages(3))).resolves.toEqual(["row 1", "row 2", "row 3"])
  })

  it("asks once for a list without rows", async () => {
    const fetchPage = vi.fn(() => Promise.resolve({ rows: [], total_pages: 0 }))
    await expect(fetchAllPages(fetchPage)).resolves.toEqual([])
    expect(fetchPage).toHaveBeenCalledTimes(1)
  })

  it("stops after 20 pages, however many the server names", async () => {
    const fetchPage = pages(5000)
    await expect(fetchAllPages(fetchPage)).resolves.toHaveLength(20)
    expect(fetchPage).toHaveBeenCalledTimes(20)
  })
})
