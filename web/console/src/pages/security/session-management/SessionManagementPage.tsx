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
import { FormPage, FormInputField, FormSelectField, FormSubmitButton, applyServerErrors, FormErrorSummary } from '@/components/form'
import { FormSwitchSubContainer } from '@/components/inputs'
import { useSessionSettings, useUpdateSessionSettings } from '@/hooks/useSessionSettings'
import { useToast } from '@/hooks/useToast'
import { ConfirmationDialog } from '@/components/dialog'
import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard'
import { sessionSettingsSchema, type SessionSettingsFormData } from '@/lib/validations'
import { numberFieldProps } from '@/lib/numberField'

const BACKEND_FIELD_MAP: Record<string, keyof SessionSettingsFormData> = {
  access_token_ttl_minutes: 'access_token_ttl_minutes',
  refresh_token_ttl_days: 'refresh_token_ttl_days',
  max_concurrent_sessions: 'max_concurrent_sessions',
  idle_timeout_minutes: 'idle_timeout_minutes',
  absolute_timeout_hours: 'absolute_timeout_hours',
  rotate_refresh_tokens: 'rotate_refresh_tokens',
  refresh_token_reuse_interval_seconds: 'refresh_token_reuse_interval_seconds',
  cookie_secure: 'cookie_secure',
  cookie_http_only: 'cookie_http_only',
  cookie_same_site: 'cookie_same_site',
  revoke_sessions_on_password_change: 'revoke_sessions_on_password_change',
}

// The values are the cookie attribute the API stores; only the labels translate.
const SAME_SITE_VALUES = [
  ['Strict', 'strict'],
  ['Lax', 'lax'],
  ['None', 'none'],
] as const

export default function SessionManagementPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const backTo = `/security?tab=sessions`

  const sameSiteOptions = SAME_SITE_VALUES.map(([value, key]) => ({ value, label: t(`security.sessions.form.sameSite.${key}`) }))

  const { data: saved, isLoading, isError } = useSessionSettings()
  const updateMutation = useUpdateSessionSettings()

  const { handleSubmit, trigger, reset, watch, setValue, setError, formState: { errors, isSubmitting, isDirty, isSubmitted } } = useForm<SessionSettingsFormData>({
    resolver: yupResolver(sessionSettingsSchema),
    defaultValues: {
      access_token_ttl_minutes: 15,
      refresh_token_ttl_days: 30,
      max_concurrent_sessions: 5,
      idle_timeout_minutes: 30,
      absolute_timeout_hours: 24,
      rotate_refresh_tokens: true,
      refresh_token_reuse_interval_seconds: 10,
      cookie_secure: true,
      cookie_http_only: true,
      cookie_same_site: 'Lax',
      revoke_sessions_on_password_change: true,
    },
    mode: 'onSubmit',
  })

  const formValues = watch()

  useEffect(() => {
    if (saved) {
      reset({
        access_token_ttl_minutes: saved.access_token_ttl_minutes ?? 15,
        refresh_token_ttl_days: saved.refresh_token_ttl_days ?? 30,
        max_concurrent_sessions: saved.max_concurrent_sessions ?? 5,
        idle_timeout_minutes: saved.idle_timeout_minutes ?? 30,
        absolute_timeout_hours: saved.absolute_timeout_hours ?? 24,
        rotate_refresh_tokens: saved.rotate_refresh_tokens ?? true,
        refresh_token_reuse_interval_seconds: saved.refresh_token_reuse_interval_seconds ?? 10,
        cookie_secure: saved.cookie_secure ?? true,
        cookie_http_only: saved.cookie_http_only ?? true,
        cookie_same_site: saved.cookie_same_site ?? 'Lax',
        revoke_sessions_on_password_change: saved.revoke_sessions_on_password_change ?? true,
      })
    }
  }, [saved, reset])

  const handleUpdate = (updates: Partial<SessionSettingsFormData>) => {
    Object.entries(updates).forEach(([key, value]) => {
      setValue(key as keyof SessionSettingsFormData, value, { shouldValidate: false, shouldDirty: true })
    })
    // After a first submit, errors follow the value as it is edited (UIX-294).
    if (isSubmitted) void trigger()
  }

  const onSubmit = async (data: SessionSettingsFormData) => {
    try {
      await updateMutation.mutateAsync(data)
      showSuccess(t('security.sessions.form.toast.saved'))
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ['refresh_token_reuse_interval_seconds', 'refresh_token_reuse_interval_seconds'],
        ['revoke_sessions_on_password_change', 'revoke_sessions_on_password_change'],
        ['absolute_timeout_hours', 'absolute_timeout_hours'],
        ['idle_timeout_minutes', 'idle_timeout_minutes'],
        ['refresh_token_ttl_days', 'refresh_token_ttl_days'],
        ['access_token_ttl_minutes', 'access_token_ttl_minutes'],
        ['max_concurrent_sessions', 'max_concurrent_sessions'],
        ['rotate_refresh_tokens', 'rotate_refresh_tokens'],
        ['cookie_same_site', 'cookie_same_site'],
        ['cookie_http_only', 'cookie_http_only'],
        ['cookie_secure', 'cookie_secure'],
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.sessions.form.backLabel')} title={t('security.sessions.form.title')} description={t('security.sessions.form.loadingDescription')} />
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.sessions.form.backLabel')} title={t('security.sessions.form.title')} description={t('security.sessions.form.loadingDescription')} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t('security.sessions.loadFailed')}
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
          backLabel={t('security.sessions.form.backLabel')}
          title={t('security.sessions.form.title')}
          description={t('security.sessions.form.description')}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.sessions.form.lifetimes.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.sessions.form.lifetimes.description')}</p>
            </CardHeader>
            <CardContent>
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.sessions.form.lifetimes.accessTtl')} description={t('security.sessions.form.lifetimes.accessTtlDescription')} type="number" {...numberFieldProps(formValues.access_token_ttl_minutes, (v) => handleUpdate({ access_token_ttl_minutes: v }))} error={errors.access_token_ttl_minutes?.message} disabled={isBusy} />
                <FormInputField label={t('security.sessions.form.lifetimes.refreshTtl')} description={t('security.sessions.form.lifetimes.refreshTtlDescription')} type="number" {...numberFieldProps(formValues.refresh_token_ttl_days, (v) => handleUpdate({ refresh_token_ttl_days: v }))} error={errors.refresh_token_ttl_days?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.sessions.form.timeouts.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.sessions.form.timeouts.description')}</p>
            </CardHeader>
            <CardContent>
              <div className="grid gap-4 md:grid-cols-3">
                <FormInputField label={t('security.sessions.form.timeouts.idle')} type="number" {...numberFieldProps(formValues.idle_timeout_minutes, (v) => handleUpdate({ idle_timeout_minutes: v }))} error={errors.idle_timeout_minutes?.message} disabled={isBusy} />
                <FormInputField label={t('security.sessions.form.timeouts.absolute')} type="number" {...numberFieldProps(formValues.absolute_timeout_hours, (v) => handleUpdate({ absolute_timeout_hours: v }))} error={errors.absolute_timeout_hours?.message} disabled={isBusy} />
                <FormInputField label={t('security.sessions.form.timeouts.maxConcurrent')} description={t('security.sessions.form.timeouts.maxConcurrentDescription')} type="number" {...numberFieldProps(formValues.max_concurrent_sessions, (v) => handleUpdate({ max_concurrent_sessions: v }))} error={errors.max_concurrent_sessions?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.sessions.form.rotation.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.sessions.form.rotation.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormSwitchSubContainer label={t('security.sessions.form.rotation.rotate')} description={t('security.sessions.form.rotation.rotateDescription')} checked={formValues.rotate_refresh_tokens} onCheckedChange={(v) => handleUpdate({ rotate_refresh_tokens: v })} disabled={isBusy} />
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.sessions.form.rotation.reuseGrace')} description={t('security.sessions.form.rotation.reuseGraceDescription')} type="number" {...numberFieldProps(formValues.refresh_token_reuse_interval_seconds, (v) => handleUpdate({ refresh_token_reuse_interval_seconds: v }))} error={errors.refresh_token_reuse_interval_seconds?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.sessions.form.cookies.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.sessions.form.cookies.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.sessions.form.cookies.secure')} description={t('security.sessions.form.cookies.secureDescription')} checked={formValues.cookie_secure} onCheckedChange={(v) => handleUpdate({ cookie_secure: v })} error={errors.cookie_secure?.message} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.sessions.form.cookies.httpOnly')} description={t('security.sessions.form.cookies.httpOnlyDescription')} checked={formValues.cookie_http_only} onCheckedChange={(v) => handleUpdate({ cookie_http_only: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.sessions.form.cookies.revoke')} description={t('security.sessions.form.cookies.revokeDescription')} checked={formValues.revoke_sessions_on_password_change} onCheckedChange={(v) => handleUpdate({ revoke_sessions_on_password_change: v })} disabled={isBusy} />
              </div>
              <FormSelectField label={t('security.sessions.form.cookies.sameSite')} options={sameSiteOptions} value={formValues.cookie_same_site} onValueChange={(v) => handleUpdate({ cookie_same_site: v as SessionSettingsFormData['cookie_same_site'] })} error={errors.cookie_same_site?.message} disabled={isBusy} />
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
