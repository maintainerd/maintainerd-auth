import { useEffect } from "react"
import { useTranslation } from "react-i18next"
import { useForm, Controller } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from "yup"
import { Plus, X } from "lucide-react"
import {
  Button,
  Input,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@maintainerd/maintainerd-ui"
import {
  FormInputField,
  FormSelectField,
  FormDateField,
} from "@/components/form"
import { FormUrlField } from "@/components/inputs"
import { userProfileSchema } from "@/lib/validations"
import { genderOptions } from "@/lib/constants"
import { useCreateUserProfile, useUpdateUserProfile } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { useMetadataFields } from "@/hooks/useMetadataFields"
import type { UserProfile } from "@/services/api/users/types"

interface ProfileFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  userId: string
  profile?: UserProfile
}

export function ProfileFormDialog({
  open,
  onOpenChange,
  userId,
  profile,
}: ProfileFormDialogProps) {
  const { t } = useTranslation()
  const {
    customFields,
    metadataError,
    metadataSaveError,
    isMetadataChanged,
    addCustomField,
    removeCustomField,
    updateCustomField,
    buildPayload,
    resetFields,
  } = useMetadataFields()

  const { showSuccess, showError } = useToast()
  const createProfileMutation = useCreateUserProfile()
  const updateProfileMutation = useUpdateUserProfile()

  const isEditing = !!profile

  const {
    register,
    handleSubmit,
    control,
    reset,
    formState: { errors, isSubmitting }
  } = useForm({
    resolver: yupResolver(userProfileSchema),
    defaultValues: {
      first_name: "",
      middle_name: undefined,
      last_name: "",
      display_name: undefined,
      birthdate: undefined,
      gender: undefined,
      profile_url: undefined,
    },
    mode: 'onSubmit',
  })

  // Load profile data if editing
  useEffect(() => {
    if (open && profile) {
      reset({
        first_name: profile.first_name,
        middle_name: profile.middle_name || undefined,
        last_name: profile.last_name || undefined,
        display_name: profile.display_name || undefined,
        birthdate: profile.birthdate ? profile.birthdate.split('T')[0] : undefined,
        gender: profile.gender || undefined,
        profile_url: profile.profile_url || undefined,
      })

      resetFields(profile.metadata ?? null)
    } else if (!open) {
      reset({
        first_name: "",
        middle_name: undefined,
        last_name: "",
        display_name: undefined,
        birthdate: undefined,
        gender: undefined,
        profile_url: undefined,
      })
      resetFields(null)
    }
  }, [open, profile, reset, resetFields])

  const isLoading = createProfileMutation.isPending || updateProfileMutation.isPending || isSubmitting

  const onSubmit = async (data: yup.InferType<typeof userProfileSchema>) => {
    const metadataProblem = metadataSaveError()
    if (metadataProblem) {
      showError(metadataProblem)
      return
    }

    try {
      const requestData = {
        first_name: data.first_name,
        middle_name: data.middle_name,
        last_name: data.last_name,
        display_name: data.display_name,
        birthdate: data.birthdate,
        gender: data.gender,
        profile_url: data.profile_url,
        metadata: isMetadataChanged ? buildPayload() : undefined,
      }

      if (isEditing) {
        await updateProfileMutation.mutateAsync({
          userId,
          profileId: profile!.profile_id,
          data: requestData
        })
        showSuccess(t("users.profileDialog.updated"))
      } else {
        await createProfileMutation.mutateAsync({
          userId,
          data: requestData
        })
        showSuccess(t("users.profileDialog.created"))
      }

      onOpenChange(false)
    } catch (error) {
      showError(error)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{isEditing ? t("users.profileDialog.editTitle") : t("users.profileDialog.createTitle")}</DialogTitle>
          <DialogDescription>
            {isEditing
              ? t("users.profileDialog.editDescription")
              : t("users.profileDialog.createDescription")}
          </DialogDescription>
        </DialogHeader>

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6">
          {/* Basic Information */}
          <div className="space-y-4">
            <h3 className="font-medium">{t("users.profileDialog.basicInfo")}</h3>
            <div className="grid gap-4 md:grid-cols-2">
              <FormInputField
                label={t("users.profileDialog.firstName")}
                placeholder={t("users.profileDialog.firstNamePlaceholder")}
                maxLength={100}
                error={errors.first_name?.message}
                required
                {...register("first_name")}
              />
              <FormInputField
                label={t("users.profileDialog.middleName")}
                placeholder={t("users.profileDialog.middleNamePlaceholder")}
                maxLength={100}
                error={errors.middle_name?.message}
                {...register("middle_name")}
              />
              <FormInputField
                label={t("users.profileDialog.lastName")}
                placeholder={t("users.profileDialog.lastNamePlaceholder")}
                maxLength={100}
                error={errors.last_name?.message}
                {...register("last_name")}
              />
            </div>

            <div className="grid gap-4 md:grid-cols-2">
              <FormInputField
                label={t("users.profileDialog.displayName")}
                placeholder={t("users.profileDialog.displayNamePlaceholder")}
                description={t("users.profileDialog.displayNameDescription")}
                maxLength={100}
                error={errors.display_name?.message}
                {...register("display_name")}
              />
              <Controller
                name="gender"
                control={control}
                render={({ field }) => (
                  <FormSelectField
                    label={t("users.profileDialog.gender")}
                    placeholder={t("users.profileDialog.genderPlaceholder")}
                    options={genderOptions}
                    value={field.value}
                    onValueChange={field.onChange}
                    error={errors.gender?.message}
                  />
                )}
              />
            </div>

            <div className="grid gap-4 md:grid-cols-2">
              <Controller
                name="birthdate"
                control={control}
                render={({ field }) => (
                  <FormDateField
                    label={t("users.profileDialog.birthdate")}
                    value={field.value || ""}
                    onChange={field.onChange}
                    error={errors.birthdate?.message}
                  />
                )}
              />
              <FormUrlField
                label={t("users.profileDialog.profileUrl")}
                placeholder="https://example.com/avatar.png"
                maxLength={1000}
                error={errors.profile_url?.message}
                {...register("profile_url")}
              />
            </div>

          </div>

          {/* Custom Metadata */}
          <div className="space-y-4">
            <div className="flex items-start justify-between gap-4">
              <div>
                <h3 className="font-medium">{t("users.profileDialog.customMetadata")}</h3>
                <p className="text-sm text-muted-foreground">
                  {t("users.profileDialog.customMetadataDescription")}
                </p>
              </div>
              <Button type="button" variant="outline" size="sm" onClick={addCustomField} className="h-9 shrink-0 gap-2">
                <Plus className="size-4" />
                {t("users.profileDialog.addField")}
              </Button>
            </div>

            {metadataError && (
              <div role="alert" className="rounded-md bg-destructive/10 p-3 text-sm text-destructive">{metadataError}</div>
            )}

            {customFields.length === 0 ? (
              <div className="rounded-lg border border-dashed py-8 text-center">
                <p className="text-sm text-muted-foreground">{t("users.profileDialog.noMetadata")}</p>
              </div>
            ) : (
              <div className="space-y-2">
                {customFields.map((field) => (
                  <div key={field.id} className="flex items-center gap-2">
                    <Input
                      aria-label={t("users.profileDialog.metadataKey")}
                      placeholder={t("users.profileDialog.metadataKeyPlaceholder")}
                      value={field.key}
                      onChange={(e) => updateCustomField(field.id, e.target.value, field.value)}
                    />
                    <Input
                      aria-label={t("users.profileDialog.metadataValue")}
                      placeholder={t("users.profileDialog.metadataValuePlaceholder")}
                      value={field.value}
                      onChange={(e) => updateCustomField(field.id, field.key, e.target.value)}
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => removeCustomField(field.id)}
                      className="size-9 shrink-0 p-0 text-muted-foreground"
                    >
                      <span className="sr-only">{t("users.profileDialog.removeField")}</span>
                      <X className="size-4" />
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={isLoading}>
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={isLoading || !!metadataError}>
              {isLoading ? t("users.profileDialog.saving") : isEditing ? t("users.profileDialog.submitUpdate") : t("users.profileDialog.submitCreate")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
