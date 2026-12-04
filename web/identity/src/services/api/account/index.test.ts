import { beforeEach, describe, expect, it, vi } from 'vitest'
import { put } from '../client'
import { changePassword } from './index'

vi.mock('../client', async () => {
  const actual = await vi.importActual<typeof import('../client')>('../client')
  return {
    ...actual,
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    deleteRequest: vi.fn(),
  }
})

describe('changePassword', () => {
  beforeEach(() => {
    vi.mocked(put).mockReset()
  })

  it('reports the server verdict verbatim', async () => {
    vi.mocked(put).mockResolvedValue({
      success: true,
      data: { other_sessions_revoked: true, reauthentication_required: true },
    })

    await expect(changePassword('old', 'new')).resolves.toEqual({
      other_sessions_revoked: true,
      reauthentication_required: true,
    })
  })

  // client.ts turns an empty 200 into `{ success: true }`. Defaulting the missing
  // body to all-false let the UI say "Password changed successfully" for a
  // response that never said so — and the user was then silently signed out.
  it('refuses to invent a verdict when the response carries no body', async () => {
    vi.mocked(put).mockResolvedValue({ success: true })

    await expect(changePassword('old', 'new')).rejects.toThrow(/could not confirm it/)
  })
})
