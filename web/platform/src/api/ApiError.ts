// The server words its errors as Go errors, "account is not active"; on a page
// they stand alone, so they start like a sentence. A field name (display_name)
// keeps its spelling.
const asSentence = (message: string) => message.replace(/^[a-z]+(?=[ ,'])/, (word) => word[0].toUpperCase() + word.slice(1))

/**
 * The one error the HTTP clients and the envelope helpers throw (ARC-017).
 * Each field is optional because each app's client fills the ones its backend
 * surface sends: the console reads `serverMessage`, identity reads
 * `requestId` and `uiLocales`.
 */
export class ApiError extends Error {
  public status: number
  public code?: string
  public requestId?: string
  // A pushed (PAR) authorize request's ui_locales, which the browser URL does
  // not carry; returned with login_required so the login page can honour it.
  public uiLocales?: string
  // Seconds to wait before retrying, parsed from the `Retry-After` response
  // header (present on 429/503). Undefined when the server did not send one.
  public retryAfter?: number
  /** The sentence the server sent, when it sent one (absent for fallbacks). */
  public serverMessage?: string
  public responseData?: {
    error: string | object
    details?: string | object
    success?: boolean
  }

  constructor({ message, status, code, requestId, retryAfter, uiLocales }: { message: string; status: number; code?: string; requestId?: string; retryAfter?: number; uiLocales?: string }) {
    super(asSentence(message))
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.requestId = requestId
    this.retryAfter = retryAfter
    this.uiLocales = uiLocales
  }
}
