import { readFileSync, statSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect } from '@playwright/test'

// The stack has no SMS provider configured, so the development build logs each
// login OTP it could not deliver (MAINTAINERD_DEV_LOG_OTP, scripts/stack.sh).
// The log redacts the phone number, so a spec takes the first code logged after
// its own mark; only one spec sends SMS codes.
const SERVER_LOG = fileURLToPath(new URL('../.stack/server.log', import.meta.url))

/** The current end of the server log: codes logged after it belong to the caller. */
export function smsMark(): number {
  return statSync(SERVER_LOG).size
}

/** Waits for the first SMS login code logged after `mark`. */
export async function smsCodeAfter(mark: number): Promise<string> {
  let code: string | undefined
  await expect
    .poll(() => {
      const lines = readFileSync(SERVER_LOG).subarray(mark).toString('utf8').split('\n')
      for (const line of lines) {
        if (!line.startsWith('{')) continue
        const entry = JSON.parse(line) as { msg?: string; otp?: string }
        if (entry.msg?.includes('login OTP') && /^\d{6}$/.test(entry.otp ?? '')) {
          code = entry.otp
          return true
        }
      }
      return false
    }, { message: 'no SMS login code in .stack/server.log', timeout: 10_000 })
    .toBe(true)
  return code!
}
