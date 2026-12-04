/**
 * Tenant Slice
 * Redux slice for tenant state management
 */

import { createSlice, type PayloadAction } from '@reduxjs/toolkit'
import { tenantExtraReducers } from './extra-reducers'
import type { TenantState } from './types'
import type { BrandingPublic } from '@/services/api/tenants/types'

const initialState: TenantState = {
  currentTenant: null,
  surface: null,
  identityUrl: null,
  consoleUrl: null,
  consoleClient: null,
  error: null,
  setupRoute: null,
  unavailableCode: null,
}

const tenantSlice = createSlice({
  name: 'tenant',
  initialState,
  reducers: {
    setTenantBranding: (state: TenantState, action: PayloadAction<BrandingPublic | null>) => {
      if (!state.currentTenant) return
      if (action.payload) {
        state.currentTenant.branding = action.payload
      } else {
        delete state.currentTenant.branding
      }
    },
    tenantUnavailable: (state: TenantState, action: PayloadAction<string>) => {
      state.unavailableCode = action.payload
    },
  },
  extraReducers: tenantExtraReducers
})

export const { setTenantBranding, tenantUnavailable } = tenantSlice.actions
export default tenantSlice.reducer
