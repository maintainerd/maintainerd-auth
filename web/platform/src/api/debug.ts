/**
 * API Debug Utilities
 * Helper functions for debugging API connectivity issues. Development only:
 * each app's client loads this module behind `import.meta.env.DEV`.
 */

/** The parts of an app's API_CONFIG the probe reads. */
interface DebugApiConfig {
  BASE_URL: string
  TIMEOUT: number
  HEADERS: Record<string, string>
}

async function debugApiConnection(config: DebugApiConfig) {
  console.group('🔍 API Connection Debug')

  // Log current configuration
  console.log('📋 Current API Configuration:')
  console.log('  Base URL:', config.BASE_URL)
  console.log('  Timeout:', config.TIMEOUT)
  console.log('  Headers:', config.HEADERS)
  console.log('  Environment:', import.meta.env.MODE)
  console.log('  Is Development:', import.meta.env.DEV)

  // Test basic connectivity
  console.log('\n🌐 Testing API Connectivity...')

  try {
    const testUrl = `${config.BASE_URL}/health`
    console.log('  Testing URL:', testUrl)

    const response = await fetch(testUrl, {
      method: 'GET',
      headers: config.HEADERS,
    })

    console.log('  Response Status:', response.status)
    console.log('  Response Headers:', Object.fromEntries(response.headers.entries()))

    if (response.ok) {
      const data = await response.text()
      console.log('  Response Data:', data)
      console.log('✅ API Connection: SUCCESS')
    } else {
      console.log('❌ API Connection: FAILED')
      console.log('  Status Text:', response.statusText)
    }
  } catch (error) {
    console.log('❌ API Connection: ERROR')
    console.error('  Error Details:', error)

    if (error instanceof Error) {
      console.log('  Error Name:', error.name)
      console.log('  Error Message:', error.message)
    }
  }

  console.groupEnd()
}

/** Puts `debugApiConnection()` on window for the browser console. */
export function installApiDebug(config: DebugApiConfig): void {
  console.log('🚀 Development mode detected - API debug info available')
  console.log('💡 Run debugApiConnection() in console to test API connectivity')
  ;(window as Window & { debugApiConnection?: () => Promise<void> }).debugApiConnection = () =>
    debugApiConnection(config)
}
