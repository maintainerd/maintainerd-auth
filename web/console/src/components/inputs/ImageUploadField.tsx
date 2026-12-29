import { useState, type ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { ImageField } from "@maintainerd/maintainerd-ui"
import { useUploadBrandingImage } from "@/hooks/useBranding"
import { useToast } from "@/hooks/useToast"
import { resolveBrandingLogoUrl } from "@/utils/branding"

// A sample URL: a value, not copy.
const IMAGE_SAMPLE = "https://…/logo.png"
const MAX_BYTES = 2 * 1024 * 1024
const TYPES = ["image/png", "image/jpeg", "image/webp", "image/gif"]

interface ImageUploadFieldProps {
  id: string
  label: string
  description: string
  value: string
  onChange: (url: string) => void
  error?: string
  /** What is shown, and used, while there is no picture of one's own. */
  fallback: ReactNode
  previewClassName?: string
  /** A picture that fills its place, not a logo. */
  isWide?: boolean
  disabled?: boolean
}

/** A picture the organization can replace, uploaded or by its address (UIX-386). */
export function ImageUploadField({ value, onChange, error, isWide, label, ...props }: ImageUploadFieldProps) {
  const { t } = useTranslation()
  const { showError } = useToast()
  const upload = useUploadBrandingImage()
  const [fileError, setFileError] = useState<string>()

  const onUpload = async (file: File) => {
    setFileError(undefined)
    const problem = !TYPES.includes(file.type) ? "wrongType" : file.size > MAX_BYTES ? "tooLarge" : null
    if (problem) {
      setFileError(t(`components.imageField.${problem}`))
      throw new Error(problem)
    }
    try {
      return (await upload.mutateAsync(file)).url
    } catch (failure) {
      showError(failure)
      throw failure
    }
  }

  return (
    <ImageField
      label={label}
      value={value}
      displayValue={resolveBrandingLogoUrl(value) ?? undefined}
      fit={isWide ? "cover" : "contain"}
      onChange={(url) => { setFileError(undefined); onChange(url) }}
      onUpload={onUpload}
      accept={TYPES.join(",")}
      hint={t("components.imageField.hint")}
      placeholder={IMAGE_SAMPLE}
      error={fileError ?? error}
      labels={{
        change: t("components.imageField.change"),
        upload: t("components.imageField.upload"),
        uploading: t("components.imageField.uploading"),
        useLink: t("components.imageField.useLink"),
        remove: t("components.imageField.remove"),
        link: t("components.imageField.link", { name: label }),
      }}
      {...props}
    />
  )
}
