import * as yup from 'yup'
import { lazyT } from '@/i18n'

// Every key here is submitted verbatim as the rate_limit_config body, and
// ValidateRateLimitConfig in internal/tenant/validation_setting.go 422s on the
// first field it does not recognise. Only enabled, per_ip, requests_per_window,
// window_duration_seconds, exempt_ips and endpoint_overrides are accepted — a
// field the backend has no concept of (there was a per_api_key here) makes the
// whole panel unsaveable, not just that one switch.
// The upper bounds ValidateRateLimitConfig enforces (requests_per_window 1-100000,
// window_duration_seconds 1-3600). An emptied box is `undefined`, so `required`
// reaches it (UIX-270).
export const RATE_LIMIT_MAX_REQUESTS = 100000
export const RATE_LIMIT_MAX_WINDOW_SECONDS = 3600

const boundedWhole = (max: number) =>
  yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(max, lazyT('validation.number.cannotExceed', { max }))

export const rateLimitConfigSchema = yup.object({
  enabled: yup.boolean().required(),
  requests_per_window: boundedWhole(RATE_LIMIT_MAX_REQUESTS),
  window_duration_seconds: boundedWhole(RATE_LIMIT_MAX_WINDOW_SECONDS),
  per_ip: yup.boolean().required(),
}).required()

export type RateLimitConfigFormData = yup.InferType<typeof rateLimitConfigSchema>
