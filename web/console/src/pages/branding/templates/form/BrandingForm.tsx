import { useEffect } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { FormProvider, useForm } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { yupResolver } from "@hookform/resolvers/yup"
import { ArrowLeft, AlertCircle } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Separator,
  Skeleton,
  StatusMessage,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormInputField,
  FormSubmitButton,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { ConfirmationDialog } from "@/components/dialog"
import { brandingSchema, loginPageCopyDraft, type BrandingFormData } from "@/lib/validations"
import { useBranding, useCreateBranding, useUpdateBranding } from "@/hooks/useBranding"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { invalidColorTokens, tokenLabel, tokensFromMetadata, metadataFromTokens } from "../themeTokens"
import {
  authUiTemplatePresentationFromMetadata,
  authUiTemplatePresentationMetadata,
  authUiTemplateIdFromMetadata,
  getAuthUiTemplate,
} from "@/lib/branding/authUiTemplates"
import {
  loginPageContentCollectionMetadata,
  loginPagePreviewsFromMetadata,
} from "@/lib/branding/loginPageContent"
import { BRANDING_THEMES_LIST_URL } from "../brandingNavigation"
import { BrandingLinkFields } from "./BrandingLinkFields"
import { BrandingLogoFields } from "./BrandingLogoFields"
import { BrandingThemeSections } from "./BrandingThemeSections"

// Backend snake_case field keys → form field names.
const BACKEND_FIELD_MAP: Record<string, keyof BrandingFormData> = {
  name: "name",
  layout: "layout",
  ui_template: "ui_template",
  company_name: "company_name",
  logo_label: "logo_label",
  logo_detail: "logo_detail",
  show_logo_label: "show_logo_label",
  identity_logo_label: "identity_logo_label",
  identity_show_logo_label: "identity_show_logo_label",
  logo_url: "logo_url",
  favicon_url: "favicon_url",
  support_url: "support_url",
  privacy_policy_url: "privacy_policy_url",
  terms_of_service_url: "terms_of_service_url",
}

export default function BrandingForm() {
  const { t } = useTranslation()
  const { brandingId } = useParams<{ brandingId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError, parseError } = useToast()

  const isEditing = Boolean(brandingId)
  const isCreating = !isEditing

  // Honour where the user came from so the back button and post-submit
  // navigation return there. Falls back to the listing.
  const listUrl = BRANDING_THEMES_LIST_URL
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? listUrl
  const backLabel = navState?.backLabel ?? t("branding.themes.backToList")

  const { data: branding, isLoading: isFetching } = useBranding(brandingId)
  const createMutation = useCreateBranding()
  const updateMutation = useUpdateBranding()

  // One form for every section; the sections read it through the form context.
  const form = useForm<BrandingFormData>({
    resolver: yupResolver(brandingSchema),
    defaultValues: {
      ...brandingSchema.getDefault(),
      name: "",
      layout: "centered",
      ui_template: "centered-card",
      company_name: "",
      logo_label: "Maintainerd-Auth",
      logo_detail: "Identity and Access Management",
      show_logo_label: true,
      identity_logo_label: "Maintainerd",
      identity_show_logo_label: true,
      logo_url: "",
      favicon_url: "",
      support_url: "",
      privacy_policy_url: "",
      terms_of_service_url: "",
    },
    mode: "onTouched",
    reValidateMode: "onChange",
  })
  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = form

  useEffect(() => {
    if (isEditing && branding) {
      reset({
        name: branding.name ?? "",
        layout: branding.layout ?? "centered",
        ui_template: authUiTemplateIdFromMetadata(branding.metadata, branding.layout),
        company_name: branding.company_name ?? "",
        logo_label: branding.logo_label ?? branding.company_name ?? "Maintainerd-Auth",
        logo_detail: branding.logo_detail ?? "Identity and Access Management",
        show_logo_label: branding.show_logo_label ?? true,
        identity_logo_label: branding.identity_logo_label ?? "Maintainerd",
        identity_show_logo_label: branding.identity_show_logo_label ?? true,
        logo_url: branding.logo_url ?? "",
        favicon_url: branding.favicon_url ?? "",
        support_url: branding.support_url ?? "",
        privacy_policy_url: branding.privacy_policy_url ?? "",
        terms_of_service_url: branding.terms_of_service_url ?? "",
        tokens: tokensFromMetadata(branding.metadata),
        logo_mode: "url",
        logo_data: "",
        logo_content_type: "",
        login_pages: loginPageCopyDraft(branding.metadata),
        presentation: authUiTemplatePresentationFromMetadata(branding.metadata),
      })
    }
  }, [isEditing, branding, reset])

  const isLoading = createMutation.isPending || updateMutation.isPending || isSubmitting

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: BrandingFormData) => {
    // The setting may sit in a closed section, so the message names it.
    const wrongColors = invalidColorTokens(data.tokens)
    if (wrongColors.length > 0) {
      showError(t("branding.themes.form.wrongColors", { settings: wrongColors.map(tokenLabel).join(", ") }))
      return
    }
    const selectedUiTemplate = getAuthUiTemplate(data.ui_template)
    const loginPages = loginPagePreviewsFromMetadata(branding?.metadata).map((page) => ({
      ...page,
      ...data.login_pages[page.id],
    }))
    const payload = {
      name: data.name.trim(),
      layout: selectedUiTemplate.layout,
      company_name: (data.company_name ?? "").trim(),
      logo_label: (data.logo_label ?? "").trim(),
      logo_detail: (data.logo_detail ?? "").trim(),
      show_logo_label: data.show_logo_label ?? true,
      identity_logo_label: (data.identity_logo_label ?? "").trim(),
      identity_show_logo_label: data.identity_show_logo_label ?? true,
      logo_url: data.logo_mode === 'url' ? (data.logo_url ?? "").trim() : "",
      favicon_url: (data.favicon_url ?? "").trim(),
      support_url: (data.support_url ?? "").trim(),
      privacy_policy_url: (data.privacy_policy_url ?? "").trim(),
      terms_of_service_url: (data.terms_of_service_url ?? "").trim(),
      metadata: loginPageContentCollectionMetadata(
        authUiTemplatePresentationMetadata({
          ...(branding?.metadata ?? {}),
          ...metadataFromTokens(data.tokens),
          auth_ui_template: selectedUiTemplate.id,
        }, data.presentation),
        loginPages,
      ),
      logo_data: data.logo_mode === 'file' && data.logo_data ? data.logo_data : undefined,
      logo_content_type: data.logo_mode === 'file' && data.logo_content_type ? data.logo_content_type : undefined,
    }

    try {
      if (isCreating) {
        await createMutation.mutateAsync(payload)
        showSuccess(t("branding.themes.form.created"))
      } else {
        await updateMutation.mutateAsync({ brandingId: brandingId!, data: payload })
        showSuccess(t("branding.themes.form.updated"))
      }
      navigate(backTo)
    } catch (error) {
      applyServerErrors(parseError(error), setError, BACKEND_FIELD_MAP, [
        ["logo url", "logo_url"],
        ["logo_url", "logo_url"],
        ["favicon url", "favicon_url"],
        ["favicon_url", "favicon_url"],
        ["support url", "support_url"],
        ["support_url", "support_url"],
        ["privacy policy", "privacy_policy_url"],
        ["privacy_policy_url", "privacy_policy_url"],
        ["terms of service", "terms_of_service_url"],
        ["terms_of_service_url", "terms_of_service_url"],
        ["company name", "company_name"],
        ["company_name", "company_name"],
        ["logo label", "logo_label"],
        ["logo_label", "logo_label"],
        ["layout", "layout"],
        ["name", "name"],
      ])
      showError(error)
    }
  }

  const pageTitle = isCreating
    ? t("branding.themes.form.createTitle")
    : t("branding.themes.form.editNamedTitle", { name: branding?.name || t("branding.themes.form.fallbackName") })
  const submitButtonText = isCreating ? t("branding.themes.form.createSubmit") : t("branding.themes.form.updateSubmit")

  // Loading state while fetching the branding to edit
  if (isEditing && isFetching && !branding) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            onBack={() => guard(() => navigate(backTo))}
            title={t("branding.themes.form.editTitle")}
            description={t("branding.themes.form.loadingDescription")}
          />
          <Card>
            <CardContent className="space-y-4 pt-6">
              <Skeleton className="h-5 w-40" />
              <div className="grid gap-4 md:grid-cols-2">
                {Array.from({ length: 2 }).map((_, i) => (
                  <Skeleton key={i} className="h-10 w-full" />
                ))}
              </div>
              <Skeleton className="h-24 w-full" />
            </CardContent>
          </Card>
        </div>
      </DetailsContainer>
    )
  }

  // Not-found state
  if (isEditing && !isFetching && !branding) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            onBack={() => guard(() => navigate(backTo))}
            title={t("branding.themes.form.editTitle")}
            description={t("branding.themes.form.loadingDescription")}
          />
          <StatusMessage variant="shell" icon={AlertCircle} title={t("branding.themes.details.notFoundTitle")} description={t("branding.themes.details.notFoundDescription")}>
            <Button variant="outline" onClick={() => guard(() => navigate(backTo))}>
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
              ? t("branding.themes.form.createDescription")
              : t("branding.themes.form.editDescription")
          }
          showSystemBadge={!!branding?.is_system}
          showWarning={!!branding?.is_system}
          warningMessage={t("branding.themes.form.systemWarning")}
        />

        <FormProvider {...form}>
          <form noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={brandingId || "create"}>
            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("branding.themes.form.basicTitle")}</CardTitle>
                <p className="text-sm text-muted-foreground">{t("branding.themes.form.basicDescription")}</p>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="grid gap-4 md:grid-cols-2">
                  <FormInputField
                    label={t("branding.themes.form.name")}
                    placeholder={t("branding.themes.form.namePlaceholder")}
                    disabled={isLoading || !!branding?.is_system}
                    description={branding?.is_system ? t("branding.themes.form.systemNameDescription") : undefined}
                    required
                    error={errors.name?.message}
                    {...register("name")}
                  />
                  <FormInputField
                    label={t("branding.themes.form.companyName")}
                    placeholder={t("branding.themes.form.companyPlaceholder")}
                    disabled={isLoading}
                    error={errors.company_name?.message}
                    {...register("company_name")}
                  />
                </div>
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle className="text-base">{t("branding.themes.form.assetsTitle")}</CardTitle>
                <p className="text-sm text-muted-foreground">
                  {t("branding.themes.form.assetsDescription")}
                </p>
              </CardHeader>
              <CardContent className="space-y-6">
                <BrandingLogoFields disabled={isLoading} />
                <Separator />
                <BrandingLinkFields disabled={isLoading} />
              </CardContent>
            </Card>

            <BrandingThemeSections savedMetadata={branding?.metadata} disabled={isLoading} />

            <FormErrorSummary errors={errors} />
            <div className="flex flex-wrap justify-end gap-3">
              <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isLoading}>
                {t("common.actions.cancel")}
              </Button>
              <FormSubmitButton isSubmitting={isLoading} submitText={submitButtonText} />
            </div>
          </form>
        </FormProvider>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title={t("branding.templateForm.discard.title")}
          description={t("branding.templateForm.discard.description")}
          confirmText={t("branding.templateForm.discard.confirm")}
          cancelText={t("branding.templateForm.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}

