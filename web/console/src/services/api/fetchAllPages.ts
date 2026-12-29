/** The most rows the server gives at once (pagination.MaxPageSize). */
export const MAX_PAGE_SIZE = 100
/** Stops a list that never ends; nothing shown whole comes near this. */
const MAX_PAGES = 20

/** Every row of a paged list, for a view that shows all of it at once. */
export async function fetchAllPages<T>(
  fetchPage: (page: number) => Promise<{ rows: T[]; total_pages: number }>,
): Promise<T[]> {
  const first = await fetchPage(1)
  const rest = Array.from({ length: Math.min(first.total_pages, MAX_PAGES) - 1 }, (_, index) => index + 2)
  const pages = await Promise.all(rest.map(fetchPage))
  return [first, ...pages].flatMap((page) => page.rows)
}
