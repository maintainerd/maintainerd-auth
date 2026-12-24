import { describe, it, expect, vi, beforeEach } from 'vitest'

const post = vi.fn()
vi.mock('../client', () => ({
  get: vi.fn(),
  post: (...a: unknown[]) => post(...a),
  patch: vi.fn(),
  put: vi.fn(),
  deleteRequest: vi.fn(),
}))

import { replayDelivery } from './index'

describe('replayDelivery (UIX-292)', () => {
  beforeEach(() => post.mockReset())

  it('posts the event and the endpoint it is replayed to, never the event alone', async () => {
    post.mockResolvedValue({ success: true, data: { message: 'queued' } })
    const result = await replayDelivery('endpoint-1', 'event-1')
    expect(post).toHaveBeenCalledWith('/webhook-replay', { event_id: 'event-1', webhook_endpoint_id: 'endpoint-1' })
    expect(result).toEqual({ message: 'queued' })
  })

  it('falls back to the envelope message, then to the default', async () => {
    post.mockResolvedValueOnce({ success: true, message: 'Replay initiated' })
    expect(await replayDelivery('e', 'v')).toEqual({ message: 'Replay initiated' })
    post.mockResolvedValueOnce({ success: true })
    expect((await replayDelivery('e', 'v')).message).toBeTruthy()
  })
})
