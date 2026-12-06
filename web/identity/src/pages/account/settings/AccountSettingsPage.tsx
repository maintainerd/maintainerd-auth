import { Controller, useForm } from 'react-hook-form'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Globe } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { Button } from '@maintainerd/maintainerd-ui'
import { FormSelectField } from '@/components/form'
import { timezoneOptions, languageOptions } from '@/lib/constants'
import { useToast } from '@/hooks/useToast'
import { fetchUserSettings, updateUserSettings, type UserSettings } from '@/services/api/account'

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
  const { data: settings, isLoading } = useQuery({
    queryKey: ['account', 'settings'],
    queryFn: fetchUserSettings,
  })

  if (isLoading) {
    return (
      <AccountLayout title={t('account.settings.title')}>
        <p className="text-sm text-muted-foreground">{t('account.settings.loading')}</p>
      </AccountLayout>
    )
  }

  return <PreferencesFormInner key={`${settings?.language ?? ''}-${settings?.timezone ?? ''}`} initial={settings ?? {}} />
}

function PreferencesFormInner({ initial }: { initial: UserSettings }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { showError, showSuccess } = useToast()
  const { control, handleSubmit, reset, formState: { isDirty } } = useForm<PreferencesForm>({
    defaultValues: toForm(initial),
  })

  const saveMutation = useMutation({
    mutationFn: (data: PreferencesForm) => {
      const optional = (value: string) => (value.trim() ? value.trim() : undefined)
      return updateUserSettings({
        language: optional(data.language),
        timezone: optional(data.timezone),
      })
    },
    onSuccess: (_result, variables) => {
      reset(variables)
      showSuccess(t('account.settings.saved'))
      queryClient.invalidateQueries({ queryKey: ['account', 'settings'] })
    },
    onError: (err) => showError(err, t('account.settings.saveError')),
  })

  return (
    <AccountLayout title={t('account.settings.title')}>
      <form onSubmit={handleSubmit((data) => saveMutation.mutate(data))} className="grid gap-6">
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
