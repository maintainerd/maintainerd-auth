import { createAsyncThunk } from '@reduxjs/toolkit'
import { fetchTenantBootstrap } from '@/services/api/tenants'
import { getSetupStatus } from '@/services/api/setup'

// Resolve the tenant for the current host via the backend bootstrap endpoint.
// The backend resolves the tenant from the FULL host — the console passes the
// whole host and never parses a slug itself.
export const bootstrapTenantAsync = createAsyncThunk(
  'tenant/bootstrap',
  async (domain: string) => {
    return await fetchTenantBootstrap(domain)
  }
)

// Asked only when the host resolved to no tenant: a fresh install has none, and
// its first-run wizard is where the visitor belongs. Resolves to the wizard
// step, or null when setup is complete (the tenant lookup simply failed).
export const detectSetupAsync = createAsyncThunk(
  'tenant/detectSetup',
  async (): Promise<string | null> => {
    const status = (await getSetupStatus()).data
    if (!status || status.is_setup_complete) return null
    return status.is_tenant_setup ? '/setup/admin' : '/setup/tenant'
  }
)
