/**
 * User wording for the error codes the backend sends (RFC 6749 protocol codes
 * and the app envelope's `code`). One table so no screen prints a bare code;
 * i18n replaces this file, not the call sites (UIX-104, UIX-117).
 */
const COPY: Record<string, string> = {
  // OAuth 2.0 / OIDC protocol errors
  invalid_request: 'The application sent a sign-in request we cannot process.',
  unauthorized_client: 'This application is not allowed to sign you in this way.',
  access_denied: 'Access was denied.',
  unsupported_response_type: 'The application asked for a sign-in type that is not supported.',
  invalid_scope: 'The application asked for permissions that are not available.',
  server_error: 'Something went wrong on our side. Please try again.',
  temporarily_unavailable: 'Sign-in is temporarily unavailable. Please try again shortly.',
  interaction_required: 'You need to sign in to continue.',
  login_required: 'You need to sign in to continue.',
  consent_required: 'You need to approve this application to continue.',
  account_selection_required: 'Choose an account to continue.',
  invalid_request_uri: 'This sign-in link has expired. Return to the application and try again.',
  invalid_request_object: 'The application sent a sign-in request we cannot process.',
  step_up_required: 'This application requires two-step verification.',
  // App envelope codes
  tenant_unavailable: 'Sign-in for this organization is unavailable. Contact your administrator.',
  rate_limited: 'Too many attempts. Wait a short while and try again.',
  account_locked: 'Your account is temporarily locked after too many attempts.',
  email_not_verified: 'Verify your email address to continue.',
  phone_not_verified: 'Verify your phone number to continue.',
  phone_in_use: 'Another account already uses this phone number.',
  reauthentication_required: 'Sign in again to continue.',
  maintenance_mode: 'The service is undergoing maintenance. Please try again later.',
}

export function errorCopy(code: string | undefined): string | undefined {
  return code ? COPY[code] : undefined
}
