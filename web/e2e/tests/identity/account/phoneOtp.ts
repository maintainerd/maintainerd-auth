import { readFileSync, statSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect } from '@playwright/test'

// The phone-verification code of /account/phone. No SMS provider is configured,
// so the development build logs the code it could not deliver
// (MAINTAINERD_DEV_LOG_OTP, scripts/stack.sh), as lib/sms.ts reads login codes.
// The log redacts the number: take the first code after the caller's mark, and
// keep the specs that use this serial.
const SERVER_LOG = fileURLToPath(new URL('../../../.stack/server.log', import.meta.url))

export function logMark(): number {
  return statSync(SERVER_LOG).size
}

export async function phoneCodeAfter(mark: number): Promise<string> {
  let code = ''
  await expect
    .poll(
      () => {
        for (const line of readFileSync(SERVER_LOG).subarray(mark).toString('utf8').split('\n')) {
          if (!line.startsWith('{')) continue
          try {
            const entry = JSON.parse(line) as { msg?: string; otp?: string }
            if (entry.msg?.includes('phone-verification OTP') && /^\d{6}$/.test(entry.otp ?? '')) {
              code = entry.otp!
              return true
            }
          } catch {
            // a partial line
          }
        }
        return false
      },
      { message: 'no phone-verification code in .stack/server.log', timeout: 10_000 },
    )
    .toBe(true)
  return code
}
