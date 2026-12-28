import { useState } from "react"
import { useForm } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { yupResolver } from "@hookform/resolvers/yup"
import { FieldGroup } from "@maintainerd/maintainerd-ui"
import { FormPasswordField, FormSubmitButton } from "@/components/form"
import { FormEmailField } from "@/components/inputs"
import { setupAdminSchema, type SetupAdminFormData } from "@/lib/validations"
import { useSetupAdmin, getSetupToken, setSetupToken } from "@/hooks/useSetup"

// tokenRequired: the instance has SETUP_BOOTSTRAP_TOKEN set (from /setup/status).
// The token typed on the tenant step is reused, so the field only appears again
// after a reload.
const SetupAdminForm = ({ tokenRequired = false }: { tokenRequired?: boolean }) => {
  const { t } = useTranslation()
  const { isLoading, createAdminAccount } = useSetupAdmin()
  // Decided once: a token refused later must not take its field away.
  const [askToken, setAskToken] = useState(() => tokenRequired && !getSetupToken())

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors }
  } = useForm<SetupAdminFormData>({
    resolver: yupResolver(setupAdminSchema),
    context: { tokenRequired: askToken },
    mode: 'onChange',
    defaultValues: {
      setup_token: "",
      email: "",
      password: "",
      confirmPassword: ""
    }
  })

  const onSubmit = async (data: SetupAdminFormData) => {
    if (askToken) setSetupToken(data.setup_token)
    const result = await createAdminAccount({
      email: data.email,
      password: data.password
    })
    if (result.tokenRefused) {
      setAskToken(true)
      setError("setup_token", { type: "server", message: t("setup.setupToken.refused") }, { shouldFocus: true })
    }
  }

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t("setup.admin.title")}</h1>
        <p className="text-sm text-muted-foreground">
          {t("setup.admin.subtitle")}
        </p>
      </div>

      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <FieldGroup>
          {askToken && (
            <FormPasswordField
              label={t("setup.setupToken.label")}
              description={t("setup.setupToken.description")}
              autoComplete="off"
              disabled={isLoading}
              error={errors.setup_token?.message}
              required
              {...register("setup_token")}
            />
          )}
          <FormEmailField
            label={t("setup.admin.emailLabel")}
            placeholder={t("setup.admin.emailPlaceholder")}
            disabled={isLoading}
            error={errors.email?.message}
            required
            {...register("email")}
          />
          <FormPasswordField
            label={t("setup.admin.passwordLabel")}
            placeholder={t("setup.admin.passwordPlaceholder")}
            autoComplete="new-password"
            disabled={isLoading}
            error={errors.password?.message}
            required
            {...register("password")}
          />
          <FormPasswordField
            label={t("setup.admin.confirmPasswordLabel")}
            placeholder={t("setup.admin.confirmPasswordPlaceholder")}
            autoComplete="new-password"
            disabled={isLoading}
            error={errors.confirmPassword?.message}
            required
            {...register("confirmPassword")}
          />
          <FormSubmitButton
            isSubmitting={isLoading}
            submitText={t("setup.admin.submit")}
            submittingText={t("setup.admin.submitting")}
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>
    </div>
  )
}

export default SetupAdminForm
