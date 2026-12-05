import { useNavigate } from 'react-router-dom'
import { useForm, Controller } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { yupResolver } from '@hookform/resolvers/yup'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { DetailsContainer } from '@/components/container'
import { FormPageHeader } from '@/components/header'
import { FormInputField, FormSelectField, FormCheckboxField, FormSubmitButton, applyServerErrors, FormErrorSummary } from '@/components/form'
import { FormSwitchSubContainer } from '@/components/inputs'
import { useMfaConfig, useUpdateMfaConfig } from '@/hooks/useMfaConfig'
import { useToast } from '@/hooks/useToast'
import { ConfirmationDialog } from '@/components/dialog'
import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard'
import * as yup from 'yup'
import { lazyT } from '@/i18n'
import type { MfaConfigPayload } from '@/services/api/mfa-config/types'

const ALL_METHODS = ['totp', 'webauthn', 'sms', 'email_otp', 'recovery_code'] as const

const MODES = ['disabled', 'optional', 'enforced'] as const

const DIGITS = [6, 8] as const

const mfaConfigSchema = yup.object({
  mode: yup.string().oneOf(['disabled', 'optional', 'enforced']).required(),
  allowed_methods: yup.array().of(yup.string().defined()).min(1, lazyT('security.mfa.form.selectMethod')).required(),
  preferred_method: yup.string().required(),
  totp_issuer: yup.string().required(),
  totp_digits: yup.number().oneOf([6, 8]).required(),
  totp_period_seconds: yup.number().min(30).max(90).required(),
  trusted_device_period_days: yup.number().min(0).required(),
  grace_period_days: yup.number().min(0).required(),
  recovery_codes_count: yup.number().min(0).max(16).required(),
  admin_grace_period_days: yup.number().min(0).required(),
  allow_sms: yup.boolean().required(),
  allow_email_otp: yup.boolean().required(),
  require_mfa_for_sensitive_actions: yup.boolean().required(),
  step_up_ttl_minutes: yup.number().min(1).max(60).required(),
})

type MfaConfigFormData = yup.InferType<typeof mfaConfigSchema>

const BACKEND_FIELD_MAP: Record<string, keyof MfaConfigFormData> = {
  mode: 'mode',
  allowed_methods: 'allowed_methods',
  preferred_method: 'preferred_method',
  totp_issuer: 'totp_issuer',
  totp_digits: 'totp_digits',
  totp_period_seconds: 'totp_period_seconds',
  trusted_device_period_days: 'trusted_device_period_days',
  grace_period_days: 'grace_period_days',
  recovery_codes_count: 'recovery_codes_count',
  step_up_ttl_minutes: 'step_up_ttl_minutes',
  allow_sms: 'allow_sms',
  allow_email_otp: 'allow_email_otp',
  require_mfa_for_sensitive_actions: 'require_mfa_for_sensitive_actions',
}

export default function MfaConfigPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const methodOptions = ALL_METHODS.map((value) => ({ value, label: t(`security.mfa.form.methods.${value}`) }))
  const modeOptions = MODES.map((value) => ({ value, label: t(`security.mfa.modes.${value}`) }))
  const digitsOptions = DIGITS.map((digits) => ({ value: String(digits), label: t('security.mfa.values.digits', { count: digits }) }))
  const backTo = `/security?tab=mfa`

  const { data: savedConfig, isLoading, isError } = useMfaConfig()
  const updateMutation = useUpdateMfaConfig()

  const { handleSubmit, watch, setValue, setError, control, formState: { errors, isSubmitting, isDirty } } = useForm<MfaConfigFormData>({
    resolver: yupResolver(mfaConfigSchema),
    defaultValues: {
      mode: 'optional',
      allowed_methods: ['totp', 'webauthn', 'recovery_code'],
      preferred_method: 'webauthn',
      totp_issuer: 'Lula',
      totp_digits: 6,
      totp_period_seconds: 30,
      trusted_device_period_days: 14,
      grace_period_days: 30,
      recovery_codes_count: 10,
      admin_grace_period_days: 0,
      allow_sms: false,
      allow_email_otp: false,
      require_mfa_for_sensitive_actions: true,
      step_up_ttl_minutes: 5,
    },
    values: savedConfig ? {
      mode: (savedConfig.mode ?? 'optional') as MfaConfigFormData['mode'],
      allowed_methods: savedConfig.allowed_methods ?? ['totp', 'webauthn', 'recovery_code'],
      preferred_method: savedConfig.preferred_method ?? 'webauthn',
      totp_issuer: savedConfig.totp_issuer ?? 'Lula',
      totp_digits: savedConfig.totp_digits ?? 6,
      totp_period_seconds: savedConfig.totp_period_seconds ?? 30,
      trusted_device_period_days: savedConfig.trusted_device_period_days ?? 14,
      grace_period_days: savedConfig.grace_period_days ?? 30,
      recovery_codes_count: savedConfig.recovery_codes_count ?? 10,
      admin_grace_period_days: savedConfig.admin_grace_period_days ?? 0,
      allow_sms: savedConfig.allow_sms ?? false,
      allow_email_otp: savedConfig.allow_email_otp ?? false,
      require_mfa_for_sensitive_actions: savedConfig.require_mfa_for_sensitive_actions ?? true,
      step_up_ttl_minutes: savedConfig.step_up_ttl_minutes ?? 5,
    } : undefined,
    mode: 'onSubmit',
  })

  const formValues = watch()
  const allowedMethods = formValues.allowed_methods || []

  const handleUpdate = (updates: Partial<MfaConfigFormData>) => {
    Object.entries(updates).forEach(([key, value]) => {
      setValue(key as keyof MfaConfigFormData, value, { shouldValidate: false, shouldDirty: true })
    })
  }

  const toggleMethod = (method: string, checked: boolean) => {
    const updated = checked
      ? [...allowedMethods, method]
      : allowedMethods.filter((m) => m !== method)
    handleUpdate({ allowed_methods: updated })

    if (method === 'sms') {
      handleUpdate({ allow_sms: checked })
    }
    if (method === 'email_otp') {
      handleUpdate({ allow_email_otp: checked })
    }

    if (!checked && formValues.preferred_method === method) {
      const next = updated[0] || 'totp'
      handleUpdate({ preferred_method: next })
    }
  }

  const preferredMethods = methodOptions.filter((m) => allowedMethods.includes(m.value))
    .map((m) => ({ value: m.value, label: m.label }))

  const onSubmit = async (data: MfaConfigFormData) => {
    try {
      const payload: MfaConfigPayload = { ...data }
      await updateMutation.mutateAsync(payload)
      showSuccess(t('security.mfa.form.toast.saved'))
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ['require_mfa_for_sensitive_actions', 'require_mfa_for_sensitive_actions'],
        ['step_up_ttl', 'step_up_ttl_minutes'],
        ['trusted_device_period', 'trusted_device_period_days'],
        ['recovery_codes_count', 'recovery_codes_count'],
        ['grace_period', 'grace_period_days'],
        ['totp_period', 'totp_period_seconds'],
        ['totp_digits', 'totp_digits'],
        ['totp_issuer', 'totp_issuer'],
        ['preferred_method', 'preferred_method'],
        ['allow_email_otp', 'allow_email_otp'],
        ['allow_sms', 'allow_sms'],
        ['allowed_methods', 'allowed_methods'],
        ['mode', 'mode'],
      ])
      showError(error)
    }
  }

  const isBusy = isSubmitting || updateMutation.isPending

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  if (isLoading) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.mfa.form.backLabel')} title={t('security.mfa.form.title')} description={t('security.mfa.form.loadingDescription')} />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid gap-4 md:grid-cols-2">
                {Array.from({ length: 4 }).map((_, i) => (
                  <Skeleton key={i} className="h-10 w-full" />
                ))}
              </div>
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  if (isError) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.mfa.form.backLabel')} title={t('security.mfa.form.title')} description={t('security.mfa.form.loadingDescription')} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t('security.mfa.loadFailed')}
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          onBack={() => guard(() => navigate(backTo))}
          backLabel={t('security.mfa.form.backLabel')}
          title={t('security.mfa.form.title')}
          description={t('security.mfa.form.description')}
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.mfa.form.enforcement.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.mfa.form.enforcement.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <Controller
                name="mode"
                control={control}
                render={({ field }) => (
                  <FormSelectField
                    label={t('security.mfa.form.enforcement.mode')}
                    options={modeOptions}
                    value={field.value}
                    onValueChange={field.onChange}
                    error={errors.mode?.message}
                    disabled={isBusy}
                  />
                )}
              />
              <div className="space-y-2">
                {errors.allowed_methods?.message && (
                  <p className="text-sm text-destructive-text">{errors.allowed_methods.message}</p>
                )}
                <div className="grid gap-2 sm:grid-cols-2">
                  {methodOptions.map((method) => (
                    <FormCheckboxField
                      key={method.value}
                      label={method.label}
                      checked={allowedMethods.includes(method.value)}
                      onCheckedChange={(checked) => toggleMethod(method.value, checked)}
                      disabled={isBusy}
                    />
                  ))}
                </div>
              </div>
              <Controller
                name="preferred_method"
                control={control}
                render={({ field }) => (
                  <FormSelectField
                    label={t('security.mfa.form.enforcement.preferredMethod')}
                    description={t('security.mfa.form.enforcement.preferredMethodDescription')}
                    options={preferredMethods.length > 0 ? preferredMethods : [{ value: '', label: '—' }]}
                    value={field.value}
                    onValueChange={field.onChange}
                    error={errors.preferred_method?.message}
                    disabled={isBusy || preferredMethods.length === 0}
                  />
                )}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.mfa.form.totp.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.mfa.form.totp.description')}</p>
            </CardHeader>
            <CardContent>
              <div className="grid gap-4 md:grid-cols-3">
                <FormInputField
                  label={t('security.mfa.form.totp.issuer')}
                  value={formValues.totp_issuer}
                  onChange={(e) => handleUpdate({ totp_issuer: e.target.value })}
                  error={errors.totp_issuer?.message}
                  disabled={isBusy}
                />
                <Controller
                  name="totp_digits"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t('security.mfa.form.totp.digits')}
                      options={digitsOptions}
                      value={String(field.value)}
                      onValueChange={(v) => field.onChange(Number(v))}
                      error={errors.totp_digits?.message}
                      disabled={isBusy}
                    />
                  )}
                />
                <FormInputField
                  label={t('security.mfa.form.totp.period')}
                  type="number"
                  value={formValues.totp_period_seconds.toString()}
                  onChange={(e) => handleUpdate({ totp_period_seconds: parseInt(e.target.value) || 30 })}
                  error={errors.totp_period_seconds?.message}
                  disabled={isBusy}
                />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.mfa.form.trust.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.mfa.form.trust.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
                <FormInputField
                  label={t('security.mfa.form.trust.trustedDevice')}
                  description={t('security.mfa.form.trust.trustedDeviceDescription')}
                  type="number"
                  value={formValues.trusted_device_period_days.toString()}
                  onChange={(e) => handleUpdate({ trusted_device_period_days: parseInt(e.target.value) || 0 })}
                  error={errors.trusted_device_period_days?.message}
                  disabled={isBusy}
                />
                <FormInputField
                  label={t('security.mfa.form.trust.enrollmentGrace')}
                  type="number"
                  value={formValues.grace_period_days.toString()}
                  onChange={(e) => handleUpdate({ grace_period_days: parseInt(e.target.value) || 0 })}
                  error={errors.grace_period_days?.message}
                  disabled={isBusy}
                />
                <FormInputField
                  label={t('security.mfa.form.trust.recoveryCodes')}
                  description={t('security.mfa.form.trust.recoveryCodesDescription')}
                  type="number"
                  value={formValues.recovery_codes_count.toString()}
                  onChange={(e) => handleUpdate({ recovery_codes_count: parseInt(e.target.value) || 0 })}
                  error={errors.recovery_codes_count?.message}
                  disabled={isBusy}
                />
                <FormInputField
                  label={t('security.mfa.form.trust.adminGrace')}
                  type="number"
                  value={formValues.admin_grace_period_days.toString()}
                  onChange={(e) => handleUpdate({ admin_grace_period_days: parseInt(e.target.value) || 0 })}
                  error={errors.admin_grace_period_days?.message}
                  disabled={isBusy}
                />
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.mfa.form.trust.allowSms')} description={t('security.mfa.form.trust.allowSmsDescription')} checked={formValues.allow_sms} onCheckedChange={(v) => handleUpdate({ allow_sms: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.mfa.form.trust.allowEmailOtp')} description={t('security.mfa.form.trust.allowEmailOtpDescription')} checked={formValues.allow_email_otp} onCheckedChange={(v) => handleUpdate({ allow_email_otp: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.mfa.form.trust.stepUp')} description={t('security.mfa.form.trust.stepUpDescription')} checked={formValues.require_mfa_for_sensitive_actions} onCheckedChange={(v) => handleUpdate({ require_mfa_for_sensitive_actions: v })} disabled={isBusy} />
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label={t('security.mfa.form.trust.stepUpTtl')}
                  description={t('security.mfa.form.trust.stepUpTtlDescription')}
                  type="number"
                  value={formValues.step_up_ttl_minutes.toString()}
                  onChange={(e) => handleUpdate({ step_up_ttl_minutes: parseInt(e.target.value) || 5 })}
                  error={errors.step_up_ttl_minutes?.message}
                  disabled={isBusy}
                />
              </div>
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div className="flex justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isBusy}>
              {t('common.actions.cancel')}
            </Button>
            <FormSubmitButton isSubmitting={isBusy} submitText={t('security.common.saveChanges')} />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t('security.common.discard.title')}
          description={t('security.common.discard.description')}
          confirmText={t('security.common.discard.confirm')}
          cancelText={t('security.common.discard.cancel')}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
