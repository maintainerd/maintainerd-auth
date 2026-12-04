/**
 * Tenant Slice
 * Redux slice for tenant state management
 */

import { createSlice } from '@reduxjs/toolkit'
import { tenantExtraReducers } from './extra-reducers'
import type { TenantState } from './types'

const initialState: TenantState = {
  currentTenant: null,
  bootstrap: null,
  isLoading: false,
  error: null
}

// The tenant belongs to the host, which never changes for the page's life, so
// nothing clears it: signing out keeps the same tenant's branding and client.
const tenantSlice = createSlice({
  name: 'tenant',
  initialState,
  reducers: {},
  extraReducers: tenantExtraReducers
})

export default tenantSlice.reducer
