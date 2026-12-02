import { useMemo, useState } from "react"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { AlertCircle } from "lucide-react"
import { FormPasswordField, FormSubmitButton, PasswordRequirements } from "@/components/form"
import { Button } from "@/components/ui/button"
import { buildResetPasswordSchema, type ResetPasswordFormData } from "@/lib/validations"
import { useTenant } from "@/hooks/useTenant"
import { resetPassword } from "@/services/api/auth"
import type { ResetPasswordQueryParams } from "@/services/api/auth/types"

interface LoginPasswordChangeStepProps {
  /** Signed /reset-password ticket returned by the login call. */
  params: ResetPasswordQueryParams
  /** Called with the new password once it is set; the caller signs in with it. */
  onChanged: (newPassword: string) => Promise<void> | void
  /** Return to the username/password form. */
  onCancel: () => void
}

/**
 * Shown when login answers require_password_change. No session exists yet: the
 * new password is set through the same /reset-password endpoint an emailed
 * link uses (same policy and history checks), then the login continues.
 */
export function LoginPasswordChangeStep({ params, onChanged, onCancel }: LoginPasswordChangeStepProps) {
  const passwordConfig = useTenant().getCurrentTenant()?.password_config
  const schema = useMemo(() => buildResetPasswordSchema(passwordConfig), [passwordConfig])
  const [error, setError] = useState<string | null>(null)
  const {
    register,
    handleSubmit,
    watch,
    formState: { errors, isSubmitting },
  } = useForm<ResetPasswordFormData>({
    resolver: yupResolver(schema),
    defaultValues: { password: "", confirmPassword: "" },
  })
  const passwordValue = watch("password") || ""

  const onSubmit = async (data: ResetPasswordFormData) => {
    setError(null)
    try {
      await resetPassword({ new_password: data.password }, params)
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to change password. Please sign in again.")
      return
    }
    await onChanged(data.password)
  }

  return (
    <form className="space-y-4" onSubmit={handleSubmit(onSubmit)}>
      <p className="text-sm text-muted-foreground">
        You need to set a new password before you can continue. This happens when your administrator gave you a
        temporary password or asked you to change it, when your password has expired, or when it was found in a
        known data breach.
      </p>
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
        label="New password"
        placeholder="Enter your new password"
        autoComplete="new-password"
        disabled={isSubmitting}
        error={errors.password?.message}
        required
        footer={passwordValue ? <PasswordRequirements password={passwordValue} config={passwordConfig} /> : undefined}
        {...register("password")}
      />
      <FormPasswordField
        label="Confirm password"
        placeholder="Confirm your new password"
        autoComplete="new-password"
        disabled={isSubmitting}
        error={errors.confirmPassword?.message}
        required
        {...register("confirmPassword")}
      />
      <FormSubmitButton
        isSubmitting={isSubmitting}
        submitText="Set new password"
        submittingText="Saving..."
        className="w-full"
      />
      <Button type="button" variant="outline" className="w-full" disabled={isSubmitting} onClick={onCancel}>
        Back to sign in
      </Button>
    </form>
  )
}
