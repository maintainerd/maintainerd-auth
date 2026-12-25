/**
 * User Profile Form Validation Schema
 *
 * Mirrors the backend `ProfileRequestDTO` validation (internal/user/validation_profile.go):
 * only `first_name` is required; every other field is optional but, when present,
 * must satisfy the same length / format / enum rules. Empty inputs are normalised
 * to `undefined` so we never send empty strings (the backend uses NilOrNotEmpty).
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { maxChars } from './stringLength'

export const GENDER_VALUES = ['male', 'female', 'other', 'prefer_not_to_say'] as const

// An optional, trimmed string that becomes `undefined` when blank.
const optionalString = () =>
  yup
    .string()
    .transform((value: unknown) => {
      if (typeof value !== 'string') return undefined
      const trimmed = value.trim()
      return trimmed === '' ? undefined : trimmed
    })
    .optional()

export const userProfileSchema = yup.object({
  first_name: yup
    .string()
    .transform((value: unknown) => (typeof value === 'string' ? value.trim() : value))
    .required(lazyT('validation.userProfile.firstNameRequired'))
    .test(maxChars(100, lazyT('validation.userProfile.firstNameMax', { max: 100 }))),
  middle_name: optionalString().test(maxChars(100, lazyT('validation.userProfile.middleNameMax', { max: 100 }))),
  last_name: optionalString().test(maxChars(100, lazyT('validation.userProfile.lastNameMax', { max: 100 }))),
  display_name: optionalString().test(maxChars(100, lazyT('validation.userProfile.displayNameMax', { max: 100 }))),
  birthdate: optionalString().matches(/^\d{4}-\d{2}-\d{2}$/, lazyT('validation.userProfile.birthdateFormat')),
  gender: optionalString().oneOf(GENDER_VALUES as unknown as string[], lazyT('validation.userProfile.genderInvalid')),
  profile_url: optionalString()
    .test('is-http-url', lazyT('validation.userProfile.profileUrlInvalid'), (value) => {
      if (!value) return true
      try {
        const url = new URL(value)
        return url.protocol === 'http:' || url.protocol === 'https:'
      } catch {
        return false
      }
    })
    .test(maxChars(1000, lazyT('validation.userProfile.profileUrlMax', { max: 1000 }))),
})
