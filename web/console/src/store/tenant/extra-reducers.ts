/**
 * Tenant Extra Reducers
 * Async thunk reducers for tenant slice
 */

import type { ActionReducerMapBuilder } from '@reduxjs/toolkit'
import i18n from '@/i18n'
import { bootstrapTenantAsync, detectSetupAsync } from './actions'
import type { TenantEntity } from '@/services/api/tenants/types'
import type { TenantState } from './types'

export const tenantExtraReducers = (builder: ActionReducerMapBuilder<TenantState>) => {
  builder
    // Bootstrap tenant from host (new backend tenant-bootstrap endpoint).
    .addCase(bootstrapTenantAsync.pending, (state) => {
      state.error = null
    })
    .addCase(bootstrapTenantAsync.fulfilled, (state, action) => {
      const data = action.payload
      const t = data.tenant
      const normalized: TenantEntity = {
        tenant_id: t.tenant_id,
        name: t.name,
        display_name: t.display_name,
        description: t.description,
        status: t.status,
        is_system: t.is_system,
        created_at: '',
        updated_at: '',
        branding: data.branding,
        password_config: data.password_config,
        registration_config: data.registration_config,
      }
      state.currentTenant = normalized
      state.surface = data.surface
      state.identityUrl = data.identity_url
      state.consoleUrl = data.console_url
      state.consoleClient = data.client ?? null
      state.error = null
    })
    .addCase(bootstrapTenantAsync.rejected, (state, action) => {
      state.error = action.error.message || i18n.t('components.services.failed.bootstrapTenant')
    })
    // A failed setup-status read leaves setupRoute null, so the failed tenant
    // lookup reads as an outage.
    .addCase(detectSetupAsync.fulfilled, (state, action) => {
      state.setupRoute = action.payload
    })
}
