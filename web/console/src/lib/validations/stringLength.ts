/**
 * String length rules that count characters the way the server does.
 *
 * yup's string `.min()` / `.max()` compare `value.length`, which counts UTF-16
 * code units, so an emoji or a rare CJK character counts twice. The server
 * counts code points (`validation.RuneLength`), so a form built on `.max(n)`
 * refused values the server accepts (UIX-320). Every string length rule in this
 * folder goes through these two helpers instead:
 *
 *   yup.string().test(maxChars(500, lazyT('validation.x.max', { max: 500 })))
 */

import type { Message, TestConfig } from 'yup'

/** The number of code points in `value` (what Go's utf8.RuneCountInString returns). */
export function charCount(value: string): number {
  // Spreading a string walks code points, not UTF-16 units.
  return [...value].length
}

type StringTest = TestConfig<string | null | undefined>

/** At least `min` characters; an absent value passes (pair with `.required()`). */
export function minChars(min: number, message: Message<{ min: number }>): StringTest {
  return {
    name: 'minChars',
    exclusive: true,
    params: { min },
    message,
    skipAbsent: true,
    test: (value) => value == null || charCount(value) >= min,
  }
}

/** At most `max` characters; an absent value passes. */
export function maxChars(max: number, message: Message<{ max: number }>): StringTest {
  return {
    name: 'maxChars',
    exclusive: true,
    params: { max },
    message,
    skipAbsent: true,
    test: (value) => value == null || charCount(value) <= max,
  }
}
