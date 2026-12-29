import { Controller, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormInputField, FormPasswordField, FormTextareaField } from "@/components/form"
import { FormSwitchSubContainer, FormUrlField } from "@/components/inputs"
import type { ProviderConnectionSchema } from "@/components/provider-config"
import type { IdentityProviderFormData } from "@/lib/validations"

/** Whether people without an account may make one with this provider. */
export function ProviderRegistrationField({ disabled }: { disabled?: boolean }) {
  const { t } = useTranslation()
  const { control } = useFormContext<IdentityProviderFormData>()
  return (
    <Controller
      name="allowRegistration"
      control={control}
      render={({ field }) => (
        <FormSwitchSubContainer
          id="allow-registration"
          label={t("identityProviders.configuration.allowRegistration")}
          description={t("identityProviders.form.fields.allowRegistrationHint")}
          checked={Boolean(field.value)}
          onCheckedChange={field.onChange}
          disabled={disabled}
        />
      )}
    />
  )
}

/** Tokens this provider issued, used here directly. Only an OpenID Connect provider has them. */
export function ProviderTokenFields({ disabled }: { disabled?: boolean }) {
  const { t } = useTranslation()
  const { control, watch } = useFormContext<IdentityProviderFormData>()
  const allowTokenFederation = watch("allowTokenFederation")
  return (
    <div className="grid gap-4">
      <Controller
        name="allowTokenFederation"
        control={control}
        render={({ field }) => (
          <FormSwitchSubContainer
            id="allow-token-federation"
            label={t("identityProviders.form.fields.allowTokenFederation")}
            description={t("identityProviders.form.fields.allowTokenFederationHint")}
            checked={Boolean(field.value)}
            onCheckedChange={field.onChange}
            disabled={disabled}
          />
        )}
      />

      <Controller
        name="allowTokenExchange"
        control={control}
        render={({ field }) => (
          <FormSwitchSubContainer
            id="allow-token-exchange"
            label={t("identityProviders.form.fields.allowTokenExchange")}
            description={t("identityProviders.form.fields.allowTokenExchangeHint")}
            checked={Boolean(field.value)}
            onCheckedChange={field.onChange}
            disabled={disabled}
          />
        )}
      />
      {allowTokenFederation && (
        <Controller
          name="allowedAudiences"
          control={control}
          render={({ field, fieldState }) => (
            <FormTextareaField
              id="allowed-audiences"
              label={t("identityProviders.configuration.allowedAudiences")}
              description={t("identityProviders.form.fields.allowedAudiencesHint")}
              placeholder={t("identityProviders.form.fields.allowedAudiencesPlaceholder")}
              error={fieldState.error?.message}
              disabled={disabled}
              {...field}
              value={field.value ?? ""}
              onChange={field.onChange}
            />
          )}
        />
      )}
    </div>
  )
}

/** The address and the keys of the provider, and what goes with them. `fields` says which. */
export function ProviderConnectionFields({ fields, isEditing = false, isRequired, disabled }: {
  fields: ProviderConnectionSchema["fields"]
  isEditing?: boolean
  /** Marks the fields a working connection needs; by default those of an active provider. */
  isRequired?: boolean
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const { control, register, watch, formState: { errors } } = useFormContext<IdentityProviderFormData>()
  const needsConnection = isRequired ?? watch("status") === "active"
  return (
    <div className="grid gap-4 md:grid-cols-2">
      {fields.map((field) => {
        if (field.key === "allow_jit_provisioning") {
          return (
            <Controller
              key={field.key}
              name="allowJITProvisioning"
              control={control}
              render={({ field: formField }) => (
                <FormSwitchSubContainer
                  id="allow-jit-provisioning"
                  label={field.label}
                  description={field.description}
                  checked={Boolean(formField.value)}
                  onCheckedChange={formField.onChange}
                  disabled={disabled}
                  containerClassName="md:col-span-2"
                />
              )}
            />
          )
        }

        if (field.key === "email_domains") {
          return (
            <FormTextareaField
              key={field.key}
              label={field.label}
              placeholder={field.placeholder}
              description={field.description}
              disabled={disabled}
              error={errors.emailDomains?.message}
              containerClassName="md:col-span-2"
              {...register("emailDomains")}
            />
          )
        }

        if (field.key === "provider_client_secret") {
          return (
            <FormPasswordField
              key={field.key}
              label={field.label}
              placeholder={field.placeholder}
              description={
                isEditing
                  ? t("identityProviders.form.fields.clientSecretEditHint")
                  : field.description
              }
              disabled={disabled}
              error={errors.clientSecret?.message}
              required={field.required && needsConnection && !isEditing}
              {...register("clientSecret")}
            />
          )
        }

        if (field.type === "url") {
          return (
            <FormUrlField
              key={field.key}
              label={field.label}
              placeholder={field.placeholder}
              description={field.description}
              disabled={disabled}
              error={field.key === "issuer" ? errors.issuer?.message : errors.clientId?.message}
              required={field.required && needsConnection}
              {...register(field.key === "issuer" ? "issuer" : "clientId")}
            />
          )
        }

        return (
          <FormInputField
            key={field.key}
            label={field.label}
            type="text"
            placeholder={field.placeholder}
            description={field.description}
            disabled={disabled}
            error={field.key === "issuer" ? errors.issuer?.message : errors.clientId?.message}
            required={field.required && needsConnection}
            {...register(field.key === "issuer" ? "issuer" : "clientId")}
          />
        )
      })}
    </div>
  )
}
