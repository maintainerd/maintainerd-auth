import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { AxiosError, type AxiosAdapter } from 'axios'
import { post, STEP_UP_CANCELLED, isSilentError } from './client'
import { clearElevatedToken, registerStepUpHandler, StepUpCancelledError, type StepUpCredential } from './stepUp'

// A management API whose writes need a step-up token the server still accepts.
function server(accepted: Set<string>) {
  // Snapshot the header per call: a retry mutates the same config object.
  const seen: { auth?: string }[] = []
  const adapter: AxiosAdapter = async (config) => {
    const auth = config.headers.get('Authorization') as string | undefined
    seen.push({ auth })
    if (auth && accepted.has(auth.replace('Bearer ', ''))) {
      return { data: { success: true }, status: 200, statusText: 'OK', headers: {}, config }
    }
    const response = { data: { code: 'step_up_required' }, status: 403, statusText: 'Forbidden', headers: {}, config }
    throw new AxiosError('forbidden', 'ERR_BAD_REQUEST', config, null, response)
  }
  return { seen, adapter }
}

describe('step-up in the API client (UIX-002)', () => {
  const handler = vi.fn<() => Promise<StepUpCredential>>()
  let unregister: () => void

  beforeEach(() => {
    clearElevatedToken()
    handler.mockReset()
    unregister = registerStepUpHandler(handler)
  })
  afterEach(() => unregister())

  it('prompts once, retries, and reuses the elevation for later writes', async () => {
    handler.mockResolvedValue({ access_token: 't1', expires_in: 900, step_up_expires_in: 300 })
    const { seen, adapter } = server(new Set(['t1']))

    await post('/clients', {}, { adapter })
    await post('/clients/1/uris', {}, { adapter })
    await post('/clients/1/uris', {}, { adapter })

    expect(handler).toHaveBeenCalledTimes(1)
    // first try, retry, then two writes that pass first time
    expect(seen).toHaveLength(4)
    expect(seen[2].auth).toBe('Bearer t1')
  })

  it('re-prompts once when the server rejects the reused elevation', async () => {
    handler.mockResolvedValueOnce({ access_token: 'old', expires_in: 900, step_up_expires_in: 300 })
    await post('/x', {}, { adapter: server(new Set(['old'])).adapter })

    handler.mockResolvedValueOnce({ access_token: 'new', expires_in: 900, step_up_expires_in: 300 })
    const { seen, adapter } = server(new Set(['new']))
    await post('/x', {}, { adapter })

    expect(handler).toHaveBeenCalledTimes(2)
    expect(seen.map((c) => c.auth)).toEqual(['Bearer old', 'Bearer new'])
  })

  it('a cancelled prompt fails with a silent error', async () => {
    handler.mockRejectedValue(new StepUpCancelledError())
    const err = (await post('/x', {}, { adapter: server(new Set()).adapter }).catch((e) => e)) as { code?: string }
    expect(err.code).toBe(STEP_UP_CANCELLED)
    expect(isSilentError(err)).toBe(true)
  })
})
