import * as yup from 'yup'
import { lazyT } from '@/i18n'

export const roleSchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.role.nameRequired'))
    .min(3, lazyT('validation.role.nameMin', { min: 3 }))
    .max(20, lazyT('validation.role.nameMax', { max: 20 }))
    .matches(
      /^[a-z0-9:-]+$/,
      lazyT('validation.role.namePattern')
    ),
  description: yup
    .string()
    .optional()
    .max(100, lazyT('validation.role.descriptionMax', { max: 100 })),
  status: yup
    .string()
    .oneOf(['active', 'inactive'], lazyT('validation.role.statusInvalid'))
    .required(lazyT('validation.role.statusRequired')),
})

export type RoleFormData = yup.InferType<typeof roleSchema>
