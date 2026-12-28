/**
 * Setup Hooks
 * Custom hooks for setup operations (tenant, admin, profile)
 */
import { useCallback, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { useToast } from '@/hooks/useToast'
import i18n from '@/i18n'
import {
  createTenantWithDefaults,
  createAdmin,
  completeSetup,
  getSetupStatus,
  setSetupToken,
} from '@/services'
import type { CreateAdminRequest, SetupStatusData } from '@/services/api/setup/types'

// The wizard's in-memory setup token travels with the setup hooks (ARC-017).
export { getSetupToken, setSetupToken } from '@/services'

export function useSetupStatus() {
  const [status, setStatus] = useState<SetupStatusData | null>(null)
  const [isLoading, setIsLoading] = useState(false)
  // Failures were swallowed into a null status, and the setup pages render
  // nothing while status is null — so a backend blip during first-run left the
  // user on a permanently blank white screen with no message and no retry.
  const [isError, setIsError] = useState(false)

  const checkStatus = useCallback(async () => {
    setIsLoading(true)
    setIsError(false)
    try {
      const response = await getSetupStatus()
      if (response.success && response.data) {
        setStatus(response.data)
        return response.data
      }
      setIsError(true)
      return null
    } catch {
      setIsError(true)
      return null
    } finally {
      setIsLoading(false)
    }
  }, [])

  return { status, isLoading, isError, checkStatus }
}

// TEN-017: on a controlled instance core owns tenant lifecycle (create,
// rename, status, delete), so the console offers none of those actions.
export function useControlledMode(): boolean {
  const { data } = useQuery({
    queryKey: ['setup-status', 'controlled'],
    queryFn: async () => (await getSetupStatus()).data?.controlled === true,
    staleTime: Infinity,
  })
  return data === true
}

// The setup endpoints answer 401 for one reason: the setup token. It is
// forgotten, so the form asks again instead of resending the refused one.
function setupTokenRefused(error: unknown): boolean {
  if ((error as { status?: number } | null)?.status !== 401) return false
  setSetupToken('')
  return true
}

export function useSetupTenant() {
  const navigate = useNavigate()
  const { showError, showSuccess } = useToast()
  const [isLoading, setIsLoading] = useState(false)

  const createTenantWithDefaultsHook = useCallback(
    async (name: string, display_name: string, description?: string) => {
      setIsLoading(true)
      try {
        const response = await createTenantWithDefaults(name, display_name, description || '')
        showSuccess(i18n.t('components.hooks.setup.tenantCreated'))
        navigate('/setup/admin')
        return { success: true, data: response }
      } catch (error: unknown) {
        if (setupTokenRefused(error)) return { success: false, tokenRefused: true }
        if (error instanceof Error) {
          showError(error, i18n.t('components.hooks.setup.createTenantFailed'))
          return { success: false, message: error.message }
        }
        showError(i18n.t('components.services.unknownError'), i18n.t('components.hooks.setup.createTenantFailed'))
        return { success: false, message: i18n.t('components.services.unknownError') }
      } finally {
        setIsLoading(false)
      }
    },
    [navigate, showError, showSuccess],
  )

  return { isLoading, createTenantWithDefaults: createTenantWithDefaultsHook }
}

export function useSetupAdmin() {
  const { showError } = useToast()
  const [isLoading, setIsLoading] = useState(false)

  // create_admin then complete. Only complete flips the tenant from `pending`
  // to `active`, and AuthEndpointTenantStatusMiddleware rejects every login
  // against a non-active tenant with 403 "tenant_unavailable" — so stopping
  // after create_admin produced a tenant nobody could ever sign in to.
  //
  // The admin's PROFILE is not created here. The admin signs in through the
  // identity app, which asks for their name when no profile exists yet and
  // derives the display name from it. /setup/complete does not gate on it.
  const createAdminAccount = useCallback(
    async (data: { email: string; password: string }) => {
      setIsLoading(true)
      try {
        const adminData: CreateAdminRequest = {
          fullname: data.email.split('@')[0],
          password: data.password,
          email: data.email,
        }
        await createAdmin(adminData)
        await completeSetup()

        // A full load, so boot resolves the tenant that now exists and the
        // admin lands on its sign-in page.
        window.location.replace('/')
        return { success: true }
      } catch (error: unknown) {
        if (setupTokenRefused(error)) return { success: false, tokenRefused: true }
        if (error instanceof Error) {
          showError(error, i18n.t('components.hooks.setup.completeSetupFailed'))
          return { success: false, message: error.message }
        }
        showError(i18n.t('components.services.unknownError'), i18n.t('components.hooks.setup.completeSetupFailed'))
        return { success: false, message: i18n.t('components.services.unknownError') }
      } finally {
        setIsLoading(false)
      }
    },
    [showError],
  )

  return { isLoading, createAdminAccount }
}
