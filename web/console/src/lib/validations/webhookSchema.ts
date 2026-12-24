/**
 * Webhook Form Validation Schema
 * Yup validation schema for webhook-endpoint forms.
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { maxChars } from './stringLength'

export const webhookSchema = yup.object({
  url: yup
    .string()
    .required(lazyT('validation.webhook.urlRequired'))
    .url(lazyT('validation.webhook.urlInvalid'))
    // The server accepts https endpoints only (private addresses stay a server rule).
    .test('https', lazyT('validation.webhook.urlHttps'), (value) => !value || /^https:\/\//i.test(value))
    .test(maxChars(2048, lazyT('validation.webhook.urlMax', { max: 2048 }))),
  description: yup
    .string()
    .test(maxChars(500, lazyT('validation.webhook.descriptionMax', { max: 500 })))
    .default(''),
  subscribeAll: yup
    .boolean()
    .required()
    .default(true),
  maxRetries: yup
    .number()
    .typeError(lazyT('validation.webhook.maxRetriesType'))
    .required(lazyT('validation.webhook.maxRetriesRequired'))
    .integer(lazyT('validation.webhook.maxRetriesInteger'))
    .min(0, lazyT('validation.webhook.maxRetriesMin', { min: 0 }))
    .max(10, lazyT('validation.webhook.maxRetriesMax', { max: 10 })),
  timeoutSeconds: yup
    .number()
    .typeError(lazyT('validation.webhook.timeoutType'))
    .required(lazyT('validation.webhook.timeoutRequired'))
    .integer(lazyT('validation.webhook.timeoutInteger'))
    .min(1, lazyT('validation.webhook.timeoutMin', { min: 1 }))
    .max(120, lazyT('validation.webhook.timeoutMax', { max: 120 })),
  status: yup
    .string()
    .oneOf(['active', 'inactive'], lazyT('validation.webhook.statusInvalid'))
    .required(lazyT('validation.webhook.statusRequired')),
})

export type WebhookFormData = {
  url: string
  description: string
  subscribeAll: boolean
  maxRetries: number
  timeoutSeconds: number
  status: 'active' | 'inactive'
}
