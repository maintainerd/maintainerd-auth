/* eslint-disable react-refresh/only-export-components -- a route table: it exports route objects, and HMR reloads it as a whole. */
import { lazy, Suspense } from 'react'
import { Navigate, Outlet, type RouteObject } from 'react-router-dom'
import { PageTitle } from '@/components/layout/PageTitle'
import { AppBootstrap } from '@/components/auth/AppBootstrap'
import { useLeaveBlocker } from '@maintainerd/auth-platform/hooks/useLeaveBlocker'
import { RouteErrorBoundary } from '@/components/ErrorBoundary'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { PrivateLayout } from '@/components/layout/PrivateLayout'
import type { RouteHandle } from '@/utils/postAuthRoute'

// The app shell (bootstrap, layout, login landing) stays eager so the first
// paint is immediate. Every route page below is code-split via React.lazy so
// the initial bundle only carries the shell + the current route's chunk.
import LoginPage from '@/pages/login/LoginPage'
import OAuthCallbackPage from '@/pages/auth/OAuthCallbackPage'
// The boot gate renders it too, so it is part of the shell.
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'

const LogoutPage = lazy(() => import('@/pages/logout/LogoutPage'))
const NoAccessPage = lazy(() => import('@/pages/no-access/NoAccessPage'))
const SetupTenantPage = lazy(() => import('@/pages/setup/tenant'))
const SetupAdminPage = lazy(() => import('@/pages/setup/admin'))
const DashboardPage = lazy(() => import('@/pages/dashboard'))
const UserManagementPage = lazy(() => import('@/pages/user-management'))
const UserDetailsPage = lazy(() => import('@/pages/users/details'))
const InviteForm = lazy(() => import('@/pages/invitations/form/InviteForm'))
const InviteDetailsPage = lazy(() => import('@/pages/invitations/details/InviteDetailsPage'))
const UserAddOrUpdateForm = lazy(() => import('@/pages/users/form'))
const AuthenticationPage = lazy(() => import('@/pages/authentication'))
const ApplicationsPage = lazy(() => import('@/pages/applications'))
const ApisResourcesPage = lazy(() => import('@/pages/apis-resources'))
const ServiceDetailsPage = lazy(() => import('@/pages/services/details'))
const ServiceAddOrUpdateForm = lazy(() => import('@/pages/services/form'))
const ApiDetailsPage = lazy(() => import('@/pages/apis/details'))
const ApiAddOrUpdateForm = lazy(() => import('@/pages/apis/form'))
const RoleDetailsPage = lazy(() => import('@/pages/roles/details'))
const RoleAddOrUpdateForm = lazy(() => import('@/pages/roles/form'))
const IdentityProviderDetailsPage = lazy(() => import('@/pages/identity-providers/details'))
const IdentityProviderEditForm = lazy(() => import('@/pages/identity-providers/form'))
const NewProviderPage = lazy(() => import('@/pages/identity-providers/new'))
const ClientDetailsPage = lazy(() => import('@/pages/clients/details'))
const ClientEditForm = lazy(() => import('@/pages/clients/form'))
const NewClientPage = lazy(() => import('@/pages/clients/new'))
const EventsAndWebhooksPage = lazy(() => import('@/pages/events/EventsAndWebhooksPage'))
const WebhookDetailsPage = lazy(() => import('@/pages/webhooks/details'))
const WebhookAddOrUpdateForm = lazy(() => import('@/pages/webhooks/form'))
const EventRouteForm = lazy(() => import('@/pages/event-routes/form/EventRouteForm'))
const WorkloadIdentityDetailsPage = lazy(() => import('@/pages/workload-identity/details'))
const WorkloadIdentityAddOrUpdateForm = lazy(() => import('@/pages/workload-identity/form'))
const PolicyDetailsPage = lazy(() => import('@/pages/policies/details'))
const PolicyAddOrUpdateForm = lazy(() => import('@/pages/policies/form'))
const MfaConfigPage = lazy(() => import('@/pages/security/mfa/MfaConfigPage'))
const PasswordPoliciesFormPage = lazy(() => import('@/pages/security/password-policies').then(m => ({ default: m.PasswordPoliciesFormPage })))
const SessionManagementFormPage = lazy(() => import('@/pages/security/session-management').then(m => ({ default: m.SessionManagementFormPage })))
const TokenConfigPage = lazy(() => import('@/pages/security/token/TokenConfigPage'))
const LockoutConfigPage = lazy(() => import('@/pages/security/lockout/LockoutConfigPage'))
const RegistrationConfigPage = lazy(() => import('@/pages/security/registration/RegistrationConfigPage'))
const ThreatDetectionFormPage = lazy(() => import('@/pages/security/threat-detection').then(m => ({ default: m.ThreatDetectionFormPage })))
const TenantSettingsPage = lazy(() => import('@/pages/tenant-settings/TenantSettingsPage').then(m => ({ default: m.TenantSettingsPage })))
const SecurityPage = lazy(() => import('@/pages/security/SecurityPage'))
const TenantsPage = lazy(() => import('@/pages/tenants'))
const TenantDetailsPage = lazy(() => import('@/pages/tenants/details'))
const TenantEditForm = lazy(() => import('@/pages/tenants/form'))
const NewTenantPage = lazy(() => import('@/pages/tenants/new'))
const RegistrationFlowDetailsPage = lazy(() => import('@/pages/registration-flows/details'))
const RegistrationFlowAddOrUpdateForm = lazy(() => import('@/pages/registration-flows/form'))
const MonitoringPage = lazy(() => import('@/pages/monitoring/MonitoringPage'))
const AuditLogDetailsPage = lazy(() => import('@/pages/audit-log/details/AuditLogDetailsPage'))
const AuthEventDetailsPage = lazy(() => import('@/pages/log-monitoring/details/AuthEventDetailsPage'))
const BrandingDetailsPage = lazy(() => import('@/pages/branding/templates/details/BrandingDetailsPage'))
const BrandingForm = lazy(() => import('@/pages/branding/templates/form/BrandingForm'))
const BrandingPage = lazy(() => import('@/pages/branding/BrandingPage'))
const EmailTemplateDetailsPage = lazy(() => import('@/pages/branding/email-templates/details'))
const EmailTemplateForm = lazy(() => import('@/pages/branding/email-templates/form'))
const SmsTemplateDetailsPage = lazy(() => import('@/pages/branding/sms-templates/details'))
const SmsTemplateForm = lazy(() => import('@/pages/branding/sms-templates/form'))
const EmailConfigPage = lazy(() => import('@/pages/messaging/email/EmailConfigPage'))
const SMSConfigPage = lazy(() => import('@/pages/messaging/sms/SMSConfigPage'))
const MessagingPage = lazy(() => import('@/pages/messaging/MessagingPage'))
const NotFoundPage = lazy(() => import('@/pages/not-found/NotFoundPage'))

const open: RouteHandle = { access: 'open' }
const guest: RouteHandle = { access: 'guest' }

/** Boot gate around every route; a lazy page's chunk shows the boot splash. */
function RootLayout() {
  useLeaveBlocker()
  return (
    <>
      <PageTitle />
      <AppBootstrap>
        <Suspense fallback={<AppLoadingScreen />}>
          <Outlet />
        </Suspense>
      </AppBootstrap>
    </>
  )
}

/**
 * Every route of the console (UIX-011). Layout routes group the pages by shell,
 * and each declares its error element:
 *  - the root's shows the branded full-page error, so a crash while booting is
 *    never a white screen;
 *  - the signed-in shell's renders inside the shell, so a page crash (or a
 *    chunk gone after a deploy) keeps the sidebar and top bar.
 * Who may open a route is declared on it (`handle.access`, utils/postAuthRoute);
 * undeclared routes are protected. Exported so tests render the real table.
 */
export const routes: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <RouteErrorBoundary />,
    children: [
      { path: '/', element: <LoginPage />, handle: guest },
      { path: '/login', element: <LoginPage />, handle: guest },
      { path: '/logout', element: <LogoutPage />, handle: { access: 'public' } satisfies RouteHandle },
      { path: '/no-access', element: <NoAccessPage />, handle: open },
      { path: '/service-unavailable', element: <ServiceUnavailablePage />, handle: open },
      { path: '/auth/callback', element: <OAuthCallbackPage />, handle: open },
      { path: '/setup/tenant', element: <SetupTenantPage />, handle: open },
      { path: '/setup/admin', element: <SetupAdminPage />, handle: open },
      {
        element: <PrivateLayout fullWidth />,
        children: [{
          errorElement: <RouteErrorBoundary variant="shell" />,
          children: [
            { path: 'monitoring', element: <MonitoringPage /> },
            { path: 'logs/:eventId', element: <AuthEventDetailsPage /> },
            { path: 'dashboard', element: <DashboardPage /> },
            { path: 'security', element: <SecurityPage /> },
            { path: 'security/mfa/configure', element: <MfaConfigPage /> },
            { path: 'security/password/configure', element: <PasswordPoliciesFormPage /> },
            { path: 'security/session/configure', element: <SessionManagementFormPage /> },
            { path: 'security/token/configure', element: <TokenConfigPage /> },
            { path: 'security/lockout/configure', element: <LockoutConfigPage /> },
            { path: 'security/registration/configure', element: <RegistrationConfigPage /> },
            { path: 'security/threat/configure', element: <ThreatDetectionFormPage /> },
            { path: 'settings', element: <TenantSettingsPage /> },
            { path: 'tenants', element: <TenantsPage /> },
            { path: 'tenants/create', element: <NewTenantPage /> },
            { path: 'tenants/:id', element: <TenantDetailsPage /> },
            { path: 'tenants/:id/edit', element: <TenantEditForm /> },
            { path: 'user-management', element: <UserManagementPage /> },
            { path: 'users', element: <UserManagementPage defaultTab="users" /> },
            { path: 'users/create', element: <UserAddOrUpdateForm /> },
            { path: 'users/:userId', element: <UserDetailsPage /> },
            { path: 'users/:userId/edit', element: <UserAddOrUpdateForm /> },
            { path: 'invites', element: <UserManagementPage defaultTab="invitations" /> },
            { path: 'invites/create', element: <InviteForm /> },
            { path: 'invites/:inviteId', element: <InviteDetailsPage /> },
            { path: 'roles', element: <UserManagementPage defaultTab="roles" /> },
            { path: 'roles/create', element: <RoleAddOrUpdateForm /> },
            { path: 'roles/:roleId', element: <RoleDetailsPage /> },
            { path: 'roles/:roleId/edit', element: <RoleAddOrUpdateForm /> },

            { path: 'authentication', element: <AuthenticationPage /> },
            { path: 'applications', element: <ApplicationsPage /> },
            { path: 'apis-resources', element: <ApisResourcesPage /> },
            { path: 'services', element: <ApisResourcesPage defaultTab="services" /> },
            { path: 'services/create', element: <ServiceAddOrUpdateForm /> },
            { path: 'services/:serviceId', element: <ServiceDetailsPage /> },
            { path: 'services/:serviceId/edit', element: <ServiceAddOrUpdateForm /> },
            { path: 'apis', element: <ApisResourcesPage defaultTab="apis" /> },
            { path: 'apis/create', element: <ApiAddOrUpdateForm /> },
            { path: 'apis/:apiId', element: <ApiDetailsPage /> },
            { path: 'apis/:apiId/edit', element: <ApiAddOrUpdateForm /> },
            { path: 'permissions', element: <Navigate to="../apis" replace /> },
            { path: 'providers/identity', element: <AuthenticationPage defaultTab="identity-providers" /> },
            { path: 'providers/identity/create', element: <NewProviderPage /> },
            { path: 'providers/identity/:providerId', element: <IdentityProviderDetailsPage /> },
            { path: 'providers/identity/:providerId/edit', element: <IdentityProviderEditForm /> },
            { path: 'clients', element: <ApplicationsPage defaultTab="clients" /> },
            { path: 'clients/create', element: <NewClientPage /> },
            { path: 'clients/:clientId', element: <ClientDetailsPage /> },
            { path: 'clients/:clientId/edit', element: <ClientEditForm /> },
            { path: 'webhooks', element: <Navigate to="../events" replace /> },
            { path: 'webhooks/create', element: <WebhookAddOrUpdateForm /> },
            { path: 'webhooks/:webhookId', element: <WebhookDetailsPage /> },
            { path: 'webhooks/:webhookId/edit', element: <WebhookAddOrUpdateForm /> },
            { path: 'events', element: <EventsAndWebhooksPage /> },
            { path: 'event-routes', element: <Navigate to="../events?tab=routes" replace /> },
            { path: 'event-routes/create', element: <EventRouteForm /> },
            { path: 'event-routes/:routeId/edit', element: <EventRouteForm /> },
            { path: 'audit-log/:uuid', element: <AuditLogDetailsPage /> },
            { path: 'workload-identity', element: <ApplicationsPage defaultTab="workload-identity" /> },
            { path: 'workload-identity/create', element: <WorkloadIdentityAddOrUpdateForm /> },
            { path: 'workload-identity/:federationId', element: <WorkloadIdentityDetailsPage /> },
            { path: 'workload-identity/:federationId/edit', element: <WorkloadIdentityAddOrUpdateForm /> },
            { path: 'policies', element: <ApisResourcesPage defaultTab="policies" /> },
            { path: 'policies/create', element: <PolicyAddOrUpdateForm /> },
            { path: 'policies/:policyId', element: <PolicyDetailsPage /> },
            { path: 'policies/:policyId/edit', element: <PolicyAddOrUpdateForm /> },
            { path: 'registration-flows', element: <AuthenticationPage defaultTab="registration-flows" /> },
            { path: 'registration-flows/create', element: <RegistrationFlowAddOrUpdateForm /> },
            { path: 'registration-flows/:registrationFlowId', element: <RegistrationFlowDetailsPage /> },
            { path: 'registration-flows/:registrationFlowId/edit', element: <RegistrationFlowAddOrUpdateForm /> },
            { path: 'branding', element: <BrandingPage /> },
            { path: 'branding/templates/create', element: <BrandingForm /> },
            { path: 'branding/templates/:brandingId', element: <BrandingDetailsPage /> },
            { path: 'branding/templates/:brandingId/edit', element: <BrandingForm /> },
            { path: 'branding/email-templates/:templateId', element: <EmailTemplateDetailsPage /> },
            { path: 'branding/email-templates/:templateId/edit', element: <EmailTemplateForm /> },
            { path: 'branding/sms-templates/:templateId', element: <SmsTemplateDetailsPage /> },
            { path: 'branding/sms-templates/:templateId/edit', element: <SmsTemplateForm /> },
            { path: 'messaging', element: <MessagingPage /> },
            { path: 'messaging/email/configure', element: <EmailConfigPage /> },
            { path: 'messaging/sms/configure', element: <SMSConfigPage /> },
            // Self-service (profile, settings, MFA, sessions) lives in the
            // identity app. Keeping a second copy here meant every change had to
            // be made twice, and the two drifted. See lib/identityAccountUrl.
            { path: '*', element: <NotFoundPage /> },
          ],
        }],
      },
    ],
  },
]
