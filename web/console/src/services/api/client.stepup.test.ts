import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { AxiosError, type AxiosAdapter } from 'axios'
import { post, STEP_UP_CANCELLED, isSilentError } from './client'
import { registerStepUpHandler } from './stepUp'
import { StepUpCancelledError } from './errors'

// A management API whose writes need an elevated session. The elevation lives
// in the httpOnly session cookie the step-up verify sets (UIX-114), so here it
// is server state the handler flips, never a header the client attaches.
function server() {
  const state = { elevated: false }
  // Snapshot the header per call: a retry mutates the same config object.
  const seen: { auth?: string }[] = []
  const adapter: AxiosAdapter = async (config) => {
    seen.push({ auth: config.headers.get('Authorization') as string | undefined })
    if (state.elevated) {
      return { data: { success: true }, status: 200, statusText: 'OK', headers: {}, config }
    }
    const response = { data: { code: 'step_up_required' }, status: 403, statusText: 'Forbidden', headers: {}, config }
    throw new AxiosError('forbidden', 'ERR_BAD_REQUEST', config, null, response)
  }
  return { state, seen, adapter }
}

describe('step-up in the API client (UIX-002, UIX-114)', () => {
  const handler = vi.fn<() => Promise<void>>()
  let unregister: () => void

  beforeEach(() => {
    handler.mockReset()
    unregister = registerStepUpHandler(handler)
  })
  afterEach(() => unregister())

  it('prompts once, retries on the session cookie, and never attaches a token', async () => {
    const { state, seen, adapter } = server()
    handler.mockImplementation(async () => { state.elevated = true })

    await post('/clients', {}, { adapter })
    await post('/clients/1/uris', {}, { adapter })

    expect(handler).toHaveBeenCalledTimes(1)
    // first try, retry, then a write that passes first time
    expect(seen).toHaveLength(3)
    expect(seen.every((c) => c.auth === undefined)).toBe(true)
  })

  it('re-prompts once the server window is over', async () => {
    const { state, adapter } = server()
    handler.mockImplementation(async () => { state.elevated = true })
    await post('/x', {}, { adapter })
    state.elevated = false
    await post('/x', {}, { adapter })

    expect(handler).toHaveBeenCalledTimes(2)
  })

  it('a cancelled prompt fails with a silent error', async () => {
    handler.mockRejectedValue(new StepUpCancelledError())
    const err = (await post('/x', {}, { adapter: server().adapter }).catch((e) => e)) as { code?: string }
    expect(err.code).toBe(STEP_UP_CANCELLED)
    expect(isSilentError(err)).toBe(true)
  })
})
