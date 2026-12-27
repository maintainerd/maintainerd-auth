import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { User, Plus, Star, Trash2, Pencil, MoreHorizontal } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import AccountLayout from '@/components/layout/AccountLayout'
import { LoadFailed } from '@/components/LoadFailed'
import { SettingsCard } from '@/components/card'
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  ListSkeleton,
} from '@maintainerd/maintainerd-ui'
import { ListingItemCard, ListingItemIcon, ListingItemMeta } from '@/components/details'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useDeleteProfile, useProfiles, useSetDefaultProfile } from '@/hooks/useAccount'
import type { UserProfile } from '@/services/api/account'
import { genderOptions, languageOptions, optionLabel } from '@/lib/constants/dropdownOptions'
import { EMPTY_VALUE, formatDateTime } from '@/lib/format'

function profileName(p: UserProfile): string {
  return (
    p.display_name ||
    [p.first_name, p.last_name].filter(Boolean).join(' ') ||
    i18n.t('account.profiles.unnamed')
  )
}

/**
 * `undefined` for a missing or unparseable value, so ViewField shows "Not set".
 * Pass `{ timeZone: 'UTC' }` for a bare "YYYY-MM-DD" such as the birthdate: it
 * parses as UTC midnight and would otherwise render a day early west of Greenwich.
 */
function fmtDate(value?: string | null, options?: { timeZone?: string }): string | undefined {
  const formatted = formatDateTime(value, 'dateNumeric', options)
  return formatted === EMPTY_VALUE ? undefined : formatted
}

function ViewField({ label, value }: { label: string; value?: string | null }) {
  const { t } = useTranslation()
  return (
    <div className="min-w-0 space-y-1 rounded-md px-3 py-2">
      <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">{label}</p>
      <p className="truncate text-sm font-medium">{value || <span className="font-normal text-muted-foreground">{t('account.profiles.notSet')}</span>}</p>
    </div>
  )
}

function ProfileActions({
  profile, onEdit, onSetDefault, onDelete,
}: {
  profile: UserProfile
  onEdit: () => void
  onSetDefault: () => void
  onDelete: () => void
}) {
  const { t } = useTranslation()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" className="size-10 p-0 sm:size-8">
          <span className="sr-only">{t('account.profiles.openMenu')}</span>
          <MoreHorizontal className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onClick={onEdit}>
          <Pencil className="mr-2 size-4" /> {t('account.profiles.edit')}
        </DropdownMenuItem>
        {!profile.is_default && (
          <DropdownMenuItem onClick={onSetDefault}>
            <Star className="mr-2 size-4" /> {t('account.profiles.setDefault')}
          </DropdownMenuItem>
        )}
        {!profile.is_default && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onClick={onDelete}>
              <Trash2 className="mr-2 size-4" /> {t('account.profiles.delete.action')}
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export default function AccountProfilesPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showError, showSuccess } = useToast()
  const [pendingDelete, setPendingDelete] = useState<UserProfile | null>(null)

  const { data: profiles = [], isLoading, isError, refetch } = useProfiles()

  const setDefaultMutation = useSetDefaultProfile({
    onSuccess: () => showSuccess(t('account.profiles.setDefaultSuccess')),
    onError: (err) => showError(err, t('account.profiles.setDefaultError')),
  })

  const deleteMutation = useDeleteProfile({
    onSuccess: () => {
      showSuccess(t('account.profiles.delete.success'))
      setPendingDelete(null)
    },
    onError: (err) => { showError(err, t('account.profiles.delete.error')); setPendingDelete(null) },
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const setDefault = useMutateOnce(setDefaultMutation.mutateAsync)
  const deleteProfile = useMutateOnce(deleteMutation.mutateAsync)

  // Feature the default profile on top; if the account has no profile flagged
  // as default yet, fall back to the first one so the summary card still shows.
  const defaultProfile = profiles.find((p: UserProfile) => p.is_default) ?? profiles[0]

  return (
    <AccountLayout title={t('account.profiles.title')}>
      <div className="space-y-6">
        {/* Default profile — full details */}
        {!isLoading && defaultProfile && (
          <SettingsCard
            title={t('account.profiles.default.title')}
            description={t('account.profiles.default.description')}
            icon={User}
            contentClassName="space-y-6"
          >
            <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex min-w-0 items-center gap-4">
                <div className="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted ring-1 ring-border">
                  {defaultProfile.profile_url ? (
                    <img src={defaultProfile.profile_url} alt="" className="size-16 rounded-full object-cover" />
                  ) : (
                    <span className="text-lg font-semibold text-muted-foreground">
                      {profileName(defaultProfile).slice(0, 2).toUpperCase()}
                    </span>
                  )}
                </div>
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="truncate text-lg font-semibold tracking-tight">{profileName(defaultProfile)}</h2>
                    {defaultProfile.is_default && (
                      <span className="rounded-full bg-info-subtle px-2 py-0.5 text-xs font-medium text-info-text">
                        {t('account.profiles.defaultBadge')}
                      </span>
                    )}
                  </div>
                  <p className="text-sm text-muted-foreground">
                    {defaultProfile.is_default ? t('account.profiles.default.yourDefault') : t('account.profiles.default.yours')}
                  </p>
                </div>
              </div>
              <Button
                size="sm"
                variant="outline"
                className="w-full shrink-0 gap-1.5 sm:w-auto"
                onClick={() => navigate(`/account/profile/${defaultProfile.profile_id}/edit`)}
              >
                <Pencil className="size-3.5" /> {t('account.profiles.edit')}
              </Button>
            </div>
            <div data-md-listing-nested className="grid gap-2 rounded-md bg-muted/20 p-3 sm:grid-cols-2 lg:grid-cols-3">
              <ViewField label={t('account.profiles.fields.displayName')} value={defaultProfile.display_name} />
              <ViewField label={t('account.profiles.fields.firstName')} value={defaultProfile.first_name} />
              <ViewField label={t('account.profiles.fields.middleName')} value={defaultProfile.middle_name} />
              <ViewField label={t('account.profiles.fields.lastName')} value={defaultProfile.last_name} />
              <ViewField label={t('account.profiles.fields.email')} value={defaultProfile.email} />
              <ViewField label={t('account.profiles.fields.gender')} value={optionLabel(genderOptions, defaultProfile.gender)} />
              <ViewField label={t('account.profiles.fields.birthdate')} value={fmtDate(defaultProfile.birthdate, { timeZone: 'UTC' })} />
              <ViewField label={t('account.profiles.fields.timezone')} value={defaultProfile.timezone} />
              <ViewField label={t('account.profiles.fields.language')} value={optionLabel(languageOptions, defaultProfile.language)} />
              <ViewField label={t('account.profiles.fields.added')} value={fmtDate(defaultProfile.created_at)} />
            </div>
          </SettingsCard>
        )}

        {/* All profiles */}
        <SettingsCard
          title={t('account.profiles.list.title')}
          description={t('account.profiles.list.description')}
          icon={User}
          action={(
            <Button
              size="sm"
              variant="outline"
              className="w-full gap-1.5 sm:w-auto"
              onClick={() => navigate('/account/profile/new')}
            >
              <Plus className="size-3.5" /> {t('account.profiles.list.add')}
            </Button>
          )}
          contentClassName="space-y-4"
        >
          {isLoading && <ListSkeleton rows={2} label={t('account.profiles.list.loading')} />}
          {isError && <LoadFailed onRetry={() => void refetch()} />}
          {!isLoading && !isError && profiles.length === 0 && (
            <div className="flex flex-col items-center gap-3 py-8 text-center">
              <User className="size-8 text-muted-foreground/50" />
              <p className="text-sm text-muted-foreground">{t('account.profiles.list.empty')}</p>
            </div>
          )}

          {!isLoading && profiles.length > 0 && (
            <div className="space-y-2">
              {profiles.map((profile: UserProfile) => (
                <ListingItemCard
                  key={profile.profile_id}
                  className="items-center p-3"
                  contentClassName="items-center"
                  action={(
                    <ProfileActions
                      profile={profile}
                      onEdit={() => navigate(`/account/profile/${profile.profile_id}/edit`)}
                      onSetDefault={() => void setDefault(profile.profile_id)}
                      onDelete={() => setPendingDelete(profile)}
                    />
                  )}
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <ListingItemIcon className="overflow-hidden rounded-full">
                      {profile.profile_url ? (
                        <img src={profile.profile_url} alt="" className="size-9 rounded-full object-cover" />
                      ) : (
                        <User className="size-4 text-muted-foreground" />
                      )}
                    </ListingItemIcon>
                    <div className="flex min-w-0 items-center gap-2">
                      <div className="min-w-0">
                        <div className="flex min-w-0 flex-wrap items-center gap-2">
                          <p className="truncate text-sm font-medium">{profileName(profile)}</p>
                          {profile.is_default && (
                            <span className="rounded-full bg-info-subtle px-1.5 py-0.5 text-xs font-medium text-info-text">
                              {t('account.profiles.defaultBadge')}
                            </span>
                          )}
                        </div>
                        <ListingItemMeta>
                          {profile.email && <span>{profile.email}</span>}
                          {profile.created_at && <span>{t('account.profiles.list.added', { date: formatDateTime(profile.created_at, 'dateNumeric') })}</span>}
                        </ListingItemMeta>
                      </div>
                    </div>
                  </div>
                </ListingItemCard>
              ))}
            </div>
          )}
        </SettingsCard>
      </div>

      <Dialog open={pendingDelete !== null} onOpenChange={(open) => { if (!open) setPendingDelete(null) }}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t('account.profiles.delete.title')}</DialogTitle>
            <DialogDescription>
              {pendingDelete
                ? t('account.profiles.delete.description', { name: profileName(pendingDelete) })
                : ''}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setPendingDelete(null)}>{t('common.actions.cancel')}</Button>
            <Button
              variant="destructive"
              disabled={deleteMutation.isPending}
              onClick={() => pendingDelete && void deleteProfile(pendingDelete.profile_id)}
            >
              {deleteMutation.isPending ? t('account.profiles.delete.deleting') : t('account.profiles.delete.action')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </AccountLayout>
  )
}
