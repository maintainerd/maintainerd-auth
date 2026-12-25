import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const AUDIT_MAX_RETENTION_DAYS = 3650

export const auditConfigSchema = yup.object({
  enabled: yup.boolean().required(),
  // ValidateAuditConfig: retention_days 1-3650. An emptied box is `undefined` (UIX-270).
  retention_days: yup
    .number()
    .typeError(lazyT('validation.number.required'))
    .required(lazyT('validation.number.required'))
    .integer(lazyT('validation.number.wholeNumber'))
    .min(1, lazyT('validation.number.atLeast', { min: 1 }))
    .max(AUDIT_MAX_RETENTION_DAYS, lazyT('validation.number.cannotExceed', { max: AUDIT_MAX_RETENTION_DAYS })),
  pii_masking: yup.boolean().required(),
  log_level: yup.string().required().oneOf(['debug', 'info', 'warn', 'critical'], lazyT('validation.auditConfig.logLevelInvalid')),
}).required()

export type AuditConfigFormData = yup.InferType<typeof auditConfigSchema>
