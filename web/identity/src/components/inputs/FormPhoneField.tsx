import { forwardRef } from 'react'
import { useTranslation } from 'react-i18next'
import { FormInputField, type FormInputFieldProps } from '@/components/form'

export type FormPhoneFieldProps = Omit<FormInputFieldProps, 'type' | 'inputMode' | 'autoComplete'>

export const FormPhoneField = forwardRef<HTMLInputElement, FormPhoneFieldProps>((props, ref) => {
  const { t } = useTranslation()
  return (
    <FormInputField
      ref={ref}
      type="tel"
      autoComplete="tel"
      inputMode="tel"
      placeholder={t('components.inputs.phonePlaceholder')}
      {...props}
    />
  )
})

FormPhoneField.displayName = 'FormPhoneField'
