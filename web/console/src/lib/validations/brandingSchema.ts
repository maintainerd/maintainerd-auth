/**
 * Branding Form Validation Schema
 * Yup validation schema for branding template forms. The editor state below the
 * fields (theme tokens, logo upload, login page copy and template presentation)
 * is a fixed key/value set the controls cannot make invalid, so it is carried
 * with defaults and no rules.
 */

import * as yup from 'yup'
import type { ParseKeys } from 'i18next'
import { lazyT } from '@/i18n'
import {
  AUTH_UI_TEMPLATE_IDS,
  authUiTemplatePresentationFromMetadata,
  type AuthUiTemplatePresentation,
} from "@/lib/branding/authUiTemplates"
import {
  loginPagePreviewsFromMetadata,
  type LoginPageCopy,
  type LoginPagePreviewId,
} from "@/lib/branding/loginPageContent"
import { DEFAULT_TOKENS } from "@/pages/branding/templates/themeTokens"
import { minChars, maxChars } from './stringLength'

/** The editable title and subtitle of each login page. */
type LoginPageCopyDraft = Record<LoginPagePreviewId, LoginPageCopy>

export function loginPageCopyDraft(metadata: Record<string, unknown> | null | undefined): LoginPageCopyDraft {
  return Object.fromEntries(
    loginPagePreviewsFromMetadata(metadata).map(({ id, title, subtitle }) => [id, { title, subtitle }]),
  ) as LoginPageCopyDraft
}

const optionalUrl = (maxKey: ParseKeys, protocolKey: ParseKeys) =>
  yup
    .string()
    .trim()
    .test(maxChars(2048, lazyT(maxKey, { max: 2048 })))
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
    .test(minChars(2, lazyT('validation.branding.nameMin', { min: 2 })))
    .test(maxChars(100, lazyT('validation.branding.nameMax', { max: 100 }))),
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
    .test(maxChars(255, lazyT('validation.branding.companyNameMax', { max: 255 })))
    .default(''),
  logo_label: yup
    .string()
    .trim()
    .test(maxChars(255, lazyT('validation.branding.logoLabelMax', { max: 255 })))
    .default('Maintainerd-Auth'),
  logo_detail: yup
    .string()
    .trim()
    .test(maxChars(255, lazyT('validation.branding.logoDetailMax', { max: 255 })))
    .default(''),
  show_logo_label: yup
    .boolean()
    .default(true),
  identity_logo_label: yup
    .string()
    .trim()
    .test(maxChars(255, lazyT('validation.branding.identityLogoLabelMax', { max: 255 })))
    .default(''),
  identity_show_logo_label: yup
    .boolean()
    .default(true),
  logo_url: optionalUrl('validation.branding.logoUrlMax', 'validation.branding.logoUrlProtocol'),
  favicon_url: optionalUrl('validation.branding.faviconUrlMax', 'validation.branding.faviconUrlProtocol'),
  support_url: optionalUrl('validation.branding.supportUrlMax', 'validation.branding.supportUrlProtocol'),
  privacy_policy_url: optionalUrl('validation.branding.privacyPolicyUrlMax', 'validation.branding.privacyPolicyUrlProtocol'),
  terms_of_service_url: optionalUrl('validation.branding.termsOfServiceUrlMax', 'validation.branding.termsOfServiceUrlProtocol'),

  // Editor state, saved into metadata and the logo upload.
  tokens: yup.mixed<Record<string, string>>().default(() => ({ ...DEFAULT_TOKENS })),
  logo_mode: yup.mixed<'url' | 'file'>().default('url'),
  // The uploaded logo as base64, and its media type; empty until a file is chosen.
  logo_data: yup.string().default(''),
  logo_content_type: yup.string().default(''),
  login_pages: yup.mixed<LoginPageCopyDraft>().default(() => loginPageCopyDraft(undefined)),
  presentation: yup.mixed<AuthUiTemplatePresentation>().default(() => authUiTemplatePresentationFromMetadata(undefined)),
})

export type BrandingFormData = yup.InferType<typeof brandingSchema>
