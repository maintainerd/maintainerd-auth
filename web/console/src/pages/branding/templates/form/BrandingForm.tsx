import { useEffect, useState } from "react"
import { useParams, useNavigate, useLocation } from "react-router-dom"
import { Controller, useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { ArrowLeft, AlertCircle } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Separator } from "@/components/ui/separator"
import { Skeleton } from "@/components/ui/skeleton"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import {
  FormCheckboxField,
  FormInputField,
  FormSelectField,
  FormSubmitButton,
  FormTextareaField,
  applyServerErrors,
  FormErrorSummary,
} from "@/components/form"
import { FormFileUploadField, FormUrlField } from "@/components/inputs"
import { ConfirmationDialog } from "@/components/dialog"
import { brandingSchema, type BrandingFormData } from "@/lib/validations"
import { useBranding, useCreateBranding, useUpdateBranding } from "@/hooks/useBranding"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { THEME_SECTIONS, DEFAULT_TOKENS, tokensFromMetadata, metadataFromTokens } from "../themeTokens"
import {
  LOGIN_FORM_LOGO_PLACEMENTS,
  SPLIT_SHOWCASE_VISUAL_STYLES,
  authUiTemplatePresentationFromMetadata,
  authUiTemplatePresentationMetadata,
  authUiTemplateIdFromMetadata,
  authUiTemplateOptions,
  getAuthUiTemplate,
  type AuthUiTemplatePresentation,
  type LoginFormLogoPlacement,
  type SplitShowcaseVisualStyle,
} from "@/lib/branding/authUiTemplates"
import {
  LOGIN_PAGE_PREVIEW_GROUPS,
  loginPageContentCollectionMetadata,
  loginPagePreviewsFromMetadata,
  type LoginPageCopy,
  type LoginPagePreview,
  type LoginPagePreviewId,
} from "@/lib/branding/loginPageContent"
import { BRANDING_THEMES_LIST_URL } from "../brandingNavigation"
import { ThemeSectionEditor } from "./ThemeSectionEditor"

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

type LoginPageCopyDraft = Record<LoginPagePreviewId, LoginPageCopy>

function pageCopyDraftFromPages(pages: LoginPagePreview[]): LoginPageCopyDraft {
  return pages.reduce<LoginPageCopyDraft>((acc, page) => ({
    ...acc,
    [page.id]: {
      title: page.title,
      subtitle: page.subtitle,
    },
  }), {} as LoginPageCopyDraft)
}

export default function BrandingForm() {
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
  const backLabel = navState?.backLabel ?? "Back to Themes"

  const { data: branding, isLoading: isFetching } = useBranding(brandingId)
  const createMutation = useCreateBranding()
  const updateMutation = useUpdateBranding()

  const [tokens, setTokens] = useState<Record<string, string>>({ ...DEFAULT_TOKENS })
  const [logoMode, setLogoMode] = useState<'url' | 'file'>('url')
  const [logoData, setLogoData] = useState<string | null>(null)
  const [logoContentType, setLogoContentType] = useState<string | null>(null)
  const [logoPreview, setLogoPreview] = useState<string | null>(null)
  const [logoFileError, setLogoFileError] = useState<string | null>(null)
  const [selectedLoginPageId, setSelectedLoginPageId] = useState<LoginPagePreviewId>("login")
  const [loginPageDraft, setLoginPageDraft] = useState<LoginPageCopyDraft>(
    () => pageCopyDraftFromPages(loginPagePreviewsFromMetadata(undefined)),
  )
  const [loginTemplatePresentation, setLoginTemplatePresentation] = useState<AuthUiTemplatePresentation>(
    () => authUiTemplatePresentationFromMetadata(undefined),
  )

  const {
    register,
    control,
    handleSubmit,
    watch,
    reset,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<BrandingFormData>({
    resolver: yupResolver(brandingSchema),
    defaultValues: {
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
      })
      setTokens(tokensFromMetadata(branding.metadata))
      setLogoMode('url')
      setLogoData(null)
      setLogoPreview(null)
      setLogoContentType(null)
      setLogoFileError(null)
      setLoginPageDraft(pageCopyDraftFromPages(loginPagePreviewsFromMetadata(branding.metadata)))
      setLoginTemplatePresentation(authUiTemplatePresentationFromMetadata(branding.metadata))
    }
  }, [isEditing, branding, reset])

  const setToken = (id: string, value: string) => setTokens((t) => ({ ...t, [id]: value }))

  const handleLogoFile = async (file: File | null) => {
    if (!file) return
    setLogoFileError(null)
    const allowedTypes = ['image/png', 'image/jpeg', 'image/webp']
    if (!allowedTypes.includes(file.type)) {
      setLogoFileError('Only PNG, JPEG, or WebP images are allowed.')
      return
    }
    if (file.size > 262144) {
      setLogoFileError('File must be 256 KB or smaller.')
      return
    }
    const base64 = await toBase64(file)
    setLogoData(base64)
    setLogoContentType(file.type)
    const reader = new FileReader()
    reader.onload = () => setLogoPreview(reader.result as string)
    reader.readAsDataURL(file)
  }

  const isLoading = createMutation.isPending || updateMutation.isPending || isSubmitting
  const selectedUiTemplate = getAuthUiTemplate(watch("ui_template"))
  const selectedTemplateUsesSplitArtwork =
    selectedUiTemplate.previewVariant === "split-showcase" ||
    selectedUiTemplate.previewVariant === "stepper-flow" ||
    selectedUiTemplate.previewVariant === "editorial-cover"
  const loginPages = loginPagePreviewsFromMetadata(branding?.metadata)
  const draftLoginPages = loginPages.map((page) => ({
    ...page,
    ...loginPageDraft[page.id],
  }))
  const selectedLoginPage =
    draftLoginPages.find((page) => page.id === selectedLoginPageId) ?? draftLoginPages[0]
  const loginPageOptions = LOGIN_PAGE_PREVIEW_GROUPS.flatMap((group) =>
    draftLoginPages
      .filter((page) => page.group === group)
      .map((page) => ({
        value: page.id,
        label: `${group} - ${page.label}`,
      })),
  )
  const isLoginPageContentDirty = draftLoginPages.some((page) => {
    const original = loginPages.find((item) => item.id === page.id)
    return original?.title !== page.title || original?.subtitle !== page.subtitle
  })
  const savedLoginTemplatePresentation = authUiTemplatePresentationFromMetadata(branding?.metadata)
  const isLoginTemplatePresentationDirty =
    savedLoginTemplatePresentation.logoPlacement !== loginTemplatePresentation.logoPlacement ||
    savedLoginTemplatePresentation.logoDetail !== loginTemplatePresentation.logoDetail ||
    savedLoginTemplatePresentation.splitShowcaseVisualStyle !== loginTemplatePresentation.splitShowcaseVisualStyle ||
    savedLoginTemplatePresentation.splitShowcaseTitle !== loginTemplatePresentation.splitShowcaseTitle ||
    savedLoginTemplatePresentation.splitShowcaseSubtitle !== loginTemplatePresentation.splitShowcaseSubtitle ||
    savedLoginTemplatePresentation.splitShowcaseImageUrl !== loginTemplatePresentation.splitShowcaseImageUrl
  const logoLabel = watch("logo_label") || "Maintainerd-Auth"
  const showLogoLabel = watch("show_logo_label") ?? true
  const logoDetail = watch("logo_detail") || ""
  const logoUrl = watch("logo_url") || ""
  const identityLogoLabel = watch("identity_logo_label") || logoLabel
  const identityShowLogoLabel = watch("identity_show_logo_label") ?? true
  const resolvedLogoUrl = logoMode === "file" ? logoPreview : logoUrl
  const topPanelPreviewBranding = {
    logoLabel,
    logoDetail,
    showLogoLabel,
    logoUrl: resolvedLogoUrl,
  }
  const loginTemplatePreviewBranding = {
    logoLabel: identityLogoLabel,
    logoDetail: loginTemplatePresentation.logoDetail,
    showLogoLabel: identityShowLogoLabel,
    logoUrl: resolvedLogoUrl,
  }
  const updateLoginPageCopy = (field: keyof LoginPageCopy, value: string) => {
    setLoginPageDraft((current) => ({
      ...current,
      [selectedLoginPage.id]: {
        ...current[selectedLoginPage.id],
        [field]: value,
      },
    }))
  }
  const updateLoginTemplatePresentation = <K extends keyof AuthUiTemplatePresentation>(
    field: K,
    value: AuthUiTemplatePresentation[K],
  ) => {
    setLoginTemplatePresentation((current) => ({
      ...current,
      [field]: value,
    }))
  }
  const loginTemplateSelector = selectedLoginPage && (
    <div className="space-y-4">
      <div className="grid gap-4 md:grid-cols-2">
        <Controller
          name="ui_template"
          control={control}
          render={({ field }) => (
            <FormSelectField
              label="Login template"
              options={authUiTemplateOptions()}
              value={field.value}
              onValueChange={field.onChange}
              disabled={isLoading}
              error={errors.ui_template?.message}
              description="Saved as configuration for the hosted login experience."
              required
            />
          )}
        />
        <FormSelectField
          label="Page preview"
          options={loginPageOptions}
          value={selectedLoginPage.id}
          onValueChange={(value) => setSelectedLoginPageId(value as LoginPagePreviewId)}
          disabled={isLoading}
          description="Choose which hosted-auth page state is shown below."
        />
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        {!selectedTemplateUsesSplitArtwork && (
          <FormSelectField
            label="Form logo"
            options={[...LOGIN_FORM_LOGO_PLACEMENTS]}
            value={loginTemplatePresentation.logoPlacement}
            onValueChange={(value) => updateLoginTemplatePresentation("logoPlacement", value as LoginFormLogoPlacement)}
            disabled={isLoading}
            description="Place the brand logo inside the form or above it."
          />
        )}
        {selectedTemplateUsesSplitArtwork && (
          <FormSelectField
            label="Visual design"
            options={[...SPLIT_SHOWCASE_VISUAL_STYLES]}
            value={loginTemplatePresentation.splitShowcaseVisualStyle}
            onValueChange={(value) => updateLoginTemplatePresentation("splitShowcaseVisualStyle", value as SplitShowcaseVisualStyle)}
            disabled={isLoading}
            description="Choose the treatment for the visual panel."
          />
        )}
      </div>
      {selectedTemplateUsesSplitArtwork && (
        <div className="grid gap-4 md:grid-cols-2">
          <FormInputField
            label="Visual panel title"
            value={loginTemplatePresentation.splitShowcaseTitle}
            onChange={(event) => updateLoginTemplatePresentation("splitShowcaseTitle", event.target.value)}
            disabled={isLoading}
          />
          <FormTextareaField
            label="Visual panel supporting text"
            value={loginTemplatePresentation.splitShowcaseSubtitle}
            onChange={(event) => updateLoginTemplatePresentation("splitShowcaseSubtitle", event.target.value)}
            disabled={isLoading}
            rows={3}
          />
        </div>
      )}
      {selectedTemplateUsesSplitArtwork && loginTemplatePresentation.splitShowcaseVisualStyle === "image" && (
        <FormUrlField
          label="Visual panel image URL"
          value={loginTemplatePresentation.splitShowcaseImageUrl}
          onChange={(event) => updateLoginTemplatePresentation("splitShowcaseImageUrl", event.target.value)}
          disabled={isLoading}
          placeholder="https://example.com/secure-access.jpg"
          description="Used as the visual panel background. Overlay and text colors still come from the theme."
        />
      )}
      <div className="grid gap-4 md:grid-cols-2">
        <FormInputField
          label="Page title"
          value={selectedLoginPage.title}
          onChange={(event) => updateLoginPageCopy("title", event.target.value)}
          disabled={isLoading}
        />
        <FormTextareaField
          label="Supporting text"
          value={selectedLoginPage.subtitle}
          onChange={(event) => updateLoginPageCopy("subtitle", event.target.value)}
          disabled={isLoading}
          rows={3}
        />
      </div>
    </div>
  )

  // Non-RHF state (tokens, logoMode) isn't captured by isDirty — same trade-off
  // as the legacy client form. The guard still protects against leaving after
  // editing RHF-tracked fields (name, URLs, layout, etc.).
  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(
    isDirty || isLoginPageContentDirty || isLoginTemplatePresentationDirty,
  )

  const onSubmit = async (data: BrandingFormData) => {
    const payload = {
      name: data.name.trim(),
      layout: selectedUiTemplate.layout,
      company_name: (data.company_name ?? "").trim(),
      logo_label: (data.logo_label ?? "").trim(),
      logo_detail: (data.logo_detail ?? "").trim(),
      show_logo_label: data.show_logo_label ?? true,
      identity_logo_label: (data.identity_logo_label ?? "").trim(),
      identity_show_logo_label: data.identity_show_logo_label ?? true,
      logo_url: logoMode === 'url' ? (data.logo_url ?? "").trim() : "",
      favicon_url: (data.favicon_url ?? "").trim(),
      support_url: (data.support_url ?? "").trim(),
      privacy_policy_url: (data.privacy_policy_url ?? "").trim(),
      terms_of_service_url: (data.terms_of_service_url ?? "").trim(),
      metadata: loginPageContentCollectionMetadata(
        authUiTemplatePresentationMetadata({
          ...(branding?.metadata ?? {}),
          ...metadataFromTokens(tokens),
          auth_ui_template: selectedUiTemplate.id,
        }, loginTemplatePresentation),
        draftLoginPages,
      ),
      logo_data: logoMode === 'file' && logoData ? logoData : undefined,
      logo_content_type: logoMode === 'file' && logoContentType ? logoContentType : undefined,
    }

    try {
      if (isCreating) {
        await createMutation.mutateAsync(payload)
        showSuccess("Branding created successfully")
      } else {
        await updateMutation.mutateAsync({ brandingId: brandingId!, data: payload })
        showSuccess("Branding updated successfully")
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

  const pageTitle = isCreating ? "Create Branding Template" : `Edit ${branding?.name || "Branding Template"}`
  const submitButtonText = isCreating ? "Create Template" : "Update Template"

  // Loading state while fetching the branding to edit
  if (isEditing && isFetching && !branding) {
    return (
      <DetailsContainer>
        <div className="flex flex-col gap-6">
          <FormPageHeader
            backUrl={backTo}
            backLabel={backLabel}
            onBack={() => guard(() => navigate(backTo))}
            title="Edit Branding Template"
            description="Update the branding theme and its values"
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
            title="Edit Branding Template"
            description="Update the branding theme and its values"
          />
          <Card>
            <CardContent className="flex flex-col items-center justify-center gap-4 py-12 text-center">
              <div className="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
                <AlertCircle className="size-6" />
              </div>
              <div className="space-y-1">
                <h2 className="text-lg font-semibold">Branding not found</h2>
                <p className="text-sm text-muted-foreground">
                  The branding template you're looking for doesn't exist or may have been removed.
                </p>
              </div>
              <Button variant="outline" onClick={() => guard(() => navigate(backTo))}>
                <ArrowLeft className="mr-2 size-4" />
                {backLabel}
              </Button>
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
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          title={pageTitle}
          description={
            isCreating
              ? "Create a new branding theme. It won't be active until you set it as the active template."
              : "Update this branding theme. Setting it as active is a separate action."
          }
          showSystemBadge={!!branding?.is_system}
          showWarning={!!branding?.is_system}
          warningMessage="This is a system template. You can edit its values, but it can't be deleted."
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={brandingId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">Basic Information</CardTitle>
              <p className="text-sm text-muted-foreground">The template name and company.</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                <FormInputField
                  label="Name"
                  placeholder="e.g., acme-light"
                  disabled={isLoading || !!branding?.is_system}
                  description={branding?.is_system ? "System theme names are fixed so restore can always find the seeded default." : undefined}
                  required
                  error={errors.name?.message}
                  {...register("name")}
                />
                <FormInputField
                  label="Company name"
                  placeholder="Acme Inc."
                  disabled={isLoading}
                  error={errors.company_name?.message}
                  {...register("company_name")}
                />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">Brand assets &amp; links</CardTitle>
              <p className="text-sm text-muted-foreground">
                Logo, labels, and the URLs surfaced across the auth experience.
              </p>
            </CardHeader>
            <CardContent className="space-y-6">
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <div>
                    <span className="text-sm font-medium leading-none">Logo</span>
                    <p className="mt-1 text-xs text-muted-foreground">
                      Shared logo image used by both the console and identity surfaces.
                    </p>
                  </div>
                  <div className="flex rounded-md border text-xs overflow-hidden">
                    <button
                      type="button"
                      className={`px-3 py-1.5 transition-colors ${logoMode === 'url' ? 'bg-primary text-primary-foreground' : 'bg-background text-muted-foreground hover:text-foreground'}`}
                      onClick={() => setLogoMode('url')}
                      disabled={isLoading}
                    >
                      URL
                    </button>
                    <button
                      type="button"
                      className={`px-3 py-1.5 transition-colors ${logoMode === 'file' ? 'bg-primary text-primary-foreground' : 'bg-background text-muted-foreground hover:text-foreground'}`}
                      onClick={() => setLogoMode('file')}
                      disabled={isLoading}
                    >
                      Upload
                    </button>
                  </div>
                </div>
                {logoMode === 'url' ? (
                  <FormUrlField
                    label="Logo URL"
                    placeholder="https://…/logo.svg"
                    disabled={isLoading}
                    error={errors.logo_url?.message}
                    {...register("logo_url")}
                  />
                ) : (
                  <div className="flex flex-col gap-2">
                    <FormFileUploadField
                      label="Logo file"
                      description="PNG, JPEG, or WebP — max 256 KB."
                      accept="image/png,image/jpeg,image/webp"
                      disabled={isLoading}
                      error={logoFileError ?? undefined}
                      onChange={handleLogoFile}
                    />
                    {logoPreview && (
                      <img
                        src={logoPreview}
                        alt="Logo preview"
                        className="mt-1 h-12 w-auto rounded-md border object-contain"
                      />
                    )}
                    <p className="text-xs text-muted-foreground">PNG, JPEG, or WebP — max 256 KB.</p>
                  </div>
                )}
              </div>

              <Separator />

              <div className="space-y-4">
                <div>
                  <h4 className="text-sm font-semibold">Console app</h4>
                  <p className="text-xs text-muted-foreground">
                    Shown in the admin console top panel and sign-in page.
                  </p>
                </div>
                <div className="flex flex-col gap-4">
                  <div className="grid gap-4 sm:grid-cols-[1fr_auto]">
                    <FormInputField
                      label="Logo label"
                      placeholder="Maintainerd-Auth"
                      disabled={isLoading}
                      error={errors.logo_label?.message}
                      description="Shown beside the logo in the console top panel."
                      {...register("logo_label")}
                    />
                    <Controller
                      name="show_logo_label"
                      control={control}
                      render={({ field }) => (
                        <FormCheckboxField
                          label="Show label"
                          checked={field.value ?? true}
                          onCheckedChange={field.onChange}
                          disabled={isLoading}
                          containerClassName="self-end pb-2"
                        />
                      )}
                    />
                  </div>
                  <FormInputField
                    label="Logo detail"
                    placeholder="Optional short text below the logo label"
                    disabled={isLoading}
                    error={errors.logo_detail?.message}
                    description="Shown under the logo label in the console top panel. Leave blank to enlarge the label."
                    {...register("logo_detail")}
                  />
                </div>
              </div>

              <Separator />

              <div className="space-y-4">
                <div>
                  <h4 className="text-sm font-semibold">Identity app</h4>
                  <p className="text-xs text-muted-foreground">
                    Shown on the public login and account pages. Public-facing — keep internal names out of it.
                  </p>
                </div>
                <div className="flex flex-col gap-4">
                  <div className="grid gap-4 sm:grid-cols-[1fr_auto]">
                    <FormInputField
                      label="Logo label"
                      placeholder="Acme Inc."
                      disabled={isLoading}
                      error={errors.identity_logo_label?.message}
                      description="Falls back to the console logo label when blank."
                      {...register("identity_logo_label")}
                    />
                    <Controller
                      name="identity_show_logo_label"
                      control={control}
                      render={({ field }) => (
                        <FormCheckboxField
                          label="Show label"
                          checked={field.value ?? true}
                          onCheckedChange={field.onChange}
                          disabled={isLoading}
                          containerClassName="self-end pb-2"
                        />
                      )}
                    />
                  </div>
                  <FormInputField
                    label="Logo detail"
                    value={loginTemplatePresentation.logoDetail}
                    onChange={(event) => updateLoginTemplatePresentation("logoDetail", event.target.value)}
                    disabled={isLoading}
                    placeholder="Optional short text below the logo label"
                    description="Shown under the logo label on hosted auth pages. Leave blank to enlarge the label."
                  />
                </div>
              </div>

              <Separator />

              <div className="space-y-4">
                <div>
                  <h4 className="text-sm font-semibold">Links</h4>
                  <p className="text-xs text-muted-foreground">
                    Favicon and legal URLs surfaced across the auth experience.
                  </p>
                </div>
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <FormUrlField
                    label="Favicon URL"
                    placeholder="https://…/favicon.ico"
                    disabled={isLoading}
                    error={errors.favicon_url?.message}
                    {...register("favicon_url")}
                  />
                  <FormUrlField
                    label="Support URL"
                    placeholder="https://…/support"
                    disabled={isLoading}
                    error={errors.support_url?.message}
                    {...register("support_url")}
                  />
                  <FormUrlField
                    label="Privacy policy URL"
                    placeholder="https://…/privacy"
                    disabled={isLoading}
                    error={errors.privacy_policy_url?.message}
                    {...register("privacy_policy_url")}
                  />
                  <FormUrlField
                    label="Terms of service URL"
                    placeholder="https://…/terms"
                    disabled={isLoading}
                    error={errors.terms_of_service_url?.message}
                    containerClassName="sm:col-span-2"
                    {...register("terms_of_service_url")}
                  />
                </div>
              </div>
            </CardContent>
          </Card>

          <div className="space-y-2">
            {THEME_SECTIONS.map((section) => (
              <ThemeSectionEditor
                key={section.id}
                section={section}
                tokens={tokens}
                previewBranding={topPanelPreviewBranding}
                loginPreviewBranding={loginTemplatePreviewBranding}
                selectedTemplate={selectedUiTemplate}
                selectedLoginPage={selectedLoginPage}
                loginTemplatePresentation={loginTemplatePresentation}
                loginTemplateSelector={section.id === "login-template" ? loginTemplateSelector : undefined}
                disabled={isLoading}
                onTokenChange={setToken}
              />
            ))}
          </div>

          <FormErrorSummary errors={errors} />
          <div className="flex justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={isLoading}>
              Cancel
            </Button>
            <FormSubmitButton isSubmitting={isLoading} submitText={submitButtonText} />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title="Discard changes?"
          description="You have unsaved changes. If you leave now, they will be lost."
          confirmText="Discard changes"
          cancelText="Keep editing"
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}

function toBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve((reader.result as string).split(',')[1])
    reader.onerror = reject
    reader.readAsDataURL(file)
  })
}
