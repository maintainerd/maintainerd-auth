import { expect, type Locator, type Page, type Request, type Response } from '@playwright/test'

// Double submit and rapid re-click (docs/qa/README.md, case D): however often
// the person clicks, the browser sends exactly one write.

export interface WriteMatch {
  method: 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  /** Matched against the request URL's pathname. */
  path: string | RegExp
}

function matches(request: Request, match: WriteMatch): boolean {
  if (request.method() !== match.method) return false
  const { pathname } = new URL(request.url())
  return typeof match.path === 'string' ? pathname === match.path : match.path.test(pathname)
}

/**
 * Runs `act`, waits for the first matching write to answer and for `settled`
 * (the UI state that follows it: a toast, a URL, a closed dialog), then asserts
 * that exactly one matching request left the browser. A duplicate is sent at
 * click time, so by the time the UI has settled it would have been counted.
 * Returns the one response.
 */
export async function expectExactlyOneWrite(
  page: Page,
  match: WriteMatch,
  act: () => Promise<unknown>,
  settled: () => Promise<unknown>,
): Promise<Response> {
  const sent: Request[] = []
  const onRequest = (request: Request) => {
    if (matches(request, match)) sent.push(request)
  }
  page.on('request', onRequest)
  try {
    const response = page.waitForResponse((r) => matches(r.request(), match))
    await act()
    const first = await response
    await settled()
    expect(sent.map((r) => `${r.method()} ${new URL(r.url()).pathname}`), 'writes sent by the browser').toHaveLength(1)
    return first
  } finally {
    page.off('request', onRequest)
  }
}

/**
 * Asserts that `act` sends no matching write at all (client-side validation,
 * a cancelled dialog). `settled` is the state that proves the act finished.
 */
export async function expectNoWrite(page: Page, match: WriteMatch, act: () => Promise<unknown>, settled: () => Promise<unknown>): Promise<void> {
  const sent: string[] = []
  const onRequest = (request: Request) => {
    if (matches(request, match)) sent.push(request.url())
  }
  page.on('request', onRequest)
  try {
    await act()
    await settled()
    expect(sent, 'no write may leave the browser').toEqual([])
  } finally {
    page.off('request', onRequest)
  }
}

/** Two clicks in a row with no pause between them: a double click on a submit button. */
export async function rapidClick(target: Locator): Promise<void> {
  await target.click({ clickCount: 2, delay: 0 })
}
