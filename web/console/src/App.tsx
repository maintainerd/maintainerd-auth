import { lazy, Suspense } from 'react'
import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { Provider } from 'react-redux'
import { QueryClientProvider } from '@tanstack/react-query'
import { store } from './store'
import { ToastContainer } from 'react-toastify'
import { toasterProps, useColorMode } from "@/lib/toaster"
import 'react-toastify/dist/ReactToastify.css'
import '@/styles/toast.css'
import { queryClient } from '@/lib/queryClient'
import { AppBootstrap } from './components/auth/AppBootstrap'
import { PrivateLayout } from './components/layout/PrivateLayout'
import AppLoadingScreen from './components/layout/AppLoadingScreen'
import ErrorBoundary from './components/ErrorBoundary'
import { ConsoleBrandingProvider } from './components/theme/ConsoleBrandingProvider'

// The app shell (bootstrap, layout, login landing) stays eager so the first
// paint is immediate. Every route page below is code-split via React.lazy so
// the initial bundle only carries the shell + the current route's chunk.
import LoginPage from './pages/login/LoginPage'
import OAuthCallbackPage from './pages/auth/OAuthCallbackPage'
// The boot gate renders it too, so it is part of the shell.
import ServiceUnavailablePage from './pages/service-unavailable/ServiceUnavailablePage'

const LogoutPage = lazy(() => import('./pages/logout/LogoutPage'))
const NoAccessPage = lazy(() => import('./pages/no-access/NoAccessPage'))
const SetupTenantPage = lazy(() => import('./pages/setup/tenant'))
const SetupAdminPage = lazy(() => import('./pages/setup/admin'))
const DashboardPage = lazy(() => import('./pages/dashboard'))
const UserManagementPage = lazy(() => import('./pages/user-management'))
const UserDetailsPage = lazy(() => import('./pages/users/details'))
const InviteForm = lazy(() => import('./pages/invitations/form/InviteForm'))
const InviteDetailsPage = lazy(() => import('./pages/invitations/details/InviteDetailsPage'))
const UserAddOrUpdateForm = lazy(() => import('./pages/users/form'))
const AuthenticationPage = lazy(() => import('./pages/authentication'))
const ApplicationsPage = lazy(() => import('./pages/applications'))
const ApisResourcesPage = lazy(() => import('./pages/apis-resources'))
const ServiceDetailsPage = lazy(() => import('./pages/services/details'))
const ServiceAddOrUpdateForm = lazy(() => import('./pages/services/form'))
const ApiDetailsPage = lazy(() => import('./pages/apis/details'))
const ApiAddOrUpdateForm = lazy(() => import('./pages/apis/form'))
const PermissionsPage = lazy(() => import('./pages/permissions/PermissionsPage'))
const RoleDetailsPage = lazy(() => import('./pages/roles/details'))
const RoleAddOrUpdateForm = lazy(() => import('./pages/roles/form'))
const IdentityProviderDetailsPage = lazy(() => import('./pages/identity-providers/details'))
const IdentityProviderAddOrUpdateForm = lazy(() => import('./pages/identity-providers/form'))
const ClientDetailsPage = lazy(() => import('./pages/clients/details'))
const ClientAddOrUpdateForm = lazy(() => import('./pages/clients/form'))
const EventsAndWebhooksPage = lazy(() => import('./pages/events/EventsAndWebhooksPage'))
const WebhookDetailsPage = lazy(() => import('./pages/webhooks/details'))
const WebhookAddOrUpdateForm = lazy(() => import('./pages/webhooks/form'))
const EventRouteForm = lazy(() => import('./pages/event-routes/form/EventRouteForm'))
const WorkloadIdentityDetailsPage = lazy(() => import('./pages/workload-identity/details'))
const WorkloadIdentityAddOrUpdateForm = lazy(() => import('./pages/workload-identity/form'))
const PolicyDetailsPage = lazy(() => import('./pages/policies/details'))
const PolicyAddOrUpdateForm = lazy(() => import('./pages/policies/form'))
const MfaConfigPage = lazy(() => import('./pages/security/mfa/MfaConfigPage'))
const PasswordPoliciesFormPage = lazy(() => import('./pages/security/password-policies').then(m => ({ default: m.PasswordPoliciesFormPage })))
const SessionManagementFormPage = lazy(() => import('./pages/security/session-management').then(m => ({ default: m.SessionManagementFormPage })))
const TokenConfigPage = lazy(() => import('./pages/security/token/TokenConfigPage'))
const LockoutConfigPage = lazy(() => import('./pages/security/lockout/LockoutConfigPage'))
const RegistrationConfigPage = lazy(() => import('./pages/security/registration/RegistrationConfigPage'))
const ThreatDetectionFormPage = lazy(() => import('./pages/security/threat-detection').then(m => ({ default: m.ThreatDetectionFormPage })))
const TenantSettingsPage = lazy(() => import('./pages/tenant-settings/TenantSettingsPage').then(m => ({ default: m.TenantSettingsPage })))
const SecurityPage = lazy(() => import('./pages/security/SecurityPage'))
const TenantsPage = lazy(() => import('./pages/tenants'))
const TenantDetailsPage = lazy(() => import('./pages/tenants/details'))
const TenantAddOrUpdateForm = lazy(() => import('./pages/tenants/form'))
const RegistrationFlowDetailsPage = lazy(() => import('./pages/registration-flows/details'))
const RegistrationFlowAddOrUpdateForm = lazy(() => import('./pages/registration-flows/form'))
const MonitoringPage = lazy(() => import('./pages/monitoring/MonitoringPage'))
const AuditLogDetailsPage = lazy(() => import('./pages/audit-log/details/AuditLogDetailsPage'))
const AuthEventDetailsPage = lazy(() => import('./pages/log-monitoring/details/AuthEventDetailsPage'))
const BrandingDetailsPage = lazy(() => import('./pages/branding/templates/details/BrandingDetailsPage'))
const BrandingForm = lazy(() => import('./pages/branding/templates/form/BrandingForm'))
const BrandingPage = lazy(() => import('./pages/branding/BrandingPage'))
const EmailTemplateDetailsPage = lazy(() => import('./pages/branding/email-templates/details'))
const EmailTemplateForm = lazy(() => import('./pages/branding/email-templates/form'))
const SmsTemplateDetailsPage = lazy(() => import('./pages/branding/sms-templates/details'))
const SmsTemplateForm = lazy(() => import('./pages/branding/sms-templates/form'))
const EmailConfigPage = lazy(() => import('./pages/messaging/email/EmailConfigPage'))
const SMSConfigPage = lazy(() => import('./pages/messaging/sms/SMSConfigPage'))
const MessagingPage = lazy(() => import('./pages/messaging/MessagingPage'))
const NotFoundPage = lazy(() => import('./pages/not-found/NotFoundPage'))

/**
 * Every route of the console, behind the boot gate. Exported so the app-level
 * tests render the real route table (src/test/utils.tsx renderApp).
 */
export function AppRoutes() {
  return (
    <Suspense fallback={<AppLoadingScreen />}>
    <Routes>
      <Route path="/" element={<LoginPage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route path="/logout" element={<LogoutPage />} />
      <Route path="/no-access" element={<NoAccessPage />} />
      <Route path="/service-unavailable" element={<ServiceUnavailablePage />} />
      <Route path="/auth/callback" element={<OAuthCallbackPage />} />
      <Route path="/setup/tenant" element={<SetupTenantPage />} />
      <Route path="/setup/admin" element={<SetupAdminPage />} />
      <Route element={<PrivateLayout fullWidth />}>
        <Route path="monitoring" element={<MonitoringPage />} />
        <Route path="logs/:eventId" element={<AuthEventDetailsPage />} />
        <Route path="dashboard" element={<DashboardPage />} />
        <Route path="security" element={<SecurityPage />} />
        <Route path="security/mfa/configure" element={<MfaConfigPage />} />
        <Route path="security/password/configure" element={<PasswordPoliciesFormPage />} />
        <Route path="security/session/configure" element={<SessionManagementFormPage />} />
        <Route path="security/token/configure" element={<TokenConfigPage />} />
        <Route path="security/lockout/configure" element={<LockoutConfigPage />} />
        <Route path="security/registration/configure" element={<RegistrationConfigPage />} />
        <Route path="security/threat/configure" element={<ThreatDetectionFormPage />} />
        <Route path="settings" element={<TenantSettingsPage />} />
        <Route path="tenants" element={<TenantsPage />} />
        <Route path="tenants/create" element={<TenantAddOrUpdateForm />} />
        <Route path="tenants/:id" element={<TenantDetailsPage />} />
        <Route path="tenants/:id/edit" element={<TenantAddOrUpdateForm />} />
        <Route path="user-management" element={<UserManagementPage />} />
        <Route path="users" element={<UserManagementPage defaultTab="users" />} />
        <Route path="users/create" element={<UserAddOrUpdateForm />} />
        <Route path="users/:userId" element={<UserDetailsPage />} />
        <Route path="users/:userId/edit" element={<UserAddOrUpdateForm />} />
        <Route path="invites" element={<UserManagementPage defaultTab="invitations" />} />
        <Route path="invites/create" element={<InviteForm />} />
        <Route path="invites/:inviteId" element={<InviteDetailsPage />} />
        <Route path="roles" element={<UserManagementPage defaultTab="roles" />} />
        <Route path="roles/create" element={<RoleAddOrUpdateForm />} />
        <Route path="roles/:roleId" element={<RoleDetailsPage />} />
        <Route path="roles/:roleId/edit" element={<RoleAddOrUpdateForm />} />

        <Route path="authentication" element={<AuthenticationPage />} />
        <Route path="applications" element={<ApplicationsPage />} />
        <Route path="apis-resources" element={<ApisResourcesPage />} />
        <Route path="services" element={<ApisResourcesPage defaultTab="services" />} />
        <Route path="services/create" element={<ServiceAddOrUpdateForm />} />
        <Route path="services/:serviceId" element={<ServiceDetailsPage />} />
        <Route path="services/:serviceId/edit" element={<ServiceAddOrUpdateForm />} />
        <Route path="apis" element={<ApisResourcesPage defaultTab="apis" />} />
        <Route path="apis/create" element={<ApiAddOrUpdateForm />} />
        <Route path="apis/:apiId" element={<ApiDetailsPage />} />
        <Route path="apis/:apiId/edit" element={<ApiAddOrUpdateForm />} />
        <Route path="permissions" element={<PermissionsPage />} />
        <Route path="providers/identity" element={<AuthenticationPage defaultTab="identity-providers" />} />
        <Route path="providers/identity/create" element={<IdentityProviderAddOrUpdateForm />} />
        <Route path="providers/identity/:providerId" element={<IdentityProviderDetailsPage />} />
        <Route path="providers/identity/:providerId/edit" element={<IdentityProviderAddOrUpdateForm />} />
        <Route path="clients" element={<ApplicationsPage defaultTab="clients" />} />
        <Route path="clients/create" element={<ClientAddOrUpdateForm />} />
        <Route path="clients/:clientId" element={<ClientDetailsPage />} />
        <Route path="clients/:clientId/edit" element={<ClientAddOrUpdateForm />} />
        <Route path="webhooks/create" element={<WebhookAddOrUpdateForm />} />
        <Route path="webhooks/:webhookId" element={<WebhookDetailsPage />} />
        <Route path="webhooks/:webhookId/edit" element={<WebhookAddOrUpdateForm />} />
        <Route path="events" element={<EventsAndWebhooksPage />} />
        <Route path="event-routes/create" element={<EventRouteForm />} />
        <Route path="event-routes/:routeId/edit" element={<EventRouteForm />} />
        <Route path="audit-log/:uuid" element={<AuditLogDetailsPage />} />
        <Route path="workload-identity" element={<ApplicationsPage defaultTab="workload-identity" />} />
        <Route path="workload-identity/create" element={<WorkloadIdentityAddOrUpdateForm />} />
        <Route path="workload-identity/:federationId" element={<WorkloadIdentityDetailsPage />} />
        <Route path="workload-identity/:federationId/edit" element={<WorkloadIdentityAddOrUpdateForm />} />
        <Route path="policies" element={<ApisResourcesPage defaultTab="policies" />} />
        <Route path="policies/create" element={<PolicyAddOrUpdateForm />} />
        <Route path="policies/:policyId" element={<PolicyDetailsPage />} />
        <Route path="policies/:policyId/edit" element={<PolicyAddOrUpdateForm />} />
        <Route path="registration-flows" element={<AuthenticationPage defaultTab="registration-flows" />} />
        <Route path="registration-flows/create" element={<RegistrationFlowAddOrUpdateForm />} />
        <Route path="registration-flows/:registrationFlowId" element={<RegistrationFlowDetailsPage />} />
        <Route path="registration-flows/:registrationFlowId/edit" element={<RegistrationFlowAddOrUpdateForm />} />
        <Route path="branding" element={<BrandingPage />} />
        <Route path="branding/templates/create" element={<BrandingForm />} />
        <Route path="branding/templates/:brandingId" element={<BrandingDetailsPage />} />
        <Route path="branding/templates/:brandingId/edit" element={<BrandingForm />} />
        <Route path="branding/email-templates/:templateId" element={<EmailTemplateDetailsPage />} />
        <Route path="branding/email-templates/:templateId/edit" element={<EmailTemplateForm />} />
        <Route path="branding/sms-templates/:templateId" element={<SmsTemplateDetailsPage />} />
        <Route path="branding/sms-templates/:templateId/edit" element={<SmsTemplateForm />} />
        <Route path="messaging" element={<MessagingPage />} />
        <Route path="messaging/email/configure" element={<EmailConfigPage />} />
        <Route path="messaging/sms/configure" element={<SMSConfigPage />} />
        {/* Self-service (profile, settings, MFA, sessions) lives in the
            identity app. Keeping a second copy here meant every change had to
            be made twice, and the two drifted. See lib/identityAccountUrl. */}
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
    </Suspense>
  )
}

/**
 * The composition root (UIX-011): every provider, in one place and one order.
 * The error boundary sits outside the boot gate, so a crash while booting shows
 * the error page rather than a white screen. Boot (tenant, then session) and
 * redirect gating live in AppBootstrap → RouteGuard; the step-up dialog is
 * mounted by the signed-in shell (PrivateLayout) only.
 */
function App() {
  const colorMode = useColorMode()

  return (
    <Provider store={store}>
    <QueryClientProvider client={queryClient}>
    <BrowserRouter>
      <ConsoleBrandingProvider>
      <ErrorBoundary>
      <AppBootstrap>
      <AppRoutes />
      </AppBootstrap>
      </ErrorBoundary>
      </ConsoleBrandingProvider>
      <ToastContainer {...toasterProps} theme={colorMode} />
    </BrowserRouter>
    </QueryClientProvider>
    </Provider>
  )
}

export default App
