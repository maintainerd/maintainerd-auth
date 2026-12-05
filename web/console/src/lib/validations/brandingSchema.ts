/**
 * Branding Form Validation Schema
 * Yup validation schema for branding template forms. Theme tokens (colors, font)
 * are managed separately as a fixed key/value set, so they are not validated here.
 */

import * as yup from 'yup'
import type { ParseKeys } from 'i18next'
import { lazyT } from '@/i18n'
import { AUTH_UI_TEMPLATE_IDS } from "@/lib/branding/authUiTemplates"

const optionalUrl = (maxKey: ParseKeys, protocolKey: ParseKeys) =>
  yup
    .string()
    .trim()
    .max(2048, lazyT(maxKey, { max: 2048 }))
    .matches(/^https?:\/\//, {
      excludeEmptyString: true,
      message: lazyT(protocolKey),
    })
    .default('')

export const brandingSchema = yup.object({
  name: yup
    .string()
    .trim()
    .required(lazyT('validation.branding.nameRequired'))
    .min(2, lazyT('validation.branding.nameMin', { min: 2 }))
    .max(100, lazyT('validation.branding.nameMax', { max: 100 })),
  layout: yup
    .string()
    .oneOf(['centered', 'full_page', 'split'], lazyT('validation.branding.layoutInvalid'))
    .required(lazyT('validation.branding.layoutRequired'))
    .default('centered'),
  ui_template: yup
    .string()
    .oneOf([...AUTH_UI_TEMPLATE_IDS], lazyT('validation.branding.uiTemplateInvalid'))
    .required(lazyT('validation.branding.uiTemplateRequired'))
    .default('centered-card'),
  company_name: yup
    .string()
    .trim()
    .max(255, lazyT('validation.branding.companyNameMax', { max: 255 }))
    .default(''),
  logo_label: yup
    .string()
    .trim()
    .max(255, lazyT('validation.branding.logoLabelMax', { max: 255 }))
    .default('Maintainerd-Auth'),
  logo_detail: yup
    .string()
    .trim()
    .max(255, lazyT('validation.branding.logoDetailMax', { max: 255 }))
    .default(''),
  show_logo_label: yup
    .boolean()
    .default(true),
  identity_logo_label: yup
    .string()
    .trim()
    .max(255, lazyT('validation.branding.identityLogoLabelMax', { max: 255 }))
    .default(''),
  identity_show_logo_label: yup
    .boolean()
    .default(true),
  logo_url: optionalUrl('validation.branding.logoUrlMax', 'validation.branding.logoUrlProtocol'),
  favicon_url: optionalUrl('validation.branding.faviconUrlMax', 'validation.branding.faviconUrlProtocol'),
  support_url: optionalUrl('validation.branding.supportUrlMax', 'validation.branding.supportUrlProtocol'),
  privacy_policy_url: optionalUrl('validation.branding.privacyPolicyUrlMax', 'validation.branding.privacyPolicyUrlProtocol'),
  terms_of_service_url: optionalUrl('validation.branding.termsOfServiceUrlMax', 'validation.branding.termsOfServiceUrlProtocol'),
})

export type BrandingFormData = yup.InferType<typeof brandingSchema>
