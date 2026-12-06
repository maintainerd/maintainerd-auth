import { beforeEach, describe, expect, it, vi } from 'vitest'
import { get, put } from '../client'
import {
  fetchEmailConfig,
  fetchEmailConfigStatus,
  fetchSMSConfig,
  updateEmailConfig,
  updateSMSConfig,
} from './index'

vi.mock('../client', () => ({
  get: vi.fn(),
  put: vi.fn(),
  ApiError: class ApiError extends Error {
    constructor({ message }: { message: string }) {
      super(message)
    }
  },
}))
const getMock = vi.mocked(get)
const putMock = vi.mocked(put)

describe('notifier service', () => {
  beforeEach(() => vi.clearAllMocks())

  it('reads each channel config from its own endpoint', async () => {
    getMock.mockResolvedValue({ success: true, data: { status: 'active' } })

    await expect(fetchEmailConfig()).resolves.toEqual({ status: 'active' })
    await expect(fetchEmailConfigStatus()).resolves.toEqual({ status: 'active' })
    await expect(fetchSMSConfig()).resolves.toEqual({ status: 'active' })
    expect(getMock.mock.calls.map(([url]) => url)).toEqual(['/email-config', '/email-config/status', '/sms-config'])
  })

  it('writes each channel config to its own endpoint', async () => {
    putMock.mockResolvedValue({ success: true, data: { status: 'active' } })

    await updateEmailConfig({ provider: 'smtp' } as never)
    await updateSMSConfig({ provider: 'twilio' } as never)
    expect(putMock).toHaveBeenNthCalledWith(1, '/email-config', { provider: 'smtp' })
    expect(putMock).toHaveBeenNthCalledWith(2, '/sms-config', { provider: 'twilio' })
  })

  it('throws the server message on a failed envelope', async () => {
    getMock.mockResolvedValue({ success: false, message: 'Email is not configured' })

    await expect(fetchEmailConfig()).rejects.toThrow('Email is not configured')
  })
})
