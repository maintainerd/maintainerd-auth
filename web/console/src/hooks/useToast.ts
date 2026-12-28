/**
 * Custom hook for toast notifications
 * Provides consistent toast messaging across the application
 */

import { useCallback } from "react"
import { toast } from "react-toastify"
import { errorKind, isSilentError } from "@/services/api/errors"
import i18n from "@/i18n"
import { flattenDetails } from "@/lib/errorDetails"
import type { ParsedError } from "@maintainerd/auth-platform/form/serverErrors"
import { fieldLabel, spellField, spellLeadingField } from "@maintainerd/auth-platform/form/fieldWords"

export interface UseToastOptions {
  defaultErrorTitle?: string
  defaultErrorDescription?: string
}

// Array positions are numbered from 1 and shown only when the list has several
// entries; "Document › Statement 2 › Action: …" points at the entry to fix.
function describePath(details: object, path: string[]): string {
  const parts: string[] = []
  let node: unknown = details
  for (const key of path) {
    const siblings = node && typeof node === 'object' ? Object.keys(node).length : 0
    node = (node as Record<string, unknown> | undefined)?.[key]
    if (/^\d+$/.test(key)) {
      if (siblings > 1 && parts.length) parts[parts.length - 1] += ` ${Number(key) + 1}`
    } else {
      parts.push(fieldLabel(key))
    }
  }
  return parts.join(' › ')
}

/** "redirect_uris: must not be blank" → "Redirect URIs must not be blank"; nested details are flattened (UIX-244).
 *  A message that is a whole sentence already names its field, so it stands alone. */
export function describeFieldErrors(details: object): string {
  return flattenDetails(details)
    .map(({ path, message: raw }) => {
      const message = spellField(raw, path[path.length - 1])
      if (path.length === 1 && /^[A-Z]/.test(message)) return message
      return i18n.t("errors.fieldError", { field: describePath(details, path), message })
    })
    .join('; ')
}

// "Saved: 3 fields updated" — one catalog pattern, not concatenation (UIX-018).
function withDetail(message: string, detail: string): string {
  return i18n.t("errors.withDetail", { message, detail })
}

export function useToast(options: UseToastOptions = {}) {
  const {
    defaultErrorDescription = i18n.t("errors.unexpected")
  } = options

  const showError = useCallback((
    error: unknown,
    _title?: string,
    description?: string
  ) => {
    if (isSilentError(error)) return
    let errorMessage = description || defaultErrorDescription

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
          } else if (typeof details === 'object') {
            // Field errors, labelled for a person rather than by backend key
            // (UIX-004); forms also place them on the fields.
            errorMessage = withDetail(apiErrorMessage, describeFieldErrors(details))
          }
        } else {
          errorMessage = spellLeadingField(apiErrorMessage)
        }
      }
    } else if (typeof error === 'string') {
      errorMessage = error
    } else if (error && typeof error === 'object' && 'message' in error) {
      errorMessage = String(error.message)
    }

    // Deduped by message, like query failures: a burst of one failure is one toast.
    toast.error(errorMessage, { toastId: errorMessage })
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

    if (error instanceof Error) {
      message = error.message

      // Check if this is an API error with responseData
      const apiError = error as { responseData?: { error: string; details?: unknown } }
      if (apiError.responseData) {
        const { error: apiErrorMessage, details } = apiError.responseData

        if (details) {
          if (typeof details === 'string') {
            // Simple string details
            message = withDetail(apiErrorMessage, details)
          } else if (typeof details === 'object') {
            // Object with field-specific errors - this is a validation error
            fieldErrors = Object.fromEntries(
              Object.entries(details as Record<string, string>).map(([key, value]) => [key, typeof value === 'string' ? spellField(value, key) : value]),
            )
            message = apiErrorMessage
            isValidationError = true
          }
        } else {
          message = spellLeadingField(apiErrorMessage)
        }
      }
    } else if (typeof error === 'string') {
      message = error
    } else if (error && typeof error === 'object' && 'message' in error) {
      message = String(error.message)
    }

    return {
      message,
      fieldErrors,
      isValidationError,
      isConflict: errorKind(error) === 'conflict',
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
