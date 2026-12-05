/**
 * Tenant Extra Reducers
 * Async thunk reducers for tenant slice
 */

import i18n from '@/i18n'
import type { ActionReducerMapBuilder } from '@reduxjs/toolkit'
import { bootstrapToTenantEntity } from '@/services'
import { initializeTenantAsync } from './actions'
import type { TenantState } from './types'

export const tenantExtraReducers = (builder: ActionReducerMapBuilder<TenantState>) => {
  builder
    // Initialize tenant (domain bootstrap)
    .addCase(initializeTenantAsync.pending, (state) => {
      state.isLoading = true
      state.error = null
    })
    .addCase(initializeTenantAsync.fulfilled, (state, action) => {
      state.isLoading = false
      state.bootstrap = action.payload
      state.currentTenant = bootstrapToTenantEntity(action.payload)
      state.error = null
    })
    .addCase(initializeTenantAsync.rejected, (state, action) => {
      state.isLoading = false
      state.error = action.error.message || i18n.t('components.store.initializeTenantFailed')
    })
}
