import { afterAll, afterEach, beforeAll } from "vitest"
import { setupServer } from "msw/node"

/**
 * The network for tests that exercise the real axios client (UIX-019): every
 * request answers from MSW handlers instead of a vi.mock of the service layer.
 * An unhandled request fails the test, so a page cannot silently depend on an
 * endpoint the test did not describe.
 */
export const server = setupServer()

/** Starts the server for the calling test file and resets handlers between tests. */
export function setupMswServer() {
  beforeAll(() => server.listen({ onUnhandledRequest: "error" }))
  afterEach(() => server.resetHandlers())
  afterAll(() => server.close())
}
