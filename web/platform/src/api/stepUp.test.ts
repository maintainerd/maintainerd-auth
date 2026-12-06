import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { registerStepUpHandler, requestStepUp } from './stepUp'

describe('step-up bridge', () => {
  let unregister: () => void
  const handler = vi.fn<() => Promise<void>>()

  beforeEach(() => {
    handler.mockReset()
    unregister = registerStepUpHandler(handler)
  })
  afterEach(() => unregister())

  it('shares one ceremony between concurrent callers', async () => {
    handler.mockResolvedValue(undefined)
    await Promise.all([requestStepUp(), requestStepUp()])
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('rejects when no dialog is mounted', async () => {
    unregister()
    await expect(requestStepUp()).rejects.toThrow("Step-up authentication is not available")
  })
})
