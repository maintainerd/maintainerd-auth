import { useForm } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { yupResolver } from "@hookform/resolvers/yup"
import { FieldGroup } from "@maintainerd/maintainerd-ui"
import { FormInputField, FormPasswordField, FormSubmitButton } from "@/components/form"
import { setupTenantSchema, type SetupTenantFormData } from "@/lib/validations"
import { useSetupTenant, getSetupToken, setSetupToken } from "@/hooks/useSetup"

// tokenRequired: the instance has SETUP_BOOTSTRAP_TOKEN set (from /setup/status).
const SetupTenantForm = ({ tokenRequired = false }: { tokenRequired?: boolean }) => {
  const { t } = useTranslation()
  const { isLoading, createTenantWithDefaults } = useSetupTenant()

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors }
  } = useForm<SetupTenantFormData>({
    resolver: yupResolver(setupTenantSchema),
    context: { tokenRequired },
    mode: 'onChange',
    defaultValues: {
      setup_token: getSetupToken(),
      name: "",
      display_name: "",
    }
  })

  const onSubmit = async (data: SetupTenantFormData) => {
    if (tokenRequired) setSetupToken(data.setup_token)
    const result = await createTenantWithDefaults(data.name, data.display_name, "")
    if (result.tokenRefused) setError("setup_token", { type: "server", message: t("setup.setupToken.refused") }, { shouldFocus: true })
  }

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col items-center gap-2 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">{t("setup.tenant.title")}</h1>
        <p className="text-sm text-muted-foreground">
          {t("setup.tenant.subtitle")}
        </p>
      </div>

      <form noValidate onSubmit={handleSubmit(onSubmit)}>
        <FieldGroup>
          {tokenRequired && (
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
          <FormInputField
            label={t("setup.tenant.nameLabel")}
            placeholder={t("setup.tenant.namePlaceholder")}
            disabled={isLoading}
            error={errors.name?.message}
            required
            {...register("name")}
          />
          <FormInputField
            label={t("setup.tenant.displayNameLabel")}
            placeholder={t("setup.tenant.displayNamePlaceholder")}
            disabled={isLoading}
            error={errors.display_name?.message}
            required
            {...register("display_name")}
          />
          <FormSubmitButton
            isSubmitting={isLoading}
            submitText={t("setup.tenant.submit")}
            submittingText={t("setup.tenant.submitting")}
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>
    </div>
  )
}

export default SetupTenantForm
