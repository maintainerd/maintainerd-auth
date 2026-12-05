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
 * is refused). Hands out the oldest step still accepted and never used for this
 * secret; `last` is the last step already spent (e.g. at enrolment).
 */
export class Authenticator {
  constructor(
    private readonly secret: string,
    private last: number,
  ) {}

  /** Resolves once an unused step is inside the accepted window. */
  async code(): Promise<string> {
    let step = Math.max(currentStep() - 1, this.last + 1)
    // Only reached on a third code inside one 30 s window: wait for the clock.
    while (step > currentStep() + 1) {
      await new Promise((r) => setTimeout(r, 250))
      step = Math.max(currentStep() - 1, this.last + 1)
    }
    this.last = step
    return totpAt(this.secret, step)
  }

  get lastStep(): number {
    return this.last
  }
}

