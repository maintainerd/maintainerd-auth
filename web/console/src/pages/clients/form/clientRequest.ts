import type { ClientFormData } from "@/lib/validations"
import type { ClientStatus, ClientType, CreateClientRequest, ReplaceClientUrisRequest } from "@/services/api/clients/types"
import type { ClientTypeCapability } from "./clientTypeConfig"
import type { UriEntry } from "./UriListField"
import { NO_BRANDING, NO_SERVICE } from "./useClientForm"

/** What the server stores on the client itself. Its URIs and its logo have writes of their own. */
export function clientRequest(formData: ClientFormData, config: Record<string, unknown>): CreateClientRequest {
  return {
    name: formData.name,
    display_name: formData.displayName,
    client_type: formData.clientType as ClientType,
    domain: formData.domain ?? "",
    status: formData.status as ClientStatus,
    branding_id: formData.brandingId !== NO_BRANDING ? formData.brandingId : undefined,
    allow_registration: formData.allowRegistration,
    allow_magic_link: formData.allowMagicLink,
    config,
    // Always sent, empty included: the server reads an omitted key as
    // "unchanged" and an empty string as "clear", so sending "" is the only way
    // to remove a logout URI.
    backchannel_logout_uri: formData.backchannelLogoutUri.trim(),
    frontchannel_logout_uri: formData.frontchannelLogoutUri.trim(),
    backchannel_logout_session_required: formData.backchannelLogoutSessionRequired,
    dpop_required: formData.dpopRequired,
    // "" unbinds; the server refuses a binding on a non-m2m client.
    service_id: formData.clientType === "m2m" && formData.serviceId !== NO_SERVICE ? formData.serviceId : "",
  }
}

/** The URI lists that matter for this type. Types the form does not show are left untouched. */
export function clientUris(formData: ClientFormData, capability: ClientTypeCapability): ReplaceClientUrisRequest {
  const list = (items: UriEntry[]) => items.map((item) => item.uri.trim()).filter(Boolean)
  const uris: ReplaceClientUrisRequest = {}
  if (capability.showRedirectUris) uris.redirect_uri = list(formData.redirectUris)
  if (capability.showLogoutUrls) uris.logout_uri = list(formData.allowedLogoutUrls)
  if (capability.showCors) uris.cors_origin_uri = list(formData.corsAllowedOrigins)
  return uris
}

// Backend snake_case field keys → form field names, for routing structured
// server validation errors onto the offending inputs.
export const CLIENT_FIELD_MAP: Record<string, keyof ClientFormData> = {
  name: "name",
  display_name: "displayName",
  client_type: "clientType",
  domain: "domain",
  status: "status",
}

/** Words of an unstructured message, most specific first, so "display name" doesn't land on "name". */
export const CLIENT_FIELD_HINTS: [string, keyof ClientFormData][] = [
  ["display name", "displayName"],
  ["display_name", "displayName"],
  ["client type", "clientType"],
  ["client_type", "clientType"],
  ["domain", "domain"],
  ["status", "status"],
  ["name", "name"],
]
