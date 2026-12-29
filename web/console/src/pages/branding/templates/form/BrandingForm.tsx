import { brandDetail, brandLabel } from "@maintainerd/auth-platform/lib/brandNames"
import { TriangleAlert } from "lucide-react"
import { useEffect, useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { FormProvider, useForm, type FieldErrors } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { yupResolver } from "@hookform/resolvers/yup"
import {
  Button,
  Card,
  CardContent,
  FormActions,
  Skeleton,
} from "@maintainerd/maintainerd-ui"
import { THEME_SETTINGS } from "@maintainerd/auth-platform/theme/settings"
import { isThemeColor, themeMode, themeValues, toSavedTheme, savedThemeFromMetadata, withoutTheme } from "@maintainerd/auth-platform/theme/theme"
import { DetailsContainer } from "@/components/container"
import { RecordUnavailable } from "@/components/details"
import { FormPageHeader } from "@/components/header"
import {
  FormPage,
  FormSubmitButton,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { ConfirmationDialog } from "@/components/dialog"
import { brandingSchema, loginPageCopyDraft, type BrandingFormData } from "@/lib/validations"
import { useBranding, useCreateBranding, useUpdateBranding } from "@/hooks/useBranding"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import {
  authUiTemplatePresentationFromMetadata,
  authUiTemplatePresentationMetadata,
  authUiTemplateIdFromMetadata,
  getAuthUiTemplate,
} from "@/lib/branding/authUiTemplates"
import {
  loginPageContentCollectionMetadata,
  loginPagePreviewsFromMetadata,
  type LoginPagePreviewId,
} from "@/lib/branding/loginPageContent"
import { settingLabelKey } from "@/components/theme/settingLabel"
import { brandImage } from "@/utils/branding"
import { BRANDING_THEMES_LIST_URL } from "../brandingNavigation"
import { DEFAULT_CONSOLE_LOGO_LABEL } from "./BrandingNames"
import { BrandingPreview, type PreviewedApp } from "./BrandingPreview"
import { BrandingSettings } from "./BrandingSettings"
import { LoginPageSettings } from "./LoginPageSettings"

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

/** The section of the panel a field is in, so that a mistake opens it. */
const SECTION_OF: Partial<Record<keyof BrandingFormData, string>> = {
  name: "basic",
  company_name: "basic",
  logo_url: "images",
  logo_dark_url: "images",
  favicon_url: "images",
  user_card_image_url: "images",
  logo_label: "consoleApp",
  logo_detail: "consoleApp",
  identity_logo_label: "identityApp",
  support_url: "links",
  privacy_policy_url: "links",
  terms_of_service_url: "links",
  ui_template: "loginTemplate",
}
/** These show on the sign-in page; the others on the console. */
const SIGN_IN_SECTIONS = new Set(["basic", "images", "identityApp", "links", "loginTemplate", "sign-in"])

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

  const { data: branding, isLoading: isFetching, error: loadError } = useBranding(brandingId)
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
  const [openSection, setOpenSection] = useState<string | null>("basic")
  const [previewedApp, setPreviewedApp] = useState<PreviewedApp>("sign-in")
  // Which sign-in page the preview shows; a view choice, not a form value.
  const [loginPageId, setLoginPageId] = useState<LoginPagePreviewId>("login")
  const {
    watch,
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
        logo_dark_url: brandImage(branding, "logo_dark_url"),
        user_card_image_url: brandImage(branding, "user_card_image_url"),
        theme: themeValues(savedThemeFromMetadata(branding.metadata)),
        mode: themeMode(savedThemeFromMetadata(branding.metadata)),
        login_pages: loginPageCopyDraft(branding.metadata),
        presentation: authUiTemplatePresentationFromMetadata(branding.metadata),
      })
    }
  }, [isEditing, branding, reset])

  const isLoading = createMutation.isPending || updateMutation.isPending || isSubmitting

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: BrandingFormData) => {
    // The setting may sit in a closed section, so the message names it.
    const wrongColors = THEME_SETTINGS.filter(({ id, kind }) => kind === "color" && !isThemeColor(data.theme[id] ?? ""))
    if (wrongColors.length > 0) {
      showError(t("branding.themes.form.wrongColors", { settings: wrongColors.map(({ id }) => t(settingLabelKey(id))).join(", ") }))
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
      logo_url: (data.logo_url ?? "").trim(),
      favicon_url: (data.favicon_url ?? "").trim(),
      support_url: (data.support_url ?? "").trim(),
      privacy_policy_url: (data.privacy_policy_url ?? "").trim(),
      terms_of_service_url: (data.terms_of_service_url ?? "").trim(),
      metadata: loginPageContentCollectionMetadata(
        authUiTemplatePresentationMetadata({
          ...withoutTheme(branding?.metadata),
          // Only what was changed; the package has the rest (UIX-387).
          ...toSavedTheme(data.theme, data.mode),
          logo_dark_url: data.logo_dark_url.trim(),
          user_card_image_url: data.user_card_image_url.trim(),
          auth_ui_template: selectedUiTemplate.id,
        }, data.presentation),
        loginPages,
      ),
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

  // A field in a closed section cannot show what is wrong with it.
  const onInvalid = (invalid: FieldErrors<BrandingFormData>) => {
    const section = Object.keys(invalid).map((field) => SECTION_OF[field as keyof BrandingFormData]).find(Boolean)
    if (section) setOpenSection(section)
  }

  const openSettings = (section: string | null) => {
    setOpenSection(section)
    if (section) setPreviewedApp(SIGN_IN_SECTIONS.has(section) ? "sign-in" : "console")
  }

  const values = watch()
  const template = getAuthUiTemplate(values.ui_template)
  const loginPages = loginPagePreviewsFromMetadata(branding?.metadata).map((page) => ({ ...page, ...values.login_pages[page.id] }))
  const loginPage = loginPages.find((page) => page.id === loginPageId) ?? loginPages[0]
  const logos = { logoUrl: values.logo_url, logoDarkUrl: values.logo_dark_url }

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
          <RecordUnavailable error={loadError} notFoundTitle={t("branding.themes.details.notFoundTitle")} notFoundDescription={t("branding.themes.details.notFoundDescription")} backLabel={backLabel} onBack={() => guard(() => navigate(backTo))} />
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
          <FormPage onSubmit={handleSubmit(onSubmit, onInvalid)} key={brandingId || "create"}>
            <div className="grid items-start gap-5 lg:grid-cols-[minmax(20rem,26rem)_minmax(0,1fr)]">
              <BrandingSettings
                isSystem={!!branding?.is_system}
                disabled={isLoading}
                open={openSection}
                onOpen={openSettings}
                loginTemplate={
                  <LoginPageSettings
                    pages={loginPages}
                    selectedPage={loginPage}
                    onSelectPage={setLoginPageId}
                    selectedTemplate={template}
                    disabled={isLoading}
                  />
                }
              />
              <BrandingPreview
                app={previewedApp}
                onAppChange={setPreviewedApp}
                theme={toSavedTheme(values.theme, values.mode)}
                template={template}
                page={loginPage}
                presentation={{ ...values.presentation, logoDetail: brandDetail(values.presentation.logoDetail, values.company_name) }}
                signInBrand={{ ...logos, logoLabel: brandLabel(values.identity_logo_label, values.company_name), showLogoLabel: values.identity_show_logo_label ?? true }}
                consoleBrand={{ ...logos, logoLabel: brandLabel(values.logo_label, values.company_name, DEFAULT_CONSOLE_LOGO_LABEL), logoDetail: values.logo_detail, showLogoLabel: values.show_logo_label ?? true }}
              />
            </div>

            <FormErrorSummary errors={errors} />
            <FormActions>
              <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isLoading}>
                {t("common.actions.cancel")}
              </Button>
              <FormSubmitButton isSubmitting={isLoading} submitText={submitButtonText} />
            </FormActions>
          </FormPage>
        </FormProvider>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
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

