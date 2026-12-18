import { createHmac } from 'node:crypto'

// RFC 6238 TOTP (SHA-1, 30 s), computed from the secret the stack returned at
// enrolment, so the suite types the code a real authenticator app would show.

const PERIOD = 30

function base32(secret: string): Buffer {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = ''
  for (const ch of secret.replace(/=+$/, '').toUpperCase()) {
    const v = alphabet.indexOf(ch)
    if (v < 0) throw new Error(`not base32: ${ch}`)
    bits += v.toString(2).padStart(5, '0')
  }
  const bytes = []
  for (let i = 0; i + 8 <= bits.length; i += 8) bytes.push(parseInt(bits.slice(i, i + 8), 2))
  return Buffer.from(bytes)
}

export function totpAt(secret: string, step: number, digits = 6): string {
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(step))
  const mac = createHmac('sha1', base32(secret)).update(counter).digest()
  const offset = mac[mac.length - 1] & 0x0f
  const value = (mac.readUInt32BE(offset) & 0x7fffffff) % 10 ** digits
  return value.toString().padStart(digits, '0')
}

export const currentStep = () => Math.floor(Date.now() / 1000 / PERIOD)

/**
 * The server accepts the previous, current and next step, each once (a replay
 * is refused), judged against ITS clock when the request lands. Hands out a
 * step never used for this secret; `last` is the last step already spent (e.g.
 * at enrolment). The oldest accepted step is only safe early in a step: a
 * request sent just before a boundary can land after it, and then step-1 is two
 * behind the server and refused ("invalid TOTP code"). So the floor is the
 * previous step for the first OLD_STEP_SAFE_MS of a step and the current step
 * after that, and a step is never handed out twice.
 */
const OLD_STEP_SAFE_MS = 20_000

export class Authenticator {
  constructor(
    private readonly secret: string,
    private last: number,
  ) {}

  private next(): number {
    const now = Date.now()
    const step = Math.floor(now / 1000 / PERIOD)
    const intoStepMs = now - step * PERIOD * 1000
    const floor = intoStepMs < OLD_STEP_SAFE_MS ? step - 1 : step
    return Math.max(floor, this.last + 1)
  }

  /** Resolves once an unused step is inside the accepted window. */
  async code(): Promise<string> {
    let step = this.next()
    // Only reached when the accepted steps are spent: wait for the clock.
    while (step > currentStep() + 1) {
      await new Promise((r) => setTimeout(r, 250))
      step = this.next()
    }
    this.last = step
    return totpAt(this.secret, step)
  }

  get lastStep(): number {
    return this.last
  }
}
