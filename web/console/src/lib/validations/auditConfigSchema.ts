import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const auditConfigSchema = yup.object({
  enabled: yup.boolean().required(),
  retention_days: yup.number().required().min(1, lazyT('validation.number.atLeast', { min: 1 })).integer(),
  pii_masking: yup.boolean().required(),
  log_level: yup.string().required().oneOf(['debug', 'info', 'warn', 'critical'], lazyT('validation.auditConfig.logLevelInvalid')),
}).required()

export type AuditConfigFormData = yup.InferType<typeof auditConfigSchema>
