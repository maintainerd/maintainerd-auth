import i18n from "@/i18n"
import type { CreateTenantFormData } from "@/lib/validations"

// Backend snake_case field keys → form field names.
export const TENANT_FIELD_MAP: Record<string, keyof CreateTenantFormData> = {
  name: "name",
  display_name: "display_name",
  "description": "description",
  status: "status",
}

// Service-layer errors come back as a flat message with no field map (the
// handler calls resp.HandleServiceError, which sends only a string — unlike the
// DTO-layer path, which sends a keyed details object). These are matched
// against the exact strings the Go code emits, most specific first, so the
// error lands on the field that caused it instead of only in a toast.
//
// The third element replaces the server's wording where the raw text does not
// tell the user what to do about it.
export const tenantErrorHints = (): Array<
  [keyword: string, field: keyof CreateTenantFormData, override?: string]
> => [
  // internal/tenant/validation_tenant.go:49 / :59 — matched ahead of the bare
  // "name" keyword below so the user gets actionable copy, not the raw string.
  [
    "is reserved",
    "name",
    i18n.t("tenants.form.errors.nameReserved"),
  ],
  // internal/tenant/service_tenant.go conflict on create and on rename:
  // "a tenant named <name> already exists", as applyServerErrors reads it.
  [
    "a tenant name already exists",
    "name",
    i18n.t("tenants.form.errors.nameTaken"),
  ],
  // internal/tenant/validation_tenant.go:46 — the slug pattern rejection.
  ["dns-safe slug", "name"],
  ["display name", "display_name"],
  ["display_name", "display_name"],
  ["description", "description"],
  ["status", "status"],
  ["name", "name"],
]
