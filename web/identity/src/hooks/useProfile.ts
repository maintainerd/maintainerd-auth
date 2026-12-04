/**
 * Profile Hook
 * Creates the first profile during registration (register/profile).
 */

import { useCallback, useState } from 'react'
import { createRegisterProfile } from '@/services'
import type { CreateProfileRequest } from '@/services/api/auth/types'

export function useProfile() {
  const [isLoading, setIsLoading] = useState(false)

  // Errors propagate: the register form shows them next to the form, not in a
  // toast (UIX-111). The caller re-reads the account afterwards, so the session
  // state lives only in the auth store (UIX-110).
  const createProfileForRegister = useCallback(async (data: CreateProfileRequest) => {
    setIsLoading(true)
    try {
      return await createRegisterProfile(data)
    } finally {
      setIsLoading(false)
    }
  }, [])

  return { isLoading, createProfileForRegister }
}
