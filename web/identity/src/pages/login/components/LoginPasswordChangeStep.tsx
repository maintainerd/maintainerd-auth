import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { AlertCircle } from "lucide-react"
import { FormPasswordField, FormSubmitButton, PasswordRequirements, applyServerErrors } from "@/components/form"
import { Button } from "@maintainerd/maintainerd-ui"
import { buildResetPasswordSchema, type ResetPasswordFormData } from "@/lib/validations"
import { useTenant } from "@/hooks/useTenant"
import { useAuth } from "@/hooks/useAuth"
import { useToast } from "@/hooks/useToast"
import { useCompletePasswordChange } from "@/hooks/useLogin"
import type { AccountEntity, ResetPasswordQueryParams } from "@/services/api/auth/types"

interface LoginPasswordChangeStepProps {
  /** Signed ticket returned by the login call. */
  params: ResetPasswordQueryParams
  /** The sign-in identifier, so password managers save the new password against it. */
  identifier: string
  /** Called once the password is set and the session exists. */
  onChanged: (account: AccountEntity | null) => void
  /** Return to the username/password form. */
  onCancel: () => void
}

/**
 * Shown when login answers require_password_change. No session exists yet:
 * /login/password-change sets the new password under the same policy and
 * history checks as an emailed reset, then signs in with the factors the login
 * already proved, so the user is not asked for MFA again (UIX-101).
 */
export function LoginPasswordChangeStep({ params, identifier, onChanged, onCancel }: LoginPasswordChangeStepProps) {
  const { t } = useTranslation()
  const { refreshAccount } = useAuth()
  const completePasswordChange = useCompletePasswordChange()
  const passwordConfig = useTenant().getCurrentTenant()?.password_config
  const schema = useMemo(() => buildResetPasswordSchema(passwordConfig), [passwordConfig])
  const { parseError } = useToast()
  const [error, setError] = useState<string | null>(null)
  const {
    register,
    handleSubmit,
    watch,
    setError: setFieldError,
    formState: { errors, isSubmitting },
  } = useForm<ResetPasswordFormData>({
    resolver: yupResolver(schema),
    defaultValues: { password: "", confirmPassword: "" },
  })
  const passwordValue = watch("password") || ""

  const onSubmit = async (data: ResetPasswordFormData) => {
    setError(null)
    try {
      await completePasswordChange.mutateAsync({ password: { new_password: data.password }, ticket: params })
    } catch (err: unknown) {
      // A policy refusal goes next to the new password (UIX-113).
      const parsed = parseError(err)
      if (!applyServerErrors(parsed, setFieldError, { new_password: "password" }, [["password", "password"]])) {
        setError(parsed.message || t("login.passwordChange.failed"))
      }
      return
    }
    onChanged(await refreshAccount())
  }

  return (
    <form noValidate className="space-y-4" onSubmit={handleSubmit(onSubmit)}>
      <p className="text-sm text-muted-foreground">
        {t("login.passwordChange.explanation")}
      </p>
      {/* Hidden identifier so password managers update the right saved entry. */}
      <input type="text" name="username" autoComplete="username" value={identifier} readOnly hidden />
      {error && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
        >
          <AlertCircle className="mt-0.5 size-4 shrink-0" />
          <span>{error}</span>
        </div>
      )}
      <FormPasswordField
        label={t("login.passwordChange.newPasswordLabel")}
        placeholder={t("login.passwordChange.newPasswordPlaceholder")}
        autoComplete="new-password"
        disabled={isSubmitting}
        error={errors.password?.message}
        required
        footer={passwordValue ? <PasswordRequirements password={passwordValue} config={passwordConfig} identity={identifier.includes("@") ? { email: identifier } : { username: identifier }} /> : undefined}
        {...register("password")}
      />
      <FormPasswordField
        label={t("login.passwordChange.confirmPasswordLabel")}
        placeholder={t("login.passwordChange.confirmPasswordPlaceholder")}
        autoComplete="new-password"
        disabled={isSubmitting}
        error={errors.confirmPassword?.message}
        required
        {...register("confirmPassword")}
      />
      <FormSubmitButton
        isSubmitting={isSubmitting}
        submitText={t("login.passwordChange.submit")}
        submittingText={t("common.actions.saving")}
        className="w-full"
      />
      <Button type="button" variant="outline" className="w-full" disabled={isSubmitting} onClick={onCancel}>
        {t("common.actions.backToSignIn")}
      </Button>
    </form>
  )
}
