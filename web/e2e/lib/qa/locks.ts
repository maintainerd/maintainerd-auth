import { mkdirSync, rmSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { expect } from '@playwright/test'

// One writer at a time for a resource every test in the tenant shares (a
// seeded template, the tenant's single email config, a security setting).
// Spec files run in parallel workers of one stack, so two tests writing the
// same singleton would overwrite each other. A directory is the lock; one older
// than five minutes belongs to a crashed test and is taken over. Locks are per
// machine, which is enough: every CI shard has its own stack.

const LOCKS = join(tmpdir(), 'maintainerd-qa-locks')

const dirOf = (name: string) => join(LOCKS, name.replace(/[^a-z0-9]/gi, '_'))

/** Takes the lock if it is free (or its holder crashed); true when taken. */
function tryLock(name: string): boolean {
  mkdirSync(LOCKS, { recursive: true })
  const dir = dirOf(name)
  try {
    mkdirSync(dir)
    return true
  } catch {
    try {
      if (Date.now() - statSync(dir).mtimeMs > 300_000) rmSync(dir, { recursive: true, force: true })
    } catch {
      // released between the two calls: the next poll takes it
    }
    return false
  }
}

/** Runs `fn` holding the first free lock of `names` (several interchangeable resources), releasing it however `fn` ends. */
export async function withAnyLock<T>(names: string[], fn: (name: string) => Promise<T>): Promise<T> {
  let held = ''
  await expect
    .poll(
      () => {
        held = names.find(tryLock) ?? ''
        return held !== ''
      },
      { timeout: 150_000, intervals: [100, 250, 500], message: `waiting for one of ${names.join(', ')}` },
    )
    .toBe(true)
  try {
    return await fn(held)
  } finally {
    rmSync(dirOf(held), { recursive: true, force: true })
  }
}

/** Runs `fn` holding the named lock, releasing it however `fn` ends. */
export const withLock = <T>(name: string, fn: () => Promise<T>): Promise<T> => withAnyLock([name], fn)
