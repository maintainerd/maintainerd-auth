import { TriangleAlert } from "lucide-react"
import { useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { yupResolver } from '@hookform/resolvers/yup'
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
} from '@maintainerd/maintainerd-ui'
import { CardTitle } from '@/components/card/CardTitle'
import { DetailsContainer } from '@/components/container'
import { FormPageHeader } from '@/components/header'
import { FormPage, FormInputField, FormTextareaField, FormSubmitButton, applyServerErrors, FormErrorSummary } from '@/components/form'
import { FormSwitchSubContainer } from '@/components/inputs'
import { useRegistrationConfig, useUpdateRegistrationConfig } from '@/hooks/useRegistrationConfig'
import { useToast } from '@/hooks/useToast'
import { ConfirmationDialog } from '@/components/dialog'
import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard'
import { registrationConfigSchema, type RegistrationConfigFormData } from '@/lib/validations'
import { numberFieldProps } from '@/lib/numberField'

const BACKEND_FIELD_MAP: Record<string, keyof RegistrationConfigFormData> = {
  self_registration_enabled: 'self_registration_enabled',
  require_email_verification: 'require_email_verification',
  require_phone_verification: 'require_phone_verification',
  auto_confirm_enabled: 'auto_confirm_enabled',
  verification_token_ttl_hours: 'verification_token_ttl_hours',
  captcha_on_signup: 'captcha_on_signup',
  registration_rate_limit_per_ip_per_hour: 'registration_rate_limit_per_ip_per_hour',
  account_deletion_grace_days: 'account_deletion_grace_days',
  allowed_email_domains: 'allowed_email_domains',
  blocked_email_domains: 'blocked_email_domains',
}

export default function RegistrationConfigPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const backTo = `/security?tab=registration`

  const { data: savedConfig, isLoading, isError } = useRegistrationConfig()
  const updateMutation = useUpdateRegistrationConfig()

  const { handleSubmit, trigger, reset, watch, setValue, setError, formState: { errors, isSubmitting, isDirty, isSubmitted } } = useForm<RegistrationConfigFormData>({
    resolver: yupResolver(registrationConfigSchema),
    defaultValues: {
      self_registration_enabled: true,
      require_email_verification: true,
      require_phone_verification: false,
      auto_confirm_enabled: false,
      verification_token_ttl_hours: 24,
      captcha_on_signup: false,
      registration_rate_limit_per_ip_per_hour: 10,
      account_deletion_grace_days: 14,
      allowed_email_domains: [],
      blocked_email_domains: [],
    },
    mode: 'onSubmit',
  })

  const formValues = watch()

  useEffect(() => {
    if (savedConfig) {
      reset({
        self_registration_enabled: savedConfig.self_registration_enabled ?? true,
        require_email_verification: savedConfig.require_email_verification ?? true,
        require_phone_verification: savedConfig.require_phone_verification ?? false,
        auto_confirm_enabled: savedConfig.auto_confirm_enabled ?? false,
        verification_token_ttl_hours: savedConfig.verification_token_ttl_hours ?? 24,
        captcha_on_signup: savedConfig.captcha_on_signup ?? false,
        registration_rate_limit_per_ip_per_hour: savedConfig.registration_rate_limit_per_ip_per_hour ?? 10,
        account_deletion_grace_days: savedConfig.account_deletion_grace_days ?? 14,
        allowed_email_domains: savedConfig.allowed_email_domains ?? [],
        blocked_email_domains: savedConfig.blocked_email_domains ?? [],
      })
    }
  }, [savedConfig, reset])

  const handleUpdate = (updates: Partial<RegistrationConfigFormData>) => {
    Object.entries(updates).forEach(([key, value]) => {
      setValue(key as keyof RegistrationConfigFormData, value, { shouldValidate: false, shouldDirty: true })
    })
    // After a first submit, errors follow the value as it is edited (UIX-294).
    if (isSubmitted) void trigger()
  }

  const parseDomains = (text: string): string[] =>
    text.split(/[\n,]/).map((d) => d.trim().toLowerCase()).filter(Boolean)

  const domainsToText = (domains: string[]): string =>
    (domains || []).join('\n')

  const onSubmit = async (data: RegistrationConfigFormData) => {
    try {
      await updateMutation.mutateAsync(data)
      showSuccess(t('security.registration.form.toast.saved'))
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ['registration_rate_limit_per_ip_per_hour', 'registration_rate_limit_per_ip_per_hour'],
        ['verification_token_ttl_hours', 'verification_token_ttl_hours'],
        ['account_deletion_grace_days', 'account_deletion_grace_days'],
        ['self_registration_enabled', 'self_registration_enabled'],
        ['require_phone_verification', 'require_phone_verification'],
        ['auto_confirm_enabled', 'auto_confirm_enabled'],
        ['require_email_verification', 'require_email_verification'],
        ['captcha_on_signup', 'captcha_on_signup'],
        ['blocked_email_domains', 'blocked_email_domains'],
        ['allowed_email_domains', 'allowed_email_domains'],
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.registration.form.backLabel')} title={t('security.registration.form.title')} description={t('security.registration.form.loadingDescription')} />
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

  // A failed load must NOT fall through to the form. The form seeds itself
  // from hardcoded defaults, so an admin who saves would overwrite the
  // tenant's real settings with them — silent, security-relevant data loss.
  if (isError) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.registration.form.backLabel')} title={t('security.registration.form.title')} description={t('security.registration.form.loadingDescription')} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t('security.registration.loadFailed')}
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
          backLabel={t('security.registration.form.backLabel')}
          title={t('security.registration.form.title')}
          description={t('security.registration.form.description')}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.registration.form.settings.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.registration.form.settings.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.registration.form.settings.selfRegistration')} description={t('security.registration.form.settings.selfRegistrationDescription')} checked={formValues.self_registration_enabled} onCheckedChange={(v) => handleUpdate({ self_registration_enabled: v })} disabled={isBusy} />
                {/* Shipping in a later release: the backend verifies a captcha token when
                    CAPTCHA_SECRET is configured, but no widget is rendered on the hosted
                    registration form yet, so enabling this would make signup impossible to
                    complete. The control stays disabled — but it must show the PERSISTED
                    value, not a hardcoded false. Hardcoding it meant a tenant whose stored
                    flag was true (the old seeded default) saw "off" here while every signup
                    was being rejected, and the page offered no way to discover or fix it. */}
                <FormSwitchSubContainer label={t('security.registration.form.settings.captcha')} description={formValues.captcha_on_signup ? t('security.registration.form.settings.captchaEnabledDescription') : t('security.registration.form.settings.captchaDescription')} checked={formValues.captcha_on_signup} onCheckedChange={(v) => handleUpdate({ captcha_on_signup: v })} disabled={isBusy || !formValues.captcha_on_signup} />
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.registration.form.settings.rateLimit')} type="number" {...numberFieldProps(formValues.registration_rate_limit_per_ip_per_hour, (v) => handleUpdate({ registration_rate_limit_per_ip_per_hour: v }))} error={errors.registration_rate_limit_per_ip_per_hour?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.registration.form.domains.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.registration.form.domains.description')}</p>
            </CardHeader>
            <CardContent>
              <div className="grid gap-4 md:grid-cols-2">
                <FormTextareaField label={t('security.registration.form.domains.allowed')} description={t('security.registration.form.domains.allowedDescription')} value={domainsToText(formValues.allowed_email_domains)} onChange={(e) => handleUpdate({ allowed_email_domains: parseDomains(e.target.value) })} error={errors.allowed_email_domains?.message} rows={5} disabled={isBusy} />
                <FormTextareaField label={t('security.registration.form.domains.blocked')} description={t('security.registration.form.domains.blockedDescription')} value={domainsToText(formValues.blocked_email_domains)} onChange={(e) => handleUpdate({ blocked_email_domains: parseDomains(e.target.value) })} error={errors.blocked_email_domains?.message} rows={5} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.registration.form.verification.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.registration.form.verification.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.registration.form.verification.email')} description={t('security.registration.form.verification.emailDescription')} checked={formValues.require_email_verification} onCheckedChange={(v) => handleUpdate({ require_email_verification: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.registration.form.verification.phone')} description={t('security.registration.form.verification.phoneDescription')} checked={formValues.require_phone_verification} onCheckedChange={(v) => handleUpdate({ require_phone_verification: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.registration.form.verification.autoConfirm')} description={t('security.registration.form.verification.autoConfirmDescription')} checked={formValues.auto_confirm_enabled} onCheckedChange={(v) => handleUpdate({ auto_confirm_enabled: v })} error={errors.auto_confirm_enabled?.message} disabled={isBusy} />
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.registration.form.verification.ttl')} type="number" {...numberFieldProps(formValues.verification_token_ttl_hours, (v) => handleUpdate({ verification_token_ttl_hours: v }))} error={errors.verification_token_ttl_hours?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.registration.form.deletion.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.registration.form.deletion.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.registration.form.deletion.grace')} type="number" {...numberFieldProps(formValues.account_deletion_grace_days, (v) => handleUpdate({ account_deletion_grace_days: v }))} error={errors.account_deletion_grace_days?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div data-form-actions className="flex flex-wrap justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isBusy}>
              {t('common.actions.cancel')}
            </Button>
            <FormSubmitButton isSubmitting={isBusy} submitText={t('security.common.saveChanges')} />
          </div>
        </FormPage>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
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
