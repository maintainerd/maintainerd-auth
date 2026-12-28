import { useEffect, useMemo } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, Controller } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from "yup"
import { ArrowLeft, Plus, AlertCircle } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
  StatusMessage,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormSelectField,
  FormSubmitButton,
  type SelectOption,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import {
  FormEmailField,
  FormPhoneFieldWithCountry,
  FormPasswordFieldWithPolicy,
  MetadataFieldEditor,
} from "@/components/inputs"
import { buildUserSchema } from "@/lib/validations"
import { useUser, useCreateUser, useUpdateUser } from "@/hooks/useUsers"
import { useToast } from "@/hooks/useToast"
import { useMetadataFields } from "@/hooks/useMetadataFields"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"
import { useTenant } from "@/hooks/useTenant"
import type { UserStatus } from "@/services/api/users/types"

export default function UserAddOrUpdateForm() {
  const { t } = useTranslation()
  // Status options for the select field
  const statusOptions: SelectOption[] = [
    { value: "active", label: t("users.form.statusActive") },
    { value: "inactive", label: t("users.form.statusInactive") },
    { value: "pending", label: t("users.form.statusPending") },
    { value: "suspended", label: t("users.form.statusSuspended") },
  ]
  const { userId } = useParams<{ userId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()

  const isEditing = Boolean(userId)
  const isCreating = !isEditing

  // Custom metadata via shared hook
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

  // Fetch existing user if editing
  const { data: userData, isLoading: isFetchingUser } = useUser(userId || '')
  const createUserMutation = useCreateUser()

  // The tenant's password config, resolved by the boot sequence.
  const passwordConfig = useTenant().currentTenant?.password_config
  const updateUserMutation = useUpdateUser()

  // Honour where the user came from (e.g. the details page) so the back button,
  // Cancel, and post-submit navigation return there. Falls back to the listing.
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? `/users`
  const backLabel = navState?.backLabel ?? (backTo === `/users` ? t("users.form.backLabel") : t("common.actions.back"))

  // Build schema dynamically from tenant password config
  const schema = useMemo(() => buildUserSchema(passwordConfig), [passwordConfig])

  // React Hook Form setup
  const {
    register,
    handleSubmit,
    control,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty, dirtyFields }
  } = useForm({
    resolver: yupResolver(schema),
    context: { isCreating },
    defaultValues: {
      username: "",
      email: "",
      phone: undefined,
      password: undefined,
      status: "active" as const,
    },
    mode: 'onTouched',
    reValidateMode: 'onChange',
  })

  // Load existing user data if editing
  useEffect(() => {
    if (isEditing && userData) {
      reset({
        username: userData.username,
        email: userData.email,
        phone: userData.phone || undefined,
        password: undefined,
        status: userData.status,
      })
      resetFields(userData.metadata)
    }
  }, [isEditing, userData, reset, resetFields])

  const isLoading = createUserMutation.isPending || updateUserMutation.isPending || isSubmitting

  // Warn before discarding unsaved edits (browser close/refresh + guarded exits).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty || isMetadataChanged)

  const onSubmit = async (data: yup.InferType<typeof schema>) => {
    const metadataProblem = metadataSaveError()
    if (metadataProblem) {
      showError(metadataProblem)
      return
    }

    try {
      if (isCreating) {
        await createUserMutation.mutateAsync({
          username: data.username,
          email: data.email,
          phone: data.phone || undefined,
          password: data.password!,
          status: data.status as UserStatus,
          metadata: isMetadataChanged ? buildPayload() : undefined,
        })
        showSuccess(t("users.form.created"))
        // A created record leaves nothing behind: Back must not show the form still
        // filled with what was submitted (UIX-239).
        reset()
        resetFields()
      } else {
        await updateUserMutation.mutateAsync({
          userId: userId!,
          data: {
            username: data.username,
            email: data.email,
            // "" clears the phone; omitting the field would leave it unchanged (UIX-222).
            phone: data.phone ?? "",
            // Only when changed here: the loaded value may be out of date, and
            // sending it back would undo another admin's suspension (IAM-046).
            status: dirtyFields.status ? (data.status as UserStatus) : undefined,
            // Like the status: only what was changed here.
            metadata: isMetadataChanged ? buildPayload() : undefined,
          },
        })
        showSuccess(t("users.form.updated"))
      }

      navigate(backTo)
    } catch (error) {
      // Route backend errors onto the offending field where we can: structured
      // field errors first, otherwise keyword-match the message (duplicate
      // username/email, or a password-policy rejection the client can't pre-check
      // — strength/common/HIBP). Anything unmapped still shows via the toast.
      const known = ["username", "email", "phone", "password", "status"] as const
      applyServerErrors(
        parseError(error),
        setError,
        Object.fromEntries(known.map((f) => [f, f])),
        [
          ["account's own email", "username", t("validation.user.usernameNotOwnEmail")],
          ...known.filter((f) => f !== "password" || isCreating).map((f) => [f, f] as const),
        ],
      )
      showError(error)
    }
  }

  const pageTitle = isCreating ? t("users.form.createTitle") : t("users.form.editTitle", { name: userData?.fullname || userData?.username || "" })
  const submitButtonText = isCreating ? t("users.form.submitCreate") : t("users.form.submitUpdate")

  // Loading state while fetching the user to edit
  if (isEditing && isFetchingUser) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("users.form.editUser")}
            description={t("users.form.editDescription")}
          />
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

  // Not-found state
  if (isEditing && !isFetchingUser && !userData) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            title={t("users.form.editUser")}
            description={t("users.form.editDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("users.form.notFoundTitle")} description={t("users.form.notFoundDescription")}>
            <Button variant="outline" onClick={() => navigate(backTo)}>
              <ArrowLeft className="mr-2 size-4" />
              {backLabel}
            </Button>
          </StatusMessage>
        </div>
      </DetailsContainer>
    )
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          title={pageTitle}
          description={
            isCreating
              ? t("users.form.createDescription")
              : t("users.form.editDescription")
          }
        />

        <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={userId || 'create'}>
          {/* Account */}
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("users.form.account")}</CardTitle>
              <p className="text-sm text-muted-foreground">
                {t("users.form.accountDescription")}
              </p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                {/* Username */}
                <FormInputField
                  label={t("users.form.usernameLabel")}
                  placeholder={t("users.form.usernamePlaceholder")}
                  description={t("users.form.usernameDescription")}
                  disabled={isLoading}
                  error={errors.username?.message}
                  required
                  {...register("username")}
                />

                {/* Email */}
                <FormEmailField
                  label={t("users.form.emailLabel")}
                  description={t("users.form.emailDescription")}
                  disabled={isLoading}
                  error={errors.email?.message}
                  required
                  {...register("email")}
                />

                {/* Phone */}
                <Controller
                  name="phone"
                  control={control}
                  render={({ field }) => (
                    <FormPhoneFieldWithCountry
                      label={t("users.form.phoneLabel")}
                      description={t("users.form.phoneDescription")}
                      disabled={isLoading}
                      error={errors.phone?.message}
                      value={field.value}
                      onChange={field.onChange}
                      onBlur={field.onBlur}
                    />
                  )}
                />

                {/* Status */}
                <Controller
                  name="status"
                  control={control}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("users.form.statusLabel")}
                      placeholder={t("users.form.statusPlaceholder")}
                      options={statusOptions}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={isLoading}
                      // Status is a constrained select defaulting to "active", so it
                      // cannot produce a validation error — the branch is unreachable.
                      /* v8 ignore next */
                      error={errors.status?.message}
                      required
                    />
                  )}
                />
              </div>

              {/* Password (only for create) */}
              {isCreating && (
                <FormPasswordFieldWithPolicy
                  label={t("users.form.passwordLabel")}
                  placeholder={t("users.form.passwordPlaceholder")}
                  disabled={isLoading}
                  error={errors.password?.message}
                  required
                  passwordConfig={passwordConfig}
                  {...register("password")}
                />
              )}
            </CardContent>
          </Card>

          {/* Custom Metadata */}
          <Card>
            <CardHeader>
              <div className="flex items-start justify-between gap-4">
                <div>
                  <CardTitle className="text-base">{t("users.form.customMetadata")}</CardTitle>
                  <p className="text-sm text-muted-foreground mt-1.5">
                    {t("users.form.customMetadataDescription")}
                  </p>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={addCustomField}
                  disabled={isLoading}
                  className="h-9 shrink-0 gap-2"
                >
                  <Plus className="size-4" />
                  {t("users.form.addField")}
                </Button>
              </div>
            </CardHeader>
            <CardContent>
              <MetadataFieldEditor
                fields={customFields}
                error={metadataError}
                disabled={isLoading}
                onAdd={addCustomField}
                onUpdate={updateCustomField}
                onRemove={removeCustomField}
              />
            </CardContent>
          </Card>

          {/* Form Actions */}
          <FormErrorSummary errors={errors} />
          <div className="flex flex-wrap justify-end gap-3">
            <Button
              type="button"
              variant="outline"
              onClick={() => guard(() => navigate(backTo))}
              disabled={isLoading}
            >
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton isSubmitting={isLoading} submitText={submitButtonText} />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("users.discardDialog.title")}
          description={t("users.discardDialog.description")}
          confirmText={t("users.discardDialog.confirm")}
          cancelText={t("users.discardDialog.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
