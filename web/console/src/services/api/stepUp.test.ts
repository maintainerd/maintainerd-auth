import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { clearElevatedToken, getElevatedToken, registerStepUpHandler, requestStepUp, type StepUpCredential } from './stepUp'

describe('step-up elevation reuse (UIX-002)', () => {
  let unregister: () => void
  const handler = vi.fn<() => Promise<StepUpCredential>>()

  beforeEach(() => {
    vi.useFakeTimers()
    clearElevatedToken()
    handler.mockReset()
    unregister = registerStepUpHandler(handler)
  })
  afterEach(() => {
    unregister()
    vi.useRealTimers()
  })

  it('keeps the token for the step-up window minus the skew, then drops it', async () => {
    handler.mockResolvedValue({ access_token: 'elev', expires_in: 900, step_up_expires_in: 120 })
    await expect(requestStepUp()).resolves.toBe('elev')
    expect(getElevatedToken()).toBe('elev')

    vi.advanceTimersByTime(120_000 - 15_000 - 1)
    expect(getElevatedToken()).toBe('elev')
    vi.advanceTimersByTime(1)
    expect(getElevatedToken()).toBeNull()
  })

  it('falls back to the default 300 s window when the server reports none', async () => {
    handler.mockResolvedValue({ access_token: 'elev', expires_in: 900 })
    await requestStepUp()
    vi.advanceTimersByTime(285_000 - 1)
    expect(getElevatedToken()).toBe('elev')
    vi.advanceTimersByTime(1)
    expect(getElevatedToken()).toBeNull()
  })

  it('clears on demand', async () => {
    handler.mockResolvedValue({ access_token: 'elev', expires_in: 900, step_up_expires_in: 300 })
    await requestStepUp()
    clearElevatedToken()
    expect(getElevatedToken()).toBeNull()
  })

  it('shares one ceremony between concurrent callers', async () => {
    handler.mockResolvedValue({ access_token: 'elev', expires_in: 900, step_up_expires_in: 300 })
    const [a, b] = await Promise.all([requestStepUp(), requestStepUp()])
    expect([a, b]).toEqual(['elev', 'elev'])
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('never writes the token to web storage', async () => {
    handler.mockResolvedValue({ access_token: 'elev-secret', expires_in: 900, step_up_expires_in: 300 })
    await requestStepUp()
    const stored = [...Object.values(window.localStorage), ...Object.values(window.sessionStorage)].join('|')
    expect(stored).not.toContain('elev-secret')
  })
})
