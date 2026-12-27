import { useState } from "react"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from 'yup'
import { AlertCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { lazyT } from "@/i18n"
import { FieldGroup } from "@maintainerd/maintainerd-ui"
import { FormInputField, FormSelectField, FormSubmitButton, applyServerErrors } from "@/components/form"
import { useProfile } from "@/hooks/useProfile"
import { useAuth } from "@/hooks/useAuth"
import { useToast } from "@/hooks/useToast"
import { genderOptions } from "@/lib/constants"
import type { CreateProfileRequest } from "@/services/api/auth/types"
import RegisterProfileSuccess from "./RegisterProfileSuccess"

// internal/user validation_profile: first, last and display name are each at most
// 100 characters. The form composes the display name from the other two, so it
// is cut to the same limit rather than refusing a pair each field allows (UIX-250).
const NAME_MAX = 100

const profileSchema = yup.object({
  first_name: yup.string().trim().required(lazyT('register.profile.firstNameRequired')).test('max-100', lazyT('register.profile.firstNameMaxLength'), (v) => !v || Array.from(v).length <= NAME_MAX),
  last_name: yup.string().trim().required(lazyT('register.profile.lastNameRequired')).test('max-100', lazyT('register.profile.lastNameMaxLength'), (v) => !v || Array.from(v).length <= NAME_MAX),
  // Asked, never demanded: signing in does not need it.
  gender: yup.string().default(''),
})

type ProfileFormData = yup.InferType<typeof profileSchema>

// The signup form may already have collected a full name (when the registration
// flow required it). Split it on the first space purely as a starting point —
// both fields stay editable, so mononyms and non-Western name orders are not
// corrupted by the guess.
function prefillFromSignup(): { first_name: string; last_name: string; gender: string } {
  const stored = sessionStorage.getItem("register_fullname")?.trim() || ""
  if (!stored) return { first_name: "", last_name: "", gender: "" }
  const space = stored.indexOf(" ")
  if (space === -1) return { first_name: stored, last_name: "", gender: "" }
  return {
    first_name: stored.slice(0, space),
    last_name: stored.slice(space + 1).trim(),
    gender: "",
  }
}

const RegisterProfileForm = () => {
  const { t } = useTranslation()
  const { isLoading, createProfileForRegister } = useProfile()
  const { refreshAccount } = useAuth()
  const { parseError } = useToast()
  const [isProfileCreated, setIsProfileCreated] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const savedEmail = sessionStorage.getItem('register_email') || ''

  const {
    register,
    handleSubmit,
    watch,
    setValue,
    setError: setFieldError,
    formState: { errors, isSubmitting }
  } = useForm<ProfileFormData>({
    resolver: yupResolver(profileSchema),
    defaultValues: prefillFromSignup(),
    mode: 'onSubmit',
  })

  const watchedValues = watch()

  const onSubmit = async (data: ProfileFormData) => {
    setError(null)
    try {
      const firstName = data.first_name.trim()
      const lastName = data.last_name.trim()
      const displayName = Array.from(`${firstName} ${lastName}`).slice(0, NAME_MAX).join('').trim()

      const profileData = {
        first_name: firstName,
        last_name: lastName,
        display_name: displayName,
        gender: data.gender || undefined,
        email: savedEmail || undefined,
      } as CreateProfileRequest

      await createProfileForRegister(profileData)
      sessionStorage.removeItem('register_email')
      sessionStorage.removeItem('register_fullname')
      // Sync auth state so the now-complete account (profile present) clears
      // the RouteGuard check when the success screen routes to login-success.
      await refreshAccount()
      setIsProfileCreated(true)
    } catch (err: unknown) {
      // Field errors go on their fields (UIX-104); the rest above the form.
      const parsed = parseError(err)
      const fields = { first_name: "first_name", last_name: "last_name", display_name: "last_name", gender: "gender" } as const
      const placed = applyServerErrors(parsed, setFieldError, fields)
      setError(placed ? null : parsed.fieldErrors ? Object.values(parsed.fieldErrors).join(' ') : parsed.message || t('register.profile.failed'))
    }
  }

  if (isProfileCreated) {
    return <RegisterProfileSuccess />
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t('loginPages.profile-form.title')}</h1>
        <p className="text-sm text-muted-foreground">
          {t('loginPages.profile-form.subtitle')}
        </p>
      </div>

      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <FieldGroup>
          {error && (
            <div role="alert" className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{error}</span>
            </div>
          )}
          <FormInputField
            label={t('register.profile.firstNameLabel')}
            placeholder={t('register.profile.firstNamePlaceholder')}
            autoComplete="given-name"
            disabled={isSubmitting}
            error={errors.first_name?.message}
            required
            {...register("first_name")}
          />
          <FormInputField
            label={t('register.profile.lastNameLabel')}
            placeholder={t('register.profile.lastNamePlaceholder')}
            autoComplete="family-name"
            disabled={isSubmitting}
            error={errors.last_name?.message}
            required
            {...register("last_name")}
          />
          <FormSelectField
            label={t('register.profile.genderLabel')}
            placeholder={t('register.profile.genderPlaceholder')}
            options={genderOptions}
            value={watchedValues.gender || ""}
            onValueChange={(v) => setValue("gender", v, { shouldValidate: true })}
            error={errors.gender?.message}
          />
          <FormSubmitButton
            isSubmitting={isSubmitting || isLoading}
            submitText={t('register.profile.submit')}
            submittingText={t('register.profile.submitting')}
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>
    </div>
  )
}

export default RegisterProfileForm
