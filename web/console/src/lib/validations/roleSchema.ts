import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { minChars, maxChars } from './stringLength'

export const roleSchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.role.nameRequired'))
    .test(minChars(3, lazyT('validation.role.nameMin', { min: 3 })))
    .test(maxChars(20, lazyT('validation.role.nameMax', { max: 20 })))
    .matches(
      /^[a-z0-9:-]+$/,
      lazyT('validation.role.namePattern')
    ),
  description: yup
    .string()
    .optional()
    .test(maxChars(100, lazyT('validation.role.descriptionMax', { max: 100 }))),
  status: yup
    .string()
    .oneOf(['active', 'inactive'], lazyT('validation.role.statusInvalid'))
    .required(lazyT('validation.role.statusRequired')),
})

export type RoleFormData = yup.InferType<typeof roleSchema>
