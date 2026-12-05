/**
 * Custom hook for toast notifications
 * Provides consistent toast messaging across the application
 */

import { useCallback } from "react"
import { toast } from "react-toastify"
import i18n from "@/i18n"

export interface UseToastOptions {
  defaultErrorTitle?: string
  defaultErrorDescription?: string
}

export interface ParsedError {
  message: string
  fieldErrors?: Record<string, string>
  isValidationError: boolean
}

// "Saved: 3 fields updated" — one catalog pattern, not concatenation (UIX-117).
function withDetail(message: string, detail: string): string {
  return i18n.t("errors.withDetail", { message, detail })
}

export function useToast(options: UseToastOptions = {}) {
  const {
    defaultErrorDescription = i18n.t("errors.unexpected")
  } = options

  // The second positional argument is the caller's fallback message. It was
  // named `_title` and never read, so the ~35 call sites that pass one
  // ("Could not revoke session", "Recovery failed", …) were silently dropped:
  // when the underlying error carried no message — a network blip, an opaque
  // 500 — the user got the generic default instead of the intended text.
  const showError = useCallback((
    error: unknown,
    fallbackMessage?: string,
    description?: string
  ) => {
    let errorMessage = description || fallbackMessage || defaultErrorDescription

    // Extract error message from different error types
    if (error instanceof Error) {
      errorMessage = error.message

      // Check if this is an API error with responseData
      const apiError = error as { responseData?: { error: string; details?: unknown } }
      if (apiError.responseData) {
        const { error: apiErrorMessage, details } = apiError.responseData

        if (details) {
          if (typeof details === 'string') {
            // Simple string details
            errorMessage = withDetail(apiErrorMessage, details)
          } else if (typeof details === 'object' && details !== null) {
            // Field errors: the sentences only. Backend field keys
            // ("password: …") are not words a user should read (UIX-104).
            const fieldErrors = Object.values(details).map(String).join(' ')
            errorMessage = fieldErrors || String(apiErrorMessage)
          }
        } else {
          errorMessage = apiErrorMessage
        }
      }
    } else if (typeof error === 'string') {
      errorMessage = error
    } else if (error && typeof error === 'object' && 'message' in error) {
      errorMessage = String(error.message)
    }

    toast.error(errorMessage)
  }, [defaultErrorDescription])

  const showSuccess = useCallback((
    title: string,
    description?: string
  ) => {
    const message = description ? withDetail(title, description) : title
    toast.success(message)
  }, [])

  const showInfo = useCallback((
    title: string,
    description?: string
  ) => {
    const message = description ? withDetail(title, description) : title
    toast.info(message)
  }, [])

  const showWarning = useCallback((
    title: string,
    description?: string
  ) => {
    const message = description ? withDetail(title, description) : title
    toast.warning(message)
  }, [])

  const parseError = useCallback((error: unknown): ParsedError => {
    let message = defaultErrorDescription
    let fieldErrors: Record<string, string> | undefined
    let isValidationError = false

    // Read structurally: an ApiError, or a thunk's plain rejection carrying the
    // same responseData, so validation details survive the store (UIX-104).
    if (error && typeof error === 'object') {
      if ('message' in error) message = String(error.message)

      const apiError = error as { responseData?: { error: string; details?: unknown } }
      if (apiError.responseData) {
        const { error: apiErrorMessage, details } = apiError.responseData

        if (details) {
          if (typeof details === 'string') {
            // Simple string details
            message = withDetail(apiErrorMessage, details)
          } else if (typeof details === 'object' && details !== null) {
            // Object with field-specific errors - this is a validation error
            fieldErrors = details as Record<string, string>
            message = apiErrorMessage
            isValidationError = true
          }
        } else {
          message = apiErrorMessage
        }
      }
    } else if (typeof error === 'string') {
      message = error
    }

    return {
      message,
      fieldErrors,
      isValidationError
    }
  }, [defaultErrorDescription])

  return {
    showError,
    showSuccess,
    showInfo,
    showWarning,
    parseError
  }
}
