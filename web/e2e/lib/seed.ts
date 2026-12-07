import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

// What global-setup.ts seeded, handed to the specs through a file because
// Playwright runs global setup and the workers in separate processes.

export const SEED_FILE = fileURLToPath(new URL('../.stack/seed.json', import.meta.url))

// The stand-in relying party: a static page on the TLS edge; the specs read the
// code off its URL and exchange it from the runner. It sits on the deployment's
// registrable domain (first-party, ADR 0001): a client on another domain cannot
// finish a hosted sign-in today (see the UIX-118 Fix section).
export const RP = 'https://rp.e2e.localhost:4002'

export interface SeedUser {
  username: string
  password: string
  phone?: string
  totpSecret?: string
  totpLastStep?: number
  backupCodes?: string[]
}

export interface Seed {
  identityClientId: string
  rpClientId: string
  consentClientId: string
  suspendedTenant: string
  /** Seeding admins for lib/qa, one per parallel worker slot (acr=2 via TOTP). */
  qaOperators: SeedUser[]
  users: Record<
    | 'consoleSession'
    | 'consoleStepUp'
    | 'password'
    | 'totp'
    | 'forced'
    | 'promptLogin'
    | 'maxAge'
    | 'acr'
    | 'consent'
    | 'logout'
    | 'logoutRedirect'
    | 'recovery'
    | 'reauthReturn'
    | 'stateTamper'
    | 'sms',
    SeedUser
  >
}

export function readSeed(): Seed {
  return JSON.parse(readFileSync(SEED_FILE, 'utf8')) as Seed
}
