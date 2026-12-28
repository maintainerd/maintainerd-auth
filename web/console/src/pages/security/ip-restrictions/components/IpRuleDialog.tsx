/**
 * IP Rule Dialog Component
 */

import { useEffect } from 'react'
import { useForm, Controller } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { yupResolver } from '@hookform/resolvers/yup'
import * as yup from 'yup'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Button,
} from '@maintainerd/maintainerd-ui'
import { FormInputField } from '@maintainerd/auth-platform/components/form/FormInputField'
import { FormSelectField } from '@maintainerd/auth-platform/components/form/FormSelectField'
import type { IpRestrictionRule } from '@/services/api/ip-restriction-rules/types'
import { useSubmitOnce } from '@/hooks/useSubmitOnce'
import { isIpOrCidr } from '@/lib/ip'
import { lazyT } from '@/i18n'

const ipRuleSchema = yup.object({
  description: yup.string().required(lazyT('security.ipRestrictions.dialog.validation.descriptionRequired')),
  type: yup.string().oneOf(['allow', 'deny'] as const).required(lazyT('security.ipRestrictions.dialog.validation.typeRequired')),
  ipAddress: yup
    .string()
    .required(lazyT('security.ipRestrictions.dialog.validation.ipRequired'))
    .test(
      'ip-or-cidr',
      lazyT('security.ipRestrictions.dialog.validation.ipInvalid'),
      (value) => !value || isIpOrCidr(value),
    ),
  status: yup.string().oneOf(['active', 'inactive'] as const).required(lazyT('security.ipRestrictions.dialog.validation.statusRequired')),
})

type IpRuleFormData = yup.InferType<typeof ipRuleSchema>

interface IpRuleDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSubmit: (data: IpRuleFormData) => Promise<void>
  rule?: IpRestrictionRule
  isLoading?: boolean
}

export function IpRuleDialog({ open, onOpenChange, onSubmit, rule, isLoading }: IpRuleDialogProps) {
  const { t } = useTranslation()
  const { handleSubmit, reset, register, control, formState: { errors } } = useForm<IpRuleFormData>({
    resolver: yupResolver(ipRuleSchema),
    defaultValues: {
      description: '',
      type: 'allow',
      ipAddress: '',
      status: 'active',
    },
  })

  useEffect(() => {
    if (rule) {
      reset({
        description: rule.description,
        type: rule.type,
        ipAddress: rule.ipAddress,
        status: rule.status,
      })
    } else {
      reset({
        description: '',
        type: 'allow',
        ipAddress: '',
        status: 'active',
      })
    }
  }, [rule, reset, open])

  // One click, one request (UIX-291): a second submit while the first is in flight is ignored.
  // Only the validated callback is guarded, so preventDefault still runs on every submit.
  const handleFormSubmit = useSubmitOnce(async (data: IpRuleFormData) => {
    await onSubmit(data)
  })

  const handleFormSubmitWithStopPropagation = async (e: React.FormEvent<HTMLFormElement>) => {
    e.stopPropagation() // Prevent event from bubbling to parent form
    await handleSubmit(handleFormSubmit)(e)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[500px]">
        <DialogHeader>
          <DialogTitle>{rule ? t('security.ipRestrictions.dialog.editTitle') : t('security.ipRestrictions.dialog.addTitle')}</DialogTitle>
          <DialogDescription>
            {rule ? t('security.ipRestrictions.dialog.editDescription') : t('security.ipRestrictions.dialog.addDescription')}
          </DialogDescription>
        </DialogHeader>

        <form noValidate onSubmit={handleFormSubmitWithStopPropagation} className="space-y-4">
          <FormInputField
            label={t('security.ipRestrictions.dialog.ipAddress')}
            placeholder={t('security.ipRestrictions.dialog.ipAddressPlaceholder')}
            error={errors.ipAddress?.message}
            required
            {...register('ipAddress')}
          />

          <Controller
            name="type"
            control={control}
            render={({ field }) => (
              <FormSelectField
                label={t('security.ipRestrictions.dialog.type')}
                placeholder={t('security.ipRestrictions.dialog.typePlaceholder')}
                error={errors.type?.message}
                required
                options={[
                  { value: 'allow', label: t('security.ipRestrictions.dialog.typeOptions.allow') },
                  { value: 'deny', label: t('security.ipRestrictions.dialog.typeOptions.deny') },
                ]}
                value={field.value}
                onValueChange={field.onChange}
              />
            )}
          />

          <FormInputField
            label={t('security.ipRestrictions.dialog.description')}
            placeholder={t('security.ipRestrictions.dialog.descriptionPlaceholder')}
            error={errors.description?.message}
            required
            {...register('description')}
          />

          <Controller
            name="status"
            control={control}
            render={({ field }) => (
              <FormSelectField
                label={t('security.ipRestrictions.dialog.status')}
                placeholder={t('security.ipRestrictions.dialog.statusPlaceholder')}
                error={errors.status?.message}
                required
                options={[
                  { value: 'active', label: t('security.ipRestrictions.dialog.statusOptions.active') },
                  { value: 'inactive', label: t('security.ipRestrictions.dialog.statusOptions.inactive') },
                ]}
                value={field.value}
                onValueChange={field.onChange}
              />
            )}
          />

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={isLoading}
            >
              {t('common.actions.cancel')}
            </Button>
            <Button type="submit" disabled={isLoading}>
              {isLoading ? t('security.ipRestrictions.dialog.saving') : rule ? t('security.ipRestrictions.dialog.update') : t('security.ipRestrictions.dialog.add')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
