import { Controller, useForm } from 'react-hook-form'
import { Globe } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { LoadFailed } from '@/components/LoadFailed'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { Button } from '@maintainerd/maintainerd-ui'
import { FormSelectField } from '@/components/form'
import { timezoneOptions, languageOptions } from '@/lib/constants'
import { useToast } from '@/hooks/useToast'
import { useSubmitOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useUnsavedChangesGuard } from '@maintainerd/auth-platform/hooks/useUnsavedChangesGuard'
import { useUpdateUserSettings, useUserSettings } from '@/hooks/useAccount'
import type { UserSettings } from '@/services/api/account'

interface PreferencesForm {
  language: string
  timezone: string
}

function toForm(settings: UserSettings): PreferencesForm {
  return {
    language: settings.language ?? '',
    timezone: settings.timezone ?? '',
  }
}

export default function AccountSettingsPage() {
  const { t } = useTranslation()
  const { data: settings, isLoading, isError, refetch } = useUserSettings()

  if (isLoading) {
    return (
      <AccountLayout title={t('account.settings.title')}>
        <p className="text-sm text-muted-foreground">{t('account.settings.loading')}</p>
      </AccountLayout>
    )
  }

  // Empty fields would invite saving over preferences that were not read.
  if (isError) {
    return (
      <AccountLayout title={t('account.settings.title')}>
        <LoadFailed onRetry={() => void refetch()} />
      </AccountLayout>
    )
  }

  return <PreferencesFormInner key={`${settings?.language ?? ''}-${settings?.timezone ?? ''}`} initial={settings ?? {}} />
}

function PreferencesFormInner({ initial }: { initial: UserSettings }) {
  const { t } = useTranslation()
  const { showError, showSuccess } = useToast()
  const { control, handleSubmit, reset, formState: { isDirty } } = useForm<PreferencesForm>({
    defaultValues: toForm(initial),
  })

  const saveMutation = useUpdateUserSettings({
    onSuccess: () => showSuccess(t('account.settings.saved')),
    onError: (err) => showError(err, t('account.settings.saveError')),
  })

  // A reload with an edited, unsaved form asks first (UIX-315).
  useUnsavedChangesGuard(isDirty)

  // A second click while the request is in flight is ignored (UIX-306).
  const save = useSubmitOnce(async (data: PreferencesForm) => {
    const optional = (value: string) => (value.trim() ? value.trim() : undefined)
    try {
      await saveMutation.mutateAsync({ language: optional(data.language), timezone: optional(data.timezone) })
    } catch {
      return // reported by the mutation's onError
    }
    // The form resets to what was typed, not the trimmed payload the server got.
    reset(data)
  })

  return (
    <AccountLayout title={t('account.settings.title')}>
      <form noValidate onSubmit={handleSubmit(save)} className="grid gap-6">
        <SettingsCard
          title={t('account.settings.localization.title')}
          description={t('account.settings.localization.description')}
          icon={Globe}
        >
          <div className="grid gap-4 sm:grid-cols-2">
            <Controller
              control={control}
              name="timezone"
              render={({ field }) => (
                <FormSelectField
                  label={t('account.settings.localization.timezone')}
                  placeholder={t('account.settings.localization.timezonePlaceholder')}
                  options={timezoneOptions}
                  value={field.value}
                  onValueChange={field.onChange}
                />
              )}
            />
            <Controller
              control={control}
              name="language"
              render={({ field }) => (
                <FormSelectField
                  label={t('account.settings.localization.language')}
                  placeholder={t('account.settings.localization.languagePlaceholder')}
                  options={languageOptions}
                  value={field.value}
                  onValueChange={field.onChange}
                />
              )}
            />
          </div>
        </SettingsCard>

        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" disabled={!isDirty || saveMutation.isPending} onClick={() => reset()}>
            {t('common.actions.cancel')}
          </Button>
          <Button type="submit" disabled={!isDirty || saveMutation.isPending}>
            {saveMutation.isPending ? t('common.actions.saving') : t('account.settings.save')}
          </Button>
        </div>
      </form>
    </AccountLayout>
  )
}
