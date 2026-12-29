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
import { FormPage, FormInputField, FormSubmitButton, applyServerErrors, FormErrorSummary } from '@/components/form'
import { FormSwitchSubContainer } from '@/components/inputs'
import { useLockoutConfig, useUpdateLockoutConfig } from '@/hooks/useLockoutConfig'
import { useToast } from '@/hooks/useToast'
import { ConfirmationDialog } from '@/components/dialog'
import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard'
import { lockoutConfigSchema, type LockoutConfigFormData } from '@/lib/validations'
import { numberFieldProps } from '@/lib/numberField'

const BACKEND_FIELD_MAP: Record<string, keyof LockoutConfigFormData> = {
  enabled: 'enabled',
  max_failed_attempts: 'max_failed_attempts',
  lockout_duration_minutes: 'lockout_duration_minutes',
  progressive_lockout: 'progressive_lockout',
  auto_unlock: 'auto_unlock',
  reset_count_on_success: 'reset_count_on_success',
  observation_window_minutes: 'observation_window_minutes',
  max_lockout_duration_minutes: 'max_lockout_duration_minutes',
  progression_reset_hours: 'progression_reset_hours',
  notify_user_on_lockout: 'notify_user_on_lockout',
}

export default function LockoutConfigPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const backTo = `/security?tab=lockout`

  const { data: savedConfig, isLoading, isError } = useLockoutConfig()
  const updateMutation = useUpdateLockoutConfig()

  const { handleSubmit, trigger, reset, watch, setValue, setError, formState: { errors, isSubmitting, isDirty, isSubmitted } } = useForm<LockoutConfigFormData>({
    resolver: yupResolver(lockoutConfigSchema),
    defaultValues: {
      enabled: true,
      max_failed_attempts: 5,
      lockout_duration_minutes: 30,
      progressive_lockout: true,
      auto_unlock: true,
      reset_count_on_success: true,
      observation_window_minutes: 15,
      max_lockout_duration_minutes: 60,
      progression_reset_hours: 24,
      notify_user_on_lockout: true,
    },
    mode: 'onSubmit',
  })

  const formValues = watch()

  useEffect(() => {
    if (savedConfig) {
      reset({
        enabled: savedConfig.enabled ?? true,
        max_failed_attempts: savedConfig.max_failed_attempts ?? 5,
        lockout_duration_minutes: savedConfig.lockout_duration_minutes ?? 30,
        progressive_lockout: savedConfig.progressive_lockout ?? true,
        auto_unlock: savedConfig.auto_unlock ?? true,
        reset_count_on_success: savedConfig.reset_count_on_success ?? true,
        observation_window_minutes: savedConfig.observation_window_minutes ?? 15,
        max_lockout_duration_minutes: savedConfig.max_lockout_duration_minutes ?? 60,
        progression_reset_hours: savedConfig.progression_reset_hours ?? 24,
        notify_user_on_lockout: savedConfig.notify_user_on_lockout ?? true,
      })
    }
  }, [savedConfig, reset])

  const handleUpdate = (updates: Partial<LockoutConfigFormData>) => {
    Object.entries(updates).forEach(([key, value]) => {
      setValue(key as keyof LockoutConfigFormData, value, { shouldValidate: false, shouldDirty: true })
    })
    // After a first submit, errors follow the value as it is edited (UIX-294).
    if (isSubmitted) void trigger()
  }

  const onSubmit = async (data: LockoutConfigFormData) => {
    try {
      await updateMutation.mutateAsync(data)
      showSuccess(t('security.lockout.form.toast.saved'))
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ['max_lockout_duration_minutes', 'max_lockout_duration_minutes'],
        ['lockout_duration_minutes', 'lockout_duration_minutes'],
        ['observation_window_minutes', 'observation_window_minutes'],
        ['progression_reset_hours', 'progression_reset_hours'],
        ['notify_user_on_lockout', 'notify_user_on_lockout'],
        ['reset_count_on_success', 'reset_count_on_success'],
        ['max_failed_attempts', 'max_failed_attempts'],
        ['progressive_lockout', 'progressive_lockout'],
        ['auto_unlock', 'auto_unlock'],
        ['enabled', 'enabled'],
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.lockout.form.backLabel')} title={t('security.lockout.form.title')} description={t('security.lockout.form.loadingDescription')} />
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.lockout.form.backLabel')} title={t('security.lockout.form.title')} description={t('security.lockout.form.loadingDescription')} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t('security.lockout.loadFailed')}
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
          backLabel={t('security.lockout.form.backLabel')}
          title={t('security.lockout.form.title')}
          description={t('security.lockout.form.description')}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.lockout.form.policy.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.lockout.form.policy.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormSwitchSubContainer
                label={t('security.lockout.form.policy.enable')}
                description={t('security.lockout.form.policy.enableDescription')}
                checked={formValues.enabled}
                onCheckedChange={(checked) => handleUpdate({ enabled: checked })}
                error={errors.enabled?.message}
                disabled={isBusy}
              />
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.lockout.form.policy.maxFailedAttempts')} type="number" {...numberFieldProps(formValues.max_failed_attempts, (v) => handleUpdate({ max_failed_attempts: v }))} error={errors.max_failed_attempts?.message} disabled={isBusy} />
                <FormInputField label={t('security.lockout.form.policy.lockoutDuration')} type="number" {...numberFieldProps(formValues.lockout_duration_minutes, (v) => handleUpdate({ lockout_duration_minutes: v }))} error={errors.lockout_duration_minutes?.message} disabled={isBusy} />
                <FormInputField label={t('security.lockout.form.policy.observationWindow')} type="number" {...numberFieldProps(formValues.observation_window_minutes, (v) => handleUpdate({ observation_window_minutes: v }))} error={errors.observation_window_minutes?.message} disabled={isBusy} />
                <FormInputField label={t('security.lockout.form.policy.maxLockoutDuration')} type="number" {...numberFieldProps(formValues.max_lockout_duration_minutes, (v) => handleUpdate({ max_lockout_duration_minutes: v }))} error={errors.max_lockout_duration_minutes?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.lockout.form.progressive.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.lockout.form.progressive.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormSwitchSubContainer label={t('security.lockout.form.progressive.toggle')} description={t('security.lockout.form.progressive.toggleDescription')} checked={formValues.progressive_lockout} onCheckedChange={(checked) => handleUpdate({ progressive_lockout: checked })} disabled={isBusy} />
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.lockout.form.progressive.reset')} type="number" {...numberFieldProps(formValues.progression_reset_hours, (v) => handleUpdate({ progression_reset_hours: v }))} error={errors.progression_reset_hours?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.lockout.form.behavior.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.lockout.form.behavior.description')}</p>
            </CardHeader>
            <CardContent>
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.lockout.form.behavior.autoUnlock')} description={t('security.lockout.form.behavior.autoUnlockDescription')} checked={formValues.auto_unlock} onCheckedChange={(checked) => handleUpdate({ auto_unlock: checked })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.lockout.form.behavior.resetCount')} description={t('security.lockout.form.behavior.resetCountDescription')} checked={formValues.reset_count_on_success} onCheckedChange={(checked) => handleUpdate({ reset_count_on_success: checked })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.lockout.form.behavior.notify')} description={t('security.lockout.form.behavior.notifyDescription')} checked={formValues.notify_user_on_lockout} onCheckedChange={(checked) => handleUpdate({ notify_user_on_lockout: checked })} disabled={isBusy} />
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
