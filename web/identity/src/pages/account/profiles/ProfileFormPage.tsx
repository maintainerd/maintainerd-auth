import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import i18n from '@/i18n'
import { LoadFailed } from '@/components/LoadFailed'
import AccountLayout from '@/components/layout/AccountLayout'
import { SettingsCard } from '@/components/card'
import { Card, CardContent, Button } from '@maintainerd/maintainerd-ui'
import { FormInputField, applyServerErrors } from '@/components/form'
import { FormSelectField } from '@/components/form'
import { FormUrlField } from '@/components/inputs'
import { useToast } from '@/hooks/useToast'
import { useMutateOnce } from '@maintainerd/auth-platform/hooks/useSubmitOnce'
import { useUnsavedChangesGuard } from '@maintainerd/auth-platform/hooks/useUnsavedChangesGuard'
import { UnsavedChangesDialog } from '@/components/UnsavedChangesDialog'
import { genderOptions } from '@/lib/constants'
import {
  accountKeys,
  useCreateProfile,
  useDeleteProfilePicture,
  useProfiles,
  useUpdateProfile,
  useUploadProfilePicture,
} from '@/hooks/useAccount'
import type { UserProfile } from '@/services/api/account'
import { AvatarField, type AvatarMode } from './AvatarField'
import { buildProfilePayload, validateMaxChars, validateNotCleared, type ProfileFormValues } from './profilePayload'

// Mirrors the backend RuneLength rules on user.ProfileRequestDTO so the user is
// told in place instead of receiving a 400 that lists fields this form has no
// visible requirement for.
const NAME_MAX_LENGTH = 100
const PROFILE_URL_MAX_LENGTH = 1000
// Backend profile keys that match the form's own field names.
const PROFILE_FIELDS = ['display_name', 'first_name', 'middle_name', 'last_name', 'gender', 'birthdate', 'profile_url'] as const

// is.URL server-side. Requiring an absolute http(s) URL is the narrower rule:
// anything that passes here passes there, and "https://…" is what the field's
// placeholder already asks for.
function validateProfileUrl(value: string): string | true {
  if (!value.trim()) return true
  let parsed: URL
  try {
    parsed = new URL(value.trim())
  } catch {
    return i18n.t('account.profiles.form.invalidUrl')
  }
  return parsed.protocol === 'http:' || parsed.protocol === 'https:'
    ? true
    : i18n.t('account.profiles.form.invalidUrl')
}

export default function ProfileFormPage() {
  const { t } = useTranslation()
  const { profileId } = useParams<{ profileId: string }>()
  const isEdit = Boolean(profileId)
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { showError, showSuccess, parseError } = useToast()

  const { data: profiles = [], isLoading, isError, refetch } = useProfiles({ enabled: isEdit })
  const editing = isEdit ? profiles.find((p: UserProfile) => p.profile_id === profileId) : undefined

  const form = useForm<ProfileFormValues>({
    defaultValues: { display_name: '', first_name: '', middle_name: '', last_name: '', gender: '', birthdate: '', profile_url: '' },
  })

  useEffect(() => {
    if (editing) {
      form.reset({
        display_name: editing.display_name ?? '',
        first_name: editing.first_name ?? '',
        middle_name: editing.middle_name ?? '',
        last_name: editing.last_name ?? '',
        gender: editing.gender ?? '',
        birthdate: editing.birthdate ?? '',
        profile_url: isUploadedAvatar(editing.profile_url) ? '' : (editing.profile_url ?? ''),
      })
      setAvatarMode(isUploadedAvatar(editing.profile_url) ? 'upload' : 'url')
    }
  }, [editing, form])

  // Which source the user is editing. Seeded from the saved profile: an avatar
  // already served by this API is an upload, anything else is a link.
  const [avatarMode, setAvatarMode] = useState<AvatarMode>('url')
  const [pendingFile, setPendingFile] = useState<File | null>(null)
  const [removePicture, setRemovePicture] = useState(false)

  const invalidate = () => qc.invalidateQueries({ queryKey: accountKeys.profiles() })
  const createProfile = useCreateProfile()
  const updateProfile = useUpdateProfile()
  const uploadPicture = useUploadProfilePicture()
  const deletePicture = useDeleteProfilePicture()

  /**
   * Applies the avatar after the profile itself is saved.
   *
   * Ordered this way because both upload and removal address the profile by
   * UUID, which does not exist until a create has returned. Failures here are
   * surfaced but do not fail the save — the profile edit already succeeded, and
   * reporting it as failed would invite the user to redo work that landed.
   */
  const applyAvatar = async (uuid: string) => {
    try {
      if (pendingFile) await uploadPicture.mutateAsync({ uuid, file: pendingFile })
      else if (removePicture) await deletePicture.mutateAsync(uuid)
    } catch (err) {
      showError(err, t('account.profiles.form.avatarError'))
      return
    }
    setPendingFile(null)
    setRemovePicture(false)
  }

  // Validation details go on their fields (UIX-104); anything else is a toast.
  const saveFailed = (err: unknown, fallback: string) => {
    const fields = Object.fromEntries(PROFILE_FIELDS.map((f) => [f, f]))
    if (!applyServerErrors(parseError(err), form.setError, fields)) showError(err, fallback)
  }

  const createMutation = useMutation({
    mutationFn: async (data: ProfileFormValues) => {
      const created = await createProfile.mutateAsync(buildProfilePayload(data))
      await applyAvatar(created.profile_id)
      return created
    },
    onSuccess: () => { showSuccess(t('account.profiles.form.created')); invalidate(); navigate('/account/profile') },
    onError: (err) => saveFailed(err, t('account.profiles.form.createError')),
  })

  const updateMutation = useMutation({
    // Only the fields the user touched are sent, so a concurrent edit from
    // another device is not reverted — see buildProfilePayload.
    mutationFn: async (data: ProfileFormValues) => {
      const updated = await updateProfile.mutateAsync({ uuid: profileId!, data: buildProfilePayload(data, form.formState.dirtyFields) })
      await applyAvatar(profileId!)
      return updated
    },
    onSuccess: () => { showSuccess(t('account.profiles.form.updated')); invalidate(); navigate('/account/profile') },
    onError: (err) => saveFailed(err, t('account.profiles.form.updateError')),
  })

  // A second submit while the request is in flight is ignored (UIX-306).
  const create = useMutateOnce(createMutation.mutateAsync)
  const update = useMutateOnce(updateMutation.mutateAsync)
  const onSubmit = form.handleSubmit((data) => {
    void (isEdit ? update(data) : create(data))
  })

  // Reload, Back and Cancel ask before dropping an edited form (UIX-315).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(
    form.formState.isDirty || pendingFile !== null || removePicture,
  )

  // dirtyFields is measured against the values form.reset() loaded, so an edit
  // submitted before the profile arrives would mark every field changed and
  // overwrite the stored values with the empty defaults.
  const pending = createMutation.isPending || updateMutation.isPending
  const waitingForProfile = isEdit && !editing
  // An uploaded avatar is never held in the link field (it is reset to empty for
  // one), so blanking that field is not clearing anything (UIX-312).
  const storedLinkUrl = isUploadedAvatar(editing?.profile_url) ? undefined : editing?.profile_url

  return (
    <AccountLayout title={t('account.profiles.title')}>
      <Link
        to="/account/profile"
        onClick={(event) => {
          event.preventDefault()
          guard(() => navigate('/account/profile'))
        }}
        className="mb-6 inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="size-4" /> {t('account.profiles.form.back')}
      </Link>

      {isEdit && !isLoading && !editing ? (
        <Card>
          <CardContent className="py-10 text-center text-sm text-muted-foreground">
            {isError ? <LoadFailed onRetry={() => void refetch()} /> : t('account.profiles.form.notFound')}
          </CardContent>
        </Card>
      ) : (
        <SettingsCard
          title={isEdit ? t('account.profiles.form.editTitle') : t('account.profiles.form.newTitle')}
          description={t('account.profiles.form.description')}
          contentClassName="space-y-6"
        >
          <form onSubmit={onSubmit} noValidate className="space-y-4">
            <AvatarField
              mode={avatarMode}
              onModeChange={(next) => {
                setAvatarMode(next)
                // Switching source abandons the other one's pending edit, so the
                // form never holds a link and a file that disagree.
                if (next === 'url') setPendingFile(null)
                else form.setValue('profile_url', '', { shouldDirty: true })
              }}
              previewUrl={editing?.profile_url}
              pendingFile={pendingFile}
              onFileChange={(file) => { setPendingFile(file); setRemovePicture(false) }}
              onRemove={() => { setPendingFile(null); setRemovePicture(true) }}
              disabled={createMutation.isPending || updateMutation.isPending}
              error={avatarMode === 'upload' ? form.formState.errors.profile_url?.message : undefined}
              urlField={
                <FormUrlField
                  label={t('account.profiles.fields.avatarUrl')}
                  placeholder="https://..."
                  error={form.formState.errors.profile_url?.message}
                  {...form.register('profile_url', {
                    validate: {
                      notCleared: validateNotCleared(t('account.profiles.fields.avatarUrl'), storedLinkUrl),
                      httpUrl: validateProfileUrl,
                      // Counted in characters, as the server does (UIX-311).
                      maxChars: validateMaxChars(t('account.profiles.fields.avatarUrl'), PROFILE_URL_MAX_LENGTH),
                    },
                  })}
                />
              }
            />

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <FormInputField
                label={t('account.profiles.fields.firstName')}
                placeholder={t('account.profiles.fields.firstName')}
                required
                error={form.formState.errors.first_name?.message}
                {...form.register('first_name', {
                  // Required by the server; the form never said so, so the rule
                  // only ever arrived as a 400.
                  validate: {
                    required: (value) => value.trim().length > 0 || t('account.profiles.form.firstNameRequired'),
                    // Counted in characters, as the server does (UIX-311).
                    maxChars: validateMaxChars(t('account.profiles.fields.firstName'), NAME_MAX_LENGTH),
                  },
                })}
              />
              <FormInputField
                label={t('account.profiles.fields.middleName')}
                placeholder={t('account.profiles.fields.middleName')}
                error={form.formState.errors.middle_name?.message}
                {...form.register('middle_name', {
                  validate: {
                    notCleared: validateNotCleared(t('account.profiles.fields.middleName'), editing?.middle_name),
                    maxChars: validateMaxChars(t('account.profiles.fields.middleName'), NAME_MAX_LENGTH),
                  },
                })}
              />
              <FormInputField
                label={t('account.profiles.fields.lastName')}
                placeholder={t('account.profiles.fields.lastName')}
                error={form.formState.errors.last_name?.message}
                {...form.register('last_name', {
                  validate: {
                    notCleared: validateNotCleared(t('account.profiles.fields.lastName'), editing?.last_name),
                    maxChars: validateMaxChars(t('account.profiles.fields.lastName'), NAME_MAX_LENGTH),
                  },
                })}
              />
            </div>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <FormInputField
                label={t('account.profiles.fields.displayName')}
                placeholder={t('account.profiles.fields.displayName')}
                error={form.formState.errors.display_name?.message}
                {...form.register('display_name', {
                  validate: {
                    notCleared: validateNotCleared(t('account.profiles.fields.displayName'), editing?.display_name),
                    maxChars: validateMaxChars(t('account.profiles.fields.displayName'), NAME_MAX_LENGTH),
                  },
                })}
              />
              <FormSelectField
                label={t('account.profiles.fields.gender')}
                placeholder={t('account.profiles.form.genderPlaceholder')}
                options={genderOptions}
                value={form.watch('gender') || ''}
                onValueChange={(v) => form.setValue('gender', v, { shouldDirty: true })}
              />
            </div>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <FormInputField
                type="date"
                label={t('account.profiles.form.birthdate')}
                error={form.formState.errors.birthdate?.message}
                {...form.register('birthdate', {
                  validate: validateNotCleared(t('account.profiles.form.birthdate'), editing?.birthdate),
                })}
              />
            </div>
            {/* Column-reverse on mobile puts the primary action under the thumb,
                matching the security forms. */}
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              <Button
                type="button"
                variant="outline"
                className="w-full sm:w-auto"
                onClick={() => guard(() => navigate('/account/profile'))}
              >
                {t('common.actions.cancel')}
              </Button>
              <Button type="submit" className="w-full sm:w-auto" disabled={pending || waitingForProfile}>
                {pending ? t('common.actions.saving') : isEdit ? t('account.profiles.form.saveChanges') : t('account.profiles.form.create')}
              </Button>
            </div>
          </form>
        </SettingsCard>
      )}
      <UnsavedChangesDialog open={isPromptOpen} onStay={cancelLeave} onLeave={confirmLeave} />
    </AccountLayout>
  )
}

/**
 * An avatar served by this API is an upload; anything else is a link the user
 * supplied. Derived from the URL rather than a separate flag so there is one
 * source of truth — the same reason the API returns only profile_url.
 */
function isUploadedAvatar(url?: string | null): boolean {
  return Boolean(url && url.startsWith('/api/v1/profiles/'))
}
