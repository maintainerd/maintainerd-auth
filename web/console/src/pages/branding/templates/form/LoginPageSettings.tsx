import { Controller, useFormContext } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { FormInputField, FormSelectField, FormTextareaField } from "@/components/form"
import { FormUrlField } from "@/components/inputs"
import type { BrandingFormData } from "@/lib/validations"
import {
  LOGIN_FORM_LOGO_PLACEMENTS,
  SPLIT_SHOWCASE_VISUAL_STYLES,
  authUiTemplateOptions,
  type AuthUiTemplate,
  type AuthUiTemplatePresentation,
  type LoginFormLogoPlacement,
  type SplitShowcaseVisualStyle,
} from "@/lib/branding/authUiTemplates"
import {
  LOGIN_PAGE_PREVIEW_GROUPS,
  type LoginPageCopy,
  type LoginPagePreview,
  type LoginPagePreviewId,
} from "@/lib/branding/loginPageContent"

// A sample URL: a value, not copy.
const SHOWCASE_IMAGE_SAMPLE = "https://example.com/secure-access.jpg"

/**
 * The login page settings of the branding form (UIX-016): the template, its
 * presentation, and the copy of the page being previewed.
 */
export function LoginPageSettings({
  pages,
  selectedPage,
  onSelectPage,
  selectedTemplate,
  disabled,
}: {
  pages: LoginPagePreview[]
  selectedPage: LoginPagePreview
  onSelectPage: (id: LoginPagePreviewId) => void
  selectedTemplate: AuthUiTemplate
  disabled: boolean
}) {
  const { t } = useTranslation()
  const { control, watch, getValues, setValue, formState: { errors } } = useFormContext<BrandingFormData>()
  const presentation = watch("presentation")
  const usesSplitArtwork =
    selectedTemplate.previewVariant === "split-showcase" ||
    selectedTemplate.previewVariant === "stepper-flow" ||
    selectedTemplate.previewVariant === "editorial-cover"
  const pageOptions = LOGIN_PAGE_PREVIEW_GROUPS.flatMap((group) =>
    pages
      .filter((page) => page.group === group)
      .map((page) => ({
        value: page.id,
        label: t("branding.themes.form.pagePreviewOption", { group, page: page.label }),
      })),
  )
  const updatePresentation = <K extends keyof AuthUiTemplatePresentation>(
    field: K,
    value: AuthUiTemplatePresentation[K],
  ) => setValue("presentation", { ...getValues("presentation"), [field]: value }, { shouldDirty: true })
  const updatePageCopy = (field: keyof LoginPageCopy, value: string) => {
    const pagesCopy = getValues("login_pages")
    setValue(
      "login_pages",
      { ...pagesCopy, [selectedPage.id]: { ...pagesCopy[selectedPage.id], [field]: value } },
      { shouldDirty: true },
    )
  }

  return (
    <div className="space-y-4">
      <div className="grid gap-4 md:grid-cols-2">
        <Controller
          name="ui_template"
          control={control}
          render={({ field }) => (
            <FormSelectField
              label={t("branding.themes.form.loginTemplate")}
              options={authUiTemplateOptions()}
              value={field.value}
              onValueChange={field.onChange}
              disabled={disabled}
              error={errors.ui_template?.message}
              description={t("branding.themes.form.loginTemplateDescription")}
              required
            />
          )}
        />
        <FormSelectField
          label={t("branding.themes.form.pagePreview")}
          options={pageOptions}
          value={selectedPage.id}
          onValueChange={(value) => onSelectPage(value as LoginPagePreviewId)}
          disabled={disabled}
          description={t("branding.themes.form.pagePreviewDescription")}
        />
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        {!usesSplitArtwork && (
          <FormSelectField
            label={t("branding.themes.form.formLogo")}
            options={[...LOGIN_FORM_LOGO_PLACEMENTS]}
            value={presentation.logoPlacement}
            onValueChange={(value) => updatePresentation("logoPlacement", value as LoginFormLogoPlacement)}
            disabled={disabled}
            description={t("branding.themes.form.formLogoDescription")}
          />
        )}
        {usesSplitArtwork && (
          <FormSelectField
            label={t("branding.themes.form.visualDesign")}
            options={[...SPLIT_SHOWCASE_VISUAL_STYLES]}
            value={presentation.splitShowcaseVisualStyle}
            onValueChange={(value) => updatePresentation("splitShowcaseVisualStyle", value as SplitShowcaseVisualStyle)}
            disabled={disabled}
            description={t("branding.themes.form.visualDesignDescription")}
          />
        )}
      </div>
      {usesSplitArtwork && (
        <div className="grid gap-4 md:grid-cols-2">
          <FormInputField
            label={t("branding.themes.form.visualPanelTitle")}
            value={presentation.splitShowcaseTitle}
            onChange={(event) => updatePresentation("splitShowcaseTitle", event.target.value)}
            disabled={disabled}
          />
          <FormTextareaField
            label={t("branding.themes.form.visualPanelSubtitle")}
            value={presentation.splitShowcaseSubtitle}
            onChange={(event) => updatePresentation("splitShowcaseSubtitle", event.target.value)}
            disabled={disabled}
            rows={3}
          />
        </div>
      )}
      {usesSplitArtwork && presentation.splitShowcaseVisualStyle === "image" && (
        <FormUrlField
          label={t("branding.themes.form.visualPanelImageUrl")}
          value={presentation.splitShowcaseImageUrl}
          onChange={(event) => updatePresentation("splitShowcaseImageUrl", event.target.value)}
          disabled={disabled}
          placeholder={SHOWCASE_IMAGE_SAMPLE}
          description={t("branding.themes.form.visualPanelImageUrlDescription")}
        />
      )}
      <div className="grid gap-4 md:grid-cols-2">
        <FormInputField
          label={t("branding.themes.form.pageTitle")}
          value={selectedPage.title}
          onChange={(event) => updatePageCopy("title", event.target.value)}
          disabled={disabled}
        />
        <FormTextareaField
          label={t("branding.themes.form.pageSubtitle")}
          value={selectedPage.subtitle}
          onChange={(event) => updatePageCopy("subtitle", event.target.value)}
          disabled={disabled}
          rows={3}
        />
      </div>
    </div>
  )
}
