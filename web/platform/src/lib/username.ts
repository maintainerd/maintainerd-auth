/**
 * The username rule, as the server applies it (valid.Username): letters, digits
 * and . _ - + ! # $ ^ ~, 3 to 50 characters, or the account's own email address.
 * Whose address it is stays the server's to check: it also moves such a username
 * along when the email changes.
 */
export const USERNAME_MIN = 3
export const USERNAME_MAX = 50
const EMAIL_MAX = 254

const USERNAME_REGEX = /^(?:[A-Za-z0-9._\-+!#$^~]+|[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,})$/

export type UsernameProblem = 'min' | 'max' | 'charset'

/** What is wrong with a non-empty username, or null. */
export function usernameProblem(username: string): UsernameProblem | null {
  const isEmail = username.includes('@')
  if (username.length < USERNAME_MIN) return 'min'
  if (username.length > (isEmail ? EMAIL_MAX : USERNAME_MAX)) return 'max'
  if (!USERNAME_REGEX.test(username)) return 'charset'
  return null
}
