import { describe, it, expect, vi } from "vitest"
import { render, screen, act } from "@testing-library/react"
import type { ColumnDef, SortingState } from "@tanstack/react-table"
import { MemoryRouter, Routes, Route, useLocation } from "react-router-dom"
import {
  useServerDataTable,
  type FilterGroup,
  type UseServerDataTableOptions,
  type UseServerDataTableResult,
} from "./useServerDataTable"

interface Row {
  id: string
  name: string
}

const COLUMNS: ColumnDef<Row>[] = [
  { id: "name", accessorKey: "name", header: "Name" },
  // Every listing labels this column for display while the API column is created_at.
  { id: "Created", accessorKey: "created_at", header: "Created" },
  { id: "actions", header: "" },
]
const DEFAULT_SORT: SortingState = [{ id: "name", desc: false }]
const SEARCH_FIELDS = ["name"]
const FILTER_GROUPS: readonly FilterGroup[] = [
  { key: "status", label: "Status", options: ["active", "inactive"] },
]
/** Backed by an endpoint that splits the param on "," into an IN (...) clause. */
const MULTI_FILTER_GROUPS: readonly FilterGroup[] = [
  { key: "status", label: "Status", options: ["active", "inactive"], multiple: true },
]

/** Spy hook capturing the params the engine assembles. */
function makeUseData(result?: { rows: Row[]; total: number; total_is_estimate?: boolean }) {
  const spy = vi.fn()
  const useData = (params: Record<string, unknown>) => {
    spy(params)
    return {
      data: result,
      isLoading: false,
      error: null as Error | null,
    }
  }
  return { spy, useData }
}

interface HarnessProps {
  options: Omit<UseServerDataTableOptions<Row, Record<string, unknown>>, "columns">
  onResult?: (result: UseServerDataTableResult<Row>) => void
}

function Harness({ options, onResult }: HarnessProps) {
  const result = useServerDataTable<Row>({ columns: COLUMNS, ...options })
  onResult?.(result)
  return (
    <div>
      <span data-testid="rowcount">{result.table.getRowModel().rows.length}</span>
      <span data-testid="pagecount">{result.table.getPageCount()}</span>
      <span data-testid="search">{result.search}</span>
      <span data-testid="chips">{result.activeFilters.join("|")}</span>
    </div>
  )
}

function renderHarness(props: HarnessProps, route = "/") {
  return render(
    <MemoryRouter initialEntries={[route]}>
      <Routes>
        <Route path="/*" element={<Harness {...props} />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe("useServerDataTable", () => {
  it("uses defaults when the URL has no query params", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData },
    })
    expect(spy).toHaveBeenCalledWith(
      expect.objectContaining({
        page: 1,
        limit: 10,
        sort_by: "name",
        sort_order: "asc",
      }),
    )
    // No search/filter params present
    const params = spy.mock.calls[0][0]
    expect(params.name).toBeUndefined()
    expect(params.status).toBeUndefined()
    // pageCount when total=0
    expect(screen.getByTestId("pagecount").textContent).toBe("0")
  })

  // UIX-237: a listing whose server takes one `search` parameter declares
  // searchFields ["search"] and sends the term once; a list of columns would copy
  // it onto each, which the server ANDs.
  it("sends the term once as `search` for a listing whose server matches any column", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness({ options: { defaultSort: DEFAULT_SORT, searchFields: ["search"], useData } }, "/?search=billing")
    const params = spy.mock.calls.at(-1)?.[0]
    expect(params.search).toBe("billing")
    expect(params).not.toHaveProperty("name")
    expect(params).not.toHaveProperty("display_name")
    expect(params).not.toHaveProperty("description")
  })

  it("seeds state from URL query params (search, filter group, sort desc, page, limit)", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: MULTI_FILTER_GROUPS, useData },
      },
      "/t1?search=bob&status=active,inactive&sortBy=name&sortOrder=desc&page=3&limit=25",
    )
    expect(spy).toHaveBeenCalledWith(
      expect.objectContaining({
        page: 3,
        limit: 25,
        sort_by: "name",
        sort_order: "desc",
        name: "bob",
        status: "active,inactive",
      }),
    )
    expect(screen.getByTestId("search").textContent).toBe("bob")
    expect(screen.getByTestId("chips").textContent).toBe("Status: active, inactive")
  })

  it("uses a custom defaultPageSize when limit is absent", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData, defaultPageSize: 50 },
    })
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ limit: 50 }))
  })

  it("defaults filterGroups to empty (omitted) — no filter params, no chips", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData },
    })
    const params = spy.mock.calls[0][0]
    expect(params.status).toBeUndefined()
    expect(screen.getByTestId("chips").textContent).toBe("")
  })

  it("uses apiKey instead of key when assembling filter params", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    const groups: readonly FilterGroup[] = [
      { key: "status", apiKey: "state", label: "Status", options: ["active"] },
    ]
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: groups, useData },
      },
      "/t1?status=active",
    )
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ state: "active" }))
    const params = spy.mock.calls.at(-1)?.[0]
    expect(params.status).toBeUndefined()
  })

  it("falls back to defaultSort[0].id in apiParams when sorting is emptied", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    let captured: UseServerDataTableResult<Row> | undefined
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData },
      onResult: (r) => {
        captured = r
      },
    })
    act(() => {
      captured!.table.setSorting([])
    })
    const params = spy.mock.calls.at(-1)?.[0]
    expect(params.sort_by).toBe("name")
    expect(params.sort_order).toBe("asc")
  })

  it("returns rows=[] when data is undefined", () => {
    const { useData } = makeUseData(undefined)
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData },
    })
    expect(screen.getByTestId("rowcount").textContent).toBe("0")
    expect(screen.getByTestId("pagecount").textContent).toBe("0")
  })

  it("computes pageCount from total and exposes rows", () => {
    const { useData } = makeUseData({ rows: [{ id: "1", name: "a" }], total: 25 })
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData },
    })
    expect(screen.getByTestId("rowcount").textContent).toBe("1")
    // ceil(25 / 10) = 3
    expect(screen.getByTestId("pagecount").textContent).toBe("3")
  })

  it("clearFilters resets all groups", () => {
    const { useData } = makeUseData({ rows: [], total: 0 })
    let captured: UseServerDataTableResult<Row> | undefined
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData },
        onResult: (r) => {
          captured = r
        },
      },
      "/t1?status=active",
    )
    expect(captured!.activeFilters).toEqual(["Status: active"])
    act(() => {
      captured!.clearFilters()
    })
    expect(captured!.activeFilters).toEqual([])
  })
})

// Most list endpoints compare a filter param against the column verbatim; only the
// handlers that explicitly split on "," build an IN (...) clause. Serializing two
// selections as "a,b" to a verbatim endpoint matches the literal string "a,b" and
// returns zero rows, so the filter looked applied while guaranteeing an empty table.
// Multi-value is therefore opt-in per group via `multiple`.
describe("filter group arity", () => {
  it("clamps a single-select group seeded with several values from the URL", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData },
      },
      "/t1?status=active,inactive",
    )
    const params = spy.mock.calls.at(-1)?.[0]
    expect(params.status).toBe("inactive")
    expect(screen.getByTestId("chips").textContent).toBe("Status: inactive")
  })

  it("keeps every value for a group that opts in with multiple", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: MULTI_FILTER_GROUPS, useData },
      },
      "/t1?status=active,inactive",
    )
    const params = spy.mock.calls.at(-1)?.[0]
    expect(params.status).toBe("active,inactive")
  })

  it("clamps a multi-value setFilters call on a single-select group", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    let captured: UseServerDataTableResult<Row> | undefined
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData },
      onResult: (r) => {
        captured = r
      },
    })
    act(() => {
      captured!.setFilters({ status: ["active", "inactive"] })
    })
    expect(captured!.filters.status).toEqual(["inactive"])
    expect(spy.mock.calls.at(-1)?.[0].status).toBe("inactive")
  })

  it("keeps a multi-value setFilters call on a multiple group", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    let captured: UseServerDataTableResult<Row> | undefined
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: MULTI_FILTER_GROUPS, useData },
      onResult: (r) => {
        captured = r
      },
    })
    act(() => {
      captured!.setFilters({ status: ["active", "inactive"] })
    })
    expect(captured!.filters.status).toEqual(["active", "inactive"])
    expect(spy.mock.calls.at(-1)?.[0].status).toBe("active,inactive")
  })

  // The toolbar appends on check, so the newest value has to win — keeping the
  // first would leave the box the user just clicked unchecked and look like a
  // dead control.
  it("replaces the selection when a single-select group is toggled again", () => {
    const { useData } = makeUseData({ rows: [], total: 0 })
    let captured: UseServerDataTableResult<Row> | undefined
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData },
        onResult: (r) => {
          captured = r
        },
      },
      "/t1?status=active",
    )
    // How ListingToolbar reports a check: append to the group's current values.
    act(() => {
      captured!.setFilters({ status: [...captured!.filters.status, "inactive"] })
    })
    expect(captured!.filters.status).toEqual(["inactive"])
  })

  it("still clears to empty via an unchecking setFilters call", () => {
    const { useData } = makeUseData({ rows: [], total: 0 })
    let captured: UseServerDataTableResult<Row> | undefined
    renderHarness(
      {
        options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData },
        onResult: (r) => {
          captured = r
        },
      },
      "/t1?status=active",
    )
    act(() => {
      captured!.setFilters({ status: [] })
    })
    expect(captured!.filters.status).toEqual([])
    expect(captured!.activeFilters).toEqual([])
  })
})

// Listing columns carry a display id so the view-options menu reads well, but the
// backend sanitizes sort_by against a per-resource allowlist — sending "Created"
// made it fall back to its default, so every header click looked like a no-op.
describe("sort field resolution", () => {
  it("sends the column's API field, not its display id", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness(
      { options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData } },
      "/t1?sortBy=Created&sortOrder=desc",
    )
    expect(spy).toHaveBeenCalledWith(
      expect.objectContaining({ sort_by: "created_at", sort_order: "desc" }),
    )
  })

  it("resolves the default sort the same way", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness({
      options: {
        defaultSort: [{ id: "Created", desc: true }],
        searchFields: SEARCH_FIELDS,
        useData,
      },
    })
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ sort_by: "created_at" }))
  })

  // A column with no accessorKey (a composite cell) has nothing to map to, so the id
  // is passed through and the server's allowlist remains the last word.
  it("passes an unmapped id through unchanged", () => {
    const { spy, useData } = makeUseData({ rows: [], total: 0 })
    renderHarness(
      { options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData } },
      "/t1?sortBy=actions",
    )
    expect(spy).toHaveBeenCalledWith(expect.objectContaining({ sort_by: "actions" }))
  })

  it("returns the server total and whether it is an estimate (DAT-024)", () => {
    let latest: UseServerDataTableResult<Row> | undefined
    const { useData } = makeUseData({ rows: [{ id: "1", name: "a" }], total: 10000, total_is_estimate: true })
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData },
      onResult: (r) => (latest = r),
    })
    expect(latest?.rowCount).toBe(10000)
    expect(latest?.totalIsEstimate).toBe(true)
    // pageCount follows the capped total, so the pager keeps working.
    expect(screen.getByTestId("pagecount")).toHaveTextContent("1000")
  })

  it("an exact total is not flagged as an estimate", () => {
    let latest: UseServerDataTableResult<Row> | undefined
    const { useData } = makeUseData({ rows: [], total: 3 })
    renderHarness({
      options: { defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, useData },
      onResult: (r) => (latest = r),
    })
    expect(latest?.rowCount).toBe(3)
    expect(latest?.totalIsEstimate).toBe(false)
  })

  // UIX-277: the URL mirrors the state, so a cleared search or filter must leave it.
  describe("URL mirror", () => {
    function Probe() {
      return <span data-testid="url">{useLocation().search}</span>
    }
    function renderWithProbe(onResult: (r: UseServerDataTableResult<Row>) => void, route: string) {
      const { useData } = makeUseData({ rows: [], total: 0 })
      return render(
        <MemoryRouter initialEntries={[route]}>
          <Routes>
            <Route
              path="/*"
              element={
                <>
                  <Harness
                    options={{ defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData }}
                    onResult={onResult}
                  />
                  <Probe />
                </>
              }
            />
          </Routes>
        </MemoryRouter>,
      )
    }

    it("removes a filter from the URL when it is cleared", () => {
      let latest: UseServerDataTableResult<Row> | undefined
      renderWithProbe((r) => (latest = r), "/?status=active&search=bob")
      expect(screen.getByTestId("url").textContent).toContain("status=active")
      act(() => latest!.clearFilters())
      const url = screen.getByTestId("url").textContent ?? ""
      expect(url).not.toContain("status")
      expect(url).toContain("search=bob")
    })

    it("removes the search from the URL when it is emptied", () => {
      let latest: UseServerDataTableResult<Row> | undefined
      renderWithProbe((r) => (latest = r), "/?search=bob")
      act(() => latest!.setSearch(""))
      expect(screen.getByTestId("url").textContent).not.toContain("search")
    })

    it("writes a filter that is set and drops it again when emptied via setFilters", () => {
      let latest: UseServerDataTableResult<Row> | undefined
      renderWithProbe((r) => (latest = r), "/")
      act(() => latest!.setFilters({ status: ["inactive"] }))
      expect(screen.getByTestId("url").textContent).toContain("status=inactive")
      act(() => latest!.setFilters({ status: [] }))
      expect(screen.getByTestId("url").textContent).not.toContain("status")
    })

    it("removes sortBy and sortOrder when sorting is cleared", () => {
      let latest: UseServerDataTableResult<Row> | undefined
      renderWithProbe((r) => (latest = r), "/?sortBy=name&sortOrder=desc")
      act(() => latest!.table.setSorting([]))
      const url = screen.getByTestId("url").textContent ?? ""
      expect(url).not.toContain("sortBy")
      expect(url).not.toContain("sortOrder")
    })
  })
})

describe("useServerDataTable pages", () => {
  function renderAt(url: string, result?: { rows: Row[]; total: number }) {
    const { spy, useData } = makeUseData(result)
    let latest!: UseServerDataTableResult<Row>
    render(
      <MemoryRouter initialEntries={[url]}>
        <Harness options={{ defaultSort: DEFAULT_SORT, searchFields: SEARCH_FIELDS, filterGroups: FILTER_GROUPS, useData }} onResult={(r) => { latest = r }} />
      </MemoryRouter>,
    )
    return { last: () => spy.mock.calls.at(-1)?.[0] as Record<string, unknown>, table: () => latest }
  }
  const row = { id: "1", name: "a" }

  it("goes back to the first page on a new search, filter or order", () => {
    for (const change of [
      (t: UseServerDataTableResult<Row>) => t.setSearch("x"),
      (t: UseServerDataTableResult<Row>) => t.setFilters({ status: ["active"] }),
      (t: UseServerDataTableResult<Row>) => t.clearFilters(),
      (t: UseServerDataTableResult<Row>) => t.table.setSorting([{ id: "name", desc: true }]),
    ]) {
      const { last, table } = renderAt("/?page=5", { rows: [row], total: 90 })
      expect(last().page).toBe(5)
      act(() => change(table()))
      expect(last().page).toBe(1)
    }
  })

  it("keeps the page when the search box only reports what it already shows", () => {
    const { last, table } = renderAt("/?page=5&search=x", { rows: [row], total: 90 })
    act(() => table().setSearch("x"))
    expect(last().page).toBe(5)
    act(() => table().setSearch(""))
    expect(last().page).toBe(1)
  })

  it("shows the last page when the asked one is past the end", () => {
    const { last } = renderAt("/?page=999", { rows: [], total: 25 })
    expect(last().page).toBe(3)
  })

  it.each(["/?page=abc&limit=0", "/?page=-1&limit=100000", "/?page=1.5&limit=x"])("ignores a page or size that is not one: %s", (url) => {
    const { last } = renderAt(url, { rows: [row], total: 1 })
    expect(last()).toMatchObject({ page: 1, limit: 10 })
  })
})
