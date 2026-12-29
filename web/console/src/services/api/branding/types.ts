/**
 * Branding API types
 *
 * Branding records are per-tenant themes. Exactly one is active (the loaded
 * style). System records (seeded default / light / dark) can be
 * edited and activated but never deleted. What a theme changed about the look
 * lives in the freeform `metadata` JSON; only logo/favicon/support/legal URLs and
 * company name are dedicated fields.
 */

export type BrandingLayout = "centered" | "full_page" | "split"

/** A branding theme as returned by the admin endpoints.
 *  Note: `branding_id` carries the record UUID — use it for update/activate/delete. */
export interface Branding {
  branding_id: string
  name: string
  is_system: boolean
  is_active: boolean
  layout: BrandingLayout
  company_name: string
  logo_label: string
  logo_detail: string
  show_logo_label: boolean
  identity_logo_label: string
  identity_show_logo_label: boolean
  logo_url: string
  favicon_url: string
  support_url: string
  privacy_policy_url: string
  terms_of_service_url: string
  metadata: Record<string, unknown> | null
  created_at: string
  updated_at: string
}

/** Payload to create or update a branding theme. */
export interface BrandingRequest {
  name: string
  layout: BrandingLayout
  company_name: string
  logo_label: string
  logo_detail: string
  show_logo_label: boolean
  identity_logo_label: string
  identity_show_logo_label: boolean
  logo_url: string
  favicon_url: string
  support_url: string
  privacy_policy_url: string
  terms_of_service_url: string
  metadata: Record<string, unknown>
}

/** An uploaded picture: the address to save in a theme or an application. */
export interface BrandingImage {
  url: string
}
