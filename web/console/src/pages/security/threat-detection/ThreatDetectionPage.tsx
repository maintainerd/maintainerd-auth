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
import { useThreatDetectionSettings, useUpdateThreatDetectionSettings } from '@/hooks/useThreatDetectionSettings'
import { useToast } from '@/hooks/useToast'
import { ConfirmationDialog } from '@/components/dialog'
import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard'
import { threatDetectionSettingsSchema, type ThreatDetectionSettingsFormData } from '@/lib/validations'
import { numberFieldProps } from '@/lib/numberField'

const BACKEND_FIELD_MAP: Record<string, keyof ThreatDetectionSettingsFormData> = {
  brute_force_detection_enabled: 'brute_force_detection_enabled',
  impossible_travel_detection_enabled: 'impossible_travel_detection_enabled',
  new_device_notification_enabled: 'new_device_notification_enabled',
  velocity_check_enabled: 'velocity_check_enabled',
  risk_based_step_up_enabled: 'risk_based_step_up_enabled',
  compromised_credential_monitoring_enabled: 'compromised_credential_monitoring_enabled',
  ip_reputation_check_enabled: 'ip_reputation_check_enabled',
  block_tor_exit_nodes: 'block_tor_exit_nodes',
  risk_step_up_threshold: 'risk_step_up_threshold',
  risk_block_threshold: 'risk_block_threshold',
  velocity_failures_per_ip_per_hour: 'velocity_failures_per_ip_per_hour',
  distinct_accounts_per_ip_per_hour: 'distinct_accounts_per_ip_per_hour',
}

export default function ThreatDetectionPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const backTo = `/security?tab=threat`

  const { data: savedSettings, isLoading, isError } = useThreatDetectionSettings()
  const updateMutation = useUpdateThreatDetectionSettings()

  const { handleSubmit, trigger, reset, watch, setValue, setError, formState: { errors, isSubmitting, isDirty, isSubmitted } } = useForm<ThreatDetectionSettingsFormData>({
    resolver: yupResolver(threatDetectionSettingsSchema),
    defaultValues: {
      brute_force_detection_enabled: true,
      impossible_travel_detection_enabled: true,
      new_device_notification_enabled: true,
      velocity_check_enabled: true,
      risk_based_step_up_enabled: false,
      compromised_credential_monitoring_enabled: true,
      ip_reputation_check_enabled: false,
      block_tor_exit_nodes: false,
      risk_step_up_threshold: 21,
      risk_block_threshold: 81,
      velocity_failures_per_ip_per_hour: 50,
      distinct_accounts_per_ip_per_hour: 10,
    },
    mode: 'onSubmit',
  })

  const formValues = watch()

  useEffect(() => {
    if (savedSettings) {
      reset({
        brute_force_detection_enabled: savedSettings.brute_force_detection_enabled ?? true,
        impossible_travel_detection_enabled: savedSettings.impossible_travel_detection_enabled ?? true,
        new_device_notification_enabled: savedSettings.new_device_notification_enabled ?? true,
        velocity_check_enabled: savedSettings.velocity_check_enabled ?? true,
        risk_based_step_up_enabled: savedSettings.risk_based_step_up_enabled ?? false,
        compromised_credential_monitoring_enabled: savedSettings.compromised_credential_monitoring_enabled ?? true,
        ip_reputation_check_enabled: savedSettings.ip_reputation_check_enabled ?? false,
        block_tor_exit_nodes: savedSettings.block_tor_exit_nodes ?? false,
        risk_step_up_threshold: savedSettings.risk_step_up_threshold ?? 21,
        risk_block_threshold: savedSettings.risk_block_threshold ?? 81,
        velocity_failures_per_ip_per_hour: savedSettings.velocity_failures_per_ip_per_hour ?? 50,
        distinct_accounts_per_ip_per_hour: savedSettings.distinct_accounts_per_ip_per_hour ?? 10,
      })
    }
  }, [savedSettings, reset])

  const handleUpdate = (updates: Partial<ThreatDetectionSettingsFormData>) => {
    Object.entries(updates).forEach(([key, value]) => {
      setValue(key as keyof ThreatDetectionSettingsFormData, value, { shouldValidate: false, shouldDirty: true })
    })
    // After a first submit, errors follow the value as it is edited (UIX-294).
    if (isSubmitted) void trigger()
  }

  const onSubmit = async (data: ThreatDetectionSettingsFormData) => {
    try {
      await updateMutation.mutateAsync(data)
      showSuccess(t('security.threat.form.toast.saved'))
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ['compromised_credential_monitoring_enabled', 'compromised_credential_monitoring_enabled'],
        ['impossible_travel_detection_enabled', 'impossible_travel_detection_enabled'],
        ['new_device_notification_enabled', 'new_device_notification_enabled'],
        ['distinct_accounts_per_ip_per_hour', 'distinct_accounts_per_ip_per_hour'],
        ['velocity_failures_per_ip_per_hour', 'velocity_failures_per_ip_per_hour'],
        ['velocity_check_enabled', 'velocity_check_enabled'],
        ['risk_based_step_up_enabled', 'risk_based_step_up_enabled'],
        ['risk_step_up_threshold', 'risk_step_up_threshold'],
        ['risk_block_threshold', 'risk_block_threshold'],
        ['ip_reputation_check_enabled', 'ip_reputation_check_enabled'],
        ['brute_force_detection_enabled', 'brute_force_detection_enabled'],
        ['block_tor_exit_nodes', 'block_tor_exit_nodes'],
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.threat.form.backLabel')} title={t('security.threat.form.title')} description={t('security.threat.form.loadingDescription')} />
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
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.threat.form.backLabel')} title={t('security.threat.form.title')} description={t('security.threat.form.loadingDescription')} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t('security.threat.form.loadFailed')}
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
          backLabel={t('security.threat.form.backLabel')}
          title={t('security.threat.form.title')}
          description={t('security.threat.form.description')}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.threat.form.engines.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.threat.form.engines.description')}</p>
            </CardHeader>
            <CardContent>
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.threat.form.engines.bruteForce')} description={t('security.threat.form.engines.bruteForceDescription')} checked={formValues.brute_force_detection_enabled} onCheckedChange={(v) => handleUpdate({ brute_force_detection_enabled: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.threat.form.engines.impossibleTravel')} description={t('security.threat.form.engines.impossibleTravelDescription')} checked={formValues.impossible_travel_detection_enabled} onCheckedChange={(v) => handleUpdate({ impossible_travel_detection_enabled: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.threat.form.engines.newDevice')} description={t('security.threat.form.engines.newDeviceDescription')} checked={formValues.new_device_notification_enabled} onCheckedChange={(v) => handleUpdate({ new_device_notification_enabled: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.threat.form.engines.velocity')} description={t('security.threat.form.engines.velocityDescription')} checked={formValues.velocity_check_enabled} onCheckedChange={(v) => handleUpdate({ velocity_check_enabled: v })} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.threat.form.risk.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.threat.form.risk.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.threat.form.risk.stepUp')} description={t('security.threat.form.risk.stepUpDescription')} checked={formValues.risk_based_step_up_enabled} onCheckedChange={(v) => handleUpdate({ risk_based_step_up_enabled: v })} disabled={isBusy} />
                <FormSwitchSubContainer label={t('security.threat.form.risk.compromised')} description={t('security.threat.form.risk.compromisedDescription')} checked={formValues.compromised_credential_monitoring_enabled} onCheckedChange={(v) => handleUpdate({ compromised_credential_monitoring_enabled: v })} disabled={isBusy} />
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.threat.form.risk.stepUpThreshold')} description={t('security.threat.form.risk.stepUpThresholdDescription')} type="number" {...numberFieldProps(formValues.risk_step_up_threshold, (v) => handleUpdate({ risk_step_up_threshold: v }))} error={errors.risk_step_up_threshold?.message} disabled={isBusy} />
                <FormInputField label={t('security.threat.form.risk.blockThreshold')} description={t('security.threat.form.risk.blockThresholdDescription')} type="number" {...numberFieldProps(formValues.risk_block_threshold, (v) => handleUpdate({ risk_block_threshold: v }))} error={errors.risk_block_threshold?.message} disabled={isBusy} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.threat.form.network.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.threat.form.network.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              {/* IP reputation and Tor blocking require an external data feed the
                  server does not yet ship, so the API rejects enabling them. The
                  switches are forced off + disabled so an admin can't toggle into
                  a validation error; re-enable once a provider is wired. */}
              <div className="grid gap-3 sm:grid-cols-2">
                <FormSwitchSubContainer label={t('security.threat.form.network.ipReputation')} description={t('security.threat.form.network.ipReputationDescription')} checked={false} onCheckedChange={() => {}} disabled />
                <FormSwitchSubContainer label={t('security.threat.form.network.blockTor')} description={t('security.threat.form.network.blockTorDescription')} checked={false} onCheckedChange={() => {}} disabled />
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField label={t('security.threat.form.network.velocityLimit')} description={t('security.threat.form.network.velocityLimitDescription')} type="number" {...numberFieldProps(formValues.velocity_failures_per_ip_per_hour, (v) => handleUpdate({ velocity_failures_per_ip_per_hour: v }))} error={errors.velocity_failures_per_ip_per_hour?.message} disabled={isBusy} />
                <FormInputField label={t('security.threat.form.network.distinctAccounts')} description={t('security.threat.form.network.distinctAccountsDescription')} type="number" {...numberFieldProps(formValues.distinct_accounts_per_ip_per_hour, (v) => handleUpdate({ distinct_accounts_per_ip_per_hour: v }))} error={errors.distinct_accounts_per_ip_per_hour?.message} disabled={isBusy} />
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
