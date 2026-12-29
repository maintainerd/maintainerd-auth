import { TriangleAlert } from "lucide-react"
import { useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { yupResolver } from '@hookform/resolvers/yup'
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Skeleton,
} from '@maintainerd/maintainerd-ui'
import { CardTitle } from '@/components/card/CardTitle'
import { DetailsContainer } from '@/components/container'
import { FormPageHeader } from '@/components/header'
import { FormPage, FormInputField, FormSelectField, FormCheckboxField, FormSubmitButton, applyServerErrors, FormErrorSummary } from '@/components/form'
import { FormSwitchSubContainer } from '@/components/inputs'
import { useTokenConfig, useUpdateTokenConfig } from '@/hooks/useTokenConfig'
import { useToast } from '@/hooks/useToast'
import { ConfirmationDialog } from '@/components/dialog'
import { useUnsavedChangesGuard } from '@/hooks/useUnsavedChangesGuard'
import { tokenConfigSchema, type TokenConfigFormData } from '@/lib/validations'
import { numberFieldProps } from '@/lib/numberField'

const BACKEND_FIELD_MAP: Record<string, keyof TokenConfigFormData> = {
  clock_skew_leeway_seconds: 'clock_skew_leeway_seconds',
  signing_algorithm: 'signing_algorithm',
  require_pkce: 'require_pkce',
  additional_id_token_claims: 'additional_id_token_claims',
  additional_access_token_claims: 'additional_access_token_claims',
}

// ES256 is intentionally absent: the server's key store is RSA-only and rejects
// ES256, so only RS256/PS256 are offered here to match what can actually sign.
const SIGNING_OPTIONS = ['RS256', 'PS256'].map((value) => ({ value, label: value }))

// Only roles and tenant_id are offered — these are the server-resolved
// authorization/tenancy claims the backend accepts. Identity claims (email,
// name, phone, …) are delivered to ID tokens by the OIDC profile/email/phone
// scopes, not this list, and do not belong in access tokens (RFC 9068 §6
// least-disclosure). Auth-context claims (acr/amr/nonce/…) must never be
// operator-set. The backend rejects anything outside this set, so offering more
// here would only let an operator pick a value the API refuses.
const KNOWN_CLAIMS = ['roles', 'tenant_id'].map((value) => ({ value, label: value }))

export default function TokenConfigPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const backTo = `/security?tab=tokens`

  const { data: savedConfig, isLoading, isError } = useTokenConfig()
  const updateMutation = useUpdateTokenConfig()

  const { handleSubmit, trigger, reset, watch, setValue, setError, formState: { errors, isSubmitting, isDirty, isSubmitted } } = useForm<TokenConfigFormData>({
    resolver: yupResolver(tokenConfigSchema),
    defaultValues: {
      clock_skew_leeway_seconds: 30,
      signing_algorithm: 'RS256',
      require_pkce: true,
      additional_id_token_claims: ['roles', 'tenant_id'],
      additional_access_token_claims: ['roles', 'tenant_id'],
    },
    mode: 'onSubmit',
  })

  const formValues = watch()

  useEffect(() => {
    if (savedConfig) {
      reset({
        clock_skew_leeway_seconds: savedConfig.clock_skew_leeway_seconds ?? 30,
        signing_algorithm: savedConfig.signing_algorithm ?? 'RS256',
        require_pkce: savedConfig.require_pkce ?? true,
        additional_id_token_claims: savedConfig.additional_id_token_claims ?? ['roles', 'tenant_id'],
        additional_access_token_claims: savedConfig.additional_access_token_claims ?? ['roles', 'tenant_id'],
      })
    }
  }, [savedConfig, reset])

  const handleUpdate = (updates: Partial<TokenConfigFormData>) => {
    Object.entries(updates).forEach(([key, value]) => {
      setValue(key as keyof TokenConfigFormData, value, { shouldValidate: false, shouldDirty: true })
    })
    // After a first submit, errors follow the value as it is edited (UIX-294).
    if (isSubmitted) void trigger()
  }

  const toggleClaim = (claims: string[], claim: string, checked: boolean) => {
    return checked ? [...claims, claim] : claims.filter((c) => c !== claim)
  }

  const onSubmit = async (data: TokenConfigFormData) => {
    try {
      await updateMutation.mutateAsync(data)
      showSuccess(t('security.tokens.form.toast.saved'))
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ['additional_access_token_claims', 'additional_access_token_claims'],
        ['additional_id_token_claims', 'additional_id_token_claims'],
        ['clock_skew_leeway_seconds', 'clock_skew_leeway_seconds'],
        ['signing_algorithm', 'signing_algorithm'],
        ['require_pkce', 'require_pkce'],
      ])
      showError(error)
    }
  }

  const isBusy = isSubmitting || updateMutation.isPending

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  if (isLoading) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.tokens.form.backLabel')} title={t('security.tokens.form.title')} description={t('security.tokens.form.loadingDescription')} />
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

  if (isError) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader backUrl={backTo} onBack={() => guard(() => navigate(backTo))} backLabel={t('security.tokens.form.backLabel')} title={t('security.tokens.form.title')} description={t('security.tokens.form.loadingDescription')} />
          <Card>
            <CardContent className="py-12 text-center text-sm text-destructive">
              {t('security.tokens.loadFailed')}
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          onBack={() => guard(() => navigate(backTo))}
          backLabel={t('security.tokens.form.backLabel')}
          title={t('security.tokens.form.title')}
          description={t('security.tokens.form.description')}
        />

        <FormPage onSubmit={handleSubmit(onSubmit)}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.tokens.form.jwt.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.tokens.form.jwt.description')}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormSelectField label={t('security.tokens.form.jwt.signingAlgorithm')} options={SIGNING_OPTIONS} value={formValues.signing_algorithm} onValueChange={(v) => handleUpdate({ signing_algorithm: v as TokenConfigFormData['signing_algorithm'] })} error={errors.signing_algorithm?.message} disabled={isBusy} />
                <FormInputField label={t('security.tokens.form.jwt.clockSkew')} description={t('security.tokens.form.jwt.clockSkewDescription')} type="number" {...numberFieldProps(formValues.clock_skew_leeway_seconds, (v) => handleUpdate({ clock_skew_leeway_seconds: v }))} error={errors.clock_skew_leeway_seconds?.message} disabled={isBusy} />
              </div>
              <FormSwitchSubContainer label={t('security.tokens.form.jwt.requirePkce')} description={t('security.tokens.form.jwt.requirePkceDescription')} checked={formValues.require_pkce} onCheckedChange={(v) => handleUpdate({ require_pkce: v })} disabled={isBusy} />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.tokens.form.idClaims.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.tokens.form.idClaims.description')}</p>
            </CardHeader>
            <CardContent>
              {errors.additional_id_token_claims?.message && (
                <p className="text-sm text-destructive-text mb-2">{errors.additional_id_token_claims.message}</p>
              )}
              <div className="grid gap-2 sm:grid-cols-3">
                {KNOWN_CLAIMS.map((claim) => (
                  <FormCheckboxField
                    key={`id-${claim.value}`}
                    id={`id-token-claim-${claim.value}`}
                    label={claim.label}
                    checked={formValues.additional_id_token_claims.includes(claim.value)}
                    onCheckedChange={(checked) => handleUpdate({ additional_id_token_claims: toggleClaim(formValues.additional_id_token_claims, claim.value, checked) })}
                    disabled={isBusy}
                  />
                ))}
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('security.tokens.form.accessClaims.title')}</CardTitle>
              <p className="text-sm text-muted-foreground">{t('security.tokens.form.accessClaims.description')}</p>
            </CardHeader>
            <CardContent>
              {errors.additional_access_token_claims?.message && (
                <p className="text-sm text-destructive-text mb-2">{errors.additional_access_token_claims.message}</p>
              )}
              <div className="grid gap-2 sm:grid-cols-3">
                {KNOWN_CLAIMS.map((claim) => (
                  <FormCheckboxField
                    key={`access-${claim.value}`}
                    id={`access-token-claim-${claim.value}`}
                    label={claim.label}
                    checked={formValues.additional_access_token_claims.includes(claim.value)}
                    onCheckedChange={(checked) => handleUpdate({ additional_access_token_claims: toggleClaim(formValues.additional_access_token_claims, claim.value, checked) })}
                    disabled={isBusy}
                  />
                ))}
              </div>
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div data-form-actions className="flex flex-wrap justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isBusy}>
              {t('common.actions.cancel')}
            </Button>
            <FormSubmitButton isSubmitting={isBusy} submitText={t('security.common.saveChanges')} />
          </div>
        </FormPage>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
          title={t('security.common.discard.title')}
          description={t('security.common.discard.description')}
          confirmText={t('security.common.discard.confirm')}
          cancelText={t('security.common.discard.cancel')}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
