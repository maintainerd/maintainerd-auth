import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { maxChars } from './stringLength'

export const maintenanceConfigSchema = yup.object({
  enabled: yup.boolean().required(),
  // The server refuses a message that is only whitespace ("message cannot be empty").
  message: yup
    .string()
    .required(lazyT('validation.maintenanceConfig.messageRequired'))
    .test('not-blank', lazyT('validation.maintenanceConfig.messageRequired'), (value) => !value || value.trim() !== '')
    .test(maxChars(500, lazyT('validation.maintenanceConfig.messageMax', { max: 500 }))),
  scheduled_start: yup.string().nullable().default(null),
  scheduled_end: yup
    .string()
    .nullable()
    .default(null)
    // ValidateMaintenanceConfig in internal/tenant/validation_setting.go refuses
    // a window whose start is not strictly before its end. Checking it here puts
    // the message on the offending field instead of surfacing the rejection as a
    // bare error toast after the round trip.
    .test('after-scheduled-start', lazyT('validation.maintenanceConfig.scheduledEndAfterStart'), function (value) {
      const start = this.parent.scheduled_start
      if (!start || !value) return true
      const startTime = new Date(start).getTime()
      const endTime = new Date(value).getTime()
      // An unparseable half of the range is not this rule's failure to report.
      if (Number.isNaN(startTime) || Number.isNaN(endTime)) return true
      return startTime < endTime
    }),
}).required()

export type MaintenanceConfigFormData = yup.InferType<typeof maintenanceConfigSchema>
