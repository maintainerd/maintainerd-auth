import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const sessionSettingsSchema = yup.object({
  access_token_ttl_minutes: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(60, lazyT('validation.number.cannotExceed', { max: 60 })),
  refresh_token_ttl_days: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(365, lazyT('validation.number.cannotExceed', { max: 365 })),
  max_concurrent_sessions: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(10000, lazyT('validation.number.cannotExceed', { max: 10000 })),
  idle_timeout_minutes: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(525600, lazyT('validation.number.cannotExceed', { max: 525600 })),
  absolute_timeout_hours: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(8760, lazyT('validation.number.cannotExceed', { max: 8760 })),
  rotate_refresh_tokens: yup.boolean().required(),
  refresh_token_reuse_interval_seconds: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(0, lazyT('validation.number.cannotBeNegative'))
    .max(86400, lazyT('validation.number.cannotExceed', { max: 86400 })),
  // The server refuses SameSite=None on a cookie that is not Secure.
  cookie_secure: yup
    .boolean()
    .required()
    .test('secure-for-none', lazyT('validation.securityRules.sameSiteNoneNeedsSecure'), function (value) {
      return !(this.parent.cookie_same_site === 'None' && value === false)
    }),
  cookie_http_only: yup.boolean().required(),
  cookie_same_site: yup
    .string()
    .required()
    .oneOf(['Strict', 'Lax', 'None']),
  revoke_sessions_on_password_change: yup.boolean().required(),
}).required()

export type SessionSettingsFormData = yup.InferType<typeof sessionSettingsSchema>
