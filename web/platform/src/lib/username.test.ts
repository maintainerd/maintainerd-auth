import { describe, expect, it } from 'vitest'
import { usernameProblem } from './username'

describe('usernameProblem (IDP-051)', () => {
  it.each([
    ['ada', null],
    ['Ada.L_1-x', null],
    ['a+b!#$^~', null],
    ['Ada@Corp.com', null],
    [`${'x'.repeat(60)}@corp.com`, null],
    ['ab', 'min'],
    ['x'.repeat(51), 'max'],
    ['ada lovelace', 'charset'],
    ['a@b@corp.com', 'charset'],
    ['has@sign', 'charset'],
    ['a@b.c', 'charset'],
    [' ada ', 'charset'],
    ['<b>ada', 'charset'],
  ])('%s is %s', (username, want) => {
    expect(usernameProblem(username)).toBe(want)
  })
})
