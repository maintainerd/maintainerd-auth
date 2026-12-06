import { afterEach, describe, expect, it, vi } from 'vitest'
import { installApiDebug } from './debug'

const config = { BASE_URL: 'https://api.test', TIMEOUT: 1000, HEADERS: { 'Content-Type': 'application/json' } }
type DebugWindow = Window & { debugApiConnection?: () => Promise<void> }

describe('installApiDebug', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    delete (window as DebugWindow).debugApiConnection
  })

  it('puts a probe of the configured /health on window', async () => {
    vi.spyOn(console, 'log').mockImplementation(() => {})
    vi.spyOn(console, 'group').mockImplementation(() => {})
    vi.spyOn(console, 'groupEnd').mockImplementation(() => {})
    const fetchMock = vi.fn().mockResolvedValue(new Response('ok', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    installApiDebug(config)
    await (window as DebugWindow).debugApiConnection!()

    expect(fetchMock).toHaveBeenCalledWith('https://api.test/health', { method: 'GET', headers: config.HEADERS })
    expect(console.log).toHaveBeenCalledWith('✅ API Connection: SUCCESS')
  })

  it('logs a failed or unreachable probe instead of throwing', async () => {
    const log = vi.spyOn(console, 'log').mockImplementation(() => {})
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(console, 'group').mockImplementation(() => {})
    vi.spyOn(console, 'groupEnd').mockImplementation(() => {})
    installApiDebug(config)

    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('', { status: 503, statusText: 'Down' })))
    await (window as DebugWindow).debugApiConnection!()
    expect(log).toHaveBeenCalledWith('❌ API Connection: FAILED')

    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    await (window as DebugWindow).debugApiConnection!()
    expect(log).toHaveBeenCalledWith('  Error Message:', 'offline')
  })
})
