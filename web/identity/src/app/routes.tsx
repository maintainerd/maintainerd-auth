/* eslint-disable react-refresh/only-export-components -- a route table: it exports route objects, and HMR reloads it as a whole. */
import { lazy, Suspense } from 'react'
import { Navigate, Outlet, type RouteObject } from 'react-router-dom'
import { AppBootstrap } from '@/components/auth/AppBootstrap'
import { RouteAnnouncer } from '@/components/auth/RouteAnnouncer'
import { useLeaveBlocker } from '@maintainerd/auth-platform/hooks/useLeaveBlocker'
import { RouteErrorBoundary } from '@/components/ErrorBoundary'
import AppLoadingScreen from '@/components/layout/AppLoadingScreen'
import { StepUpProvider } from '@/components/stepup/StepUpProvider'
import type { RouteHandle } from '@/utils/postAuthRoute'
// The boot gate renders it too, so it is part of the shell.
import ServiceUnavailablePage from '@/pages/service-unavailable/ServiceUnavailablePage'

// Route pages are code-split with React.lazy so the initial bundle only carries
// the app shell; each route's chunk is fetched on demand. <Suspense> shows the
// existing bootstrap splash while a chunk loads.
const NoAccessPage = lazy(() => import('@/pages/no-access/NoAccessPage'))
const LoginPage = lazy(() => import('@/pages/login'))
const RegisterPage = lazy(() => import('@/pages/register'))
const RegisterInvitePage = lazy(() => import('@/pages/register/invite/RegisterInvitePage'))
const ForgotPasswordPage = lazy(() => import('@/pages/forgot-password'))
const ResetPasswordPage = lazy(() => import('@/pages/reset-password'))
const MagicLinkPage = lazy(() => import('@/pages/magic-link/MagicLinkPage'))
const RegisterProfilePage = lazy(() => import('@/pages/register/profile'))
const VerifyEmailPage = lazy(() => import('@/pages/register/verify-email/VerifyEmailPage'))
const LoginSuccessPage = lazy(() => import('@/pages/login-success'))
const OAuthAuthorizePage = lazy(() => import('@/pages/oauth/authorize/OAuthAuthorizePage'))
const OAuthCallbackPage = lazy(() => import('@/pages/oauth/callback/OAuthCallbackPage'))
const LogoutPage = lazy(() => import('@/pages/logout/LogoutPage'))
const OAuthConsentPage = lazy(() => import('@/pages/oauth/consent/OAuthConsentPage'))
const OAuthDevicePage = lazy(() => import('@/pages/oauth/device/OAuthDevicePage'))
const OAuthCIBAPage = lazy(() => import('@/pages/oauth/ciba/OAuthCIBAPage'))
const OAuthGrantsPage = lazy(() => import('@/pages/oauth/grants/OAuthGrantsPage'))
const OAuthEndSessionPage = lazy(() => import('@/pages/oauth/end-session/OAuthEndSessionPage'))
const MFAPage = lazy(() => import('@/pages/account/mfa'))
const MFATotpPage = lazy(() => import('@/pages/account/mfa/TOTPSetupPage'))
const MFAPasskeyPage = lazy(() => import('@/pages/account/mfa/PasskeySetupPage'))
const MFASmsPage = lazy(() => import('@/pages/account/mfa/SMSSetupPage'))
const MFABackupCodesPage = lazy(() => import('@/pages/account/mfa/BackupCodesPage'))
const MFAEmailOtpPage = lazy(() => import('@/pages/account/mfa/EmailOtpSetupPage'))
const SMSLoginPage = lazy(() => import('@/pages/sms-login/SMSLoginPage'))
const LinkedIdentitiesPage = lazy(() => import('@/pages/account/identities/LinkedIdentitiesPage'))
const VerifyPhonePage = lazy(() => import('@/pages/account/phone/VerifyPhonePage'))
const BackupCodeRecoveryPage = lazy(() => import('@/pages/recovery/BackupCodeRecoveryPage'))
const AccountLockedPage = lazy(() => import('@/pages/account-locked/AccountLockedPage'))
const TooManyRequestsPage = lazy(() => import('@/pages/too-many-requests/TooManyRequestsPage'))
const TenantUnavailablePage = lazy(() => import('@/pages/tenant-unavailable/TenantUnavailablePage'))
const NotFoundPage = lazy(() => import('@/pages/not-found/NotFoundPage'))
const AccountLinkPage = lazy(() => import('@/pages/account-link/AccountLinkPage'))
const DeleteAccountPage = lazy(() => import('@/pages/account/delete/DeleteAccountPage'))
const DeletionScheduledPage = lazy(() => import('@/pages/account-deletion/DeletionScheduledPage'))
const CancelDeletionPage = lazy(() => import('@/pages/account-deletion/CancelDeletionPage'))
const AccountProfilesPage = lazy(() => import('@/pages/account/profiles/AccountProfilesPage'))
const AccountProfileFormPage = lazy(() => import('@/pages/account/profiles/ProfileFormPage'))
const AccountSecurityPage = lazy(() => import('@/pages/account/security/AccountSecurityPage'))
const ChangeEmailPage = lazy(() => import('@/pages/account/security/ChangeEmailPage'))
const ChangeUsernamePage = lazy(() => import('@/pages/account/security/ChangeUsernamePage'))
const ChangePasswordPage = lazy(() => import('@/pages/account/security/ChangePasswordPage'))
const AccountSessionsPage = lazy(() => import('@/pages/account/sessions/AccountSessionsPage'))
const AccountDevicesPage = lazy(() => import('@/pages/account/devices/AccountDevicesPage'))
const AccountSettingsPage = lazy(() => import('@/pages/account/settings/AccountSettingsPage'))
const AccountDataPage = lazy(() => import('@/pages/account/data/AccountDataPage'))

/** Boot gate around every route; a lazy page's chunk shows the boot splash. */
function RootLayout() {
  useLeaveBlocker()
  return (
    <StepUpProvider>
      <AppBootstrap>
        <Suspense fallback={<AppLoadingScreen />}>
          <RouteAnnouncer />
          <Outlet />
        </Suspense>
      </AppBootstrap>
    </StepUpProvider>
  )
}

/**
 * Every route of the identity app (UIX-110), grouped by who may open them:
 * each group is a pathless layout route declaring `handle.access`, read by the
 * boot gate and RouteGuard (utils/postAuthRoute). `tenantOptional` marks the
 * pages an explicit client_id carries when the domain lookup fails.
 *
 * The root's error element is the branded full-page error, outside the boot
 * gate, so a crash in boot, the guard or a page is never a white screen; it
 * clears on navigation. Exported so tests render the real table.
 */
export const routes: RouteObject[] = [
  {
    element: <RootLayout />,
    errorElement: <RouteErrorBoundary />,
    children: [
      {
        handle: { access: 'open' } satisfies RouteHandle,
        children: [
          { path: '/no-access', element: <NoAccessPage /> },
          { path: '/service-unavailable', element: <ServiceUnavailablePage />, handle: { tenantOptional: true } },
          { path: '/register/invite', element: <RegisterInvitePage />, handle: { tenantOptional: true } },
          { path: '/callback', element: <OAuthCallbackPage /> },
          { path: '/oauth/end_session', element: <OAuthEndSessionPage />, handle: { tenantOptional: true } },
          { path: '/oauth/end-session', element: <OAuthEndSessionPage />, handle: { tenantOptional: true } },
          { path: '/end-session', element: <OAuthEndSessionPage />, handle: { tenantOptional: true } },
          // Where RP-initiated logout ends: the person has just signed out, so it
          // renders without a session (and for the refused ?error= variant) (UIX-251).
          { path: '/logout', element: <LogoutPage /> },
          { path: '/account-locked', element: <AccountLockedPage /> },
          { path: '/too-many-requests', element: <TooManyRequestsPage /> },
          { path: '/tenant-unavailable', element: <TenantUnavailablePage /> },
          { path: '/account-link', element: <AccountLinkPage /> },
          { path: '/account/deletion/scheduled', element: <DeletionScheduledPage /> },
          { path: '/account/deletion/cancel', element: <CancelDeletionPage /> },
        ],
      },
      {
        handle: { access: 'home' } satisfies RouteHandle,
        children: [
          { path: '/', element: <Navigate to="/login" replace /> },
        ],
      },
      {
        handle: { access: 'guest' } satisfies RouteHandle,
        children: [
          { path: '/login', element: <LoginPage />, handle: { tenantOptional: true } },
          { path: '/register', element: <RegisterPage />, handle: { tenantOptional: true } },
          { path: '/forgot-password', element: <ForgotPasswordPage /> },
          { path: '/reset-password', element: <ResetPasswordPage />, handle: { tenantOptional: true } },
          { path: '/magic-link', element: <MagicLinkPage />, handle: { tenantOptional: true } },
          // Other ways to sign in, linked from the login form and the lockout
          // page: a signed-out visitor must reach them (TST-022, UIX-118).
          { path: '/sms-login', element: <SMSLoginPage /> },
          { path: '/recovery', element: <BackupCodeRecoveryPage /> },
        ],
      },
      {
        handle: { access: 'verify-email' } satisfies RouteHandle,
        children: [
          { path: '/email-verification', element: <VerifyEmailPage /> },
        ],
      },
      {
        handle: { access: 'profile-setup' } satisfies RouteHandle,
        children: [
          { path: '/register/profile', element: <RegisterProfilePage />, handle: { tenantOptional: true } },
        ],
      },
      {
        handle: { access: 'continuation' } satisfies RouteHandle,
        children: [
          { path: '/login-success', element: <LoginSuccessPage /> },
        ],
      },
      {
        handle: { access: 'authorize' } satisfies RouteHandle,
        children: [
          { path: '/authorize', element: <OAuthAuthorizePage />, handle: { tenantOptional: true } },
          { path: '/oauth/authorize', element: <OAuthAuthorizePage />, handle: { tenantOptional: true } },
        ],
      },
      {
        handle: { access: 'oauth' } satisfies RouteHandle,
        children: [
          { path: '/oauth/consent/:challengeId', element: <OAuthConsentPage />, handle: { tenantOptional: true } },
          { path: '/device', element: <OAuthDevicePage />, handle: { tenantOptional: true } },
          { path: '/oauth/device', element: <OAuthDevicePage />, handle: { tenantOptional: true } },
          { path: '/ciba', element: <OAuthCIBAPage />, handle: { tenantOptional: true } },
          { path: '/oauth/ciba', element: <OAuthCIBAPage />, handle: { tenantOptional: true } },
          { path: '/oauth/grants', element: <OAuthGrantsPage />, handle: { tenantOptional: true } },
        ],
      },
      {
        handle: { access: 'session' } satisfies RouteHandle,
        children: [
          { path: '*', element: <NotFoundPage /> },
        ],
      },
      {
        // The self-service account area (the default access).
        handle: { access: 'account' } satisfies RouteHandle,
        children: [
          { path: '/account/mfa', element: <MFAPage /> },
          { path: '/account/mfa/totp', element: <MFATotpPage /> },
          { path: '/account/mfa/passkeys', element: <MFAPasskeyPage /> },
          { path: '/account/mfa/sms', element: <MFASmsPage /> },
          { path: '/account/mfa/email-otp', element: <MFAEmailOtpPage /> },
          { path: '/account/mfa/backup-codes', element: <MFABackupCodesPage /> },
          { path: '/account/identities', element: <LinkedIdentitiesPage /> },
          { path: '/account/phone', element: <VerifyPhonePage /> },
          { path: '/account/delete', element: <DeleteAccountPage /> },
          { path: '/account', element: <Navigate to="/account/profile" replace /> },
          { path: '/account/profile', element: <AccountProfilesPage /> },
          { path: '/account/profile/new', element: <AccountProfileFormPage /> },
          { path: '/account/profile/:profileId/edit', element: <AccountProfileFormPage /> },
          { path: '/account/security', element: <AccountSecurityPage /> },
          { path: '/account/security/email', element: <ChangeEmailPage /> },
          { path: '/account/security/username', element: <ChangeUsernamePage /> },
          { path: '/account/security/password', element: <ChangePasswordPage /> },
          { path: '/account/sessions', element: <AccountSessionsPage /> },
          { path: '/account/devices', element: <AccountDevicesPage /> },
          { path: '/account/settings', element: <AccountSettingsPage /> },
          { path: '/account/data', element: <AccountDataPage /> },
        ],
      },
    ],
  },
]
